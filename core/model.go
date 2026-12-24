package core

import (
	"sort"
	"sync"
)

type DataNode struct {
	ID      int
	Name    string
	X, Y, Z float32
}

// Triangle is a face. UV holds the texture coordinates of its three corners (OBJ convention: the origin is the
// bottom-left of the picture, v grows upwards); they only mean something when HasUV is set. Mat is the number
// of the face's material (1 is the first one in Model.Mats), 0 for none.
type Triangle struct {
	ID    int
	IDs   [3]int
	UV    [3][2]float32
	HasUV bool
	Mat   int
}

// flip reverses which way the face points; the corner coordinates follow their corners.
func (t *Triangle) flip() {
	t.IDs[1], t.IDs[2] = t.IDs[2], t.IDs[1]
	t.UV[1], t.UV[2] = t.UV[2], t.UV[1]
}

// Model is the shared project: loose points (nodes) joined into faces (triangles).
type Model struct {
	mu        sync.Mutex
	Nodes     map[int]*DataNode
	Triangles map[int]*Triangle
	Mats      []*Material   // texture materials; an entry is nil once its material was removed
	Links     map[int]*Link // links between vertices (links.go)
	gd        guideState    // guides and the reference mesh (guides.go); not part of the undo list
	kind      string        // the model's label (kind.go); not part of the undo list
	anim      *AnimSet      // the clip made by Drape (drape.go); not part of the undo list
	animRev   uint64
	NextLink  int
	Snaps     []*SnapEntry // named save points (snapshots.go)
	nextSnap  int
	NextNode  int
	NextTri   int
	rev       uint64
	hist      history
	nodeOrder []int // cached ascending ids, see OrderedNodeIDs
	triOrder  []int
}

func NewModel() *Model {
	return &Model{Nodes: map[int]*DataNode{}, Triangles: map[int]*Triangle{}}
}

func (m *Model) Lock()   { m.mu.Lock() }
func (m *Model) Unlock() { m.mu.Unlock() }

// Rev increases on every change that went through the model API.
func (m *Model) Rev() uint64 { m.mu.Lock(); defer m.mu.Unlock(); return m.rev }

// Touch marks the model changed (call under Lock after editing fields directly).
func (m *Model) Touch() { m.rev++ }

func (m *Model) AddNode(x, y, z float32, name string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushNodesLocked([]int{m.NextNode})
	return m.addNodeLocked(x, y, z, name)
}

func (m *Model) addNodeLocked(x, y, z float32, name string) int {
	id := m.NextNode
	m.NextNode++
	if name == "" {
		name = "def"
	}
	m.Nodes[id] = &DataNode{ID: id, X: ClampCoord(x), Y: ClampCoord(y), Z: ClampCoord(z), Name: name}
	m.rev++
	return id
}

func (m *Model) AddTriangle(a, b, c int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushLocked()
	return m.addTriLocked(a, b, c)
}

func (m *Model) addTriLocked(a, b, c int) int {
	id := m.NextTri
	m.NextTri++
	m.Triangles[id] = &Triangle{ID: id, IDs: [3]int{a, b, c}}
	m.rev++
	return id
}

// RemoveNode deletes a node and every triangle that used it.
func (m *Model) RemoveNode(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.Nodes[id]; !ok {
		return
	}
	m.pushLocked()
	delete(m.Nodes, id)
	for k, t := range m.Triangles {
		if t.IDs[0] == id || t.IDs[1] == id || t.IDs[2] == id {
			delete(m.Triangles, k)
		}
	}
	m.rev++
}

func (m *Model) RemoveTriangle(id int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.Triangles[id]; !ok {
		return
	}
	m.pushLocked()
	delete(m.Triangles, id)
	m.rev++
}

func (m *Model) ClearAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Nodes) > 0 || len(m.Triangles) > 0 || len(m.Mats) > 0 {
		m.pushLocked()
	}
	m.Nodes = map[int]*DataNode{}
	m.Triangles = map[int]*Triangle{}
	m.Mats = nil
	m.Links, m.NextLink = nil, 0
	m.NextNode, m.NextTri = 0, 0
	m.rev++
}

