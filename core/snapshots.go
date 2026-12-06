package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Snapshots are named save points of the mesh that stay with the project (they are saved with it, so they are still
// there after Forge is closed). Unlike undo steps they are never dropped when a hundred other things happen. They keep
// the vertices, the faces and the faces' texture coordinates; pictures (materials) stay as they are when one is restored.

const (
	// MaxSnapshots is how many snapshots the project keeps; saving one more drops the oldest automatic one, or the oldest.
	MaxSnapshots = 30
	// MaxAutoSnapshots is how many of those may be automatic checkpoints.
	MaxAutoSnapshots = 5
)

// SnapEntry is one save point.
type SnapEntry struct {
	ID    int
	Name  string
	At    time.Time
	Auto  bool
	Nodes int // how many vertices and faces it holds
	Tris  int

	nodes map[int]DataNode
	tris  map[int]Triangle
}

var snapGen uint64 // changes whenever the list of snapshots does, so saving can skip the file when nothing changed

// Snapshots lists the save points, oldest first.
func (m *Model) Snapshots() []SnapEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SnapEntry, len(m.Snaps))
	for i, s := range m.Snaps {
		out[i] = SnapEntry{ID: s.ID, Name: s.Name, At: s.At, Auto: s.Auto, Nodes: len(s.nodes), Tris: len(s.tris)}
	}
	return out
}

func (m *Model) snapIndexLocked(id int) int {
	for i, s := range m.Snaps {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// SaveSnapshot stores the mesh as it is now and returns the new snapshot's id (0 when the mesh is empty).
func (m *Model) SaveSnapshot(name string, at time.Time, auto bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Nodes) == 0 {
		return 0
	}
	mem := m.memoLocked()
	m.nextSnap++
	e := &SnapEntry{ID: m.nextSnap, Name: name, At: at, Auto: auto, nodes: mem.nodes, tris: mem.tris}
	m.Snaps = append(m.Snaps, e)
	// keep the list within its limits
	for auto && countAuto(m.Snaps) > MaxAutoSnapshots {
		for i, s := range m.Snaps {
			if s.Auto {
				m.Snaps = append(m.Snaps[:i], m.Snaps[i+1:]...)
				break
			}
		}
	}
	for len(m.Snaps) > MaxSnapshots {
		drop := 0
		for i, s := range m.Snaps {
			if s.Auto {
				drop = i
				break
			}
		}
		m.Snaps = append(m.Snaps[:drop], m.Snaps[drop+1:]...)
	}
	snapGen++
	return e.ID
}

func countAuto(l []*SnapEntry) int {
	n := 0
	for _, s := range l {
		if s.Auto {
			n++
		}
	}
	return n
}

// RenameSnapshot changes a snapshot's name.
func (m *Model) RenameSnapshot(id int, name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.snapIndexLocked(id); i >= 0 && name != "" {
		m.Snaps[i].Name = name
		m.Snaps[i].Auto = false
		snapGen++
	}
}

// DeleteSnapshot removes a snapshot.
func (m *Model) DeleteSnapshot(id int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.snapIndexLocked(id)
	if i < 0 {
		return false
	}
	m.Snaps = append(m.Snaps[:i], m.Snaps[i+1:]...)
	snapGen++
	return true
}

// ClearSnapshots forgets every snapshot (a new model starts with none).
func (m *Model) ClearSnapshots() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Snaps) > 0 {
		m.Snaps = nil
		snapGen++
	}
}

// RestoreSnapshot puts the mesh back to a snapshot. It is one undo step.
func (m *Model) RestoreSnapshot(id int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.snapIndexLocked(id)
	if i < 0 {
		return false
	}
	s := m.Snaps[i]
	m.pushLocked()
	next := m.NextNode
	m.Nodes = make(map[int]*DataNode, len(s.nodes))
	for k, n := range s.nodes {
		n := n
		m.Nodes[k] = &n
		if k >= next {
			next = k + 1
		}
	}
	nextT := m.NextTri
	m.Triangles = make(map[int]*Triangle, len(s.tris))
	for k, t := range s.tris {
		t := t
		if t.Mat > len(m.Mats) || (t.Mat > 0 && m.Mats[t.Mat-1] == nil) {
			t.Mat, t.HasUV = 0, false
		}
		m.Triangles[k] = &t
		if k >= nextT {
			nextT = k + 1
		}
	}
	m.NextNode, m.NextTri = next, nextT
	m.rev++
	return true
}

// SnapDiff is how the mesh now differs from a snapshot.
type SnapDiff struct {
	Moved, Added, Removed int        // vertices that moved, that are new, and that are gone
	FacesAdded, FacesGone int        // faces that are new and faces that are gone
	Size                  [3]float32 // the size of the mesh now, minus its size then, on each axis
}

