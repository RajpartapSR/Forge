package core

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// Reference guides: boxes in model space that you size a model against, and a reference mesh from one of your own files
// that is drawn behind the model as thin lines.
//
// A guide is a named box (its lowest and highest corner). The editors draw it; Fit to Guide moves and scales the chosen
// vertices into it as one undo step. A reference mesh is any model file Forge can open, shown only as a wireframe to
// work against; it never becomes part of the model.
//
// Guides and the reference mesh belong to the project (guides.json) but not to the undo list: they are the frame the
// model is built in, not the model.

const (
	maxGuides      = 8
	maxGuideName   = 40
	maxRefSegments = 60000
	maxRefTris     = 30000 // faces kept for Wrap (the reference is drawn from its edges)
	guidesFile     = "guides.json"
	minGuideSize   = 0.001
)

// Guide is one box.
type Guide struct {
	ID     int        `json:"id"`
	Name   string     `json:"name"`
	Min    [3]float32 `json:"min"`
	Max    [3]float32 `json:"max"`
	Hidden bool       `json:"hidden,omitempty"`
}

// Size is the box's size on each axis.
func (g Guide) Size() [3]float32 {
	return [3]float32{g.Max[0] - g.Min[0], g.Max[1] - g.Min[1], g.Max[2] - g.Min[2]}
}

// Center is the middle of the box.
func (g Guide) Center() [3]float32 {
	return [3]float32{(g.Min[0] + g.Max[0]) / 2, (g.Min[1] + g.Max[1]) / 2, (g.Min[2] + g.Max[2]) / 2}
}

// RefMesh is the reference mesh: the edges of a model file, as x0,y0,z0,x1,y1,z1.
type RefMesh struct {
	Name     string // the file's name
	Segs     [][6]float32
	Tris     [][9]float32 // the faces, for Wrap; an even share of them when the file has more than maxRefTris
	Min, Max [3]float32
	Verts    int
	Faces    int
	Thinned  bool // the file had more edges than are drawn, so some are left out
	Hidden   bool
}

// guideState is what a model keeps about its guides.
type guideState struct {
	list []Guide
	next int
	ref  *RefMesh
	rev  uint64
}

// GuideRev changes whenever a guide or the reference mesh changes (the panel re-reads on it).
func (m *Model) GuideRev() uint64 { m.mu.Lock(); defer m.mu.Unlock(); return m.gd.rev }

// Guides lists the guides, oldest first.
func (m *Model) Guides() []Guide {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Guide(nil), m.gd.list...)
}

// GuidesLocked is Guides for a caller that holds the model lock (the editors draw under it).
func (m *Model) GuidesLocked() []Guide { return m.gd.list }

// GuideByID returns one guide.
func (m *Model) GuideByID(id int) (Guide, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i := m.guideIndexLocked(id); i >= 0 {
		return m.gd.list[i], true
	}
	return Guide{}, false
}

func (m *Model) guideIndexLocked(id int) int {
	for i := range m.gd.list {
		if m.gd.list[i].ID == id {
			return i
		}
	}
	return -1
}

// CleanGuideName trims a guide's name and keeps it short and free of control characters.
func CleanGuideName(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if r < 32 || r == 127 || r == utf8.RuneError {
			continue
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if n := []rune(out); len(n) > maxGuideName {
		out = strings.TrimSpace(string(n[:maxGuideName]))
	}
	return out
}

// tidyBox puts the corners in order, keeps the numbers sane and never lets an axis shrink to nothing.
func tidyBox(lo, hi [3]float32) ([3]float32, [3]float32) {
	for a := 0; a < 3; a++ {
		l, h := ClampCoord(lo[a]), ClampCoord(hi[a])
		if l > h {
			l, h = h, l
		}
		if h-l < minGuideSize {
			mid := (l + h) / 2
			l, h = mid-minGuideSize/2, mid+minGuideSize/2
		}
		lo[a], hi[a] = tidy(float64(l)), tidy(float64(h))
	}
	return lo, hi
}

// AddGuide adds a box. It reports false when there are already eight.
func (m *Model) AddGuide(name string, lo, hi [3]float32) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.gd.list) >= maxGuides {
		return 0, false
	}
	name = CleanGuideName(name)
	if name == "" {
		name = "Guide " + itoa(m.gd.next+1)
	}
	lo, hi = tidyBox(lo, hi)
	id := m.gd.next
	m.gd.next++
	m.gd.list = append(m.gd.list, Guide{ID: id, Name: name, Min: lo, Max: hi})
	m.gd.rev++
	return id, true
}

