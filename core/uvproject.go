package core

import (
	"math"
	"sort"
)

// Texture coordinates made from the shape: projections (planar, box, cylinder, sphere), automatic unwrapping
// into islands, and moving, scaling, rotating and flipping coordinates. Every public method is one undo step
// (except NudgeUV, which is meant for the many small steps of a mouse drag after one Checkpoint).

// UVRef names one corner of one face.
type UVRef struct{ Tri, Corner int }

type ProjMode int

const (
	ProjPlanar   ProjMode = iota // straight through the mesh, as seen in the Top, Front or Side view
	ProjBox                      // every face is projected from the side it mostly faces
	ProjCylinder                 // wrapped around an axis
	ProjSphere                   // wrapped around a center point
)

// ProjOpts says how to project. Axis is the axis you look along for Planar and Box (2 is the Top view, 1 the
// Front view, 0 the Side view) and the axis through the poles for Cylinder and Sphere.
type ProjOpts struct {
	Mode       ProjMode
	Axis       int
	Stretch    bool // Planar and Box: fill the whole picture instead of keeping the proportions of the shape
	TexW, TexH int  // size of the picture in pixels, so that it is not stretched (0 means square)
	Mat        int  // the material the faces are given as well (0 leaves their material alone)
}

func texAspect(w, h int) (float32, float32) {
	if w < 1 || h < 1 {
		return 1, 1
	}
	return float32(w), float32(h)
}

// axisPlane gives the model axes that become U and V when looking along an axis (the same as the editor views).
func axisPlane(axis int) (h, v int) {
	switch axis {
	case 0:
		return 1, 2
	case 1:
		return 0, 2
	}
	return 0, 1
}

func coord(n *DataNode, axis int) float32 {
	switch axis {
	case 0:
		return n.X
	case 1:
		return n.Y
	}
	return n.Z
}

// matOK is the material number when it exists, otherwise 0.
func (m *Model) matOK(mat int) int {
	if mat < 1 || mat > len(m.Mats) || m.Mats[mat-1] == nil {
		return 0
	}
	return mat
}

// workTris lists the faces that exist and whose three corners exist, in ascending order.
func (m *Model) workTrisLocked(ids []int) []*Triangle {
	seen := map[int]bool{}
	var keys []int
	for _, k := range ids {
		t := m.Triangles[k]
		if t == nil || seen[k] {
			continue
		}
		if m.Nodes[t.IDs[0]] == nil || m.Nodes[t.IDs[1]] == nil || m.Nodes[t.IDs[2]] == nil {
			continue
		}
		seen[k] = true
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]*Triangle, len(keys))
	for i, k := range keys {
		out[i] = m.Triangles[k]
	}
	return out
}

type bounds3 struct{ lo, hi [3]float32 }

func (m *Model) boundsOf(ts []*Triangle) bounds3 {
	b := bounds3{lo: [3]float32{3e38, 3e38, 3e38}, hi: [3]float32{-3e38, -3e38, -3e38}}
	for _, t := range ts {
		for _, id := range t.IDs {
			n := m.Nodes[id]
			for a := 0; a < 3; a++ {
				c := coord(n, a)
				b.lo[a] = float32(math.Min(float64(b.lo[a]), float64(c)))
				b.hi[a] = float32(math.Max(float64(b.hi[a]), float64(c)))
			}
		}
	}
	return b
}

func span(lo, hi float32) float32 {
	if hi-lo < 1e-6 {
		return 1
	}
	return hi - lo
}

// faceNormal is the unit normal of a face (0,0,1 for a face with no area).
func (m *Model) faceNormal(t *Triangle) [3]float64 {
	a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
	ux, uy, uz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	vx, vy, vz := float64(c.X-a.X), float64(c.Y-a.Y), float64(c.Z-a.Z)
	nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
	l := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if l < 1e-12 {
		return [3]float64{0, 0, 1}
	}
	return [3]float64{nx / l, ny / l, nz / l}
}

