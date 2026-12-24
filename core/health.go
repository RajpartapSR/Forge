package core

import (
	"math"
	"sort"
)

// HealthKind picks which of the problems Check reports a repair should deal with.
type HealthKind uint

const (
	HLoose    HealthKind = 1 << iota // vertices no face uses
	HFlat                            // faces that use a vertex twice or have no area
	HRepeated                        // faces that repeat an earlier face
	HFlipped                         // faces that face the opposite way to their neighbors
	HOverlap                         // vertices sitting on top of another vertex
	HAll      = HLoose | HFlat | HRepeated | HFlipped | HOverlap
)

type edgeUse struct {
	tri int
	fwd bool // the face walks the edge from the lower vertex number to the higher one
}

// flippedLocked finds the faces that point the opposite way to the faces they share an edge with. Two joined faces
// agree when they walk their shared edge in opposite directions. Within every connected patch of faces the smaller
// group is the odd one out (a tie keeps the patch's first face as it is). Edges used by more than two faces and
// repeated faces are ignored, so they cannot cause a false alarm.
func (m *Model) flippedLocked() []int {
	keys := make([]int, 0, len(m.Triangles))
	for k := range m.Triangles {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	seen := map[[3]int]bool{}
	edges := map[[2]int][]edgeUse{}
	valid := map[int]bool{}
	for _, k := range keys {
		t := m.Triangles[k]
		if t.IDs[0] == t.IDs[1] || t.IDs[1] == t.IDs[2] || t.IDs[0] == t.IDs[2] {
			continue
		}
		if m.Nodes[t.IDs[0]] == nil || m.Nodes[t.IDs[1]] == nil || m.Nodes[t.IDs[2]] == nil {
			continue
		}
		key := triKey(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		valid[k] = true
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			fwd := a < b
			if !fwd {
				a, b = b, a
			}
			e := [2]int{a, b}
			edges[e] = append(edges[e], edgeUse{k, fwd})
		}
	}
	orient := map[int]int8{}
	var out []int
	for _, seed := range keys {
		if !valid[seed] || orient[seed] != 0 {
			continue
		}
		orient[seed] = 1
		comp := []int{seed}
		for q := 0; q < len(comp); q++ {
			cur := comp[q]
			t := m.Triangles[cur]
			for i := 0; i < 3; i++ {
				a, b := t.IDs[i], t.IDs[(i+1)%3]
				fwd := a < b
				if !fwd {
					a, b = b, a
				}
				use := edges[[2]int{a, b}]
				if len(use) != 2 {
					continue
				}
				o := use[0]
				if o.tri == cur {
					o = use[1]
				}
				if orient[o.tri] != 0 {
					continue
				}
				if o.fwd != fwd { // opposite directions: they agree
					orient[o.tri] = orient[cur]
				} else {
					orient[o.tri] = -orient[cur]
				}
				comp = append(comp, o.tri)
			}
		}
		neg, pos := 0, 0
		for _, k := range comp {
			if orient[k] < 0 {
				neg++
			} else {
				pos++
			}
		}
		odd := int8(-1)
		if neg > pos {
			odd = 1
		}
		// a patch with no open edge is a solid: its faces must point outward, whatever most of them do. The sign
		// of the volume the faces enclose, counted with the faces as they now agree, says which way they point.
		if vol, ok := m.solidVolumeLocked(comp, orient, edges); ok {
			if vol < 0 {
				odd = 1
			} else if vol > 0 {
				odd = -1
			}
		}
		for _, k := range comp {
			if orient[k] == odd {
				out = append(out, k)
			}
		}
	}
	sort.Ints(out)
	return out
}

// Fix repairs the kinds of problem asked for in one undoable step and says how many vertices were removed, how many
// faces were removed and how many faces were turned round.
func (m *Model) Fix(kinds HealthKind) (verts, tris, flipped int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := m.checkLocked()
	todo := (kinds&HLoose != 0 && len(h.Loose) > 0) ||
		(kinds&HFlat != 0 && len(h.Degenerate) > 0) ||
		(kinds&HRepeated != 0 && len(h.Duplicate) > 0) ||
		(kinds&HFlipped != 0 && len(h.Flipped) > 0) ||
		(kinds&HOverlap != 0 && h.Overlapping > 0)
	if !todo {
		return 0, 0, 0
	}
	m.pushLocked()
	n0, t0 := len(m.Nodes), len(m.Triangles)
	if kinds&HOverlap != 0 && h.Overlapping > 0 {
		ids := make([]int, 0, len(m.Nodes))
		for id := range m.Nodes {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		remap := m.weldTargetsLocked(ids)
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
		m.cleanTrisLocked() // faces that collapsed or now repeat another are dropped with the weld
	}
	if kinds&HFlat != 0 {
		for k, t := range m.Triangles {
			a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
			bad := t.IDs[0] == t.IDs[1] || t.IDs[1] == t.IDs[2] || t.IDs[0] == t.IDs[2] || a == nil || b == nil || c == nil
			if !bad {
				ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
				vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
				cx, cy, cz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
				bad = cx*cx+cy*cy+cz*cz < 1e-12
			}
			if bad {
				delete(m.Triangles, k)
			}
		}
	}
	if kinds&HRepeated != 0 {
		keys := make([]int, 0, len(m.Triangles))
		for k := range m.Triangles {
			keys = append(keys, k)
		}
		sort.Ints(keys)
		seen := map[[3]int]bool{}
		for _, k := range keys {
			key := triKey(m.Triangles[k])
			if seen[key] {
				delete(m.Triangles, k)
				continue
			}
			seen[key] = true
		}
	}
	if kinds&HFlipped != 0 {
		for _, k := range m.flippedLocked() {
			m.Triangles[k].flip()
			flipped++
		}
	}
	if kinds&HLoose != 0 {
		used := m.linkNodesLocked() // a vertex that only a link uses is not loose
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
	}
	m.rev++
	return n0 - len(m.Nodes), t0 - len(m.Triangles), flipped
}

// weldTargetsLocked says, for every vertex that sits (within overlapDist) on an earlier vertex of ids (which must be
// sorted), the earlier vertex it lands on. A grid of cells keeps this fast for big meshes.
func (m *Model) weldTargetsLocked(ids []int) map[int]int {
	remap := map[int]int{}
	const cell = overlapDist
	type key [3]int64
	grid := map[key][]int{}
	cellOf := func(n *DataNode) key {
		return key{int64(math.Floor(float64(n.X) / cell)), int64(math.Floor(float64(n.Y) / cell)), int64(math.Floor(float64(n.Z) / cell))}
	}
	for _, id := range ids {
		n := m.Nodes[id]
		if n == nil {
			continue
		}
		c := cellOf(n)
		target := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, k := range grid[key{c[0] + dx, c[1] + dy, c[2] + dz}] {
						o := m.Nodes[k]
						ex, ey, ez := float64(n.X-o.X), float64(n.Y-o.Y), float64(n.Z-o.Z)
						if ex*ex+ey*ey+ez*ez <= overlapDist*overlapDist && (target < 0 || k < target) {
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
	return remap
}

// solidVolumeLocked is the volume enclosed by the faces of a closed, consistently joined patch, counted positive
// when faces labeled +1 point outward. ok is false when the patch has an open or shared-by-many edge, or its
// labels clash (a patch that cannot be turned into a solid).
func (m *Model) solidVolumeLocked(comp []int, orient map[int]int8, edges map[[2]int][]edgeUse) (float64, bool) {
	var vol, big float64
	for _, k := range comp {
		t := m.Triangles[k]
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			fwd := a < b
			if !fwd {
				a, b = b, a
			}
			use := edges[[2]int{a, b}]
			if len(use) != 2 {
				return 0, false
			}
			o := use[0]
			if o.tri == k {
				o = use[1]
			}
			if (o.fwd != fwd) != (orient[o.tri] == orient[k]) { // the labels do not match how the faces meet
				return 0, false
			}
		}
		p, q, r := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		ax, ay, az := float64(p.X), float64(p.Y), float64(p.Z)
		bx, by, bz := float64(q.X), float64(q.Y), float64(q.Z)
		cx, cy, cz := float64(r.X), float64(r.Y), float64(r.Z)
		v := (ax*(by*cz-bz*cy) + ay*(bz*cx-bx*cz) + az*(bx*cy-by*cx)) / 6
		vol += v * float64(orient[k])
		big += math.Abs(v)
	}
	if math.Abs(vol) <= big*1e-9 {
		return 0, false
	}
	return vol, true
}
