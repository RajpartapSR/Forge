package core

import (
	"errors"
	"math"
	"sort"
)

// Cloth tools: shaping soft surfaces such as capes, robes, padded armor and helmets. Every tool keeps the number of
// vertices and faces (Thicken is the one that adds some), and every tool is one undo step.

// ---------------------------------------------------------------- finding your way around the mesh

// adjacencyLocked lists the neighbors of every vertex (in ascending order) and which vertices lie on an open border.
func (m *Model) adjacencyLocked() (nbr map[int][]int, border map[int]bool) {
	uses := map[edge]int{}
	for _, t := range m.Triangles {
		if m.Nodes[t.IDs[0]] == nil || m.Nodes[t.IDs[1]] == nil || m.Nodes[t.IDs[2]] == nil {
			continue
		}
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			if a > b {
				a, b = b, a
			}
			uses[edge{a, b}]++
		}
	}
	nbr = map[int][]int{}
	border = map[int]bool{}
	for e, c := range uses {
		nbr[e.a] = append(nbr[e.a], e.b)
		nbr[e.b] = append(nbr[e.b], e.a)
		if c == 1 {
			border[e.a], border[e.b] = true, true
		}
	}
	for _, l := range nbr {
		sort.Ints(l)
	}
	return nbr, border
}

// vertexNormalsLocked gives each vertex of the faces a unit normal: the average of the faces around it, bigger faces
// counting more. Vertices whose faces cancel out get no entry.
func (m *Model) vertexNormalsLocked(tris []int) map[int][3]float64 {
	sum := map[int][3]float64{}
	for _, k := range tris {
		t := m.Triangles[k]
		if t == nil {
			continue
		}
		a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		if a == nil || b == nil || c == nil {
			continue
		}
		ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
		vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
		n := [3]float64{uy*vz - uz*vy, uz*vx - ux*vz, ux*vy - uy*vx} // twice the face's area, pointing out
		for _, id := range t.IDs {
			s := sum[id]
			sum[id] = [3]float64{s[0] + n[0], s[1] + n[1], s[2] + n[2]}
		}
	}
	for id, s := range sum {
		l := math.Sqrt(s[0]*s[0] + s[1]*s[1] + s[2]*s[2])
		if l < 1e-12 {
			delete(sum, id)
			continue
		}
		sum[id] = [3]float64{s[0] / l, s[1] / l, s[2] / l}
	}
	return sum
}

