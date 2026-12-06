package core

import (
	"math"
	"sort"
	"strings"
)

// Animation. A Clip is its own layer on top of the mesh: it never changes the mesh. The mesh you edit stays the
// rest pose; a clip says how vertices are moved away from it at each frame. Three things can move vertices:
//
//   - a vertex track (Verts): an offset from rest that is keyed per vertex, for shape changes;
//   - a point cache (Cache): an offset for many vertices at every frame, for clips that were loaded;
//   - transform channels (Chans and Whole): move, rotate and scale a group of vertices about a pivot, and
//     a channel can have a parent, so an arm follows its body.
//
// Everything is looked up by vertex number, so editing the mesh afterwards never breaks a clip: vertices that are
// gone are skipped, and vertices that were added simply do not move until they are keyed.

type V3 [3]float32

// Ease says how the move into a key is shaped.
type Ease uint8

const (
	EaseSmooth Ease = iota // slow in, slow out (the default)
	EaseLinear             // constant speed
	EaseHold               // stay put until the key, then jump
)

func (e Ease) String() string {
	switch e {
	case EaseLinear:
		return "Linear"
	case EaseHold:
		return "Hold"
	}
	return "Smooth"
}

// Limits keep a damaged or hostile file from using all the memory.
const (
	MaxClips       = 16
	MaxClipFrames  = 7200
	MaxChans       = 128
	MaxChanKeys    = 20000
	MaxVertTracks  = 2000000
	MaxVertKeys    = 4000000
	MaxCachePoints = 40000000 // frames * points
)

// TKey is a transform at a frame: Pos is a move, Rot is a turn in degrees about X, then Y, then Z (applied in that
// order), Scl is a scale per axis.
type TKey struct {
	F             int
	Pos, Rot, Scl V3
	Ease          Ease
}

// IdentityKey is the rest pose at frame f: nothing moved, turned or scaled.
func IdentityKey(f int) TKey { return TKey{F: f, Scl: V3{1, 1, 1}} }

// VKey is a vertex's offset from rest at a frame.
type VKey struct {
	F    int
	Off  V3
	Ease Ease
}

// Chan is a transform channel.
type Chan struct {
	Name   string
	IDs    []int // the vertices it moves (ascending): a copy of the part's vertices when it was made
	Follow bool  // follow the live part of the same name when there is one (the app decides)
	Parent int   // the channel it hangs from (an earlier one), or -1 for the whole mesh only
	Pivot  V3
	Custom bool // Pivot was set by hand; otherwise the middle of the vertices at rest
	Muted  bool
	Keys   []TKey // ascending by frame
}

// VChan is one vertex's keys.
type VChan struct{ Keys []VKey }

// PointCache holds an offset from rest for IDs at every frame 0..Frames-1.
type PointCache struct {
	Name   string
	Frames int
	IDs    []int
	Data   []float32 // Frames * len(IDs) * 3
}

// Clip is one animation.
type Clip struct {
	Name   string
	Frames int // the last frame number (a clip has Frames+1 positions, 0..Frames)
	Fps    int
	Loop   bool
	Whole  Chan
	Chans  []*Chan
	Verts  map[int]*VChan
	Cache  *PointCache // never changed once made, so copies share it
}

// NewClip makes an empty 2 second clip at 24 frames per second.
func NewClip(name string) *Clip {
	return &Clip{Name: name, Frames: 48, Fps: 24, Loop: true, Whole: Chan{Name: "Whole Mesh", Parent: -1}, Verts: map[int]*VChan{}}
}

// Seconds is how long the clip lasts.
func (c *Clip) Seconds() float32 { return float32(c.Frames) / float32(c.Fps) }

// ExportFrames is how many pictures an export makes: a looping clip leaves out its last frame, which is the first one again.
func (c *Clip) ExportFrames() int {
	if c.Loop && c.Frames > 0 {
		return c.Frames
	}
	return c.Frames + 1
}

// Clone copies everything but the cache (which is read-only).
func (c *Clip) Clone() *Clip {
	n := *c
	n.Whole = cloneChan(&c.Whole)
	n.Chans = make([]*Chan, len(c.Chans))
	for i, ch := range c.Chans {
		cc := cloneChan(ch)
		n.Chans[i] = &cc
	}
	n.Verts = make(map[int]*VChan, len(c.Verts))
	for id, v := range c.Verts {
		n.Verts[id] = &VChan{Keys: append([]VKey(nil), v.Keys...)}
	}
	return &n
}

