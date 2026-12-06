package app

import (
	"math"
	"sort"

	"forge/core"
)

// Best view: before the picture of a model is shown on Home, the app looks at the model from a ring of angles and picks the
// one that shows it best. A good view fills the picture with the model, shows as much of its surface as possible, shows
// faces that are turned towards the viewer rather than edge-on, and has some light and shade on it so the shape reads.
// The usual three-quarter view of the Orbit camera is the starting point: a model that looks good from there keeps it, and
// an angle that is steeper, lower or more remote has to be clearly better to win.

const (
	bvGrid    = 56   // the side of the little picture each angle is drawn into, in pixels
	bvMaxTris = 3500 // a bigger model is judged by an even sample of its faces
)

// bvTri is a face prepared for judging: its corners, its unit normal and its area.
type bvTri struct {
	p    [3][3]float32
	n    [3]float32
	area float32
}

// BestViewAngles is the angle (yaw and pitch of the Orbit camera) from which the model shows best. A model with no faces
// gets the usual three-quarter angle. The preview tests use it.
func BestViewAngles(m *core.Model) (yaw, pitch float32) {
	yaw, pitch, _ = bestView(m)
	return
}

// bestView judges the angles and returns the best one, and whether the model had faces to judge by.
func bestView(m *core.Model) (yaw, pitch float32, judged bool) {
	tris, center, radius := bvCollect(m)
	if len(tris) == 0 || radius <= 0 {
		return camDefaultYaw, camDefaultPitch, false
	}
	var total float64
	for _, t := range tris {
		total += float64(t.area)
	}
	if total <= 0 {
		return camDefaultYaw, camDefaultPitch, false
	}
	best, bestScore := [2]float32{camDefaultYaw, camDefaultPitch}, math.Inf(-1)
	try := func(yw, pt float32) {
		if s := bvScore(tris, center, radius, total, yw, pt); s > bestScore+1e-9 {
			best, bestScore = [2]float32{yw, pt}, s
		}
	}
	try(camDefaultYaw, camDefaultPitch) // first, so that a tie goes to the usual angle
	const yawSteps = 24
	for _, pt := range []float32{0.14, 0.36, 0.6, 0.84, 1.08} {
		for i := 0; i < yawSteps; i++ {
			try(wrapAngle(camDefaultYaw+2*math.Pi*float32(i)/yawSteps), pt)
		}
	}
	// a closer look round the winner
	y0, p0 := best[0], best[1]
	for _, dp := range []float32{-0.1, 0, 0.1} {
		for _, dy := range []float32{-0.13, -0.065, 0, 0.065, 0.13} {
			pt := minf(maxf(p0+dp, 0.05), 1.2)
			try(wrapAngle(y0+dy), pt)
		}
	}
	return best[0], best[1], true
}

// bvCollect gathers the faces (all of them, or an even sample of a big model) and the model's middle and radius.
func bvCollect(m *core.Model) (tris []bvTri, center [3]float32, radius float32) {
	m.Lock()
	defer m.Unlock()
	ids := make([]int, 0, len(m.Triangles))
	for id := range m.Triangles {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	step := 1
	if len(ids) > bvMaxTris {
		step = (len(ids) + bvMaxTris - 1) / bvMaxTris
	}
	var lo, hi [3]float32
	first := true
	for i := 0; i < len(ids); i += step {
		tr := m.Triangles[ids[i]]
		a, b, c := m.Nodes[tr.IDs[0]], m.Nodes[tr.IDs[1]], m.Nodes[tr.IDs[2]]
		if a == nil || b == nil || c == nil {
			continue
		}
		t := bvTri{p: [3][3]float32{{a.X, a.Y, a.Z}, {b.X, b.Y, b.Z}, {c.X, c.Y, c.Z}}}
		ok := true
		for _, p := range t.p {
			for k, f := range p {
				if !finite(f) || f > 1e7 || f < -1e7 {
					ok = false
				}
				if first || f < lo[k] {
					lo[k] = f
				}
				if first || f > hi[k] {
					hi[k] = f
				}
			}
			first = false
		}
		if !ok {
			return nil, center, 0
		}
		e1 := [3]float32{t.p[1][0] - t.p[0][0], t.p[1][1] - t.p[0][1], t.p[1][2] - t.p[0][2]}
		e2 := [3]float32{t.p[2][0] - t.p[0][0], t.p[2][1] - t.p[0][1], t.p[2][2] - t.p[0][2]}
		n := [3]float32{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
		ln := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])))
		if ln < 1e-9 {
			continue // a face with no area
		}
		t.n = [3]float32{n[0] / ln, n[1] / ln, n[2] / ln}
		t.area = ln / 2
		tris = append(tris, t)
	}
	if first {
		return nil, center, 0
	}
	for k := range center {
		center[k] = (lo[k] + hi[k]) / 2
	}
	var r2 float64
	for _, t := range tris {
		for _, p := range t.p {
			dx, dy, dz := float64(p[0]-center[0]), float64(p[1]-center[1]), float64(p[2]-center[2])
			r2 = math.Max(r2, dx*dx+dy*dy+dz*dz)
		}
	}
	return tris, center, float32(math.Sqrt(r2))
}