// SetGuide replaces a guide's name and box.
func (m *Model) SetGuide(id int, name string, lo, hi [3]float32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.guideIndexLocked(id)
	if i < 0 {
		return false
	}
	if name = CleanGuideName(name); name == "" {
		name = m.gd.list[i].Name
	}
	lo, hi = tidyBox(lo, hi)
	g := &m.gd.list[i]
	if g.Name == name && g.Min == lo && g.Max == hi {
		return false
	}
	g.Name, g.Min, g.Max = name, lo, hi
	m.gd.rev++
	return true
}

// SetGuideHidden shows or hides a guide.
func (m *Model) SetGuideHidden(id int, hidden bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.guideIndexLocked(id)
	if i < 0 || m.gd.list[i].Hidden == hidden {
		return false
	}
	m.gd.list[i].Hidden = hidden
	m.gd.rev++
	return true
}

// RemoveGuide deletes one guide.
func (m *Model) RemoveGuide(id int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	i := m.guideIndexLocked(id)
	if i < 0 {
		return false
	}
	m.gd.list = append(m.gd.list[:i], m.gd.list[i+1:]...)
	m.gd.rev++
	return true
}

// ClearGuides removes every guide and the reference mesh (a new model starts with none).
func (m *Model) ClearGuides() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.gd.list) > 0 || m.gd.ref != nil || m.gd.next != 0 {
		m.gd = guideState{rev: m.gd.rev + 1}
	}
}

// NodesBox is the smallest box that holds the vertices (all of them when ids is empty).
func (m *Model) NodesBox(ids []int) (lo, hi [3]float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.nodesBoxLocked(ids)
}

func (m *Model) nodesBoxLocked(ids []int) (lo, hi [3]float32, ok bool) {
	visit := func(n *DataNode) {
		v := [3]float32{n.X, n.Y, n.Z}
		if !ok {
			lo, hi, ok = v, v, true
			return
		}
		for a := 0; a < 3; a++ {
			if v[a] < lo[a] {
				lo[a] = v[a]
			}
			if v[a] > hi[a] {
				hi[a] = v[a]
			}
		}
	}
	if len(ids) == 0 {
		for _, n := range m.Nodes {
			visit(n)
		}
	} else {
		for _, id := range ids {
			if n := m.Nodes[id]; n != nil {
				visit(n)
			}
		}
	}
	return
}

// FitMode says how Fit to Guide places the vertices in the box.
type FitMode int

const (
	FitProportional FitMode = iota // scale evenly, as large as fits, and center in the box
	FitStretch                     // scale each axis on its own until the vertices fill the box
	FitCenter                      // do not scale; move the middle to the box's middle
)

// FitReport is what a fit did.
type FitReport struct {
	Scale [3]float32 // the factor applied on each axis
	Moved [3]float32 // how far the middle of the vertices moved
}

// fitFactors works out the scale for each axis. An axis the vertices do not spread along (a flat model) keeps a factor
// of 1, so it is never blown up from nothing.
func fitFactors(src, dst [3]float32, mode FitMode) [3]float32 {
	f := [3]float32{1, 1, 1}
	const flat = 1e-6
	switch mode {
	case FitStretch:
		for a := 0; a < 3; a++ {
			if src[a] > flat {
				f[a] = dst[a] / src[a]
			}
		}
	case FitProportional:
		best := float32(math.MaxFloat32)
		for a := 0; a < 3; a++ {
			if src[a] > flat {
				if s := dst[a] / src[a]; s < best {
					best = s
				}
			}
		}
		if best != float32(math.MaxFloat32) {
			f = [3]float32{best, best, best}
		}
	}
	return f
}