// ProjectUV gives the faces texture coordinates from their shape. It returns how many faces were changed.
func (m *Model) ProjectUV(ids []int, o ProjOpts) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	ts := m.workTrisLocked(ids)
	if len(ts) == 0 {
		return 0
	}
	if o.Axis < 0 || o.Axis > 2 {
		o.Axis = 2
	}
	m.pushLocked()
	b := m.boundsOf(ts)
	tw, th := texAspect(o.TexW, o.TexH)

	// planar: coordinates along the two axes of a plane, fitted to the unit square
	planar := func(n *DataNode, axis int, flip bool) (float32, float32) {
		hh, vv := axisPlane(axis)
		w, h := span(b.lo[hh], b.hi[hh]), span(b.lo[vv], b.hi[vv])
		u, v := (coord(n, hh)-b.lo[hh])/w, (coord(n, vv)-b.lo[vv])/h
		if !o.Stretch {
			// the same number of pixels per unit of length in both directions
			su, sv := w/tw, h/th
			k := su
			if sv > k {
				k = sv
			}
			u = (coord(n, hh)-b.lo[hh])/tw/k + (1-su/k)/2
			v = (coord(n, vv)-b.lo[vv])/th/k + (1-sv/k)/2
		}
		if flip {
			u = 1 - u
		}
		return u, v
	}

	for _, t := range ts {
		var uv [3][2]float32
		switch o.Mode {
		case ProjPlanar:
			for i := 0; i < 3; i++ {
				uv[i][0], uv[i][1] = planar(m.Nodes[t.IDs[i]], o.Axis, false)
			}
		case ProjBox:
			nrm := m.faceNormal(t)
			ax := 0
			for a := 1; a < 3; a++ {
				if math.Abs(nrm[a]) > math.Abs(nrm[ax])+1e-9 {
					ax = a
				}
			}
			// seen from outside, the picture reads the right way round
			flip := nrm[ax] < 0
			if ax == 1 {
				flip = !flip // looking along Y the right-hand side is the other way round
			}
			for i := 0; i < 3; i++ {
				uv[i][0], uv[i][1] = planar(m.Nodes[t.IDs[i]], ax, flip)
			}
		default:
			m.wrapUV(t, &uv, o, b)
		}
		t.UV, t.HasUV = cleanUV(uv), true
		if mat := m.matOK(o.Mat); mat > 0 {
			t.Mat = mat
		}
	}
	m.rev++
	return len(ts)
}

// wrapUV is the cylinder and sphere projection of one face.
func (m *Model) wrapUV(t *Triangle, uv *[3][2]float32, o ProjOpts, b bounds3) {
	ax := o.Axis
	pa, qa := (ax+1)%3, (ax+2)%3 // the plane the angle is measured in, counter-clockwise looking along the axis
	cp, cq, ca := (b.lo[pa]+b.hi[pa])/2, (b.lo[qa]+b.hi[qa])/2, (b.lo[ax]+b.hi[ax])/2
	if o.Mode == ProjCylinder {
		// the flat ends of a cylinder cannot be wrapped around its axis: they are projected straight on
		if nrm := m.faceNormal(t); math.Abs(nrm[ax]) > 0.85 {
			for i := 0; i < 3; i++ {
				n := m.Nodes[t.IDs[i]]
				uv[i][0] = (coord(n, pa) - b.lo[pa]) / span(b.lo[pa], b.hi[pa])
				uv[i][1] = (coord(n, qa) - b.lo[qa]) / span(b.lo[qa], b.hi[qa])
			}
			return
		}
	}
	var u [3]float64
	var ok [3]bool
	ref := -1
	for i := 0; i < 3; i++ {
		n := m.Nodes[t.IDs[i]]
		dp, dq := float64(coord(n, pa)-cp), float64(coord(n, qa)-cq)
		rad := math.Hypot(dp, dq)
		if rad > 1e-6 {
			u[i] = math.Atan2(dq, dp)/(2*math.Pi) + 0.5
			ok[i] = true
			if ref < 0 {
				ref = i
			}
		}
		switch o.Mode {
		case ProjCylinder:
			uv[i][1] = (coord(n, ax) - b.lo[ax]) / span(b.lo[ax], b.hi[ax])
		default:
			dh := float64(coord(n, ax) - ca)
			uv[i][1] = float32(math.Atan2(dh, rad)/math.Pi + 0.5)
		}
	}
	if ref < 0 {
		u = [3]float64{0.5, 0.5, 0.5}
	} else {
		// a face that crosses the seam must not run backwards across the whole picture
		for i := 0; i < 3; i++ {
			if !ok[i] {
				continue
			}
			for u[i]-u[ref] > 0.5 {
				u[i]--
			}
			for u[i]-u[ref] < -0.5 {
				u[i]++
			}
		}
		// a corner on the axis itself (a pole) takes the middle of the others
		sum, cnt := 0.0, 0
		for i := 0; i < 3; i++ {
			if ok[i] {
				sum += u[i]
				cnt++
			}
		}
		for i := 0; i < 3; i++ {
			if !ok[i] {
				u[i] = sum / float64(cnt)
			}
		}
		lo := math.Min(u[0], math.Min(u[1], u[2]))
		shift := math.Floor(lo)
		for i := range u {
			u[i] -= shift
		}
	}
	for i := 0; i < 3; i++ {
		uv[i][0] = float32(u[i])
	}
}

