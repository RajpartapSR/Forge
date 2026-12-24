package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
)

const animMagic = 0x464E4D31 // "FNM1"

// AnimSet is every clip of the project and which one is open.
type AnimSet struct {
	Clips []*Clip
	Cur   int
}

// Clone copies the set (caches are shared).
func (s *AnimSet) Clone() *AnimSet {
	n := &AnimSet{Cur: s.Cur}
	for _, c := range s.Clips {
		n.Clips = append(n.Clips, c.Clone())
	}
	return n
}

type animWriter struct{ buf bytes.Buffer }

func (w *animWriter) i32(v int) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(int32(v)))
	w.buf.Write(b[:])
}
func (w *animWriter) f32(v float32) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
	w.buf.Write(b[:])
}
func (w *animWriter) b(v bool) {
	if v {
		w.buf.WriteByte(1)
	} else {
		w.buf.WriteByte(0)
	}
}
func (w *animWriter) str(s string) {
	u := encodeModifiedUTF8(s)
	w.buf.WriteByte(byte(len(u) >> 8))
	w.buf.WriteByte(byte(len(u)))
	w.buf.Write(u)
}
func (w *animWriter) v3(v V3) {
	for _, f := range v {
		w.f32(f)
	}
}

func (w *animWriter) chanOut(ch *Chan) {
	w.str(ch.Name)
	w.b(ch.Follow)
	w.i32(ch.Parent)
	w.v3(ch.Pivot)
	w.b(ch.Custom)
	w.b(ch.Muted)
	w.i32(len(ch.IDs))
	for _, id := range ch.IDs {
		w.i32(id)
	}
	w.i32(len(ch.Keys))
	for _, k := range ch.Keys {
		w.i32(k.F)
		w.v3(k.Pos)
		w.v3(k.Rot)
		w.v3(k.Scl)
		w.buf.WriteByte(byte(k.Ease))
	}
}

func (w *animWriter) clipOut(c *Clip) {
	w.str(c.Name)
	w.i32(c.Frames)
	w.i32(c.Fps)
	w.b(c.Loop)
	w.chanOut(&c.Whole)
	w.i32(len(c.Chans))
	for _, ch := range c.Chans {
		w.chanOut(ch)
	}
	ids := make([]int, 0, len(c.Verts))
	for id := range c.Verts {
		ids = append(ids, id)
	}
	sortInts(ids)
	w.i32(len(ids))
	for _, id := range ids {
		v := c.Verts[id]
		w.i32(id)
		w.i32(len(v.Keys))
		for _, k := range v.Keys {
			w.i32(k.F)
			w.v3(k.Off)
			w.buf.WriteByte(byte(k.Ease))
		}
	}
	w.b(c.Cache != nil)
	if pc := c.Cache; pc != nil {
		w.str(pc.Name)
		w.i32(pc.Frames)
		w.i32(len(pc.IDs))
		for _, id := range pc.IDs {
			w.i32(id)
		}
		for _, f := range pc.Data {
			w.f32(f)
		}
	}
}

func sortInts(a []int) {
	// small insertion-free helper: sort.Ints without importing sort twice in this file's namespace
	quick(a, 0, len(a)-1)
}

func quick(a []int, lo, hi int) {
	for lo < hi {
		p := a[(lo+hi)/2]
		i, j := lo, hi
		for i <= j {
			for a[i] < p {
				i++
			}
			for a[j] > p {
				j--
			}
			if i <= j {
				a[i], a[j] = a[j], a[i]
				i++
				j--
			}
		}
		if j-lo < hi-i {
			quick(a, lo, j)
			lo = i
		} else {
			quick(a, i, hi)
			hi = j
		}
	}
}

// EncodeAnim writes the clips as bytes.
func EncodeAnim(s *AnimSet) []byte {
	var w animWriter
	w.i32(animMagic)
	w.i32(1)
	w.i32(s.Cur)
	w.i32(len(s.Clips))
	for _, c := range s.Clips {
		w.clipOut(c)
	}
	return w.buf.Bytes()
}

// EncodeClip writes one clip as a .fanim file.
func EncodeClip(c *Clip) []byte { return EncodeAnim(&AnimSet{Clips: []*Clip{c}}) }

type animReader struct {
	r   *bytes.Reader
	err error
}

func (j *animReader) fail(msg string) {
	if j.err == nil {
		j.err = errors.New(msg)
	}
}
func (j *animReader) i32() int {
	var b [4]byte
	if j.err != nil {
		return 0
	}
	if n, err := j.r.Read(b[:]); err != nil || n != 4 {
		j.fail("short")
		return 0
	}
	return int(int32(binary.BigEndian.Uint32(b[:])))
}
func (j *animReader) f32() float32 {
	var b [4]byte
	if j.err != nil {
		return 0
	}
	if n, err := j.r.Read(b[:]); err != nil || n != 4 {
		j.fail("short")
		return 0
	}
	return math.Float32frombits(binary.BigEndian.Uint32(b[:]))
}
func (j *animReader) byte1() byte {
	if j.err != nil {
		return 0
	}
	b, err := j.r.ReadByte()
	if err != nil {
		j.fail("short")
	}
	return b
}
func (j *animReader) b() bool { return j.byte1() == 1 }
func (j *animReader) str() string {
	if j.err != nil {
		return ""
	}
	hi, lo := j.byte1(), j.byte1()
	n := int(hi)<<8 | int(lo)
	if n > j.r.Len() {
		j.fail("short")
		return ""
	}
	buf := make([]byte, n)
	j.r.Read(buf)
	return decodeModifiedUTF8(buf)
}
func (j *animReader) v3() V3 { return V3{j.f32(), j.f32(), j.f32()} }