// bvScore draws the faces small from the angle and rates what shows. The parts of the rating:
//
//	size     how much of the picture's room the model takes (its outline against its own bounding sphere)
//	surface  how much of the model's surface can be seen at all
//	facing   how squarely the faces that show are turned to the viewer (edge-on faces tell nothing)
//	relief   how different the light on the faces is, so the shape reads as solid and not as a flat patch
//	usual    how close the angle is to the three-quarter view of the Orbit camera
func bvScore(tris []bvTri, center [3]float32, radius float32, total float64, yaw, pitch float32) float64 {
	cam := orbitCam{yaw: yaw, pitch: pitch}
	r, u, t := cam.basis()
	light := [3]float32{}
	var ln float32
	for i := 0; i < 3; i++ {
		light[i] = -0.35*r[i] + 0.55*u[i] + 0.75*t[i]
		ln += light[i] * light[i]
	}
	ln = float32(math.Sqrt(float64(ln)))
	for i := range light {
		light[i] /= ln
	}
	dot := func(a, b [3]float32) float32 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

	// the picture covers the bounding sphere, so every angle is drawn at the same scale
	const g = bvGrid
	s := float32(g) / (2 * radius * 1.04)
	var zbuf [g * g]float32
	var shade [g * g]float32
	var owner [g * g]int32
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(-1))
		owner[i] = -1
	}
	for ti := range tris {
		tr := &tris[ti]
		var sx, sy, sz [3]float32
		for k := 0; k < 3; k++ {
			q := [3]float32{tr.p[k][0] - center[0], tr.p[k][1] - center[1], tr.p[k][2] - center[2]}
			sx[k] = float32(g)/2 + dot(q, r)*s
			sy[k] = float32(g)/2 - dot(q, u)*s
			sz[k] = dot(q, t)
		}
		facing := dot(tr.n, t)
		sh := dot(tr.n, light)
		if facing < 0 {
			sh = -sh
		}
		if sh < 0 {
			sh = 0
		}
		x0, x1 := int(math.Floor(float64(min3(sx[0], sx[1], sx[2])))), int(math.Ceil(float64(max3(sx[0], sx[1], sx[2]))))
		y0, y1 := int(math.Floor(float64(min3(sy[0], sy[1], sy[2])))), int(math.Ceil(float64(max3(sy[0], sy[1], sy[2]))))
		if x0 < 0 {
			x0 = 0
		}
		if y0 < 0 {
			y0 = 0
		}
		if x1 > g-1 {
			x1 = g - 1
		}
		if y1 > g-1 {
			y1 = g - 1
		}
		det := (sx[1]-sx[0])*(sy[2]-sy[0]) - (sx[2]-sx[0])*(sy[1]-sy[0])
		if det > -1e-9 && det < 1e-9 {
			continue
		}
		for py := y0; py <= y1; py++ {
			for px := x0; px <= x1; px++ {
				fx, fy := float32(px)+0.5, float32(py)+0.5
				w1 := ((fx-sx[0])*(sy[2]-sy[0]) - (sx[2]-sx[0])*(fy-sy[0])) / det
				w2 := ((sx[1]-sx[0])*(fy-sy[0]) - (fx-sx[0])*(sy[1]-sy[0])) / det
				w0 := 1 - w1 - w2
				if w0 < -0.001 || w1 < -0.001 || w2 < -0.001 {
					continue
				}
				z := w0*sz[0] + w1*sz[1] + w2*sz[2]
				i := py*g + px
				if z > zbuf[i] {
					zbuf[i], shade[i], owner[i] = z, sh, int32(ti)
				}
			}
		}
	}

	var covered int
	var sum, sum2 float64
	seen := make([]bool, len(tris))
	for i := range owner {
		if owner[i] < 0 {
			continue
		}
		covered++
		sum += float64(shade[i])
		sum2 += float64(shade[i]) * float64(shade[i])
		seen[owner[i]] = true
	}
	if covered == 0 {
		return math.Inf(-1)
	}
	n := float64(covered)
	mean := sum / n
	std := math.Sqrt(math.Max(sum2/n-mean*mean, 0))

	var seenArea, facingArea float64
	for i := range tris {
		if seen[i] {
			seenArea += float64(tris[i].area)
			facingArea += float64(tris[i].area) * math.Abs(float64(dot(tris[i].n, t)))
		}
	}
	size := math.Min(n/(math.Pi*(g/2.08)*(g/2.08)), 1) // against the disc of the bounding sphere
	surface := seenArea / total
	squareness := 0.0
	if seenArea > 0 {
		squareness = facingArea / seenArea
	}
	relief := math.Min(std/0.2, 1)
	usual := math.Max(float64(dot(t, [3]float32{
		float32(math.Sin(camDefaultYaw) * math.Cos(camDefaultPitch)),
		float32(-math.Cos(camDefaultYaw) * math.Cos(camDefaultPitch)),
		float32(math.Sin(camDefaultPitch)),
	})), 0)
	steep := math.Max(float64(pitch)-0.95, 0) // looking nearly straight down shows the roof of everything
	low := math.Max(0.25-float64(pitch), 0)   // and level with the floor shows nothing of the top

	return 1.1*size + 0.9*surface + 0.9*squareness + 0.45*relief + 0.35*usual - 0.8*steep - 1.2*low
}
