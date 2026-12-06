package core

import (
	"math"
	"sort"
)

// Edge tools: Subdivide (split faces into smaller ones), Split Edge (a vertex in the middle of an edge) and Fill Holes
// (close the open rims of the mesh). Texture coordinates and materials are carried over to the new faces.

type corner struct {
	id int
	uv [2]float32
}

func midCorner(a, b corner, mid int) corner {
	return corner{mid, [2]float32{(a.uv[0] + b.uv[0]) / 2, (a.uv[1] + b.uv[1]) / 2}}
}

func edgeKey(a, b int) edge {
	if a > b {
		return edge{b, a}
	}
	return edge{a, b}
}

// splitEdgesLocked puts a vertex in the middle of every edge in want (made once and shared by the faces on both
// sides) and re-cuts every face that touches one of them. It returns the new vertices, the new faces and which of
// them came from a face in only (nil: all of them).
func (m *Model) splitEdgesLocked(want map[edge]bool, only map[int]bool) (nodes []int, tris []int) {
	mids := map[edge]int{}
	keys := make([]edge, 0, len(want))
	for e := range want {
		if m.Nodes[e.a] != nil && m.Nodes[e.b] != nil {
			keys = append(keys, e)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].a != keys[j].a {
			return keys[i].a < keys[j].a
		}
		return keys[i].b < keys[j].b
	})
	for _, e := range keys {
		a, b := m.Nodes[e.a], m.Nodes[e.b]
		id := m.addNodeLocked((a.X+b.X)/2, (a.Y+b.Y)/2, (a.Z+b.Z)/2, "def")
		mids[e] = id
		nodes = append(nodes, id)
	}
	var old []int
	for k, t := range m.Triangles {
		for i := 0; i < 3; i++ {
			if _, ok := mids[edgeKey(t.IDs[i], t.IDs[(i+1)%3])]; ok {
				old = append(old, k)
				break
			}
		}
	}
	sort.Ints(old)
	for _, k := range old {
		t := m.Triangles[k]
		var c [3]corner
		for i := 0; i < 3; i++ {
			c[i] = corner{t.IDs[i], t.UV[i]}
		}
		var split [3]int // the vertex in the middle of the edge from corner i to i+1 (0 for none)
		n := 0
		for i := 0; i < 3; i++ {
			if id, ok := mids[edgeKey(c[i].id, c[(i+1)%3].id)]; ok {
				split[i] = id
				n++
			}
		}
		var out [][3]corner
		switch n {
		case 3:
			m0, m1, m2 := midCorner(c[0], c[1], split[0]), midCorner(c[1], c[2], split[1]), midCorner(c[2], c[0], split[2])
			out = [][3]corner{{c[0], m0, m2}, {m0, c[1], m1}, {m2, m1, c[2]}, {m0, m1, m2}}
		case 1:
			i := 0
			for split[i] == 0 {
				i++
			}
			a, b, o := c[i], c[(i+1)%3], c[(i+2)%3]
			mm := midCorner(a, b, split[i])
			out = [][3]corner{{a, mm, o}, {mm, b, o}}
		case 2:
			i := 0 // the corner the two split edges meet at is i+1
			for split[i] == 0 || split[(i+1)%3] == 0 {
				i++
			}
			a, b, o := c[i], c[(i+1)%3], c[(i+2)%3]
			m0, m1 := midCorner(a, b, split[i]), midCorner(b, o, split[(i+1)%3])
			// the quad a, m0, m1, o is cut along its shorter diagonal, so the faces stay as even as they can
			if m.cornerDist(m0, o) < m.cornerDist(a, m1) {
				out = [][3]corner{{m0, b, m1}, {a, m0, o}, {m0, m1, o}}
			} else {
				out = [][3]corner{{m0, b, m1}, {a, m0, m1}, {a, m1, o}}
			}
		}
		mat, hasUV := t.Mat, t.HasUV
		delete(m.Triangles, k)
		for _, q := range out {
			id := m.addTriLocked(q[0].id, q[1].id, q[2].id)
			nt := m.Triangles[id]
			nt.UV = [3][2]float32{q[0].uv, q[1].uv, q[2].uv}
			nt.HasUV, nt.Mat = hasUV, mat
			if only == nil || only[k] {
				tris = append(tris, id)
			}
		}
	}
	return nodes, tris
}