// ---------------------------------------------------------------- automatic unwrapping

// UnwrapOpts: Angle is how far (in degrees) a face may turn away from the average of its island; Margin is the gap
// between islands as a part of the picture.
type UnwrapOpts struct {
	Angle      float32
	Margin     float32
	TexW, TexH int
	Mat        int // the material the faces are given as well (0 leaves their material alone)
}

type uvChart struct {
	faces []int // indexes into the face list
	pts   map[[2]int][2]float64
	w, h  float64
	x, y  float64 // where the chart was packed
}

// AutoUnwrap cuts the faces into islands of similar direction, flattens every island and packs them side by
// side into the picture without overlapping. It returns the number of islands (0 when nothing was done).
func (m *Model) AutoUnwrap(ids []int, o UnwrapOpts) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	ts := m.workTrisLocked(ids)
	if len(ts) == 0 {
		return 0
	}
	if o.Angle < 5 {
		o.Angle = 5
	}
	if o.Angle > 90 {
		o.Angle = 90
	}
	if o.Margin < 0 {
		o.Margin = 0
	}
	if o.Margin > 0.1 {
		o.Margin = 0.1
	}
	m.pushLocked()

	nrm := make([][3]float64, len(ts))
	for i, t := range ts {
		nrm[i] = m.faceNormal(t)
	}
	// faces that share an edge are neighbors
	type edgeKey struct{ a, b int }
	ek := func(a, b int) edgeKey {
		if a > b {
			a, b = b, a
		}
		return edgeKey{a, b}
	}
	byEdge := map[edgeKey][]int{}
	for i, t := range ts {
		for c := 0; c < 3; c++ {
			k := ek(t.IDs[c], t.IDs[(c+1)%3])
			byEdge[k] = append(byEdge[k], i)
		}
	}
	nbrs := func(i int) []int {
		var out []int
		t := ts[i]
		for c := 0; c < 3; c++ {
			for _, j := range byEdge[ek(t.IDs[c], t.IDs[(c+1)%3])] {
				if j != i {
					out = append(out, j)
				}
			}
		}
		return out
	}

	cosLimit := math.Cos(float64(o.Angle) * math.Pi / 180)
	visited := make([]bool, len(ts))
	var charts []*uvChart
	chartNormal := [][3]float64{}
	unit := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		if l < 1e-9 {
			return [3]float64{0, 0, 1}
		}
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	// grow collects the faces that join start, one neighbor at a time, while each one is within the angle of the
	// island's average direction so far (and, for the second pass, is one of the faces still waiting for an island)
	grow := func(start int, wanted func(int) bool) {
		ch := &uvChart{}
		sum := nrm[start]
		visited[start] = true
		queue := []int{start}
		for len(queue) > 0 {
			i := queue[0]
			queue = queue[1:]
			ch.faces = append(ch.faces, i)
			for _, j := range nbrs(i) {
				if visited[j] || !wanted(j) {
					continue
				}
				l := math.Sqrt(sum[0]*sum[0] + sum[1]*sum[1] + sum[2]*sum[2])
				if l < 1e-9 {
					l = 1
				}
				d := (sum[0]*nrm[j][0] + sum[1]*nrm[j][1] + sum[2]*nrm[j][2]) / l
				if d >= cosLimit {
					visited[j] = true
					sum[0] += nrm[j][0]
					sum[1] += nrm[j][1]
					sum[2] += nrm[j][2]
					queue = append(queue, j)
				}
			}
		}
		charts = append(charts, ch)
		chartNormal = append(chartNormal, unit(sum))
	}
	everyone := func(int) bool { return true }
	for start := range ts {
		if !visited[start] {
			grow(start, everyone)
		}
	}
	// the average direction drifts while an island grows, so a face added early can end up edge-on or even turned
	// away from the final direction, and flattening would fold it over its neighbors. Such faces are taken out and
	// grouped into islands of their own (every pass starts from a face that faces its own island, so it ends).
	for pass := 0; pass < 8; pass++ {
		var pool []int
		inPool := map[int]bool{}
		for ci, ch := range charts {
			keep := ch.faces[:0:0]
			for _, fi := range ch.faces {
				d := dot3(nrm[fi], chartNormal[ci])
				if d < 0.05 && len(ch.faces) > 1 {
					pool = append(pool, fi)
					inPool[fi] = true
				} else {
					keep = append(keep, fi)
				}
			}
			ch.faces = keep
		}
		if len(pool) == 0 {
			break
		}
		for _, fi := range pool {
			visited[fi] = false
		}
		for _, fi := range pool {
			if !visited[fi] {
				grow(fi, func(j int) bool { return inPool[j] })
			}
		}
	}

	for ci := len(charts) - 1; ci >= 0; ci-- { // an island every face left has nothing to flatten
		if len(charts[ci].faces) == 0 {
			charts = append(charts[:ci], charts[ci+1:]...)
			chartNormal = append(chartNormal[:ci], chartNormal[ci+1:]...)
		}
	}

	// flatten each island onto the plane it mostly faces
	for ci, ch := range charts {
		n := chartNormal[ci]
		up := [3]float64{0, 0, 1}
		if math.Abs(n[2]) > 0.99 {
			up = [3]float64{0, 1, 0}
		}
		e1 := cross3(up, n)
		e1 = norm3(e1)
		e2 := cross3(n, e1)
		ch.pts = map[[2]int][2]float64{}
		var all [][2]float64
		for _, fi := range ch.faces {
			t := ts[fi]
			for c := 0; c < 3; c++ {
				nd := m.Nodes[t.IDs[c]]
				p := [3]float64{float64(nd.X), float64(nd.Y), float64(nd.Z)}
				pt := [2]float64{dot3(p, e1), dot3(p, e2)}
				ch.pts[[2]int{fi, c}] = pt
				all = append(all, pt)
			}
		}
		// turn the island to the angle that wraps it in the smallest box, but only for a clear gain
		area := func(a float64) (float64, float64, float64, float64, float64) {
			s, c := math.Sin(a), math.Cos(a)
			lox, loy, hix, hiy := 1e300, 1e300, -1e300, -1e300
			for _, p := range all {
				x, y := p[0]*c-p[1]*s, p[0]*s+p[1]*c
				lox, hix = math.Min(lox, x), math.Max(hix, x)
				loy, hiy = math.Min(loy, y), math.Max(hiy, y)
			}
			return (hix - lox) * (hiy - loy), lox, loy, hix, hiy
		}
		bestA, bestArea := 0.0, 0.0
		bestArea, _, _, _, _ = area(0)
		base := bestArea
		for d := 5; d < 90; d += 5 {
			a := float64(d) * math.Pi / 180
			if ar, _, _, _, _ := area(a); ar < bestArea {
				bestA, bestArea = a, ar
			}
		}
		if bestArea > base*0.98 {
			bestA = 0
		}
		_, lox, loy, hix, hiy := area(bestA)
		s, c := math.Sin(bestA), math.Cos(bestA)
		for k, p := range ch.pts {
			x, y := p[0]*c-p[1]*s-lox, p[0]*s+p[1]*c-loy
			ch.pts[k] = [2]float64{x, y}
		}
		ch.w, ch.h = hix-lox, hiy-loy
	}

	// the picture's shape, so that a pixel covers the same length in both directions
	tw, th := texAspect(o.TexW, o.TexH)
	long := math.Max(float64(tw), float64(th))
	rw, rh := float64(tw)/long, float64(th)/long

	margin := float64(o.Margin)
	var scale float64
	var okPack bool
	for tries := 0; tries < 10 && !okPack; tries++ {
		scale, okPack = packCharts(charts, rw, rh, margin)
		if !okPack {
			margin /= 2
		}
	}
	if !okPack {
		scale, _ = packCharts(charts, rw, rh, 0)
		margin = 0
	}
	for _, ch := range charts {
		for k, p := range ch.pts {
			x := ch.x + margin/2 + p[0]*scale
			y := ch.y + margin/2 + p[1]*scale
			t := ts[k[0]]
			t.UV[k[1]] = [2]float32{float32(x / rw), float32(y / rh)}
		}
	}
	mat := m.matOK(o.Mat)
	for _, t := range ts {
		t.UV, t.HasUV = cleanUV(t.UV), true
		if mat > 0 {
			t.Mat = mat
		}
	}
	m.rev++
	return len(charts)
}

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func dot3(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func norm3(a [3]float64) [3]float64 {
	l := math.Sqrt(dot3(a, a))
	if l < 1e-12 {
		return [3]float64{1, 0, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

// packCharts places the islands in rows inside a rw x rh area, as large as they will go. It sets each island's
// x and y and returns the scale that was used.
func packCharts(charts []*uvChart, rw, rh, margin float64) (float64, bool) {
	order := make([]int, len(charts))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return charts[order[a]].h > charts[order[b]].h })
	maxSide := 1e-9
	for _, c := range charts {
		maxSide = math.Max(maxSide, math.Max(c.w, c.h))
	}
	fits := func(s float64, place bool) bool {
		x, y, rowH := 0.0, 0.0, 0.0
		for _, i := range order {
			c := charts[i]
			w, h := c.w*s+margin, c.h*s+margin
			if w > rw+1e-9 || h > rh+1e-9 {
				return false
			}
			if x+w > rw+1e-9 {
				x, y, rowH = 0, y+rowH, 0
			}
			if y+h > rh+1e-9 {
				return false
			}
			if place {
				c.x, c.y = x, y
			}
			x += w
			rowH = math.Max(rowH, h)
		}
		return true
	}
	lo, hi := 0.0, math.Max(rw, rh)/maxSide
	if !fits(1e-9, false) {
		return 0, false
	}
	for it := 0; it < 50; it++ {
		mid := (lo + hi) / 2
		if fits(mid, false) {
			lo = mid
		} else {
			hi = mid
		}
	}
	if lo <= 0 {
		return 0, false
	}
	fits(lo, true)
	return lo, true
}

// ---------------------------------------------------------------- moving coordinates

func (m *Model) refsLocked(refs []UVRef) []UVRef {
	out := make([]UVRef, 0, len(refs))
	seen := map[UVRef]bool{}
	for _, r := range refs {
		t := m.Triangles[r.Tri]
		if t == nil || !t.HasUV || r.Corner < 0 || r.Corner > 2 || seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return out
}

// UVBounds is the box around some coordinates.
func (m *Model) UVBounds(refs []UVRef) (lo, hi [2]float32, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.uvBoundsLocked(m.refsLocked(refs))
}

func (m *Model) uvBoundsLocked(refs []UVRef) (lo, hi [2]float32, ok bool) {
	if len(refs) == 0 {
		return
	}
	lo, hi = [2]float32{3e38, 3e38}, [2]float32{-3e38, -3e38}
	for _, r := range refs {
		uv := m.Triangles[r.Tri].UV[r.Corner]
		for k := 0; k < 2; k++ {
			lo[k] = float32(math.Min(float64(lo[k]), float64(uv[k])))
			hi[k] = float32(math.Max(float64(hi[k]), float64(uv[k])))
		}
	}
	return lo, hi, true
}

// NudgeUV moves coordinates without making an undo step (call Checkpoint once before a drag).
func (m *Model) NudgeUV(refs []UVRef, du, dv float32) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	refs = m.refsLocked(refs)
	for _, r := range refs {
		t := m.Triangles[r.Tri]
		t.UV[r.Corner][0] += du
		t.UV[r.Corner][1] += dv
		t.UV = cleanUV(t.UV)
	}
	if len(refs) > 0 {
		m.rev++
	}
	return len(refs)
}

// MoveUV moves coordinates (one undo step).
func (m *Model) MoveUV(refs []UVRef, du, dv float32) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	refs = m.refsLocked(refs)
	if len(refs) == 0 {
		return 0
	}
	m.pushLocked()
	for _, r := range refs {
		t := m.Triangles[r.Tri]
		t.UV[r.Corner][0] += du
		t.UV[r.Corner][1] += dv
		t.UV = cleanUV(t.UV)
	}
	m.rev++
	return len(refs)
}

// mapUV changes every listed coordinate with f, as one undo step. f gets the coordinate and the center of the group.
func (m *Model) mapUV(refs []UVRef, f func(u, v, cu, cv float64) (float64, float64)) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	refs = m.refsLocked(refs)
	if len(refs) == 0 {
		return 0
	}
	lo, hi, _ := m.uvBoundsLocked(refs)
	cu, cv := float64(lo[0]+hi[0])/2, float64(lo[1]+hi[1])/2
	m.pushLocked()
	for _, r := range refs {
		t := m.Triangles[r.Tri]
		u, v := f(float64(t.UV[r.Corner][0]), float64(t.UV[r.Corner][1]), cu, cv)
		t.UV[r.Corner] = [2]float32{float32(u), float32(v)}
		t.UV = cleanUV(t.UV)
	}
	m.rev++
	return len(refs)
}