func (m *Model) Counts() (nodes, tris int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.Nodes), len(m.Triangles)
}

func (m *Model) ZeroZ() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Nodes) > 0 {
		m.pushLocked()
	}
	for _, n := range m.Nodes {
		n.Z = 0
	}
	m.rev++
}

func axisGet(n *DataNode, a int) float32 {
	switch a {
	case 0:
		return n.X
	case 1:
		return n.Y
	}
	return n.Z
}

func axisSet(n *DataNode, a int, v float32) {
	switch a {
	case 0:
		n.X = ClampCoord(v)
	case 1:
		n.Y = ClampCoord(v)
	default:
		n.Z = ClampCoord(v)
	}
}

func (m *Model) SwapAxes(a, b int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Nodes) > 0 {
		m.pushLocked()
	}
	for _, n := range m.Nodes {
		t := axisGet(n, a)
		axisSet(n, a, axisGet(n, b))
		axisSet(n, b, t)
	}
	m.rev++
}

// CenterOffset is the offset that puts the middle of the model on the origin
// for one axis (0=X, 1=Y, 2=Z), as text ("0", "12", "-3.45").
func (m *Model) CenterOffset(axis int) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	any := false
	var lo, hi float32 = 3.4e38, -3.4e38
	for _, n := range m.Nodes {
		v := axisGet(n, axis)
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
		any = true
	}
	if !any {
		return "0"
	}
	r := roundHalfUp((lo + hi) * -0.5 * 100)
	if r%100 == 0 {
		return itoa(r / 100)
	}
	return FormatFloat(float32(r) / 100)
}

func roundHalfUp(f float32) int {
	// round half up: floor(f + 0.5)
	v := float64(f) + 0.5
	i := int(v)
	if float64(i) > v {
		i--
	}
	return i
}

func itoa(i int) string {
	neg := i < 0
	if neg {
		i = -i
	}
	s := ""
	if i == 0 {
		s = "0"
	}
	for i > 0 {
		s = string(rune('0'+i%10)) + s
		i /= 10
	}
	if neg {
		s = "-" + s
	}
	return s
}

// Bounds returns minX,maxX,minY,maxY.
func (m *Model) Bounds() (b [4]float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	first := true
	for _, n := range m.Nodes {
		if first {
			b = [4]float32{n.X, n.X, n.Y, n.Y}
			first = false
			continue
		}
		if n.X < b[0] {
			b[0] = n.X
		}
		if n.X > b[1] {
			b[1] = n.X
		}
		if n.Y < b[2] {
			b[2] = n.Y
		}
		if n.Y > b[3] {
			b[3] = n.Y
		}
	}
	return b, !first
}

func (m *Model) SortedNodeIDs() []int {
	ids := make([]int, 0, len(m.Nodes))
	for k := range m.Nodes {
		ids = append(ids, k)
	}
	sort.Ints(ids)
	return ids
}

func (m *Model) SortedTriIDs() []int {
	ids := make([]int, 0, len(m.Triangles))
	for k := range m.Triangles {
		ids = append(ids, k)
	}
	sort.Ints(ids)
	return ids
}

// OrderedNodeIDs returns every vertex id in ascending order. The slice is cached and shared, so callers must
// not change it, and the model must be locked. Drawing in a fixed order matters: map order is random, and
// overlapping faces and vertices drawn in random order shimmer from one frame to the next.
func (m *Model) OrderedNodeIDs() []int {
	if len(m.nodeOrder) == len(m.Nodes) {
		same := true
		for _, id := range m.nodeOrder {
			if m.Nodes[id] == nil {
				same = false
				break
			}
		}
		if same {
			return m.nodeOrder
		}
	}
	m.nodeOrder = m.SortedNodeIDs()
	return m.nodeOrder
}

// OrderedTriIDs is OrderedNodeIDs for faces.
func (m *Model) OrderedTriIDs() []int {
	if len(m.triOrder) == len(m.Triangles) {
		same := true
		for _, id := range m.triOrder {
			if m.Triangles[id] == nil {
				same = false
				break
			}
		}
		if same {
			return m.triOrder
		}
	}
	m.triOrder = m.SortedTriIDs()
	return m.triOrder
}