// FitToGuide moves and scales the vertices (all of them when ids is empty) into a guide, as one undo step.
func (m *Model) FitToGuide(ids []int, guide int, mode FitMode) (FitReport, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	gi := m.guideIndexLocked(guide)
	if gi < 0 {
		return FitReport{}, false
	}
	g := m.gd.list[gi]
	if len(ids) > 0 {
		ids = m.existingLocked(ids)
		if len(ids) == 0 {
			return FitReport{}, false
		}
	}
	lo, hi, ok := m.nodesBoxLocked(ids)
	if !ok {
		return FitReport{}, false
	}
	src := [3]float32{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	f := fitFactors(src, g.Size(), mode)
	sc := [3]float32{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}
	gc := g.Center()
	rep := FitReport{Scale: f, Moved: [3]float32{gc[0] - sc[0], gc[1] - sc[1], gc[2] - sc[2]}}
	if f == [3]float32{1, 1, 1} && rep.Moved == [3]float32{} {
		return rep, false
	}
	m.pushLocked()
	apply := func(n *DataNode) {
		v := [3]float32{n.X, n.Y, n.Z}
		for a := 0; a < 3; a++ {
			v[a] = tidy(float64(ClampCoord(gc[a] + (v[a]-sc[a])*f[a])))
		}
		n.X, n.Y, n.Z = v[0], v[1], v[2]
	}
	if len(ids) == 0 {
		for _, n := range m.Nodes {
			apply(n)
		}
	} else {
		for _, id := range ids {
			apply(m.Nodes[id])
		}
	}
	m.rev++
	return rep, true
}

// Overhang says how far the vertices (all when ids is empty) stick out of a guide on each axis; 0 means inside on that
// axis. ok is false when the guide or the vertices are missing.
func (m *Model) Overhang(ids []int, guide int) (out [3]float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	gi := m.guideIndexLocked(guide)
	if gi < 0 {
		return out, false
	}
	lo, hi, has := m.nodesBoxLocked(ids)
	if !has {
		return out, false
	}
	g := m.gd.list[gi]
	for a := 0; a < 3; a++ {
		if d := g.Min[a] - lo[a]; d > out[a] {
			out[a] = d
		}
		if d := hi[a] - g.Max[a]; d > out[a] {
			out[a] = d
		}
	}
	return out, true
}

// ---------------------------------------------------------------- the reference mesh

// RefMeshInfo returns the reference mesh (nil when there is none). Its edge list is shared and must not be changed.
func (m *Model) RefMeshInfo() *RefMesh {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.gd.ref
}

// SetRefMesh makes r the reference mesh (nil removes it).
func (m *Model) SetRefMesh(r *RefMesh) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gd.ref = r
	m.gd.rev++
}

// SetRefHidden shows or hides the reference mesh.
func (m *Model) SetRefHidden(hidden bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gd.ref == nil || m.gd.ref.Hidden == hidden {
		return
	}
	cp := *m.gd.ref
	cp.Hidden = hidden
	m.gd.ref = &cp
	m.gd.rev++
}

var errRefNothing = errors.New("no vertices or faces were found in that file")
var errRefFormat = errors.New("Forge cannot use that kind of file as a reference")