// ScaleUV scales coordinates about the middle of the group.
func (m *Model) ScaleUV(refs []UVRef, su, sv float32) int {
	if su == 0 || sv == 0 || su != su || sv != sv {
		return 0
	}
	return m.mapUV(refs, func(u, v, cu, cv float64) (float64, float64) {
		return cu + (u-cu)*float64(su), cv + (v-cv)*float64(sv)
	})
}

// RotateUV turns coordinates about the middle of the group; the picture size keeps the turn from shearing.
func (m *Model) RotateUV(refs []UVRef, deg float32, texW, texH int) int {
	if deg != deg {
		return 0
	}
	tw, th := texAspect(texW, texH)
	a := float64(deg) * math.Pi / 180
	s, c := math.Sin(a), math.Cos(a)
	return m.mapUV(refs, func(u, v, cu, cv float64) (float64, float64) {
		x, y := (u-cu)*float64(tw), (v-cv)*float64(th)
		x, y = x*c-y*s, x*s+y*c
		return cu + x/float64(tw), cv + y/float64(th)
	})
}

// FlipUV mirrors coordinates about the middle of the group: axis 0 turns left and right, axis 1 top and bottom.
func (m *Model) FlipUV(refs []UVRef, axis int) int {
	return m.mapUV(refs, func(u, v, cu, cv float64) (float64, float64) {
		if axis == 0 {
			return 2*cu - u, v
		}
		return u, 2*cv - v
	})
}