func (m *Model) allTrisLocked() []int {
	out := make([]int, 0, len(m.Triangles))
	for k := range m.Triangles {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

func setPos(n *DataNode, v [3]float64) {
	n.X, n.Y, n.Z = ClampCoord(float32(v[0])), ClampCoord(float32(v[1])), ClampCoord(float32(v[2]))
}

// ---------------------------------------------------------------- Smooth

// SmoothNodes relaxes the vertices toward the average of their neighbors, passes times. Each pass gently pulls and then
// pushes back (Taubin smoothing), so lumps and wrinkles even out without the shape shrinking. strength runs from 0 to
// 1. With keepEdges, vertices on an open border stay where they are, so a hem or a collar keeps its outline. It returns
// how many vertices it worked on.
func (m *Model) SmoothNodes(ids []int, strength float32, passes int, keepEdges bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 || strength <= 0 || passes <= 0 {
		return 0
	}
	if strength > 1 {
		strength = 1
	}
	if passes > 100 {
		passes = 100
	}
	nbr, border := m.adjacencyLocked()
	var move []int
	for _, id := range ids {
		if len(nbr[id]) > 0 && !(keepEdges && border[id]) {
			move = append(move, id)
		}
	}
	if len(move) == 0 {
		return 0
	}
	m.pushLocked()
	lam := float64(strength)
	mu := 1 / (0.1 - 1/lam) // a little more than -lam, which cancels the shrinking
	step := func(k float64) {
		next := make([][3]float64, len(move))
		for i, id := range move {
			n := m.Nodes[id]
			var avg [3]float64
			for _, o := range nbr[id] {
				p := m.Nodes[o]
				avg[0] += float64(p.X)
				avg[1] += float64(p.Y)
				avg[2] += float64(p.Z)
			}
			c := float64(len(nbr[id]))
			next[i] = [3]float64{
				float64(n.X) + k*(avg[0]/c-float64(n.X)),
				float64(n.Y) + k*(avg[1]/c-float64(n.Y)),
				float64(n.Z) + k*(avg[2]/c-float64(n.Z)),
			}
		}
		for i, id := range move {
			setPos(m.Nodes[id], next[i])
		}
	}
	for p := 0; p < passes; p++ {
		step(lam)
		step(mu)
	}
	m.rev++
	return len(move)
}

// ---------------------------------------------------------------- Bend, Twist, Taper

// Deform says which of the three shape changes DeformNodes makes.
type Deform int

const (
	DeformBend  Deform = iota // curve the part along an axis
	DeformTwist               // turn it more and more along an axis
	DeformTaper               // make it narrower (or wider) toward one end
)

var DeformNames = [3]string{"Bend", "Twist", "Taper"}

// DeformNodes bends, twists or tapers the vertices along an axis (0 X, 1 Y, 2 Z) through the middle of their box.
// For Bend and Twist the amount is in degrees across the whole length; a bend curls toward the next axis (X to Y, Y to
// Z, Z to X). For Taper the amount is a percent: 30 makes the high end 30 percent narrower, -30 makes it wider.
// Vertices within blend of the selection follow it less and less, so the change fades out instead of ending in a crease.
func (m *Model) DeformNodes(ids []int, kind Deform, axis int, amount, blend float32) bool {
	if axis < 0 || axis > 2 || amount == 0 || kind < DeformBend || kind > DeformTaper {
		return false
	}
	var infIDs []int
	var infW []float32
	if blend > 0 {
		infIDs, infW = m.Influence(ids, blend, FalloffSmooth, nil)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 {
		return false
	}
	lo, hi, _ := m.nodesBoxLocked(ids)
	L := float64(hi[axis] - lo[axis])
	if L < 1e-6 {
		return false
	}
	var c [3]float64
	for a := 0; a < 3; a++ {
		c[a] = float64(lo[a]+hi[a]) / 2
	}
	p1, p2 := (axis+1)%3, (axis+2)%3
	rad := float64(amount) * math.Pi / 180
	var fn func(v [3]float64) [3]float64
	switch kind {
	case DeformBend:
		k := rad / L
		if math.Abs(rad) < 1e-6 {
			return false
		}
		R := 1 / k
		fn = func(v [3]float64) [3]float64 {
			s, d := v[axis]-c[axis], v[p1]-c[p1]
			phi := k * s
			v[axis] = c[axis] + (R-d)*math.Sin(phi)
			v[p1] = c[p1] + R - (R-d)*math.Cos(phi)
			return v
		}
	case DeformTwist:
		fn = func(v [3]float64) [3]float64 {
			s := math.Max(-L/2, math.Min(L/2, v[axis]-c[axis]))
			phi := rad * s / L
			sn, cs := math.Sincos(phi)
			d1, d2 := v[p1]-c[p1], v[p2]-c[p2]
			v[p1] = c[p1] + d1*cs - d2*sn
			v[p2] = c[p2] + d1*sn + d2*cs
			return v
		}
	default:
		fn = func(v [3]float64) [3]float64 {
			t := math.Max(0, math.Min(1, (v[axis]-c[axis])/L+0.5))
			f := math.Max(0, 1-float64(amount)/100*t)
			v[p1] = c[p1] + (v[p1]-c[p1])*f
			v[p2] = c[p2] + (v[p2]-c[p2])*f
			return v
		}
	}
	m.pushLocked()
	apply := func(id int, w float64) {
		n := m.Nodes[id]
		if n == nil {
			return
		}
		old := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		nw := fn(old)
		for a := 0; a < 3; a++ {
			nw[a] = old[a] + w*(nw[a]-old[a])
		}
		setPos(n, nw)
	}
	for _, id := range ids {
		apply(id, 1)
	}
	for i, id := range infIDs {
		apply(id, float64(infW[i]))
	}
	m.rev++
	return true
}

// ---------------------------------------------------------------- Pleats

// PleatNodes makes folds in the vertices. The folds run along the axis (0 X, 1 Y, 2 Z), like the pleats of a robe that
// hangs down Y. With around, the folds ring a tube (a skirt or a sleeve): the surface moves in and out from the axis.
// Without it, the folds ripple across a flat sheet: for a sheet that hangs along Y and faces you, the waves run across X
// and the surface moves in and out along Z. folds is how many
// ripples there are, depth how far they reach out (negative flips them). With grow, the folds start flat at the high
// end and deepen toward the low end, like a hem.
func (m *Model) PleatNodes(ids []int, around bool, axis, folds int, depth float32, grow bool) bool {
	if axis < 0 || axis > 2 || depth == 0 || folds < 1 {
		return false
	}
	if folds > 64 {
		folds = 64
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 {
		return false
	}
	lo, hi, _ := m.nodesBoxLocked(ids)
	L := float64(hi[axis] - lo[axis])
	p1, p2 := (axis+1)%3, (axis+2)%3
	cx, cy := float64(lo[p1]+hi[p1])/2, float64(lo[p2]+hi[p2])/2
	w2 := float64(hi[p2] - lo[p2])
	m.pushLocked()
	for _, id := range ids {
		n := m.Nodes[id]
		v := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		amp := float64(depth)
		if grow {
			if L < 1e-6 {
				continue
			}
			amp *= math.Max(0, math.Min(1, (float64(hi[axis])-v[axis])/L))
		}
		if around {
			d1, d2 := v[p1]-cx, v[p2]-cy
			r := math.Hypot(d1, d2)
			if r < 1e-6 {
				continue
			}
			th := math.Atan2(d2, d1)
			nr := r + amp*math.Sin(float64(folds)*th)
			v[p1], v[p2] = cx+d1*nr/r, cy+d2*nr/r
		} else {
			u := 0.0
			if w2 > 1e-6 {
				u = (v[p2] - float64(lo[p2])) / w2
			}
			v[p1] += amp * math.Sin(2*math.Pi*float64(folds)*u)
		}
		setPos(n, v)
	}
	m.rev++
	return true
}

// ---------------------------------------------------------------- Inflate

// InflateNodes moves the vertices along the way the surface faces: a positive distance puffs it out, a negative one
// pulls it in. It returns how many vertices moved.
func (m *Model) InflateNodes(ids []int, dist float32) int {
	if dist == 0 {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 {
		return 0
	}
	nrm := m.vertexNormalsLocked(m.allTrisLocked())
	var move []int
	for _, id := range ids {
		if _, ok := nrm[id]; ok {
			move = append(move, id)
		}
	}
	if len(move) == 0 {
		return 0
	}
	m.pushLocked()
	d := float64(dist)
	for _, id := range move {
		n, v := m.Nodes[id], nrm[id]
		setPos(n, [3]float64{float64(n.X) + v[0]*d, float64(n.Y) + v[1]*d, float64(n.Z) + v[2]*d})
	}
	m.rev++
	return len(move)
}

// ---------------------------------------------------------------- Thicken

// Thicken gives a sheet real thickness. The faces are copied, the copy is moved thick along the way the faces point (a
// negative thick moves it the other way), and the sides are closed with walls, so a single layer becomes a solid shell.
// A closed shape becomes a hollow one. It returns the new vertices and faces.
func (m *Model) Thicken(triIDs []int, thick float32) Made {
	if thick == 0 {
		return Made{}
	}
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
	nrm := m.vertexNormalsLocked(tris)
	if len(nrm) == 0 {
		return Made{}
	}
	m.pushLocked()
	var out Made
	remap := map[int]int{}
	copyOf := func(id int) int {
		if c, ok := remap[id]; ok {
			return c
		}
		n := m.Nodes[id]
		v := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		if u, ok := nrm[id]; ok {
			v[0] += u[0] * float64(thick)
			v[1] += u[1] * float64(thick)
			v[2] += u[2] * float64(thick)
		}
		c := m.addNodeLocked(0, 0, 0, n.Name)
		setPos(m.Nodes[c], v)
		remap[id] = c
		out.Nodes = append(out.Nodes, c)
		return c
	}
	outward := thick > 0
	count := map[edge]int{}
	dir := map[edge]edge{}
	type corner struct{ tri, i int }
	from := map[edge]corner{}
	for _, k := range tris {
		t := m.Triangles[k]
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			e := edge{a, b}
			if a > b {
				e = edge{b, a}
			}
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
	// the copy of every face, on the new vertices
	for _, k := range tris {
		t := m.Triangles[k]
		ids := [3]int{copyOf(t.IDs[0]), copyOf(t.IDs[1]), copyOf(t.IDs[2])}
		nk := m.addTriLocked(ids[0], ids[1], ids[2])
		nt := m.Triangles[nk]
		nt.UV, nt.HasUV, nt.Mat = t.UV, t.HasUV, t.Mat
		out.Tris = append(out.Tris, nk)
	}
	// walls along the rim, then turn the layer that has to face inward around
	for _, e := range rim {
		a, b := e.a, e.b
		a2, b2 := remap[a], remap[b]
		var w1, w2 int
		var uv1, uv2 [3][2]float32
		c := from[e]
		st := m.Triangles[c.tri]
		ua, ub := st.UV[c.i], st.UV[(c.i+1)%3]
		if outward {
			w1, w2 = m.addTriLocked(a, b, b2), m.addTriLocked(a, b2, a2)
			uv1, uv2 = [3][2]float32{ua, ub, ub}, [3][2]float32{ua, ub, ua}
		} else {
			w1, w2 = m.addTriLocked(b, a, a2), m.addTriLocked(b, a2, b2)
			uv1, uv2 = [3][2]float32{ub, ua, ua}, [3][2]float32{ub, ua, ub}
		}
		for k, uv := range map[int][3][2]float32{w1: uv1, w2: uv2} {
			wt := m.Triangles[k]
			wt.UV, wt.HasUV, wt.Mat = uv, st.HasUV, st.Mat
		}
		out.Tris = append(out.Tris, w1, w2)
	}
	if outward {
		for _, k := range tris {
			m.Triangles[k].flip()
		}
	} else {
		for _, k := range out.Tris[:len(tris)] {
			m.Triangles[k].flip()
		}
	}
	m.rev++
	return out
}

// ---------------------------------------------------------------- Wrap

// WrapMode says how WrapNodes treats the vertices.
type WrapMode int

const (
	WrapFit  WrapMode = iota // every vertex goes onto the surface, the gap away from it
	WrapPush                 // only vertices that are inside the surface or closer than the gap move, out to the gap
)

var errWrapNoBody = errors.New("there is no body to wrap onto: select only the garment, so the rest of the model is the body")
var errWrapNoRef = errors.New("there is no reference mesh with faces: load one in Guides first")

// WrapNodes pulls vertices onto a surface, the gap away from it. The surface is the rest of the model (the faces that
// do not touch the vertices) or, with useRef, the reference mesh. strength (0 to 1) says how much of the way each vertex
// goes, and reach, when above 0, leaves vertices farther than that from the surface alone. It returns how many
// vertices moved.
func (m *Model) WrapNodes(ids []int, useRef bool, gap, strength, reach float32, mode WrapMode) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	if len(ids) == 0 {
		return 0, nil
	}
	var soup [][9]float32
	if useRef {
		if r := m.gd.ref; r == nil || len(r.Tris) == 0 {
			return 0, errWrapNoRef
		} else {
			soup = r.Tris
		}
	} else {
		in := make(map[int]bool, len(ids))
		for _, id := range ids {
			in[id] = true
		}
		for _, k := range m.allTrisLocked() {
			t := m.Triangles[k]
			if in[t.IDs[0]] || in[t.IDs[1]] || in[t.IDs[2]] {
				continue
			}
			a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
			if a == nil || b == nil || c == nil {
				continue
			}
			soup = append(soup, [9]float32{a.X, a.Y, a.Z, b.X, b.Y, b.Z, c.X, c.Y, c.Z})
		}
		if len(soup) == 0 {
			return 0, errWrapNoBody
		}
	}
	if strength <= 0 {
		return 0, nil
	}
	if strength > 1 {
		strength = 1
	}
	bvh := buildBVH(soup)
	g := float64(gap)
	type move struct {
		id int
		to [3]float64
	}
	var moves []move
	for _, id := range ids {
		n := m.Nodes[id]
		p := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		q, ti, d2 := bvh.nearest(p)
		if ti < 0 {
			continue
		}
		dist := math.Sqrt(d2)
		if reach > 0 && dist > float64(reach) {
			continue
		}
		nt := bvh.normal(ti)
		side := (p[0]-q[0])*nt[0] + (p[1]-q[1])*nt[1] + (p[2]-q[2])*nt[2]
		sgn := 1.0
		if side < 0 {
			sgn = -1
		}
		var to [3]float64
		if mode == WrapPush {
			if sgn > 0 && dist >= g {
				continue
			}
			sgn = 1
			if side < 0 && dist >= 0 {
				sgn = 1 // inside: it comes out on the outer side
			}
		}
		for a := 0; a < 3; a++ {
			to[a] = q[a] + sgn*nt[a]*g
		}
		if mode == WrapPush && side >= 0 {
			// a vertex outside but too close slides straight out from its nearest point
			if dist > 1e-9 {
				for a := 0; a < 3; a++ {
					to[a] = q[a] + (p[a]-q[a])/dist*g
				}
			}
		}
		for a := 0; a < 3; a++ {
			to[a] = p[a] + float64(strength)*(to[a]-p[a])
		}
		moves = append(moves, move{id, to})
	}
	var moved []move
	for _, mv := range moves {
		n := m.Nodes[mv.id]
		d := math.Abs(mv.to[0]-float64(n.X)) + math.Abs(mv.to[1]-float64(n.Y)) + math.Abs(mv.to[2]-float64(n.Z))
		if d > 1e-5 {
			moved = append(moved, mv)
		}
	}
	if len(moved) == 0 {
		return 0, nil
	}
	m.pushLocked()
	for _, mv := range moved {
		setPos(m.Nodes[mv.id], mv.to)
	}
	m.rev++
	return len(moved), nil
}

// ---------------------------------------------------------------- finding the nearest point on a mesh

type bvhNode struct {
	lo, hi      [3]float32
	left, right int32 // children; -1 in a leaf
	start, n    int32 // a leaf's faces: idx[start : start+n]
}

type triBVH struct {
	tris  [][9]float32
	idx   []int32
	nodes []bvhNode
}

const bvhLeaf = 4

func buildBVH(tris [][9]float32) *triBVH {
	b := &triBVH{tris: tris, idx: make([]int32, len(tris))}
	for i := range b.idx {
		b.idx[i] = int32(i)
	}
	if len(tris) > 0 {
		b.build(0, len(tris))
	}
	return b
}

func (b *triBVH) centroid(i int32, a int) float32 {
	t := &b.tris[i]
	return (t[a] + t[3+a] + t[6+a]) / 3
}

func (b *triBVH) build(start, end int) int32 {
	id := int32(len(b.nodes))
	nd := bvhNode{left: -1, right: -1, start: int32(start), n: int32(end - start)}
	first := true
	for _, i := range b.idx[start:end] {
		t := &b.tris[i]
		for v := 0; v < 3; v++ {
			for a := 0; a < 3; a++ {
				x := t[v*3+a]
				if first || x < nd.lo[a] {
					nd.lo[a] = x
				}
				if first || x > nd.hi[a] {
					nd.hi[a] = x
				}
			}
			first = false
		}
	}
	b.nodes = append(b.nodes, nd)
	if end-start <= bvhLeaf {
		return id
	}
	axis := 0
	for a := 1; a < 3; a++ {
		if nd.hi[a]-nd.lo[a] > nd.hi[axis]-nd.lo[axis] {
			axis = a
		}
	}
	part := b.idx[start:end]
	sort.Slice(part, func(i, j int) bool { return b.centroid(part[i], axis) < b.centroid(part[j], axis) })
	mid := (start + end) / 2
	l := b.build(start, mid)
	r := b.build(mid, end)
	b.nodes[id].left, b.nodes[id].right, b.nodes[id].n = l, r, 0
	return id
}

func boxDist2(lo, hi [3]float32, p [3]float64) float64 {
	var d float64
	for a := 0; a < 3; a++ {
		if v := float64(lo[a]) - p[a]; v > 0 {
			d += v * v
		} else if v := p[a] - float64(hi[a]); v > 0 {
			d += v * v
		}
	}
	return d
}

// nearest finds the point of the mesh closest to p, which face it is on and the squared distance (-1 when empty).
func (b *triBVH) nearest(p [3]float64) (q [3]float64, tri int, d2 float64) {
	tri, d2 = -1, math.MaxFloat64
	if len(b.nodes) == 0 {
		return
	}
	stack := []int32{0}
	for len(stack) > 0 {
		id := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		nd := &b.nodes[id]
		if boxDist2(nd.lo, nd.hi, p) >= d2 {
			continue
		}
		if nd.left < 0 {
			for _, i := range b.idx[nd.start : nd.start+nd.n] {
				c := closestOnTriangle(p, &b.tris[i])
				dx, dy, dz := c[0]-p[0], c[1]-p[1], c[2]-p[2]
				if d := dx*dx + dy*dy + dz*dz; d < d2 {
					q, tri, d2 = c, int(i), d
				}
			}
			continue
		}
		l, r := &b.nodes[nd.left], &b.nodes[nd.right]
		dl, dr := boxDist2(l.lo, l.hi, p), boxDist2(r.lo, r.hi, p)
		if dl < dr { // look at the nearer child first: it is pushed last
			stack = append(stack, nd.right, nd.left)
		} else {
			stack = append(stack, nd.left, nd.right)
		}
	}
	return
}

// normal is the unit normal of face i (0,0,1 for a face with no area).
func (b *triBVH) normal(i int) [3]float64 {
	t := &b.tris[i]
	ux, uy, uz := float64(t[3]-t[0]), float64(t[4]-t[1]), float64(t[5]-t[2])
	vx, vy, vz := float64(t[6]-t[0]), float64(t[7]-t[1]), float64(t[8]-t[2])
	n := [3]float64{uy*vz - uz*vy, uz*vx - ux*vz, ux*vy - uy*vx}
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	if l < 1e-12 {
		return [3]float64{0, 0, 1}
	}
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}
}

func dotV(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func subV(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

// closestOnTriangle is the point of the triangle nearest to p (the standard region test, vertex by vertex, edge by
// edge, then the inside).
func closestOnTriangle(p [3]float64, t *[9]float32) [3]float64 {
	a := [3]float64{float64(t[0]), float64(t[1]), float64(t[2])}
	b := [3]float64{float64(t[3]), float64(t[4]), float64(t[5])}
	c := [3]float64{float64(t[6]), float64(t[7]), float64(t[8])}
	ab, ac, ap := subV(b, a), subV(c, a), subV(p, a)
	d1, d2 := dotV(ab, ap), dotV(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := subV(p, b)
	d3, d4 := dotV(ab, bp), dotV(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}
	}
	cp := subV(p, c)
	d5, d6 := dotV(ab, cp), dotV(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return [3]float64{b[0] + w*(c[0]-b[0]), b[1] + w*(c[1]-b[1]), b[2] + w*(c[2]-b[2])}
	}
	den := 1 / (va + vb + vc)
	v, w := vb*den, vc*den
	return [3]float64{a[0] + ab[0]*v + ac[0]*w, a[1] + ab[1]*v + ac[1]*w, a[2] + ab[2]*v + ac[2]*w}
}
