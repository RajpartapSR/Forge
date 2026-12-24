package core

import (
	"math"
	"sort"
)

// Modelling operations. Each one is a single undo step and works on a set of vertex (or face) numbers.

// Made lists what an operation created, so the editor can select it.
type Made struct {
	Nodes []int
	Tris  []int
}

func tidy(v float64) float32 { return ClampCoord(float32(math.Round(v*1e6) / 1e6)) }

// MaxCoord is the largest distance from the origin a vertex may have. It is far beyond any real model and
// keeps every calculation, the drawing and the exports finite.
const MaxCoord = 1e9

// ClampCoord brings a coordinate into range: anything unreadable becomes 0 and anything too large stops at the limit.
func ClampCoord(v float32) float32 {
	switch {
	case v != v:
		return 0
	case v > MaxCoord:
		return MaxCoord
	case v < -MaxCoord:
		return -MaxCoord
	}
	return v
}

// existing keeps the numbers that are real vertices, sorted and without repeats.
func (m *Model) existingLocked(ids []int) []int {
	seen := make(map[int]bool, len(ids))
	var out []int
	for _, id := range ids {
		if m.Nodes[id] != nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

func (m *Model) pivotLocked(ids []int) (p [3]float32) {
	var lo, hi [3]float32
	for i, id := range ids {
		n := m.Nodes[id]
		v := [3]float32{n.X, n.Y, n.Z}
		for a := range v {
			if i == 0 || v[a] < lo[a] {
				lo[a] = v[a]
			}
			if i == 0 || v[a] > hi[a] {
				hi[a] = v[a]
			}
		}
	}
	for a := range p {
		p[a] = (lo[a] + hi[a]) / 2
	}
	return
}

// RotateNodes turns the vertices by deg degrees around the X (0), Y (1) or Z (2) axis through their middle.
func (m *Model) RotateNodes(ids []int, axis int, deg float32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 || axis < 0 || axis > 2 || deg == 0 {
		return false
	}
	m.pushLocked()
	p := m.pivotLocked(ids)
	s, c := math.Sincos(float64(deg) * math.Pi / 180)
	a, b := (axis+1)%3, (axis+2)%3
	for _, id := range ids {
		n := m.Nodes[id]
		v := [3]float32{n.X, n.Y, n.Z}
		da, db := float64(v[a]-p[a]), float64(v[b]-p[b])
		v[a] = tidy(float64(p[a]) + da*c - db*s)
		v[b] = tidy(float64(p[b]) + da*s + db*c)
		n.X, n.Y, n.Z = v[0], v[1], v[2]
	}
	m.rev++
	return true
}

// ScaleNodes scales the vertices about their middle; a factor of 1 leaves that axis alone.
func (m *Model) ScaleNodes(ids []int, sx, sy, sz float32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 || (sx == 1 && sy == 1 && sz == 1) {
		return false
	}
	m.pushLocked()
	p := m.pivotLocked(ids)
	f := [3]float32{sx, sy, sz}
	for _, id := range ids {
		n := m.Nodes[id]
		v := [3]float32{n.X, n.Y, n.Z}
		for a := range v {
			v[a] = tidy(float64(p[a]) + float64(v[a]-p[a])*float64(f[a]))
		}
		n.X, n.Y, n.Z = v[0], v[1], v[2]
	}
	m.rev++
	return true
}

func reflectLocked(n *DataNode, axis int, about float32) {
	switch axis {
	case 0:
		n.X = tidy(2*float64(about) - float64(n.X))
	case 1:
		n.Y = tidy(2*float64(about) - float64(n.Y))
	default:
		n.Z = tidy(2*float64(about) - float64(n.Z))
	}
}

// flipInside reverses the winding of every face whose three vertices are all in the set.
func (m *Model) flipInsideLocked(in map[int]bool) {
	for _, t := range m.Triangles {
		if in[t.IDs[0]] && in[t.IDs[1]] && in[t.IDs[2]] {
			t.flip()
		}
	}
}

// MirrorNodes flips the vertices across a plane. about is the position of the plane on the axis, or
// the middle of the vertices when useMiddle is set. Mirrored faces are turned round so they still face outward.
func (m *Model) MirrorNodes(ids []int, axis int, about float32, useMiddle bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 || axis < 0 || axis > 2 {
		return false
	}
	m.pushLocked()
	if useMiddle {
		about = m.pivotLocked(ids)[axis]
	}
	in := make(map[int]bool, len(ids))
	for _, id := range ids {
		reflectLocked(m.Nodes[id], axis, about)
		in[id] = true
	}
	m.flipInsideLocked(in)
	m.rev++
	return true
}

// duplicateLocked copies the vertices and the faces between them and returns the copies.
func (m *Model) duplicateLocked(ids []int) (Made, map[int]int) {
	var out Made
	remap := make(map[int]int, len(ids))
	for _, id := range ids {
		n := m.Nodes[id]
		nid := m.addNodeLocked(n.X, n.Y, n.Z, n.Name)
		remap[id] = nid
		out.Nodes = append(out.Nodes, nid)
	}
	keys := make([]int, 0, len(m.Triangles))
	for k := range m.Triangles {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	for _, k := range keys {
		t := m.Triangles[k]
		a, aok := remap[t.IDs[0]]
		b, bok := remap[t.IDs[1]]
		c, cok := remap[t.IDs[2]]
		if aok && bok && cok {
			nt := m.addTriLocked(a, b, c)
			m.Triangles[nt].UV, m.Triangles[nt].HasUV, m.Triangles[nt].Mat = t.UV, t.HasUV, t.Mat
			out.Tris = append(out.Tris, nt)
		}
	}
	return out, remap
}

// Duplicate copies the vertices and the faces joining them. The copies sit exactly on top of the originals.
func (m *Model) Duplicate(ids []int) Made {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 {
		return Made{}
	}
	m.pushLocked()
	made, _ := m.duplicateLocked(ids)
	return made
}

// MirrorCopy adds a mirrored copy of the vertices, flipped across the plane at about on the axis. That is
// how you build a symmetric part: model half, then mirror it across 0.
func (m *Model) MirrorCopy(ids []int, axis int, about float32) Made {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 || axis < 0 || axis > 2 {
		return Made{}
	}
	m.pushLocked()
	made, _ := m.duplicateLocked(ids)
	in := make(map[int]bool, len(made.Nodes))
	for _, id := range made.Nodes {
		reflectLocked(m.Nodes[id], axis, about)
		in[id] = true
	}
	m.flipInsideLocked(in)
	return made
}

type edge struct{ a, b int }

// ExtrudeTris pushes the faces out: their vertices are copied, the faces move onto the copies and
// walls join the copies to the edge of the old patch. It returns the new vertices and faces, ready to be moved.
func (m *Model) ExtrudeTris(triIDs []int) Made {
	m.mu.Lock()
	defer m.mu.Unlock()
	var tris []int
	seen := map[int]bool{}
	for _, k := range triIDs {
		if t := m.Triangles[k]; t != nil && !seen[k] {
			if m.Nodes[t.IDs[0]] != nil && m.Nodes[t.IDs[1]] != nil && m.Nodes[t.IDs[2]] != nil {
				seen[k] = true
				tris = append(tris, k)
			}
		}
	}
	if len(tris) == 0 {
		return Made{}
	}
	sort.Ints(tris)
	m.pushLocked()
	var out Made
	remap := map[int]int{}
	copyOf := func(id int) int {
		if c, ok := remap[id]; ok {
			return c
		}
		n := m.Nodes[id]
		c := m.addNodeLocked(n.X, n.Y, n.Z, n.Name)
		remap[id] = c
		out.Nodes = append(out.Nodes, c)
		return c
	}
	// edges used by exactly one selected face are the rim of the patch
	count := map[edge]int{}
	dir := map[edge]edge{}
	type corner struct{ tri, i int }
	from := map[edge]corner{} // which face and corner a rim edge starts at (the walls borrow its texture coordinates)
	norm := func(a, b int) edge {
		if a > b {
			return edge{b, a}
		}
		return edge{a, b}
	}
	for _, k := range tris {
		t := m.Triangles[k]
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			e := norm(a, b)
			count[e]++
			dir[e] = edge{a, b}
			from[edge{a, b}] = corner{k, i}
		}
	}
	var rim []edge
	for e, c := range count {
		if c == 1 {
			rim = append(rim, dir[e])
		}
	}
	sort.Slice(rim, func(i, j int) bool {
		if rim[i].a != rim[j].a {
			return rim[i].a < rim[j].a
		}
		return rim[i].b < rim[j].b
	})
	for _, k := range tris {
		t := m.Triangles[k]
		for i := range t.IDs {
			t.IDs[i] = copyOf(t.IDs[i])
		}
		out.Tris = append(out.Tris, k)
	}
	for _, e := range rim {
		a, b := e.a, e.b
		a2, b2 := remap[a], remap[b]
		w1, w2 := m.addTriLocked(a, b, b2), m.addTriLocked(a, b2, a2)
		if c, ok := from[e]; ok {
			st := m.Triangles[c.tri]
			ua, ub := st.UV[c.i], st.UV[(c.i+1)%3]
			for k, uv := range map[int][3][2]float32{w1: {ua, ub, ub}, w2: {ua, ub, ua}} {
				wt := m.Triangles[k]
				wt.UV, wt.HasUV, wt.Mat = uv, st.HasUV, st.Mat
			}
		}
		out.Tris = append(out.Tris, w1, w2)
	}
	// a vertex in the middle of the patch has nothing left to join (the walls only run along the rim), so its
	// old copy would sit there as a loose vertex; drop it
	used := map[int]bool{}
	for _, t := range m.Triangles {
		for _, v := range t.IDs {
			used[v] = true
		}
	}
	for old := range remap {
		if !used[old] {
			delete(m.Nodes, old)
		}
	}
	m.rev++
	return out
}

// FlipTris reverses the winding of the faces (which way they face).
func (m *Model) FlipTris(ids []int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []*Triangle
	for _, k := range ids {
		if t := m.Triangles[k]; t != nil {
			list = append(list, t)
		}
	}
	if len(list) == 0 {
		return 0
	}
	m.pushLocked()
	for _, t := range list {
		t.flip()
	}
	m.rev++
	return len(list)
}

func triKey(t *Triangle) [3]int {
	k := t.IDs
	sort.Ints(k[:])
	return k
}

// cleanTrisLocked removes faces that use a vertex twice and faces that repeat an earlier face.
func (m *Model) cleanTrisLocked() (degenerate, duplicate int) {
	keys := make([]int, 0, len(m.Triangles))
	for k := range m.Triangles {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	seen := map[[3]int]bool{}
	for _, k := range keys {
		t := m.Triangles[k]
		if t.IDs[0] == t.IDs[1] || t.IDs[1] == t.IDs[2] || t.IDs[0] == t.IDs[2] {
			delete(m.Triangles, k)
			degenerate++
			continue
		}
		key := triKey(t)
		if seen[key] {
			delete(m.Triangles, k)
			duplicate++
			continue
		}
		seen[key] = true
	}
	return
}

// MergeByDistance welds vertices that are closer than dist to an earlier one. Faces follow the weld;
// faces that collapse or repeat are dropped. It returns how many vertices were removed.
func (m *Model) MergeByDistance(ids []int, dist float32) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) < 2 || dist < 0 {
		return 0
	}
	d2 := float64(dist) * float64(dist)
	// a grid with cells as wide as the distance, so each vertex only meets the ones near it (big meshes stay fast)
	cell := math.Max(float64(dist), 1e-4)
	type cellKey [3]int64
	cellOf := func(n *DataNode) cellKey {
		return cellKey{int64(math.Floor(float64(n.X) / cell)), int64(math.Floor(float64(n.Y) / cell)), int64(math.Floor(float64(n.Z) / cell))}
	}
	grid := map[cellKey][]int{}
	order := make(map[int]int, len(ids)) // the earlier a vertex was given, the sooner it wins
	remap := map[int]int{}
	for i, id := range ids {
		order[id] = i
		n := m.Nodes[id]
		c := cellOf(n)
		target := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, k := range grid[cellKey{c[0] + dx, c[1] + dy, c[2] + dz}] {
						o := m.Nodes[k]
						ex, ey, ez := float64(n.X-o.X), float64(n.Y-o.Y), float64(n.Z-o.Z)
						if ex*ex+ey*ey+ez*ez <= d2 && (target < 0 || order[k] < order[target]) {
							target = k
						}
					}
				}
			}
		}
		if target < 0 {
			grid[c] = append(grid[c], id)
		} else {
			remap[id] = target
		}
	}
	if len(remap) == 0 {
		return 0
	}
	m.pushLocked()
	for id := range remap {
		delete(m.Nodes, id)
	}
	m.remapLinksLocked(remap)
	for _, t := range m.Triangles {
		for i, v := range t.IDs {
			if r, ok := remap[v]; ok {
				t.IDs[i] = r
			}
		}
	}
	m.cleanTrisLocked()
	m.rev++
	return len(remap)
}