// FitUV scales and moves a group so that it fills the whole picture (keeping its proportions unless stretch).
func (m *Model) FitUV(refs []UVRef, stretch bool, texW, texH int) int {
	m.mu.Lock()
	refs = m.refsLocked(refs)
	lo, hi, ok := m.uvBoundsLocked(refs)
	m.mu.Unlock()
	if !ok {
		return 0
	}
	w, h := float64(span(lo[0], hi[0])), float64(span(lo[1], hi[1]))
	tw, th := texAspect(texW, texH)
	su, sv := 1/w, 1/h
	if !stretch {
		// pixels stay square: one unit across and one up cover the same number of pixels
		k := math.Min(1/(w*float64(tw)), 1/(h*float64(th)))
		su, sv = k*float64(tw), k*float64(th)
	}
	cu, cv := float64(lo[0]+hi[0])/2, float64(lo[1]+hi[1])/2
	return m.mapUV(refs, func(u, v, _, _ float64) (float64, float64) {
		return 0.5 + (u-cu)*su, 0.5 + (v-cv)*sv
	})
}

// uvPoint is a corner's place, to tell which corners are the same point of an island.
type uvPoint struct {
	node int
	u, v int32
}

func quant(f float32) int32 { return int32(math.Round(float64(f) * 1e4)) }