// Subdivide cuts each of the faces into four. Faces next to them that share a cut edge are split to match, so no
// gaps open. It returns the new vertices and the new faces that came from the chosen ones.
func (m *Model) Subdivide(triIDs []int) Made {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[edge]bool{}
	only := map[int]bool{}
	for _, k := range triIDs {
		t := m.Triangles[k]
		if t == nil || m.Nodes[t.IDs[0]] == nil || m.Nodes[t.IDs[1]] == nil || m.Nodes[t.IDs[2]] == nil {
			continue
		}
		only[k] = true
		for i := 0; i < 3; i++ {
			want[edgeKey(t.IDs[i], t.IDs[(i+1)%3])] = true
		}
	}
	if len(want) == 0 {
		return Made{}
	}
	m.pushLocked()
	n, t := m.splitEdgesLocked(want, only)
	m.rev++
	return Made{Nodes: n, Tris: t}
}

// SplitEdge puts a new vertex in the middle of the edge between two vertices and cuts the faces that use the edge.
// ok is false when no face joins the two vertices.
func (m *Model) SplitEdge(a, b int) (mid int, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := edgeKey(a, b)
	found := false
	for _, t := range m.Triangles {
		for i := 0; i < 3; i++ {
			if edgeKey(t.IDs[i], t.IDs[(i+1)%3]) == e {
				found = true
			}
		}
	}
	if !found || m.Nodes[a] == nil || m.Nodes[b] == nil {
		return 0, false
	}
	m.pushLocked()
	nodes, _ := m.splitEdgesLocked(map[edge]bool{e: true}, nil)
	m.rev++
	return nodes[0], true
}

// BoundaryEdges are the edges that only one face uses, each from the way that face runs along it (a to b).
func (m *Model) boundaryEdgesLocked() []edge {
	count := map[edge]int{}
	dir := map[edge]edge{}
	for _, t := range m.Triangles {
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			if a == b {
				continue
			}
			k := edgeKey(a, b)
			count[k]++
			dir[k] = edge{a, b}
		}
	}
	var out []edge
	for k, c := range count {
		if c == 1 {
			out = append(out, dir[k])
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].a != out[j].a {
			return out[i].a < out[j].a
		}
		return out[i].b < out[j].b
	})
	return out
}

