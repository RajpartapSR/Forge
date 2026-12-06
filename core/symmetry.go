package core

import (
	"math"
	"sort"
)

// Symmetry is live mirror editing: while it is on, moving a vertex moves its twin on the other side of a mirror plane
// the same way, and vertices that sit on the plane stay on it. Twins are found by position, so any model that is
// already symmetric works, however it was made. The model itself does not change when the mode is switched on.
type Symmetry struct {
	On    bool
	Axis  int     // 0 X, 1 Y, 2 Z: the axis the plane cuts across
	About float32 // where the plane is on that axis
	Tol   float32 // how far from its exact mirror position a vertex may be and still count as the twin

	pairs map[int]int
	last  map[int][3]float32
	sig   [2]int
}

// DefaultSymTol is the match distance used when none was set.
const DefaultSymTol = 0.05

// Reset forgets the twins, so they are found again on the next sync (call it when the axis or the plane changes).
func (s *Symmetry) Reset() { s.pairs, s.last = nil, nil }

func (s *Symmetry) tol() float32 {
	if s.Tol <= 0 {
		return DefaultSymTol
	}
	return s.Tol
}

// Pairs is how many twin pairs and how many on-plane vertices the last sync found.
func (s *Symmetry) Pairs() (pairs, onPlane int) {
	for a, b := range s.pairs {
		if a == b {
			onPlane++
		} else if a < b {
			pairs++
		}
	}
	return
}

func nodeSig(m *Model) [2]int {
	sum := 0
	for id := range m.Nodes {
		sum += id*31 + 7
	}
	return [2]int{len(m.Nodes), sum}
}

type symKey [3]int64

func symCell(x, y, z, cell float64) symKey {
	return symKey{int64(math.Floor(x / cell)), int64(math.Floor(y / cell)), int64(math.Floor(z / cell))}
}

func (s *Symmetry) rebuildLocked(m *Model) {
	tol := float64(s.tol())
	s.pairs = map[int]int{}
	s.last = make(map[int][3]float32, len(m.Nodes))
	ids := make([]int, 0, len(m.Nodes))
	grid := map[symKey][]int{}
	for id, n := range m.Nodes {
		ids = append(ids, id)
		s.last[id] = [3]float32{n.X, n.Y, n.Z}
		grid[symCell(float64(n.X), float64(n.Y), float64(n.Z), tol)] = append(grid[symCell(float64(n.X), float64(n.Y), float64(n.Z), tol)], id)
	}
	sort.Ints(ids)
	about := float64(s.About)
	for _, id := range ids {
		if _, done := s.pairs[id]; done {
			continue
		}
		n := m.Nodes[id]
		p := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		if math.Abs(p[s.Axis]-about) <= tol {
			s.pairs[id] = id
			continue
		}
		q := p
		q[s.Axis] = 2*about - p[s.Axis]
		c := symCell(q[0], q[1], q[2], tol)
		best, bd := -1, math.MaxFloat64
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, o := range grid[symKey{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if o == id {
							continue
						}
						if _, done := s.pairs[o]; done {
							continue
						}
						on := m.Nodes[o]
						ex, ey, ez := float64(on.X)-q[0], float64(on.Y)-q[1], float64(on.Z)-q[2]
						d := ex*ex + ey*ey + ez*ez
						if d <= tol*tol && (d < bd || (d == bd && o < best)) {
							best, bd = o, d
						}
					}
				}
			}
		}
		if best >= 0 {
			s.pairs[id], s.pairs[best] = best, id
		}
	}
	s.sig = nodeSig(m)
}

