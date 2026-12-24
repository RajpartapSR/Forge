package core

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"unicode/utf16"
)

const (
	stateMagic = 1397109249
	stateLimit = 20000000
)

var (
	fileLock sync.Mutex
	epoch    atomic.Int64
)

// LoadState restores the saved project from dir/state.bin (if any).
func LoadState(dir string, m *Model) {
	path := filepath.Join(dir, "state.bin")
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if err := decodeState(data, m); err == nil {
		loadTextureState(dir, m)
		loadSnapshots(dir, m)
		loadLinks(dir, m)
		loadGuides(dir, m)
		LoadKind(dir, m)
		loadModelAnim(dir, m)
	} else {
		m.mu.Lock()
		m.Nodes = map[int]*DataNode{}
		m.Triangles = map[int]*Triangle{}
		m.Links, m.NextLink = nil, 0
		m.NextNode, m.NextTri = 0, 0
		m.mu.Unlock()
		os.Rename(path, filepath.Join(dir, "state.bad"))
	}
}

// LoadStateGeometry reads only the saved mesh into m (no pictures, no snapshots) and says whether there was a usable
// one. The start screen uses it to describe the session that "Continue" would bring back, without opening it.
func LoadStateGeometry(dir string, m *Model) bool {
	data, err := os.ReadFile(filepath.Join(dir, "state.bin"))
	if err != nil {
		return false
	}
	return decodeState(data, m) == nil
}

// stateReader reads the big-endian values the saved-state file is made of.
type stateReader struct {
	r   *bytes.Reader
	err error
}

func (j *stateReader) i32() int {
	var b [4]byte
	if _, err := io.ReadFull(j.r, b[:]); err != nil {
		j.err = err
		return 0
	}
	return int(int32(binary.BigEndian.Uint32(b[:])))
}
func (j *stateReader) f32() float32 {
	var b [4]byte
	if _, err := io.ReadFull(j.r, b[:]); err != nil {
		j.err = err
		return 0
	}
	return math.Float32frombits(binary.BigEndian.Uint32(b[:]))
}
func (j *stateReader) utf() string {
	var b [2]byte
	if _, err := io.ReadFull(j.r, b[:]); err != nil {
		j.err = err
		return ""
	}
	n := int(binary.BigEndian.Uint16(b[:]))
	buf := make([]byte, n)
	if _, err := io.ReadFull(j.r, buf); err != nil {
		j.err = err
		return ""
	}
	return decodeModifiedUTF8(buf)
}

func decodeModifiedUTF8(b []byte) string {
	var u []uint16
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c < 0x80:
			u = append(u, uint16(c))
			i++
		case c>>5 == 6 && i+1 < len(b):
			u = append(u, uint16(c&0x1F)<<6|uint16(b[i+1]&0x3F))
			i += 2
		case c>>4 == 14 && i+2 < len(b):
			u = append(u, uint16(c&0x0F)<<12|uint16(b[i+1]&0x3F)<<6|uint16(b[i+2]&0x3F))
			i += 3
		default:
			u = append(u, '?')
			i++
		}
	}
	return string(utf16.Decode(u))
}

func encodeModifiedUTF8(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		switch {
		case u != 0 && u < 0x80:
			out = append(out, byte(u))
		case u < 0x800:
			out = append(out, 0xC0|byte(u>>6), 0x80|byte(u&0x3F))
		default:
			out = append(out, 0xE0|byte(u>>12), 0x80|byte((u>>6)&0x3F), 0x80|byte(u&0x3F))
		}
	}
	if len(out) > 65535 {
		out = out[:65535]
	}
	return out
}