// LinkedUV extends a group of corners to every corner of the islands they belong to: faces that share a vertex
// at the same place in the picture belong to one island.
func (m *Model) LinkedUV(refs []UVRef) []UVRef {
	m.mu.Lock()
	defer m.mu.Unlock()
	refs = m.refsLocked(refs)
	at := map[uvPoint][]int{}
	var ids []int
	for k, t := range m.Triangles {
		if !t.HasUV {
			continue
		}
		ids = append(ids, k)
		for c := 0; c < 3; c++ {
			p := uvPoint{t.IDs[c], quant(t.UV[c][0]), quant(t.UV[c][1])}
			at[p] = append(at[p], k)
		}
	}
	sort.Ints(ids)
	done := map[int]bool{}
	var queue []int
	push := func(k int) {
		if !done[k] {
			done[k] = true
			queue = append(queue, k)
		}
	}
	for _, r := range refs {
		push(r.Tri)
	}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		t := m.Triangles[k]
		for c := 0; c < 3; c++ {
			for _, j := range at[uvPoint{t.IDs[c], quant(t.UV[c][0]), quant(t.UV[c][1])}] {
				push(j)
			}
		}
	}
	var out []UVRef
	for _, k := range ids {
		if done[k] {
			out = append(out, UVRef{k, 0}, UVRef{k, 1}, UVRef{k, 2})
		}
	}
	return out
}