// LoadRefMesh reads a model file (scene XML, OBJ, STL, PLY, OFF, glTF or GLB) into a reference mesh. name is the file's
// name, whose extension picks the reader. load finds the files an OBJ, PLY or glTF names (it may be nil).
func LoadRefMesh(name string, data []byte, load FileLoader) (*RefMesh, error) {
	tmp := NewModel()
	var res Result
	switch strings.ToLower(filepath.Ext(name)) {
	case ".xml":
		res = tmp.ParseXML(DecodeText(data))
	case ".obj":
		res = tmp.ImportOBJFiles(DecodeText(data), load)
	case ExtSTL:
		res = tmp.ImportSTL(data)
	case ExtPLY:
		res = tmp.ImportPLY(data, load)
	case ExtOFF:
		res = tmp.ImportOFF(DecodeText(data))
	case ExtGLB, ExtGLTF:
		res = tmp.ImportGLTF(data, load)
	default:
		return nil, errRefFormat
	}
	tmp.mu.Lock()
	defer tmp.mu.Unlock()
	if len(tmp.Nodes) == 0 || len(tmp.Triangles) == 0 {
		return nil, errRefNothing
	}
	_ = res
	r := &RefMesh{Name: CleanGuideName(filepath.Base(name)), Verts: len(tmp.Nodes), Faces: len(tmp.Triangles)}
	lo, hi, _ := tmp.nodesBoxLocked(nil)
	r.Min, r.Max = lo, hi
	r.Segs, r.Thinned = edgeSegments(tmp, maxRefSegments)
	r.Tris = faceTriangles(tmp, maxRefTris)
	if len(r.Segs) == 0 {
		return nil, errRefNothing
	}
	return r, nil
}

// faceTriangles lists the faces of the model as nine numbers each; with more than limit faces an even share is kept.
func faceTriangles(m *Model, limit int) [][9]float32 {
	ids := make([]int, 0, len(m.Triangles))
	for id := range m.Triangles {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	var all [][9]float32
	for _, id := range ids {
		t := m.Triangles[id]
		a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		if a == nil || b == nil || c == nil {
			continue
		}
		all = append(all, [9]float32{a.X, a.Y, a.Z, b.X, b.Y, b.Z, c.X, c.Y, c.Z})
	}
	if len(all) <= limit {
		return all
	}
	out := make([][9]float32, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, all[int(int64(i)*int64(len(all))/int64(limit))])
	}
	return out
}

// edgeSegments lists each edge of the model once. With more than limit edges, an even share of them is kept.
func edgeSegments(m *Model, limit int) ([][6]float32, bool) {
	ids := make([]int, 0, len(m.Triangles))
	for id := range m.Triangles {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	seen := map[[2]int]bool{}
	var all [][6]float32
	for _, id := range ids {
		t := m.Triangles[id]
		for c := 0; c < 3; c++ {
			a, b := t.IDs[c], t.IDs[(c+1)%3]
			if a > b {
				a, b = b, a
			}
			if seen[[2]int{a, b}] {
				continue
			}
			na, nb := m.Nodes[a], m.Nodes[b]
			if na == nil || nb == nil {
				continue
			}
			seen[[2]int{a, b}] = true
			all = append(all, [6]float32{na.X, na.Y, na.Z, nb.X, nb.Y, nb.Z})
		}
	}
	if len(all) <= limit {
		return all, false
	}
	out := make([][6]float32, 0, limit)
	for i := 0; i < limit; i++ {
		out = append(out, all[int(int64(i)*int64(len(all))/int64(limit))])
	}
	return out, true
}

// ---------------------------------------------------------------- keeping guides between sessions

type guidesDoc struct {
	Version int     `json:"version"`
	Next    int     `json:"next"`
	Guides  []Guide `json:"guides"`
	Ref     *refDoc `json:"ref,omitempty"`
}

type refDoc struct {
	Name    string     `json:"name"`
	Verts   int        `json:"verts"`
	Faces   int        `json:"faces"`
	Thinned bool       `json:"thinned,omitempty"`
	Hidden  bool       `json:"hidden,omitempty"`
	Min     [3]float32 `json:"min"`
	Max     [3]float32 `json:"max"`
	Segs    string     `json:"segs"`           // the edges as little-endian float32, base64
	Tris    string     `json:"tris,omitempty"` // the faces the same way, nine numbers each
}

func encodeGuides(m *Model) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.gd.list) == 0 && m.gd.ref == nil {
		return nil
	}
	d := guidesDoc{Version: 1, Next: m.gd.next, Guides: m.gd.list}
	if r := m.gd.ref; r != nil {
		raw := make([]byte, 0, len(r.Segs)*24)
		for _, s := range r.Segs {
			for _, v := range s {
				raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
			}
		}
		var traw []byte
		for _, t := range r.Tris {
			for _, v := range t {
				traw = binary.LittleEndian.AppendUint32(traw, math.Float32bits(v))
			}
		}
		d.Ref = &refDoc{Tris: base64.StdEncoding.EncodeToString(traw), Name: r.Name, Verts: r.Verts, Faces: r.Faces, Thinned: r.Thinned, Hidden: r.Hidden, Min: r.Min, Max: r.Max,
			Segs: base64.StdEncoding.EncodeToString(raw)}
	}
	b, _ := json.Marshal(d)
	return b
}