func decodeState(data []byte, m *Model) error {
	r := &stateReader{r: bytes.NewReader(data)}
	if r.i32() != stateMagic {
		return errors.New("bad magic")
	}
	nextNode, nextTri := r.i32(), r.i32()
	r.f32()
	r.f32()
	r.f32()
	r.f32()
	var flag [1]byte
	r.r.Read(flag[:])
	nn := r.i32()
	if r.err != nil || nn < 0 || nn > stateLimit {
		return errors.New("bad node count")
	}
	nodes := make(map[int]*DataNode)
	for i := 0; i < nn; i++ {
		key := r.i32()
		id := r.i32()
		x, y, z := r.f32(), r.f32(), r.f32()
		name := r.utf()
		if r.err != nil {
			return r.err
		}
		nodes[key] = &DataNode{ID: id, X: ClampCoord(x), Y: ClampCoord(y), Z: ClampCoord(z), Name: name}
	}
	nt := r.i32()
	if r.err != nil || nt < 0 || nt > stateLimit {
		return errors.New("bad triangle count")
	}
	tris := make(map[int]*Triangle)
	for i := 0; i < nt; i++ {
		key := r.i32()
		id := r.i32()
		a, b, c := r.i32(), r.i32(), r.i32()
		if r.err != nil {
			return r.err
		}
		tris[key] = &Triangle{ID: id, IDs: [3]int{a, b, c}}
	}
	// a damaged file must not leave ids that disagree with their keys, or faces that point at missing vertices
	for k, n := range nodes {
		n.ID = k
	}
	for k, t := range tris {
		t.ID = k
		if nodes[t.IDs[0]] == nil || nodes[t.IDs[1]] == nil || nodes[t.IDs[2]] == nil {
			delete(tris, k)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Nodes, m.Triangles = nodes, tris
	m.NextNode, m.NextTri = nextNode, nextTri
	m.FixCounters()
	return nil
}

func encodeState(s *Snapshot) []byte {
	var buf bytes.Buffer
	w := bufio.NewWriter(&buf)
	i32 := func(v int) { var b [4]byte; binary.BigEndian.PutUint32(b[:], uint32(int32(v))); w.Write(b[:]) }
	f32 := func(v float32) { var b [4]byte; binary.BigEndian.PutUint32(b[:], math.Float32bits(v)); w.Write(b[:]) }
	i32(stateMagic)
	i32(s.NextNode)
	i32(s.NextTri)
	f32(-100)
	f32(100)
	f32(0)
	f32(0)
	w.WriteByte(0)
	i32(len(s.NodeIDs))
	for i, k := range s.NodeIDs {
		i32(k)
		i32(k)
		f32(s.X[i])
		f32(s.Y[i])
		f32(s.Z[i])
		u := encodeModifiedUTF8(s.Names[i])
		w.WriteByte(byte(len(u) >> 8))
		w.WriteByte(byte(len(u)))
		w.Write(u)
	}
	i32(len(s.TriKeys))
	for i, k := range s.TriKeys {
		i32(k)
		i32(s.TriIDs[i])
		i32(s.Tris[i][0])
		i32(s.Tris[i][1])
		i32(s.Tris[i][2])
	}
	w.Flush()
	return buf.Bytes()
}

// SaveState writes the project to dir/state.bin and reports whether the mesh itself reached the disk. A save that
// started before DeleteState ran is dropped, so "Clear all" can never be undone by a late save.
//
// The snapshot is taken while the file lock is held: two saves started close together (autosaves run on their own
// goroutines) then write in the order they ran, so an older picture of the model can never overwrite a newer one.
func SaveState(dir string, m *Model) error {
	ep := epoch.Load()
	fileLock.Lock()
	defer fileLock.Unlock()
	if ep != epoch.Load() {
		return nil
	}
	SaveGuides(dir, m)
	SaveKind(dir, m)
	writeAnim(dir, m.Anim()) // the file lock is held here
	snap := m.Snapshot()
	if len(snap.NodeIDs) == 0 && len(snap.Tris) == 0 && len(snap.Mats) == 0 && len(snap.Links) == 0 && snap.NextNode == 0 && snap.NextTri == 0 {
		// A project with nothing in it has nothing to keep: no empty file is written, and one left from
		// earlier work is removed (this is what closing Forge after Delete All does).
		for _, n := range []string{"state.bin", "uvs.bin", "textures.bin", "snapshots.bin", "anim.bin", linksFile} {
			os.Remove(filepath.Join(dir, n))
		}
		lastTexSaved = nil
		return nil
	}
	data := encodeState(snap)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	err := WriteFileSafe(filepath.Join(dir, "state.bin"), data)
	saveTextureState(dir, snap)
	saveSnapshots(dir, m)
	saveLinks(dir, m)
	return err
}

func DeleteState(dir string) {
	fileLock.Lock()
	defer fileLock.Unlock()
	epoch.Add(1)
	for _, n := range []string{"state.bin", "state.tmp", "state.bad", "state.bin.part", "uvs.bin", "uvs.bad", "textures.bin", "textures.bad", "snapshots.bin", "snapshots.bad", "anim.bin", "anim.bad", linksFile, "links.bad", guidesFile, "guides.bad", kindFile} {
		os.Remove(filepath.Join(dir, n))
	}
	lastTexSaved = nil
}
