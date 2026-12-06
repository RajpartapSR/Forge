package core

import "math"

// Proportional editing: when you move some vertices, the vertices around them follow with a weight that
// falls from 1 (next to the selection) to 0 (at the radius).

// Falloff shapes how the weight drops with distance.
type Falloff int

const (
	FalloffSmooth Falloff = iota // an S curve: gentle at both ends
	FalloffLinear
	FalloffSharp // drops quickly near the selection and levels out at the edge
)

var FalloffNames = [3]string{"Smooth", "Linear", "Sharp"}

// Weight is the share of the move a vertex at distance d from the selection takes, for a radius r.
func (f Falloff) Weight(d, r float32) float32 {
	if r <= 0 || d >= r {
		return 0
	}
	if d < 0 {
		d = 0
	}
	t := 1 - d/r
	switch f {
	case FalloffLinear:
		return t
	case FalloffSharp:
		return t * t
	}
	return t * t * (3 - 2*t)
}

// Influence lists the vertices outside the selection that lie within r of it (measured to the nearest selected
// vertex) and the weight each one gets. Vertices in skip (hidden ones, say) are left out. The ids come back in
// ascending order with their weights beside them.
func (m *Model) Influence(selected []int, r float32, f Falloff, skip map[int]bool) (ids []int, weights []float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r <= 0 || len(selected) == 0 {
		return nil, nil
	}
	sel := make(map[int]bool, len(selected))
	pts := make([][3]float32, 0, len(selected))
	for _, id := range selected {
		if n := m.Nodes[id]; n != nil {
			sel[id] = true
			pts = append(pts, [3]float32{n.X, n.Y, n.Z})
		}
	}
	// a grid of cells one radius wide, so each vertex only looks at the selected vertices next to it
	type cell [3]int32
	cellOf := func(p [3]float32) cell {
		return cell{int32(math.Floor(float64(p[0] / r))), int32(math.Floor(float64(p[1] / r))), int32(math.Floor(float64(p[2] / r)))}
	}
	grid := map[cell][]int{}
	for i, p := range pts {
		c := cellOf(p)
		grid[c] = append(grid[c], i)
	}
	r2 := float64(r) * float64(r)
	for _, id := range m.SortedNodeIDs() {
		if sel[id] || skip[id] {
			continue
		}
		n := m.Nodes[id]
		p := [3]float32{n.X, n.Y, n.Z}
		c := cellOf(p)
		best := math.MaxFloat64
		for dx := int32(-1); dx <= 1; dx++ {
			for dy := int32(-1); dy <= 1; dy++ {
				for dz := int32(-1); dz <= 1; dz++ {
					for _, i := range grid[cell{c[0] + dx, c[1] + dy, c[2] + dz}] {
						q := pts[i]
						ex, ey, ez := float64(p[0]-q[0]), float64(p[1]-q[1]), float64(p[2]-q[2])
						if d := ex*ex + ey*ey + ez*ez; d < best {
							best = d
						}
					}
				}
			}
		}
		if best >= r2 {
			continue
		}
		if w := f.Weight(float32(math.Sqrt(best)), r); w > 0 {
			ids = append(ids, id)
			weights = append(weights, w)
		}
	}
	return ids, weights
}

// MoveNodesWeighted moves each vertex by its weight times (dx, dy, dz). weights runs parallel to ids.
func (m *Model) MoveNodesWeighted(ids []int, weights []float32, dx, dy, dz float32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, id := range ids {
		if n := m.Nodes[id]; n != nil && i < len(weights) {
			w := weights[i]
			n.X, n.Y, n.Z = ClampCoord(n.X+dx*w), ClampCoord(n.Y+dy*w), ClampCoord(n.Z+dz*w)
		}
	}
	m.rev++
}