// Health is what is wrong with the mesh. Nothing in it stops an export; it is a list of things worth tidying.
type Health struct {
	Loose       []int // vertices no face uses
	Degenerate  []int // faces that use one vertex twice, or have no area
	Duplicate   []int // faces that repeat an earlier face
	Overlapping int   // vertices sitting on top of another vertex
	OverlapIDs  []int // those vertices (each one sits on an earlier vertex)
	Flipped     []int // faces that face the opposite way to the faces joined to them
}

func (h Health) Problems() int {
	return len(h.Loose) + len(h.Degenerate) + len(h.Duplicate) + h.Overlapping + len(h.Flipped)
}

const overlapDist = 1e-4

func (m *Model) Check() Health {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.checkLocked()
}

func (m *Model) checkLocked() Health {
	var h Health
	used := m.linkNodesLocked() // a vertex that only a link uses is not loose
	keys := make([]int, 0, len(m.Triangles))
	for k := range m.Triangles {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	seen := map[[3]int]bool{}
	for _, k := range keys {
		t := m.Triangles[k]
		for _, v := range t.IDs {
			used[v] = true
		}
		a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		flat := t.IDs[0] == t.IDs[1] || t.IDs[1] == t.IDs[2] || t.IDs[0] == t.IDs[2]
		if !flat && a != nil && b != nil && c != nil {
			ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
			vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
			cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
			flat = cx*cx+cy*cy+cz*cz < 1e-12
		}
		if flat {
			h.Degenerate = append(h.Degenerate, k)
			continue
		}
		key := triKey(t)
		if seen[key] {
			h.Duplicate = append(h.Duplicate, k)
		}
		seen[key] = true
	}
	ids := make([]int, 0, len(m.Nodes))
	for id := range m.Nodes {
		ids = append(ids, id)
		if !used[id] {
			h.Loose = append(h.Loose, id)
		}
	}
	sort.Ints(ids)
	sort.Ints(h.Loose)
	remap := m.weldTargetsLocked(ids)
	for _, id := range ids {
		if _, ok := remap[id]; ok {
			h.OverlapIDs = append(h.OverlapIDs, id)
		}
	}
	h.Overlapping = len(h.OverlapIDs)
	h.Flipped = m.flippedLocked()
	return h
}

// CleanUp fixes what Check reports: welds overlapping vertices, drops bad and repeated faces and loose vertices.
func (m *Model) CleanUp() (verts, tris int) {
	h := m.Check()
	if h.Problems()-len(h.Flipped) == 0 { // facing is fixed on its own (Fix), never silently
		return 0, 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushLocked()
	n0, t0 := len(m.Nodes), len(m.Triangles)
	ids := make([]int, 0, len(m.Nodes))
	for id := range m.Nodes {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	// weld overlaps
	remap := m.weldTargetsLocked(ids)
	for id := range remap {
		delete(m.Nodes, id)
	}
	for _, t := range m.Triangles {
		for i, v := range t.IDs {
			if r, ok := remap[v]; ok {
				t.IDs[i] = r
			}
		}
	}
	m.cleanTrisLocked()
	// zero-area faces
	for k, t := range m.Triangles {
		a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		if a == nil || b == nil || c == nil {
			delete(m.Triangles, k)
			continue
		}
		ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
		vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
		cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
		if cx*cx+cy*cy+cz*cz < 1e-12 {
			delete(m.Triangles, k)
		}
	}
	used := m.linkNodesLocked() // links keep their vertices
	for _, t := range m.Triangles {
		for _, v := range t.IDs {
			used[v] = true
		}
	}
	for id := range m.Nodes {
		if !used[id] {
			delete(m.Nodes, id)
		}
	}
	m.rev++
	return n0 - len(m.Nodes), t0 - len(m.Triangles)
}

// Dimensions is the size of the box around the vertices.
func (m *Model) Dimensions(ids []int) (w, h, d float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var lo, hi [3]float32
	for _, id := range ids {
		n := m.Nodes[id]
		if n == nil {
			continue
		}
		v := [3]float32{n.X, n.Y, n.Z}
		for a := range v {
			if !ok || v[a] < lo[a] {
				lo[a] = v[a]
			}
			if !ok || v[a] > hi[a] {
				hi[a] = v[a]
			}
		}
		ok = true
	}
	return hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2], ok
}

// CenterNodes moves the vertices so the middle of their box is at 0 on the chosen axes.
func (m *Model) CenterNodes(ids []int, axes [3]bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 {
		return false
	}
	p := m.pivotLocked(ids)
	var d [3]float32
	moved := false
	for a := range d {
		if axes[a] && p[a] != 0 {
			d[a] = -p[a]
			moved = true
		}
	}
	if !moved {
		return false
	}
	m.pushLocked()
	for _, id := range ids {
		n := m.Nodes[id]
		n.X, n.Y, n.Z = tidy(float64(n.X+d[0])), tidy(float64(n.Y+d[1])), tidy(float64(n.Z+d[2]))
	}
	m.rev++
	return true
}