// SymSync keeps the model symmetric after an edit: every vertex that moved since the last sync drags its twin to the
// mirror position, and a vertex on the plane is kept on it. An edit that moved more than half of the mesh at once
// (a flip, a rotate of everything) is left alone. Call it after every edit while the mode is on; it does not touch the
// undo history, so one undo step brings both sides back. It returns how many vertices it moved.
func (m *Model) SymSync(s *Symmetry) int {
	if !s.On {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.Axis < 0 || s.Axis > 2 {
		return 0
	}
	if s.pairs == nil || nodeSig(m) != s.sig {
		s.rebuildLocked(m)
		return 0
	}
	var moved []int
	for id, n := range m.Nodes {
		if s.last[id] != [3]float32{n.X, n.Y, n.Z} {
			moved = append(moved, id)
		}
	}
	if len(moved) == 0 {
		return 0
	}
	sort.Ints(moved)
	changed := 0
	if len(moved)*2 <= len(m.Nodes) {
		isMoved := make(map[int]bool, len(moved))
		for _, id := range moved {
			isMoved[id] = true
		}
		for _, id := range moved {
			t, ok := s.pairs[id]
			if !ok {
				continue
			}
			n := m.Nodes[id]
			if t == id {
				if axisGet(n, s.Axis) != s.About {
					axisSet(n, s.Axis, s.About)
					changed++
				}
				continue
			}
			if isMoved[t] {
				continue
			}
			o := m.Nodes[t]
			o.X, o.Y, o.Z = n.X, n.Y, n.Z
			reflectLocked(o, s.Axis, s.About)
			changed++
		}
	}
	for id, n := range m.Nodes {
		s.last[id] = [3]float32{n.X, n.Y, n.Z}
	}
	if changed > 0 {
		m.rev++
	}
	return changed
}

// SymTwins adds the twin of every vertex in ids, so deleting or selecting them takes both sides along.
func (m *Model) SymTwins(s *Symmetry, ids []int) []int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !s.On || s.pairs == nil {
		return ids
	}
	seen := make(map[int]bool, len(ids)*2)
	out := make([]int, 0, len(ids)*2)
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
		if t, ok := s.pairs[id]; ok && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	sort.Ints(out)
	return out
}

// MakeSymmetric rebuilds one side of the plane as the mirror image of the other. keepHigh keeps the side with the larger
// numbers on the axis. Vertices on the plane stay as they are; the vertices of the other side are removed and a flipped copy
// of the kept side takes their place. Faces that cross the plane are first cut along it (new vertices on the plane),
// so the part on the kept side stays and the seam closes. It returns how many vertices were added and
// how many were removed.
func (m *Model) MakeSymmetric(axis int, about float32, keepHigh bool, tol float32) (added, removed int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if axis < 0 || axis > 2 {
		return 0, 0
	}
	if tol <= 0 {
		tol = DefaultSymTol
	}
	side := func(n *DataNode) int { // 1 kept side, -1 other side, 0 on the plane
		d := axisGet(n, axis) - about
		if d > tol {
			if keepHigh {
				return 1
			}
			return -1
		}
		if d < -tol {
			if keepHigh {
				return -1
			}
			return 1
		}
		return 0
	}
	var keep, drop []int
	for id, n := range m.Nodes {
		switch side(n) {
		case 1:
			keep = append(keep, id)
		case -1:
			drop = append(drop, id)
		}
	}
	if len(keep) == 0 && len(drop) == 0 {
		return 0, 0
	}
	m.pushLocked()
	if m.cutAtPlaneLocked(axis, about, tol) { // faces straddling the plane are cut along it, so the seam has no gap
		keep, drop = keep[:0], drop[:0]
		for id, n := range m.Nodes {
			switch side(n) {
			case 1:
				keep = append(keep, id)
			case -1:
				drop = append(drop, id)
			}
		}
	}
	sort.Ints(keep)
	for _, id := range drop {
		delete(m.Nodes, id)
	}
	for k, t := range m.Triangles {
		for _, v := range t.IDs {
			if m.Nodes[v] == nil {
				delete(m.Triangles, k)
				break
			}
		}
	}
	removed = len(drop)
	remap := make(map[int]int, len(keep))
	for _, id := range keep {
		n := m.Nodes[id]
		nid := m.addNodeLocked(n.X, n.Y, n.Z, n.Name)
		reflectLocked(m.Nodes[nid], axis, about)
		remap[id] = nid
		added++
	}
	for id, n := range m.Nodes {
		if side(n) == 0 {
			remap[id] = id
		}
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
		if !aok || !bok || !cok {
			continue
		}
		if a == t.IDs[0] && b == t.IDs[1] && c == t.IDs[2] {
			continue // entirely on the plane
		}
		nt := m.addTriLocked(a, c, b) // turned round, so it still faces outward
		m.Triangles[nt].Mat = t.Mat
		if t.HasUV {
			m.Triangles[nt].HasUV = true
			m.Triangles[nt].UV = [3][2]float32{t.UV[0], t.UV[2], t.UV[1]}
		}
	}
	m.rev++
	return added, removed
}