// decodeRefTris reads the saved faces of a reference mesh; a bad list is dropped (Wrap then asks for the file again).
func decodeRefTris(enc string) [][9]float32 {
	if enc == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(raw) < 36 || len(raw)%36 != 0 || len(raw)/36 > maxRefTris {
		return nil
	}
	out := make([][9]float32, len(raw)/36)
	for i := range out {
		for j := 0; j < 9; j++ {
			v := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*36+j*4:]))
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return nil
			}
			out[i][j] = v
		}
	}
	return out
}

func finite3(v [3]float32) bool {
	for _, x := range v {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return false
		}
	}
	return true
}

// decodeGuides reads saved guides; a bad guide is dropped, a bad file is dropped whole.
func decodeGuides(data []byte) (guideState, error) {
	var gs guideState
	if len(data) > 64<<20 {
		return gs, errors.New("too big")
	}
	var d guidesDoc
	if err := json.Unmarshal(data, &d); err != nil || d.Version != 1 {
		return gs, errors.New("not a guides file")
	}
	gs.next = d.Next
	used := map[int]bool{}
	for _, g := range d.Guides {
		if len(gs.list) >= maxGuides || g.ID < 0 || used[g.ID] || !finite3(g.Min) || !finite3(g.Max) {
			continue
		}
		g.Name = CleanGuideName(g.Name)
		if g.Name == "" {
			g.Name = "Guide " + itoa(g.ID+1)
		}
		g.Min, g.Max = tidyBox(g.Min, g.Max)
		used[g.ID] = true
		gs.list = append(gs.list, g)
		if g.ID >= gs.next {
			gs.next = g.ID + 1
		}
	}
	if r := d.Ref; r != nil {
		raw, err := base64.StdEncoding.DecodeString(r.Segs)
		if err == nil && len(raw) >= 24 && len(raw)%24 == 0 && len(raw)/24 <= maxRefSegments && finite3(r.Min) && finite3(r.Max) {
			segs := make([][6]float32, len(raw)/24)
			ok := true
			for i := range segs {
				for j := 0; j < 6; j++ {
					v := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*24+j*4:]))
					if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
						ok = false
					}
					segs[i][j] = v
				}
			}
			if ok {
				gs.ref = &RefMesh{Name: CleanGuideName(r.Name), Segs: segs, Min: r.Min, Max: r.Max, Verts: r.Verts, Faces: r.Faces,
					Thinned: r.Thinned, Hidden: r.Hidden, Tris: decodeRefTris(r.Tris)}
			}
		}
	}
	return gs, nil
}

// SaveGuides writes the guides next to the project (or removes the file when there are none).
func SaveGuides(dir string, m *Model) {
	data := encodeGuides(m)
	p := filepath.Join(dir, guidesFile)
	if data == nil {
		os.Remove(p)
		return
	}
	if err := os.MkdirAll(dir, 0o755); err == nil {
		WriteFileSafe(p, data)
	}
}

// loadGuides brings the saved guides back; with no usable file the model has none.
func loadGuides(dir string, m *Model) {
	var gs guideState
	if data, err := os.ReadFile(filepath.Join(dir, guidesFile)); err == nil {
		got, err := decodeGuides(data)
		if err != nil {
			os.Rename(filepath.Join(dir, guidesFile), filepath.Join(dir, "guides.bad"))
		} else {
			gs = got
		}
	}
	m.mu.Lock()
	gs.rev = m.gd.rev + 1
	m.gd = gs
	m.mu.Unlock()
}

// LoadGuides is loadGuides for a caller outside the package (a project that was just opened).
func LoadGuides(dir string, m *Model) { loadGuides(dir, m) }