// BoundaryNodes lists the vertices on an open edge of the mesh (the rim of every hole and the outside border).
func (m *Model) BoundaryNodes() []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[int]bool{}
	for _, e := range m.boundaryEdgesLocked() {
		seen[e.a], seen[e.b] = true, true
	}
	out := make([]int, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

// FillHoles closes each open rim whose vertices are all in ids (every rim when ids is empty) with faces: a rim of
// three edges gets one face and a longer one is cut into faces between its own vertices (no new vertices, so it
// follows a curved or notched rim). A rim that cannot be cut cleanly, such as one that crosses itself, gets a fan
// round a new vertex in the middle. Rims that branch are skipped.
// It returns what it made and how many holes it closed.
func (m *Model) FillHoles(ids []int) (Made, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	in := map[int]bool{}
	for _, id := range ids {
		in[id] = true
	}
	var edges []edge
	for _, e := range m.boundaryEdgesLocked() {
		if m.Nodes[e.a] == nil || m.Nodes[e.b] == nil {
			continue
		}
		if len(in) == 0 || (in[e.a] && in[e.b]) {
			edges = append(edges, e)
		}
	}
	next := map[int][]int{}
	for _, e := range edges {
		next[e.a] = append(next[e.a], e.b)
	}
	used := map[int]bool{}
	var loops [][]int
	for _, e := range edges {
		if used[e.a] {
			continue
		}
		loop := []int{e.a}
		cur := e.a
		ok := true
		for {
			outs := next[cur]
			if len(outs) != 1 {
				ok = false
				break
			}
			nx := outs[0]
			if nx == e.a {
				break
			}
			if used[nx] || len(loop) > 100000 {
				ok = false
				break
			}
			loop = append(loop, nx)
			cur = nx
		}
		for _, v := range loop {
			used[v] = true
		}
		if ok && len(loop) >= 3 {
			loops = append(loops, loop)
		}
	}
	if len(loops) == 0 {
		return Made{}, 0
	}
	m.pushLocked()
	var out Made
	for _, loop := range loops {
		// the open edges run a->b, so the cap winds the other way round
		rim := make([]int, len(loop))
		pts := make([][3]float64, len(loop))
		for i := range loop {
			rim[i] = loop[len(loop)-1-i]
			n := m.Nodes[rim[i]]
			pts[i] = [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		}
		if len(loop) == 3 {
			out.Tris = append(out.Tris, m.addTriLocked(rim[0], rim[1], rim[2]))
			continue
		}
		if cut, ok := clipRim(pts); ok {
			for _, t := range cut {
				out.Tris = append(out.Tris, m.addTriLocked(rim[t[0]], rim[t[1]], rim[t[2]]))
			}
			continue
		}
		var sx, sy, sz float64
		for _, v := range loop {
			n := m.Nodes[v]
			sx, sy, sz = sx+float64(n.X), sy+float64(n.Y), sz+float64(n.Z)
		}
		k := float64(len(loop))
		c := m.addNodeLocked(float32(sx/k), float32(sy/k), float32(sz/k), "def")
		out.Nodes = append(out.Nodes, c)
		for i, v := range loop {
			w := loop[(i+1)%len(loop)]
			out.Tris = append(out.Tris, m.addTriLocked(w, v, c))
		}
	}
	m.rev++
	return out, len(loops)
}

// ---- selection growing

func (m *Model) nodeNeighborsLocked() map[int][]int {
	adj := map[int][]int{}
	for _, t := range m.Triangles {
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			if m.Nodes[a] != nil && m.Nodes[b] != nil && a != b {
				adj[a] = append(adj[a], b)
				adj[b] = append(adj[b], a)
			}
		}
	}
	return adj
}

// GrowNodes adds every vertex that shares an edge with one of ids; ShrinkNodes drops the vertices of ids that
// have a neighbor outside it. Both return the new set, ascending.
func (m *Model) GrowNodes(ids []int) []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	adj := m.nodeNeighborsLocked()
	set := map[int]bool{}
	for _, id := range ids {
		if m.Nodes[id] != nil {
			set[id] = true
		}
	}
	grown := map[int]bool{}
	for id := range set {
		grown[id] = true
		for _, w := range adj[id] {
			grown[w] = true
		}
	}
	return sortedKeys(grown)
}

func (m *Model) ShrinkNodes(ids []int) []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	adj := m.nodeNeighborsLocked()
	set := map[int]bool{}
	for _, id := range ids {
		if m.Nodes[id] != nil {
			set[id] = true
		}
	}
	keep := map[int]bool{}
	for id := range set {
		ok := true
		for _, w := range adj[id] {
			if !set[w] {
				ok = false
				break
			}
		}
		if ok && len(adj[id]) > 0 {
			keep[id] = true
		}
	}
	return sortedKeys(keep)
}

// GrowTris adds every face that shares a vertex with one of ids; ShrinkTris drops the faces of ids that touch a
// face outside it.
func (m *Model) GrowTris(ids []int) []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := map[int]bool{}
	verts := map[int]bool{}
	for _, k := range ids {
		if t := m.Triangles[k]; t != nil {
			set[k] = true
			for _, v := range t.IDs {
				verts[v] = true
			}
		}
	}
	for k, t := range m.Triangles {
		if verts[t.IDs[0]] || verts[t.IDs[1]] || verts[t.IDs[2]] {
			set[k] = true
		}
	}
	return sortedKeys(set)
}