// count reads a number of items and checks that the rest of the file could hold them.
func (j *animReader) count(max, perItem int) int {
	n := j.i32()
	if j.err != nil {
		return 0
	}
	if n < 0 || n > max || (perItem > 0 && n > j.r.Len()/perItem) {
		j.fail("bad count")
		return 0
	}
	return n
}

func (j *animReader) chanIn(ch *Chan) {
	ch.Name = j.str()
	ch.Follow = j.b()
	ch.Parent = j.i32()
	ch.Pivot = j.v3()
	ch.Custom = j.b()
	ch.Muted = j.b()
	n := j.count(stateLimit, 4)
	ch.IDs = make([]int, 0, n)
	for i := 0; i < n && j.err == nil; i++ {
		ch.IDs = append(ch.IDs, j.i32())
	}
	n = j.count(MaxChanKeys, 41)
	ch.Keys = make([]TKey, 0, n)
	for i := 0; i < n && j.err == nil; i++ {
		var k TKey
		k.F = j.i32()
		k.Pos, k.Rot, k.Scl = j.v3(), j.v3(), j.v3()
		k.Ease = Ease(j.byte1())
		ch.Keys = append(ch.Keys, k)
	}
}

func (j *animReader) clipIn() *Clip {
	c := &Clip{Verts: map[int]*VChan{}}
	c.Name = j.str()
	c.Frames = j.i32()
	c.Fps = j.i32()
	c.Loop = j.b()
	j.chanIn(&c.Whole)
	n := j.count(MaxChans, 30)
	for i := 0; i < n && j.err == nil; i++ {
		ch := &Chan{}
		j.chanIn(ch)
		c.Chans = append(c.Chans, ch)
	}
	nv := j.count(MaxVertTracks, 8)
	total := 0
	for i := 0; i < nv && j.err == nil; i++ {
		id := j.i32()
		nk := j.count(MaxClipFrames+1, 17)
		total += nk
		if total > MaxVertKeys {
			j.fail("too many keys")
			break
		}
		v := &VChan{Keys: make([]VKey, 0, nk)}
		for k := 0; k < nk && j.err == nil; k++ {
			var vk VKey
			vk.F = j.i32()
			vk.Off = j.v3()
			vk.Ease = Ease(j.byte1())
			v.Keys = append(v.Keys, vk)
		}
		c.Verts[id] = v
	}
	if j.b() {
		pc := &PointCache{}
		pc.Name = j.str()
		pc.Frames = j.i32()
		np := j.count(stateLimit, 4)
		if pc.Frames < 0 || pc.Frames > MaxClipFrames+1 || (np > 0 && pc.Frames*np > MaxCachePoints) {
			j.fail("bad cache")
			return c
		}
		pc.IDs = make([]int, 0, np)
		for i := 0; i < np && j.err == nil; i++ {
			pc.IDs = append(pc.IDs, j.i32())
		}
		want := pc.Frames * np * 3
		if want*4 > j.r.Len() {
			j.fail("short")
			return c
		}
		pc.Data = make([]float32, want)
		for i := range pc.Data {
			pc.Data[i] = j.f32()
		}
		if j.err == nil {
			c.Cache = pc
		}
	}
	return c
}

// DecodeAnim reads bytes made by EncodeAnim. Every clip comes back fixed up and safe to use.
func DecodeAnim(data []byte) (*AnimSet, error) {
	j := &animReader{r: bytes.NewReader(data)}
	if j.i32() != animMagic {
		return nil, errors.New("not a Forge animation")
	}
	if v := j.i32(); v != 1 {
		return nil, errors.New("unknown animation version")
	}
	s := &AnimSet{}
	s.Cur = j.i32()
	n := j.count(MaxClips, 30)
	for i := 0; i < n && j.err == nil; i++ {
		c := j.clipIn()
		if j.err != nil {
			break
		}
		c.Fix()
		s.Clips = append(s.Clips, c)
	}
	if j.err != nil {
		return nil, j.err
	}
	if s.Cur < 0 || s.Cur >= len(s.Clips) {
		s.Cur = 0
	}
	return s, nil
}

func animPath(dir string) string { return filepath.Join(dir, "anim.bin") }

// SaveAnim writes the clips next to the project (or removes the file when there are none). A save that began before
// DeleteState ran is dropped.
func SaveAnim(dir string, s *AnimSet) {
	ep := epoch.Load()
	fileLock.Lock()
	defer fileLock.Unlock()
	if ep != epoch.Load() {
		return
	}
	writeAnim(dir, s)
}

// writeAnim does the writing for SaveAnim; the caller holds the file lock.
func writeAnim(dir string, s *AnimSet) {
	if s == nil || len(s.Clips) == 0 {
		os.Remove(animPath(dir))
		return
	}
	os.MkdirAll(dir, 0o755)
	WriteFileSafe(animPath(dir), EncodeAnim(s))
}

// LoadAnim reads the clips saved with the project (nil when there are none or the file is damaged, which is then set aside).
func LoadAnim(dir string) *AnimSet {
	data, err := os.ReadFile(animPath(dir))
	if err != nil {
		return nil
	}
	s, err := DecodeAnim(data)
	if err != nil {
		os.Rename(animPath(dir), filepath.Join(dir, "anim.bad"))
		return nil
	}
	return s
}