func cloneChan(ch *Chan) Chan {
	n := *ch
	n.IDs = append([]int(nil), ch.IDs...)
	n.Keys = append([]TKey(nil), ch.Keys...)
	return n
}

// Fix makes a clip safe to use: sane sizes, sorted unique keys inside the clip, parents that come earlier.
func (c *Clip) Fix() {
	if c.Fps < 1 {
		c.Fps = 24
	}
	if c.Fps > 120 {
		c.Fps = 120
	}
	if c.Frames < 1 {
		c.Frames = 1
	}
	if c.Frames > MaxClipFrames {
		c.Frames = MaxClipFrames
	}
	c.Name = CleanClipName(c.Name)
	if c.Verts == nil {
		c.Verts = map[int]*VChan{}
	}
	c.Whole.Parent = -1
	c.Whole.IDs = nil
	c.Whole.fix(c.Frames)
	if len(c.Chans) > MaxChans {
		c.Chans = c.Chans[:MaxChans]
	}
	for i, ch := range c.Chans {
		ch.fix(c.Frames)
		ch.Name = CleanClipName(ch.Name)
		if ch.Parent >= i || ch.Parent < -1 {
			ch.Parent = -1
		}
	}
	for id, v := range c.Verts {
		v.fix(c.Frames)
		if len(v.Keys) == 0 {
			delete(c.Verts, id)
		}
	}
	if c.Cache != nil && (c.Cache.Frames < 1 || len(c.Cache.IDs) == 0 || len(c.Cache.Data) != c.Cache.Frames*len(c.Cache.IDs)*3) {
		c.Cache = nil
	}
}

func (ch *Chan) fix(frames int) {
	for i := range ch.Pivot {
		ch.Pivot[i] = finiteOr(ch.Pivot[i], 0)
	}
	keys := ch.Keys[:0]
	for _, k := range ch.Keys {
		if k.F < 0 || k.F > frames {
			continue
		}
		for i := 0; i < 3; i++ {
			k.Pos[i], k.Rot[i], k.Scl[i] = finiteOr(k.Pos[i], 0), finiteOr(k.Rot[i], 0), finiteOr(k.Scl[i], 1)
		}
		if k.Ease > EaseHold {
			k.Ease = EaseSmooth
		}
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool { return keys[i].F < keys[j].F })
	out := keys[:0]
	for _, k := range keys {
		if len(out) > 0 && out[len(out)-1].F == k.F {
			out[len(out)-1] = k
			continue
		}
		out = append(out, k)
	}
	ch.Keys = out
	ids := append([]int(nil), ch.IDs...)
	sort.Ints(ids)
	u := ids[:0]
	for i, id := range ids {
		if i == 0 || id != ids[i-1] {
			u = append(u, id)
		}
	}
	ch.IDs = u
}

func (v *VChan) fix(frames int) {
	keys := v.Keys[:0]
	for _, k := range v.Keys {
		if k.F < 0 || k.F > frames {
			continue
		}
		for i := 0; i < 3; i++ {
			k.Off[i] = finiteOr(k.Off[i], 0)
		}
		if k.Ease > EaseHold {
			k.Ease = EaseSmooth
		}
		keys = append(keys, k)
	}
	sort.SliceStable(keys, func(i, j int) bool { return keys[i].F < keys[j].F })
	out := keys[:0]
	for _, k := range keys {
		if len(out) > 0 && out[len(out)-1].F == k.F {
			out[len(out)-1] = k
			continue
		}
		out = append(out, k)
	}
	v.Keys = out
}

func finiteOr(f, d float32) float32 {
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
		return d
	}
	if f > 1e7 {
		return 1e7
	}
	if f < -1e7 {
		return -1e7
	}
	return f
}

// CleanClipName trims a clip, channel or preset name to something that fits on a row.
func CleanClipName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	if s == "" {
		return "Clip"
	}
	return s
}

// ---------------------------------------------------------------- keys

func ease(w float32, e Ease) float32 {
	switch e {
	case EaseLinear:
		return w
	case EaseHold:
		return 0
	}
	return w * w * (3 - 2*w)
}

func lerp3(a, b V3, w float32) V3 {
	return V3{a[0] + (b[0]-a[0])*w, a[1] + (b[1]-a[1])*w, a[2] + (b[2]-a[2])*w}
}

// findKey is the index of the first key at or after frame f in a list of key frames.
func findKey(n int, frameOf func(i int) int, f int) int {
	return sort.Search(n, func(i int) bool { return frameOf(i) >= f })
}