func (m *Model) ShrinkTris(ids []int) []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	set := map[int]bool{}
	for _, k := range ids {
		if m.Triangles[k] != nil {
			set[k] = true
		}
	}
	bad := map[int]bool{} // vertices that a face outside the set uses
	for k, t := range m.Triangles {
		if !set[k] {
			for _, v := range t.IDs {
				bad[v] = true
			}
		}
	}
	keep := map[int]bool{}
	for k := range set {
		t := m.Triangles[k]
		if !bad[t.IDs[0]] && !bad[t.IDs[1]] && !bad[t.IDs[2]] {
			keep[k] = true
		}
	}
	return sortedKeys(keep)
}

func sortedKeys(s map[int]bool) []int {
	out := make([]int, 0, len(s))
	for k := range s {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// ---- measuring

// Distance between two vertices and the difference on each axis.
func (m *Model) Distance(a, b int) (d float32, delta [3]float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	na, nb := m.Nodes[a], m.Nodes[b]
	if na == nil || nb == nil {
		return 0, delta, false
	}
	delta = [3]float32{nb.X - na.X, nb.Y - na.Y, nb.Z - na.Z}
	d = float32(math.Sqrt(float64(delta[0]*delta[0] + delta[1]*delta[1] + delta[2]*delta[2])))
	return d, delta, true
}

// Angle at vertex b between the lines to a and c, in degrees.
func (m *Model) Angle(a, b, c int) (deg float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	na, nb, nc := m.Nodes[a], m.Nodes[b], m.Nodes[c]
	if na == nil || nb == nil || nc == nil {
		return 0, false
	}
	u := [3]float64{float64(na.X - nb.X), float64(na.Y - nb.Y), float64(na.Z - nb.Z)}
	v := [3]float64{float64(nc.X - nb.X), float64(nc.Y - nb.Y), float64(nc.Z - nb.Z)}
	lu := math.Sqrt(u[0]*u[0] + u[1]*u[1] + u[2]*u[2])
	lv := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if lu == 0 || lv == 0 {
		return 0, false
	}
	cos := (u[0]*v[0] + u[1]*v[1] + u[2]*v[2]) / (lu * lv)
	cos = math.Max(-1, math.Min(1, cos))
	return float32(math.Acos(cos) * 180 / math.Pi), true
}

// Surface is the total area of the faces (all of them when ids is empty) and, for the whole mesh, its volume
// (only meaningful when the mesh is closed, which closed reports).
type Surface struct {
	Area   float32
	Volume float32
	Faces  int
	Closed bool
}

func (m *Model) Surface(ids []int) Surface {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []*Triangle
	if len(ids) == 0 {
		for _, t := range m.Triangles {
			list = append(list, t)
		}
	} else {
		for _, k := range ids {
			if t := m.Triangles[k]; t != nil {
				list = append(list, t)
			}
		}
	}
	var area, vol float64
	n := 0
	for _, t := range list {
		a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		if a == nil || b == nil || c == nil {
			continue
		}
		n++
		ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
		vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
		cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
		area += math.Sqrt(cx*cx+cy*cy+cz*cz) / 2
		vol += (float64(a.X)*(float64(b.Y)*float64(c.Z)-float64(b.Z)*float64(c.Y)) -
			float64(a.Y)*(float64(b.X)*float64(c.Z)-float64(b.Z)*float64(c.X)) +
			float64(a.Z)*(float64(b.X)*float64(c.Y)-float64(b.Y)*float64(c.X))) / 6
	}
	s := Surface{Area: float32(area), Faces: n}
	if len(ids) == 0 {
		s.Closed = n > 0 && len(m.boundaryEdgesLocked()) == 0
		s.Volume = float32(math.Abs(vol))
	}
	return s
}

// cornerDist is the straight distance between two corners.
func (m *Model) cornerDist(p, q corner) float64 {
	a, b := m.Nodes[p.id], m.Nodes[q.id]
	dx, dy, dz := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}