func (m *Model) FixCounters() {
	for k := range m.Nodes {
		if k >= m.NextNode {
			m.NextNode = k + 1
		}
	}
	for k := range m.Triangles {
		if k >= m.NextTri {
			m.NextTri = k + 1
		}
	}
}

// Snapshot is a frozen copy used for exporting and saving.
type Snapshot struct {
	NodeIDs           []int
	X, Y, Z           []float32
	Names             []string
	TriKeys           []int
	TriIDs            []int
	Tris              [][3]int
	TriUV             [][3][2]float32 // texture coordinates per corner (see Triangle)
	TriHasUV          []bool
	TriMat            []int
	Mats              []*Material
	Links             []Link // the live links, oldest first
	NextNode, NextTri int
}

func (m *Model) Snapshot() *Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func (m *Model) snapshotLocked() *Snapshot {
	s := &Snapshot{NextNode: m.NextNode, NextTri: m.NextTri}
	s.NodeIDs = m.SortedNodeIDs()
	n := len(s.NodeIDs)
	s.X, s.Y, s.Z, s.Names = make([]float32, n), make([]float32, n), make([]float32, n), make([]string, n)
	for i, id := range s.NodeIDs {
		d := m.Nodes[id]
		s.X[i], s.Y[i], s.Z[i], s.Names[i] = d.X, d.Y, d.Z, d.Name
	}
	s.TriKeys = m.SortedTriIDs()
	s.TriIDs = make([]int, len(s.TriKeys))
	s.Tris = make([][3]int, len(s.TriKeys))
	s.TriUV = make([][3][2]float32, len(s.TriKeys))
	s.TriHasUV = make([]bool, len(s.TriKeys))
	s.TriMat = make([]int, len(s.TriKeys))
	for i, k := range s.TriKeys {
		t := m.Triangles[k]
		s.TriIDs[i] = t.ID
		s.Tris[i] = t.IDs
		s.TriUV[i], s.TriHasUV[i], s.TriMat[i] = t.UV, t.HasUV, t.Mat
	}
	s.Mats = append([]*Material(nil), m.Mats...)
	for _, id := range m.liveLinkIDsLocked() {
		s.Links = append(s.Links, m.Links[id].clone())
	}
	return s
}

// RemoveNodes deletes several vertices (and every face that used one of them) as a single undo step.
func (m *Model) RemoveNodes(ids []int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	gone := make(map[int]bool, len(ids))
	for _, id := range ids {
		if _, ok := m.Nodes[id]; ok {
			gone[id] = true
		}
	}
	if len(gone) == 0 {
		return
	}
	m.pushLocked()
	for id := range gone {
		delete(m.Nodes, id)
	}
	for k, t := range m.Triangles {
		if gone[t.IDs[0]] || gone[t.IDs[1]] || gone[t.IDs[2]] {
			delete(m.Triangles, k)
		}
	}
	m.rev++
}

// RemoveTriangles deletes several faces as a single undo step.
func (m *Model) RemoveTriangles(ids []int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, id := range ids {
		if _, ok := m.Triangles[id]; ok {
			n++
		}
	}
	if n == 0 {
		return
	}
	m.pushLocked()
	for _, id := range ids {
		delete(m.Triangles, id)
	}
	m.rev++
}

// MoveNodes moves the given vertices by the same amount (the caller makes the undo checkpoint).
func (m *Model) MoveNodes(ids []int, dx, dy, dz float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range ids {
		if n := m.Nodes[id]; n != nil {
			n.X, n.Y, n.Z = ClampCoord(n.X+dx), ClampCoord(n.Y+dy), ClampCoord(n.Z+dz)
		}
	}
	m.rev++
}

// Median is the middle of the bounding box of the given vertices.
func (m *Model) Median(ids []int) (x, y, z float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var lo, hi [3]float32
	for _, id := range ids {
		n := m.Nodes[id]
		if n == nil {
			continue
		}
		v := [3]float32{n.X, n.Y, n.Z}
		for i := range v {
			if !ok || v[i] < lo[i] {
				lo[i] = v[i]
			}
			if !ok || v[i] > hi[i] {
				hi[i] = v[i]
			}
		}
		ok = true
	}
	return (lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2, ok
}