// CompareSnapshot says how the mesh now differs from a snapshot.
func (m *Model) CompareSnapshot(id int) (SnapDiff, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var d SnapDiff
	i := m.snapIndexLocked(id)
	if i < 0 {
		return d, false
	}
	s := m.Snaps[i]
	for k, n := range m.Nodes {
		o, ok := s.nodes[k]
		switch {
		case !ok:
			d.Added++
		case n.X != o.X || n.Y != o.Y || n.Z != o.Z:
			d.Moved++
		}
	}
	for k := range s.nodes {
		if m.Nodes[k] == nil {
			d.Removed++
		}
	}
	for k := range m.Triangles {
		if _, ok := s.tris[k]; !ok {
			d.FacesAdded++
		}
	}
	for k := range s.tris {
		if m.Triangles[k] == nil {
			d.FacesGone++
		}
	}
	var lo, hi, lo2, hi2 [3]float32
	first := true
	for _, n := range m.Nodes {
		v := [3]float32{n.X, n.Y, n.Z}
		for a := range v {
			if first || v[a] < lo[a] {
				lo[a] = v[a]
			}
			if first || v[a] > hi[a] {
				hi[a] = v[a]
			}
		}
		first = false
	}
	first = true
	for _, n := range s.nodes {
		v := [3]float32{n.X, n.Y, n.Z}
		for a := range v {
			if first || v[a] < lo2[a] {
				lo2[a] = v[a]
			}
			if first || v[a] > hi2[a] {
				hi2[a] = v[a]
			}
		}
		first = false
	}
	for a := 0; a < 3; a++ {
		d.Size[a] = (hi[a] - lo[a]) - (hi2[a] - lo2[a])
	}
	return d, true
}

// SnapshotSegments lists the edges of a snapshot as x0,y0,z0,x1,y1,z1 (each edge once), for drawing it as a ghost.
func (m *Model) SnapshotSegments(id int, limit int) [][6]float32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.snapIndexLocked(id)
	if i < 0 {
		return nil
	}
	s := m.Snaps[i]
	keys := make([]int, 0, len(s.tris))
	for k := range s.tris {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	seen := map[[2]int]bool{}
	var out [][6]float32
	for _, k := range keys {
		t := s.tris[k]
		for c := 0; c < 3; c++ {
			a, b := t.IDs[c], t.IDs[(c+1)%3]
			if a > b {
				a, b = b, a
			}
			if seen[[2]int{a, b}] {
				continue
			}
			seen[[2]int{a, b}] = true
			na, oka := s.nodes[a]
			nb, okb := s.nodes[b]
			if !oka || !okb {
				continue
			}
			out = append(out, [6]float32{na.X, na.Y, na.Z, nb.X, nb.Y, nb.Z})
			if limit > 0 && len(out) >= limit {
				return out
			}
		}
	}
	return out
}

// ---- saving with the project

const snapMagic = 0x464e5331 // "FNS1"

var lastSnapSaved uint64 = ^uint64(0)

type snapWriter struct{ b bytes.Buffer }

func (w *snapWriter) i32(v int)     { binary.Write(&w.b, binary.BigEndian, int32(v)) }
func (w *snapWriter) i64(v int64)   { binary.Write(&w.b, binary.BigEndian, v) }
func (w *snapWriter) f32(v float32) { binary.Write(&w.b, binary.BigEndian, math.Float32bits(v)) }
func (w *snapWriter) str(s string)  { w.i32(len(s)); w.b.WriteString(s) }
func (w *snapWriter) bool32(v bool) {
	if v {
		w.i32(1)
	} else {
		w.i32(0)
	}
}

func (m *Model) encodeSnapsLocked() []byte {
	var w snapWriter
	w.i32(snapMagic)
	w.i32(m.nextSnap)
	w.i32(len(m.Snaps))
	for _, s := range m.Snaps {
		w.i32(s.ID)
		w.str(s.Name)
		w.i64(s.At.Unix())
		w.bool32(s.Auto)
		nk := make([]int, 0, len(s.nodes))
		for k := range s.nodes {
			nk = append(nk, k)
		}
		sort.Ints(nk)
		w.i32(len(nk))
		for _, k := range nk {
			n := s.nodes[k]
			w.i32(k)
			w.f32(n.X)
			w.f32(n.Y)
			w.f32(n.Z)
			w.str(n.Name)
		}
		tk := make([]int, 0, len(s.tris))
		for k := range s.tris {
			tk = append(tk, k)
		}
		sort.Ints(tk)
		w.i32(len(tk))
		for _, k := range tk {
			t := s.tris[k]
			w.i32(k)
			for c := 0; c < 3; c++ {
				w.i32(t.IDs[c])
			}
			w.bool32(t.HasUV)
			for c := 0; c < 3; c++ {
				w.f32(t.UV[c][0])
				w.f32(t.UV[c][1])
			}
			w.i32(t.Mat)
		}
	}
	return w.b.Bytes()
}

