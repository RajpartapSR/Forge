package app

import (
	"math"

	"forge/core"
)

// Mesh snapping: while you drag vertices, the one you hold can jump onto another vertex or onto an edge that
// is close to the mouse. The snap is in all three axes, so snapping two vertices together makes them
// coincide (Merge by Distance then joins them). Move away and the vertex comes back along the drag.

type snapKind int

const (
	snapNone snapKind = iota
	snapVertex
	snapEdge
)

// snapHit is where the dragged vertex would land.
type snapHit struct {
	kind   snapKind
	pos    [3]float32 // the point in the model
	sx, sy float32    // the same point on the screen
}

// findSnap looks for the vertex, else the edge, nearest to the screen point (mx, my) within radius pixels.
// project gives a vertex's place on the screen. Vertices and edges that are selected (they move with the drag)
// or hidden are not candidates. A vertex wins over an edge unless the edge is clearly closer.
func findSnap(m *core.Model, project func(*core.DataNode) (float32, float32), skip pickSet, hide *hideState, mx, my, radius float32) snapHit {
	m.Lock()
	defer m.Unlock()
	var best snapHit
	bestVert := radius * radius
	for id, n := range m.Nodes {
		if skip[id] || hide.effN[id] {
			continue
		}
		sx, sy := project(n)
		dx, dy := sx-mx, sy-my
		if d := dx*dx + dy*dy; d < bestVert || (d == bestVert && best.kind == snapVertex && vecLess(n, best.pos)) {
			bestVert = d
			best = snapHit{snapVertex, [3]float32{n.X, n.Y, n.Z}, sx, sy}
		}
	}
	edgeLimit := radius * radius
	if best.kind == snapVertex {
		// an edge has to beat the vertex by a clear margin (a third of the radius) to be preferred
		lim := float32(math.Sqrt(float64(bestVert))) - radius/3
		if lim < 0 {
			lim = 0
		}
		edgeLimit = lim * lim
	}
	var edge snapHit
	for id, t := range m.Triangles {
		if hide.effT[id] {
			continue
		}
		for i := 0; i < 3; i++ {
			ai, bi := t.IDs[i], t.IDs[(i+1)%3]
			if skip[ai] || skip[bi] {
				continue
			}
			a, b := m.Nodes[ai], m.Nodes[bi]
			if a == nil || b == nil {
				continue
			}
			ax, ay := project(a)
			bx, by := project(b)
			vx, vy := bx-ax, by-ay
			l2 := vx*vx + vy*vy
			if l2 == 0 {
				continue
			}
			u := ((mx-ax)*vx + (my-ay)*vy) / l2
			if u <= 0 || u >= 1 { // the ends belong to the vertices
				continue
			}
			px, py := ax+u*vx, ay+u*vy
			dx, dy := px-mx, py-my
			if d := dx*dx + dy*dy; d < edgeLimit {
				edgeLimit = d
				edge = snapHit{snapEdge, [3]float32{a.X + u*(b.X-a.X), a.Y + u*(b.Y-a.Y), a.Z + u*(b.Z-a.Z)}, px, py}
			}
		}
	}
	if edge.kind == snapEdge {
		return edge
	}
	return best
}

func vecLess(n *core.DataNode, p [3]float32) bool {
	if n.X != p[0] {
		return n.X < p[0]
	}
	if n.Y != p[1] {
		return n.Y < p[1]
	}
	return n.Z < p[2]
}