// At is the channel's transform at a frame (which may be between frames).
func (ch *Chan) At(f float32) (pos, rot, scl V3) {
	k := ch.Keys
	if len(k) == 0 {
		return V3{}, V3{}, V3{1, 1, 1}
	}
	if f <= float32(k[0].F) {
		return k[0].Pos, k[0].Rot, k[0].Scl
	}
	last := k[len(k)-1]
	if f >= float32(last.F) {
		return last.Pos, last.Rot, last.Scl
	}
	i := sort.Search(len(k), func(i int) bool { return float32(k[i].F) > f })
	a, b := k[i-1], k[i]
	w := (f - float32(a.F)) / float32(b.F-a.F)
	w = ease(w, b.Ease)
	return lerp3(a.Pos, b.Pos, w), lerp3(a.Rot, b.Rot, w), lerp3(a.Scl, b.Scl, w)
}

// KeyAt returns the key at exactly frame f.
func (ch *Chan) KeyAt(f int) (TKey, bool) {
	i := findKey(len(ch.Keys), func(i int) int { return ch.Keys[i].F }, f)
	if i < len(ch.Keys) && ch.Keys[i].F == f {
		return ch.Keys[i], true
	}
	return TKey{}, false
}

// SetKey adds or replaces the key at k.F. The first key of a channel at a later frame also puts the rest pose at
// frame 0, so the part stays still until then.
func (ch *Chan) SetKey(k TKey) {
	if len(ch.Keys) == 0 && k.F > 0 {
		ch.Keys = append(ch.Keys, IdentityKey(0))
	}
	i := findKey(len(ch.Keys), func(i int) int { return ch.Keys[i].F }, k.F)
	if i < len(ch.Keys) && ch.Keys[i].F == k.F {
		ch.Keys[i] = k
		return
	}
	ch.Keys = append(ch.Keys, TKey{})
	copy(ch.Keys[i+1:], ch.Keys[i:])
	ch.Keys[i] = k
}

// DeleteKey removes the key at frame f.
func (ch *Chan) DeleteKey(f int) bool {
	i := findKey(len(ch.Keys), func(i int) int { return ch.Keys[i].F }, f)
	if i < len(ch.Keys) && ch.Keys[i].F == f {
		ch.Keys = append(ch.Keys[:i], ch.Keys[i+1:]...)
		return true
	}
	return false
}

// MoveKey moves the key at frame from to frame to (which must be free).
func (ch *Chan) MoveKey(from, to int) bool {
	k, ok := ch.KeyAt(from)
	if !ok || to < 0 {
		return false
	}
	if _, taken := ch.KeyAt(to); taken && to != from {
		return false
	}
	ch.DeleteKey(from)
	k.F = to
	ch.SetKey(k)
	return true
}

// At is the vertex's offset at a frame.
func (v *VChan) At(f float32) V3 {
	k := v.Keys
	if len(k) == 0 {
		return V3{}
	}
	if f <= float32(k[0].F) {
		return k[0].Off
	}
	last := k[len(k)-1]
	if f >= float32(last.F) {
		return last.Off
	}
	i := sort.Search(len(k), func(i int) bool { return float32(k[i].F) > f })
	a, b := k[i-1], k[i]
	w := ease((f-float32(a.F))/float32(b.F-a.F), b.Ease)
	return lerp3(a.Off, b.Off, w)
}

// SetVertKey keys vertex id's offset at frame f.
func (c *Clip) SetVertKey(id, f int, off V3, e Ease) {
	v := c.Verts[id]
	if v == nil {
		v = &VChan{}
		c.Verts[id] = v
		if f > 0 {
			v.Keys = append(v.Keys, VKey{F: 0})
		}
	}
	k := VKey{F: f, Off: off, Ease: e}
	i := findKey(len(v.Keys), func(i int) int { return v.Keys[i].F }, f)
	if i < len(v.Keys) && v.Keys[i].F == f {
		v.Keys[i] = k
		return
	}
	v.Keys = append(v.Keys, VKey{})
	copy(v.Keys[i+1:], v.Keys[i:])
	v.Keys[i] = k
}

// DeleteVertKey removes the key of vertex id at frame f (and the track when nothing is left).
func (c *Clip) DeleteVertKey(id, f int) bool {
	v := c.Verts[id]
	if v == nil {
		return false
	}
	i := findKey(len(v.Keys), func(i int) int { return v.Keys[i].F }, f)
	if i < len(v.Keys) && v.Keys[i].F == f {
		v.Keys = append(v.Keys[:i], v.Keys[i+1:]...)
		if len(v.Keys) == 0 {
			delete(c.Verts, id)
		}
		return true
	}
	return false
}