type snapReader struct {
	b   *bytes.Reader
	err error
}

func (r *snapReader) i32() int {
	var v int32
	if r.err == nil {
		r.err = binary.Read(r.b, binary.BigEndian, &v)
	}
	return int(v)
}
func (r *snapReader) i64() int64 {
	var v int64
	if r.err == nil {
		r.err = binary.Read(r.b, binary.BigEndian, &v)
	}
	return v
}
func (r *snapReader) f32() float32 {
	var v uint32
	if r.err == nil {
		r.err = binary.Read(r.b, binary.BigEndian, &v)
	}
	return math.Float32frombits(v)
}
func (r *snapReader) str() string {
	n := r.i32()
	if r.err != nil || n < 0 || n > r.b.Len() {
		r.err = errors.New("bad text")
		return ""
	}
	buf := make([]byte, n)
	if _, err := r.b.Read(buf); err != nil && n > 0 {
		r.err = err
	}
	return string(buf)
}

func decodeSnaps(data []byte) (list []*SnapEntry, next int, err error) {
	r := &snapReader{b: bytes.NewReader(data)}
	if r.i32() != snapMagic {
		return nil, 0, errors.New("not a snapshot file")
	}
	next = r.i32()
	n := r.i32()
	if r.err != nil || n < 0 || n > 1000 {
		return nil, 0, errors.New("bad snapshot count")
	}
	for i := 0; i < n; i++ {
		e := &SnapEntry{}
		e.ID = r.i32()
		e.Name = r.str()
		e.At = time.Unix(r.i64(), 0)
		e.Auto = r.i32() != 0
		nn := r.i32()
		if r.err != nil || nn < 0 || nn > r.b.Len() {
			return nil, 0, errors.New("bad vertex count")
		}
		e.nodes = make(map[int]DataNode, nn)
		for j := 0; j < nn; j++ {
			id := r.i32()
			x, y, z := r.f32(), r.f32(), r.f32()
			e.nodes[id] = DataNode{ID: id, X: x, Y: y, Z: z, Name: r.str()}
		}
		nt := r.i32()
		if r.err != nil || nt < 0 || nt > r.b.Len() {
			return nil, 0, errors.New("bad face count")
		}
		e.tris = make(map[int]Triangle, nt)
		for j := 0; j < nt; j++ {
			id := r.i32()
			var t Triangle
			t.ID = id
			for c := 0; c < 3; c++ {
				t.IDs[c] = r.i32()
			}
			t.HasUV = r.i32() != 0
			for c := 0; c < 3; c++ {
				t.UV[c][0], t.UV[c][1] = r.f32(), r.f32()
			}
			t.Mat = r.i32()
			e.tris[id] = t
		}
		if r.err != nil {
			return nil, 0, r.err
		}
		e.Nodes, e.Tris = len(e.nodes), len(e.tris)
		list = append(list, e)
	}
	return list, next, nil
}

// saveSnapshots writes the snapshots next to the project (or removes the file when there are none). Called with
// fileLock held.
func saveSnapshots(dir string, m *Model) {
	m.mu.Lock()
	gen := snapGen
	if gen == lastSnapSaved {
		m.mu.Unlock()
		if _, err := os.Stat(filepath.Join(dir, "snapshots.bin")); err == nil || len(m.snapsView()) == 0 {
			return
		}
		m.mu.Lock()
	}
	if len(m.Snaps) == 0 {
		m.mu.Unlock()
		os.Remove(filepath.Join(dir, "snapshots.bin"))
		lastSnapSaved = gen
		return
	}
	data := m.encodeSnapsLocked()
	m.mu.Unlock()
	if WriteFileSafe(filepath.Join(dir, "snapshots.bin"), data) == nil {
		lastSnapSaved = gen
	}
}

func (m *Model) snapsView() []*SnapEntry { m.mu.Lock(); defer m.mu.Unlock(); return m.Snaps }

func loadSnapshots(dir string, m *Model) {
	data, err := os.ReadFile(filepath.Join(dir, "snapshots.bin"))
	if err != nil {
		return
	}
	list, next, err := decodeSnaps(data)
	if err != nil {
		os.Rename(filepath.Join(dir, "snapshots.bin"), filepath.Join(dir, "snapshots.bad"))
		return
	}
	m.mu.Lock()
	m.Snaps = list
	m.nextSnap = next
	for _, s := range list {
		if s.ID > m.nextSnap {
			m.nextSnap = s.ID
		}
	}
	snapGen++
	lastSnapSaved = snapGen
	m.mu.Unlock()
}