// cutAtPlaneLocked cuts every face that has vertices clearly on both sides of the plane (further than tol) along the
// plane. The new vertices sit exactly on it and are shared with the face on the other side of each cut edge, and the
// pieces keep the face's material and texture coordinates. It reports whether anything was cut.
func (m *Model) cutAtPlaneLocked(axis int, about, tol float32) bool {
	sgn := func(id int) (int, float64) {
		d := float64(axisGet(m.Nodes[id], axis) - about)
		switch {
		case d > float64(tol):
			return 1, d
		case d < -float64(tol):
			return -1, d
		}
		return 0, d
	}
	keys := make([]int, 0, len(m.Triangles))
	for k, t := range m.Triangles {
		if m.Nodes[t.IDs[0]] == nil || m.Nodes[t.IDs[1]] == nil || m.Nodes[t.IDs[2]] == nil {
			continue
		}
		hi, lo := false, false
		for _, v := range t.IDs {
			if s, _ := sgn(v); s > 0 {
				hi = true
			} else if s < 0 {
				lo = true
			}
		}
		if hi && lo {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return false
	}
	sort.Ints(keys)
	cuts := map[edge]int{}
	cutAt := func(a, b corner) corner {
		_, da := sgn(a.id)
		_, db := sgn(b.id)
		t := da / (da - db)
		e := edgeKey(a.id, b.id)
		id, ok := cuts[e]
		if !ok {
			// work from the lower vertex number so both faces on the edge get the very same point
			lo, hi := m.Nodes[e.a], m.Nodes[e.b]
			_, dl := sgn(e.a)
			_, dh := sgn(e.b)
			tt := dl / (dl - dh)
			x := float32(float64(lo.X) + (float64(hi.X)-float64(lo.X))*tt)
			y := float32(float64(lo.Y) + (float64(hi.Y)-float64(lo.Y))*tt)
			z := float32(float64(lo.Z) + (float64(hi.Z)-float64(lo.Z))*tt)
			id = m.addNodeLocked(x, y, z, "def")
			switch axis {
			case 0:
				m.Nodes[id].X = about
			case 1:
				m.Nodes[id].Y = about
			default:
				m.Nodes[id].Z = about
			}
			cuts[e] = id
		}
		return corner{id, [2]float32{float32(float64(a.uv[0]) + (float64(b.uv[0])-float64(a.uv[0]))*t), float32(float64(a.uv[1]) + (float64(b.uv[1])-float64(a.uv[1]))*t)}}
	}
	for _, k := range keys {
		t := m.Triangles[k]
		var c [3]corner
		for i := 0; i < 3; i++ {
			c[i] = corner{t.IDs[i], t.UV[i]}
		}
		type pt struct {
			c     corner
			plane bool
		}
		var ring []pt
		for i := 0; i < 3; i++ {
			a, b := c[i], c[(i+1)%3]
			sa, _ := sgn(a.id)
			sb, _ := sgn(b.id)
			ring = append(ring, pt{a, sa == 0})
			if sa*sb < 0 {
				ring = append(ring, pt{cutAt(a, b), true})
			}
		}
		var at []int
		for i, p := range ring {
			if p.plane {
				at = append(at, i)
			}
		}
		if len(at) != 2 {
			continue // cannot happen (a face straddling the plane crosses it exactly twice); leave it be
		}
		mat, hasUV := t.Mat, t.HasUV
		delete(m.Triangles, k)
		part := func(from, to int) {
			var poly []corner
			for i := from; ; i = (i + 1) % len(ring) {
				poly = append(poly, ring[i].c)
				if i == to {
					break
				}
			}
			emit := func(a, b, d corner) {
				id := m.addTriLocked(a.id, b.id, d.id)
				nt := m.Triangles[id]
				nt.UV = [3][2]float32{a.uv, b.uv, d.uv}
				nt.HasUV, nt.Mat = hasUV, mat
			}
			switch len(poly) {
			case 3:
				emit(poly[0], poly[1], poly[2])
			case 4: // the shorter diagonal keeps the faces even
				if m.cornerDist(poly[1], poly[3]) < m.cornerDist(poly[0], poly[2]) {
					emit(poly[0], poly[1], poly[3])
					emit(poly[1], poly[2], poly[3])
				} else {
					emit(poly[0], poly[1], poly[2])
					emit(poly[0], poly[2], poly[3])
				}
			}
		}
		part(at[0], at[1])
		part(at[1], at[0])
	}
	return true
}