// VertKeyFrames lists the frames at which any vertex has a key.
func (c *Clip) VertKeyFrames() []int {
	seen := map[int]bool{}
	for _, v := range c.Verts {
		for _, k := range v.Keys {
			seen[k.F] = true
		}
	}
	out := make([]int, 0, len(seen))
	for f := range seen {
		out = append(out, f)
	}
	sort.Ints(out)
	return out
}

// MoveVertKeys moves every vertex key at frame from to frame to (which must have none).
func (c *Clip) MoveVertKeys(from, to int) bool {
	if from == to || to < 0 || to > c.Frames {
		return false
	}
	for _, v := range c.Verts {
		for _, k := range v.Keys {
			if k.F == to {
				return false
			}
		}
	}
	for _, v := range c.Verts {
		for i := range v.Keys {
			if v.Keys[i].F == from {
				v.Keys[i].F = to
			}
		}
		v.fix(c.Frames)
	}
	return true
}

// SetFrames changes the length; keys past the new end are dropped.
func (c *Clip) SetFrames(n int) {
	if n < 1 {
		n = 1
	}
	if n > MaxClipFrames {
		n = MaxClipFrames
	}
	c.Frames = n
	c.Whole.fix(n)
	for _, ch := range c.Chans {
		ch.fix(n)
	}
	for id, v := range c.Verts {
		v.fix(n)
		if len(v.Keys) == 0 {
			delete(c.Verts, id)
		}
	}
}

// AddChan adds a channel for these vertices and returns its index.
func (c *Clip) AddChan(name string, ids []int) int {
	ch := &Chan{Name: CleanClipName(name), Parent: -1, Follow: true}
	ch.IDs = append(ch.IDs, ids...)
	ch.fix(c.Frames)
	c.Chans = append(c.Chans, ch)
	return len(c.Chans) - 1
}

// RemoveChan deletes channel i; the channels that hung from it move up to its parent.
func (c *Clip) RemoveChan(i int) {
	if i < 0 || i >= len(c.Chans) {
		return
	}
	par := c.Chans[i].Parent
	c.Chans = append(c.Chans[:i], c.Chans[i+1:]...)
	for _, ch := range c.Chans {
		switch {
		case ch.Parent == i:
			ch.Parent = par
		case ch.Parent > i:
			ch.Parent--
		}
	}
}

// SetParent hangs channel i from p (-1 for the whole mesh). It reports false when that would make a loop.
// Parents are kept earlier in the list, so the channel moves just after its new parent when needed.
func (c *Clip) SetParent(i, p int) bool {
	if i < 0 || i >= len(c.Chans) || p < -1 || p >= len(c.Chans) || p == i {
		return false
	}
	for q := p; q >= 0; q = c.Chans[q].Parent { // p must not be i or below i
		if q == i {
			return false
		}
	}
	c.Chans[i].Parent = p
	c.reorder()
	return true
}

// reorder puts every channel after its parent (keeping the original order otherwise) and renumbers the parents.
func (c *Clip) reorder() {
	n := len(c.Chans)
	order := make([]int, 0, n)
	done := make([]bool, n)
	var visit func(i int)
	visit = func(i int) {
		if done[i] {
			return
		}
		done[i] = true
		if p := c.Chans[i].Parent; p >= 0 {
			visit(p)
		}
		order = append(order, i)
	}
	for i := 0; i < n; i++ {
		visit(i)
	}
	newIdx := make([]int, n)
	for pos, old := range order {
		newIdx[old] = pos
	}
	out := make([]*Chan, n)
	for pos, old := range order {
		ch := c.Chans[old]
		if ch.Parent >= 0 {
			ch.Parent = newIdx[ch.Parent]
		}
		out[pos] = ch
	}
	c.Chans = out
}

// ChanIndexByName finds a channel (-1 when there is none).
func (c *Clip) ChanIndexByName(name string) int {
	for i, ch := range c.Chans {
		if strings.EqualFold(ch.Name, name) {
			return i
		}
	}
	return -1
}

// HasKeys says whether anything is keyed at all.
func (c *Clip) HasKeys() bool {
	if len(c.Whole.Keys) > 0 || len(c.Verts) > 0 || c.Cache != nil {
		return true
	}
	for _, ch := range c.Chans {
		if len(ch.Keys) > 0 {
			return true
		}
	}
	return false
}
