package core

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sort"
)

// Drape: letting soft parts fall, hang and settle on a body, then keeping the result as the shape or as an animation.
//
// The simulation is position based: every vertex of the garment is a point, every edge of a face is a stick that wants to
// keep its length, and across each pair of faces a second, weaker stick resists folding. Each small time step moves the
// points with gravity and wind, then pulls the sticks back to length a few times, then pushes any point that went into
// the body back out. Pinned points never move.
//
// A Drape is made under the model's lock from copies, then runs without touching the model, so it can work on its own
// thread while the window keeps drawing.

// DrapeBody says what the garment may not pass through.
type DrapeBody int

const (
	DrapeNone DrapeBody = iota // nothing: it simply falls
	DrapeRest                  // the rest of the model (every face that is not part of the garment)
	DrapeRef                   // the reference mesh loaded in Guides
)

// DrapeOpts are the settings of a drape. Lengths are in model units.
type DrapeOpts struct {
	Gravity  float32 // 1 is natural for the size of the garment, 0 switches it off
	Wind     float32 // how hard it blows; negative blows the other way
	WindAxis int     // 0 X, 1 Y, 2 Z
	Stiff    float32 // 0 (silk) to 1 (leather): how much the cloth resists folding
	Gap      float32 // how far it stays from the body
	Grip     float32 // 0 slides freely over the body, 1 sticks to it
	Body     DrapeBody
	Fps      int // pictures per second of an animation (24 when 0)
}

// Drape limits keep one run short enough to wait for.
const (
	MaxDrapePoints = 30000
	MaxDrapeFrames = 600
	drapeSub       = 6 // small steps per picture
	drapeIters     = 3 // stick passes per small step
)

var (
	errDrapeNoFaces = errors.New("the cloth needs faces: select the vertices of the garment, or make sure its faces are there")
	errDrapeTooBig  = errors.New("this cloth has too many vertices to drape at once: select a smaller part")
)

type dstick struct {
	a, b int32
	rest float64
}

// dbend keeps the fold along the edge a-b: c and d are the points on either side, phi the angle it had at the start.
type dbend struct {
	a, b, c, d int32
	phi        float64
}

// Drape is a simulation in progress.
type Drape struct {
	o       DrapeOpts
	ids     []int // the vertex numbers of the points
	pos     [][3]float64
	prev    [][3]float64
	w       []float64 // 1 for a point that moves, 0 for a pinned one
	tris    [][3]int32
	sticks  []dstick
	bends   []dbend
	nrm     [][3]float64
	body    *triBVH
	flip    bool    // the body's faces point inwards, so its normals are turned round
	size    float64 // the garment's diagonal
	edgeL   float64 // the average edge length
	t       float64 // seconds run so far
	kStr    float64
	kBend   float64
	iters   int
	home    [][3]float64 // where every point started: stiff cloth is drawn back toward it
	kHold   float64
	skip    []int32 // small steps left before a point needs another look at the body
	limit   float64 // the farthest a point may move in one small step
	frames  int
	maxMove float64 // the farthest any point moved in the last picture
}

// NewDrape prepares a drape of the faces whose three vertices are all in ids. Vertices in pins stay where they are.
func (m *Model) NewDrape(ids, pins []int, o DrapeOpts) (*Drape, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids = m.existingLocked(ids)
	in := make(map[int]bool, len(ids))
	for _, id := range ids {
		in[id] = true
	}
	var gt [][3]int
	used := map[int]bool{}
	for _, k := range m.allTrisLocked() {
		t := m.Triangles[k]
		if in[t.IDs[0]] && in[t.IDs[1]] && in[t.IDs[2]] && m.Nodes[t.IDs[0]] != nil && m.Nodes[t.IDs[1]] != nil && m.Nodes[t.IDs[2]] != nil {
			gt = append(gt, t.IDs)
			used[t.IDs[0]], used[t.IDs[1]], used[t.IDs[2]] = true, true, true
		}
	}
	if len(gt) == 0 {
		return nil, errDrapeNoFaces
	}
	if len(used) > MaxDrapePoints {
		return nil, errDrapeTooBig
	}
	d := &Drape{o: o}
	for id := range used {
		d.ids = append(d.ids, id)
	}
	sort.Ints(d.ids)
	at := make(map[int]int32, len(d.ids))
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i, id := range d.ids {
		at[id] = int32(i)
		n := m.Nodes[id]
		p := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
		d.pos = append(d.pos, p)
		for a := 0; a < 3; a++ {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	d.prev = append([][3]float64(nil), d.pos...)
	d.home = append([][3]float64(nil), d.pos...)
	d.skip = make([]int32, len(d.pos))
	d.nrm = make([][3]float64, len(d.pos))
	d.w = make([]float64, len(d.pos))
	for i := range d.w {
		d.w[i] = 1
	}
	for _, id := range pins {
		if i, ok := at[id]; ok {
			d.w[i] = 0
		}
	}
	d.size = math.Sqrt(sq(hi[0]-lo[0]) + sq(hi[1]-lo[1]) + sq(hi[2]-lo[2]))
	if d.size < 1e-6 {
		d.size = 1
	}

	// sticks along every edge, and across every pair of faces that share one
	type ekey struct{ a, b int32 }
	opp := map[ekey][]int32{}
	for _, t := range gt {
		ti := [3]int32{at[t[0]], at[t[1]], at[t[2]]}
		d.tris = append(d.tris, ti)
		for k := 0; k < 3; k++ {
			a, b, c := ti[k], ti[(k+1)%3], ti[(k+2)%3]
			if a > b {
				a, b = b, a
			}
			opp[ekey{a, b}] = append(opp[ekey{a, b}], c)
		}
	}
	keys := make([]ekey, 0, len(opp))
	for k := range opp {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].a != keys[j].a {
			return keys[i].a < keys[j].a
		}
		return keys[i].b < keys[j].b
	})
	var total float64
	for _, k := range keys {
		l := distV(d.pos[k.a], d.pos[k.b])
		if l < 1e-9 {
			continue
		}
		d.sticks = append(d.sticks, dstick{k.a, k.b, l})
		total += l
		if os := opp[k]; len(os) == 2 && os[0] != os[1] {
			if phi, ok := d.foldAngle(k.a, k.b, os[0], os[1]); ok {
				d.bends = append(d.bends, dbend{k.a, k.b, os[0], os[1], phi})
			}
		}
	}
	if len(d.sticks) > 0 {
		d.edgeL = total / float64(len(d.sticks))
	} else {
		d.edgeL = d.size / 10
	}

	// the body
	var soup [][9]float32
	switch o.Body {
	case DrapeRest:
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
			return nil, errWrapNoBody
		}
	case DrapeRef:
		r := m.gd.ref
		if r == nil || len(r.Tris) == 0 {
			return nil, errWrapNoRef
		}
		soup = r.Tris
	}
	if len(soup) > 0 {
		d.body = buildBVH(soup)
		var vol float64
		for i := range soup {
			t := &soup[i]
			a := [3]float64{float64(t[0]), float64(t[1]), float64(t[2])}
			b := [3]float64{float64(t[3]), float64(t[4]), float64(t[5])}
			c := [3]float64{float64(t[6]), float64(t[7]), float64(t[8])}
			vol += dotV(a, cross3(b, c))
		}
		d.flip = vol < 0 // a closed body whose faces point inwards has a negative volume
	}

	if o.Fps < 1 {
		d.o.Fps = 24
	}
	d.o.Stiff = unit32(o.Stiff)
	d.o.Grip = unit32(o.Grip)
	if d.o.Gap < 0 {
		d.o.Gap = 0
	}
	d.limit = 0.5 * math.Max(float64(d.o.Gap), d.edgeL)
	d.iters = drapeIters + int(d.o.Stiff*5)
	st := float64(d.o.Stiff)
	d.kHold = 0.02 * st * st * st // 0 for silk, so strong at 1 that the cloth keeps its modeled shape
	d.kStr = perIteration(0.98, d.iters)
	d.kBend = perIteration(float64(d.o.Stiff), d.iters)
	return d, nil
}

func sq(f float64) float64 { return f * f }
func unit32(f float32) float32 {
	if f < 0 || f != f {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}
func distV(a, b [3]float64) float64 { return math.Sqrt(sq(a[0]-b[0]) + sq(a[1]-b[1]) + sq(a[2]-b[2])) }

// perIteration turns the share of a stick's error to fix in one small step into the share to fix in each pass.
func perIteration(k float64, iters int) float64 {
	if k <= 0 {
		return 0
	}
	if k >= 1 {
		return 1
	}
	return 1 - math.Pow(1-k, 1/float64(iters))
}

// Count is how many points the cloth has.
func (d *Drape) Count() int { return len(d.ids) }

// Frames is how many pictures have been run.
func (d *Drape) Frames() int { return d.frames }

// IDs are the vertex numbers of the points, ascending.
func (d *Drape) IDs() []int { return d.ids }

// Positions are where the points are now, in the order of IDs.
func (d *Drape) Positions() [][3]float32 {
	out := make([][3]float32, len(d.pos))
	for i, p := range d.pos {
		out[i] = [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}
	}
	return out
}

// normals finds the vertex normals of the cloth as it is now (for the wind).
func (d *Drape) normals() {
	for i := range d.nrm {
		d.nrm[i] = [3]float64{}
	}
	for _, t := range d.tris {
		a, b, c := d.pos[t[0]], d.pos[t[1]], d.pos[t[2]]
		n := cross3(subV(b, a), subV(c, a))
		for _, k := range t {
			for x := 0; x < 3; x++ {
				d.nrm[k][x] += n[x]
			}
		}
	}
	for i, n := range d.nrm {
		if l := math.Sqrt(dotV(n, n)); l > 1e-12 {
			d.nrm[i] = [3]float64{n[0] / l, n[1] / l, n[2] / l}
		}
	}
}

// Frame runs one picture's worth of time (a 24th of a second at the usual rate).
func (d *Drape) Frame() {
	dt := 1 / (float64(d.o.Fps) * drapeSub)
	var wind [3]float64
	if d.o.Wind != 0 && d.o.WindAxis >= 0 && d.o.WindAxis < 3 {
		wind[d.o.WindAxis] = 1
		d.normals()
	}
	start := append([][3]float64(nil), d.pos...)
	for s := 0; s < drapeSub; s++ {
		d.substep(dt, wind)
		d.t += dt
	}
	d.maxMove = 0
	for i := range d.pos {
		if m := distV(d.pos[i], start[i]); m > d.maxMove {
			d.maxMove = m
		}
	}
	d.frames++
}

func (d *Drape) substep(dt float64, wind [3]float64) {
	g := -4 * d.size * float64(d.o.Gravity) // Z is up
	ws := float64(d.o.Wind) * d.size * 3
	limit := d.limit
	const damp = 0.99
	for i := range d.pos {
		if d.w[i] == 0 {
			continue
		}
		p, q := d.pos[i], d.prev[i]
		var acc [3]float64
		acc[2] = g
		if ws != 0 {
			n := d.nrm[i]
			f := dotV(n, wind)
			gust := 0.75 + 0.25*math.Sin(2*math.Pi*(0.8*d.t+0.35*p[0]/d.size+0.55*p[1]/d.size+0.2*p[2]/d.size))
			for a := 0; a < 3; a++ {
				acc[a] += ws * gust * f * n[a]
			}
		}
		var step [3]float64
		var l2 float64
		for a := 0; a < 3; a++ {
			step[a] = (p[a]-q[a])*damp + acc[a]*dt*dt
			l2 += step[a] * step[a]
		}
		if l := math.Sqrt(l2); l > limit && l > 0 { // never so fast it could jump through the body
			for a := 0; a < 3; a++ {
				step[a] *= limit / l
			}
		}
		d.prev[i] = p
		for a := 0; a < 3; a++ {
			d.pos[i][a] = p[a] + step[a]
		}
	}
	if d.kHold > 0 {
		for i := range d.pos {
			if d.w[i] != 0 {
				for a := 0; a < 3; a++ {
					d.pos[i][a] += (d.home[i][a] - d.pos[i][a]) * d.kHold
				}
			}
		}
	}
	for it := 0; it < d.iters; it++ {
		d.solve(d.sticks, d.kStr)
		if d.kBend > 0 {
			d.bend()
		}
	}
	d.collide()
}

// foldAngle is the angle between the two faces that meet along a-b, as the bend constraint measures it.
func (d *Drape) foldAngle(a, b, c, e int32) (float64, bool) {
	p2, p3, p4 := subV(d.pos[b], d.pos[a]), subV(d.pos[c], d.pos[a]), subV(d.pos[e], d.pos[a])
	c1, c2 := cross3(p2, p3), cross3(p2, p4)
	l1, l2 := math.Sqrt(dotV(c1, c1)), math.Sqrt(dotV(c2, c2))
	if l1 < 1e-12 || l2 < 1e-12 {
		return 0, false
	}
	dd := dotV(c1, c2) / (l1 * l2)
	return math.Acos(math.Max(-1, math.Min(1, dd))), true
}

// bend pulls every fold back toward the angle it had (the dihedral constraint of Muller and others, 2007).
func (d *Drape) bend() {
	for _, s := range d.bends {
		p1 := d.pos[s.a]
		p2, p3, p4 := subV(d.pos[s.b], p1), subV(d.pos[s.c], p1), subV(d.pos[s.d], p1)
		c1, c2 := cross3(p2, p3), cross3(p2, p4)
		l1, l2 := math.Sqrt(dotV(c1, c1)), math.Sqrt(dotV(c2, c2))
		if l1 < 1e-12 || l2 < 1e-12 {
			continue
		}
		n1 := [3]float64{c1[0] / l1, c1[1] / l1, c1[2] / l1}
		n2 := [3]float64{c2[0] / l2, c2[1] / l2, c2[2] / l2}
		dd := math.Max(-1, math.Min(1, dotV(n1, n2)))
		root := math.Sqrt(1 - dd*dd)
		if root < 1e-7 {
			continue
		}
		var q [4][3]float64
		a1, a2 := cross3(p2, n2), cross3(n1, p2)
		b1, b2 := cross3(p2, n1), cross3(n2, p2)
		g1, g2 := cross3(p3, n2), cross3(n1, p3)
		h1, h2 := cross3(p4, n1), cross3(n2, p4)
		for x := 0; x < 3; x++ {
			q[2][x] = (a1[x] + a2[x]*dd) / l1
			q[3][x] = (b1[x] + b2[x]*dd) / l2
			q[1][x] = -(g1[x]+g2[x]*dd)/l1 - (h1[x]+h2[x]*dd)/l2
			q[0][x] = -q[1][x] - q[2][x] - q[3][x]
		}
		idx := [4]int32{s.a, s.b, s.c, s.d}
		var sum float64
		for i := 0; i < 4; i++ {
			sum += d.w[idx[i]] * dotV(q[i], q[i])
		}
		if sum < 1e-14 {
			continue
		}
		c := d.kBend * root * (math.Acos(dd) - s.phi) / sum
		for i := 0; i < 4; i++ {
			w := d.w[idx[i]]
			if w == 0 {
				continue
			}
			for x := 0; x < 3; x++ {
				d.pos[idx[i]][x] -= c * w * q[i][x]
			}
		}
	}
}

func (d *Drape) solve(ss []dstick, k float64) {
	for _, s := range ss {
		a, b := d.pos[s.a], d.pos[s.b]
		dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
		l := math.Sqrt(dx*dx + dy*dy + dz*dz)
		wa, wb := d.w[s.a], d.w[s.b]
		if l < 1e-12 || wa+wb == 0 {
			continue
		}
		c := k * (l - s.rest) / (l * (wa + wb))
		d.pos[s.a][0] += dx * c * wa
		d.pos[s.a][1] += dy * c * wa
		d.pos[s.a][2] += dz * c * wa
		d.pos[s.b][0] -= dx * c * wb
		d.pos[s.b][1] -= dy * c * wb
		d.pos[s.b][2] -= dz * c * wb
	}
}

// collide pushes every point that is inside the body, or closer than the gap, back out along the body's surface, and
// slows its sliding by the grip.
func (d *Drape) collide() {
	if d.body == nil {
		return
	}
	gap := float64(d.o.Gap)
	for i := range d.pos {
		if d.w[i] == 0 {
			continue
		}
		if d.skip[i] > 0 {
			d.skip[i]--
			continue
		}
		p := d.pos[i]
		q, ti, d2 := d.body.nearest(p)
		if ti < 0 {
			continue
		}
		dist := math.Sqrt(d2)
		if dist > gap+d.edgeL*2 {
			// it cannot get to the body before this many small steps, even at full speed
			d.skip[i] = int32((dist - gap - d.edgeL) / (3 * d.limit))
			continue
		}
		nt := d.body.normal(ti)
		if d.flip {
			nt = [3]float64{-nt[0], -nt[1], -nt[2]}
		}
		side := dotV(subV(p, q), nt)
		if side >= gap {
			continue
		}
		// the way out: along the face's normal, or straight away from the nearest point when it is clearly outside
		out := nt
		if side > 0 && dist > 1e-9 {
			out = [3]float64{(p[0] - q[0]) / dist, (p[1] - q[1]) / dist, (p[2] - q[2]) / dist}
		}
		for a := 0; a < 3; a++ {
			d.pos[i][a] = q[a] + out[a]*gap
		}
		// friction: the sliding along the body is held back by as much as the push out was (Coulomb), so cloth on a
		// slope stays put when it grips and slides when it does not
		v := subV(d.pos[i], d.prev[i])
		vn := dotV(v, out)
		var vt [3]float64
		for a := 0; a < 3; a++ {
			vt[a] = v[a] - vn*out[a]
		}
		if sl := math.Sqrt(dotV(vt, vt)); sl > 1e-12 {
			f := math.Min(1, 1.5*float64(d.o.Grip)*(gap-side)/sl)
			if gap-side <= 0 {
				f = 0
			}
			for a := 0; a < 3; a++ {
				vt[a] *= 1 - f
			}
		}
		if vn < 0 {
			vn = 0
		}
		for a := 0; a < 3; a++ {
			d.prev[i][a] = d.pos[i][a] - (vt[a] + vn*out[a])
		}
	}
}

// Settle runs until the cloth is nearly still (or maxFrames pictures have passed) and says how many pictures it ran.
// stop is asked between pictures; when it says yes the run ends early.
func (d *Drape) Settle(maxFrames int, stop func() bool) int {
	ran := 0
	calm := 0
	for ran < maxFrames && ran < MaxDrapeFrames {
		if stop != nil && stop() {
			break
		}
		d.Frame()
		ran++
		if ran >= 12 && d.maxMove < 0.0008*d.size {
			calm++
			if calm >= 6 {
				break
			}
		} else {
			calm = 0
		}
	}
	return ran
}

// Record runs frames pictures and keeps where every point was in each one as a clip (the first position is the start).
// It returns nil when stop ended it early.
func (d *Drape) Record(name string, frames int, rest map[int]*DataNode, stop func() bool) *Clip {
	if frames < 1 {
		frames = 1
	}
	if frames > MaxDrapeFrames {
		frames = MaxDrapeFrames
	}
	n := len(d.ids)
	data := make([]float32, 0, (frames+1)*n*3)
	put := func() {
		for i, id := range d.ids {
			r := rest[id]
			data = append(data, float32(d.pos[i][0])-r.X, float32(d.pos[i][1])-r.Y, float32(d.pos[i][2])-r.Z)
		}
	}
	put()
	for f := 0; f < frames; f++ {
		if stop != nil && stop() {
			return nil
		}
		d.Frame()
		put()
	}
	c := NewClip(name)
	c.Frames, c.Fps, c.Loop = frames, d.o.Fps, false
	c.Cache = &PointCache{Name: name, Frames: frames + 1, IDs: append([]int(nil), d.ids...), Data: data}
	c.Fix()
	return c
}

// RestOf is a copy of where every vertex is now (for Record, which keeps the moves relative to it).
func (m *Model) RestOf() map[int]*DataNode {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[int]*DataNode, len(m.Nodes))
	for id, n := range m.Nodes {
		c := *n
		out[id] = &c
	}
	return out
}

// SetPositions moves vertices to the given places as one undo step and says how many it moved.
func (m *Model) SetPositions(ids []int, pos [][3]float32) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	type mv struct {
		n  *DataNode
		to [3]float64
	}
	var moves []mv
	for i, id := range ids {
		if i >= len(pos) {
			break
		}
		n := m.Nodes[id]
		if n == nil {
			continue
		}
		p := pos[i]
		if !finiteF(p[0]) || !finiteF(p[1]) || !finiteF(p[2]) {
			continue
		}
		if math.Abs(float64(p[0]-n.X))+math.Abs(float64(p[1]-n.Y))+math.Abs(float64(p[2]-n.Z)) > 1e-5 {
			moves = append(moves, mv{n, [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}})
		}
	}
	if len(moves) == 0 {
		return 0
	}
	m.pushLocked()
	for _, v := range moves {
		setPos(v.n, v.to)
	}
	m.rev++
	return len(moves)
}

func finiteF(f float32) bool { return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) }

// ---------------------------------------------------------------- the clip kept with the model

// Anim is a copy of the clips kept with the model (nil when there are none).
func (m *Model) Anim() *AnimSet {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.anim == nil || len(m.anim.Clips) == 0 {
		return nil
	}
	return m.anim.Clone()
}

// DrapeClip is the clip made by Record, or nil.
func (m *Model) DrapeClip() *Clip {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.anim == nil || len(m.anim.Clips) == 0 {
		return nil
	}
	return m.anim.Clips[m.anim.Cur]
}

// SetClip keeps c as the model's clip (replacing the one before). Clips are not part of the undo list.
func (m *Model) SetClip(c *Clip) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c == nil {
		m.anim = nil
	} else {
		m.anim = &AnimSet{Clips: []*Clip{c}}
	}
	m.animRev++
	m.rev++
}

// AnimRev changes whenever the clip does.
func (m *Model) AnimRev() uint64 { m.mu.Lock(); defer m.mu.Unlock(); return m.animRev }

// SaveModelAnim writes the model's clips next to the project (or removes the file when there are none).
func SaveModelAnim(dir string, m *Model) { SaveAnim(dir, m.Anim()) }

func loadModelAnim(dir string, m *Model) {
	s := LoadAnim(dir)
	m.mu.Lock()
	m.anim = s
	m.animRev++
	m.mu.Unlock()
}

// LoadModelAnim is loadModelAnim for a caller outside the package.
func LoadModelAnim(dir string, m *Model) { loadModelAnim(dir, m) }

// ApplyClipFrame makes the clip's picture at frame f the mesh (one undo step) and says how many vertices moved.
func (m *Model) ApplyClipFrame(c *Clip, f float32) int {
	m.mu.Lock()
	rest := make(map[int]*DataNode, len(m.Nodes))
	for id, n := range m.Nodes {
		rest[id] = n
	}
	rig := NewRig(c, rest, nil)
	out := map[int]*DataNode{}
	rig.Pose(f, rest, out)
	var ids []int
	var pos [][3]float32
	for id, o := range out {
		n := rest[id]
		if n == nil || (n.X == o.X && n.Y == o.Y && n.Z == o.Z) {
			continue
		}
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		o := out[id]
		pos = append(pos, [3]float32{o.X, o.Y, o.Z})
	}
	m.mu.Unlock()
	return m.SetPositions(ids, pos)
}

// ---------------------------------------------------------------- showing a clip without touching the mesh

// PosePreview is a private copy of the model that can be set to any picture of a clip, for drawing.
type PosePreview struct {
	M    *Model
	rest map[int]*DataNode
	rig  *Rig
	rev  uint64
	Lo   V3 // the box of everything over the whole clip
	Hi   V3
}

// NewPosePreview copies the model for drawing a clip. The copy shares the model's pictures but no vertex.
func (m *Model) NewPosePreview(c *Clip) *PosePreview {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := NewModel()
	rest := make(map[int]*DataNode, len(m.Nodes))
	for id, n := range m.Nodes {
		a, b := *n, *n
		cp.Nodes[id] = &a
		rest[id] = &b
	}
	for id, t := range m.Triangles {
		tc := *t
		cp.Triangles[id] = &tc
	}
	cp.Mats = append([]*Material(nil), m.Mats...)
	cp.NextNode, cp.NextTri = m.NextNode, m.NextTri
	p := &PosePreview{M: cp, rest: rest, rev: m.rev}
	p.rig = NewRig(c, rest, nil)
	step := c.Frames / 12
	if step < 1 {
		step = 1
	}
	p.Lo, p.Hi, _ = p.rig.Bounds(rest, step)
	return p
}

// Rev is the revision of the model this copy was made from.
func (p *PosePreview) Rev() uint64 { return p.rev }

// Show sets the copy to frame f.
func (p *PosePreview) Show(f float32) {
	p.M.mu.Lock()
	p.rig.Pose(f, p.rest, p.M.Nodes)
	p.M.rev++
	p.M.mu.Unlock()
}

// PoseSnapshot is the model's snapshot with the clip's picture at frame f in place of the mesh (to export a frame).
func (m *Model) PoseSnapshot(c *Clip, f float32) *Snapshot {
	s := m.Snapshot()
	rest := make(map[int]*DataNode, len(s.NodeIDs))
	for i, id := range s.NodeIDs {
		rest[id] = &DataNode{ID: id, X: s.X[i], Y: s.Y[i], Z: s.Z[i]}
	}
	rig := NewRig(c, rest, nil)
	out := map[int]*DataNode{}
	rig.Pose(f, rest, out)
	for i, id := range s.NodeIDs {
		if o := out[id]; o != nil {
			s.X[i], s.Y[i], s.Z[i] = o.X, o.Y, o.Z
		}
	}
	return s
}

// ExportClipOBJ writes every picture of the clip as an OBJ file beside path: name_0001.obj, name_0002.obj and so on
// (path's name without its extension). A model with pictures gets them, and one .mtl they all share, written once.
// It says how many files it wrote.
func ExportClipOBJ(path string, m *Model, c *Clip, scale, mx, my, mz float32, top, bottom string) (int, error) {
	head, tail := "", ""
	if top != "" {
		head = "# " + top + "\n"
	}
	if bottom != "" {
		tail = "# " + bottom + "\n"
	}
	dir := filepath.Dir(path)
	base := trimExt(filepath.Base(path))
	n := c.ExportFrames()
	var pics map[int]string
	for f := 0; f < n; f++ {
		s := m.PoseSnapshot(c, float32(f))
		if err := CheckExportRange(s, scale, mx, my, mz); err != nil {
			return f, err
		}
		if f == 0 {
			pics = objPictureNames(s, base)
			for k, file := range pics {
				if s.Mats[k-1].Missing {
					continue
				}
				if err := WriteFileSafe(filepath.Join(dir, file), s.Mats[k-1].PNG); err != nil {
					return 0, err
				}
			}
		}
		mtlName := ""
		if len(pics) > 0 {
			mtlName = base + ".mtl"
		}
		obj, mtl := RenderOBJTex(s, scale, mx, my, mz, mtlName, pics)
		if f == 0 && len(pics) > 0 {
			if err := WriteFileSafe(filepath.Join(dir, mtlName), []byte(mtl)); err != nil {
				return 0, err
			}
		}
		name := base + "_" + fmt.Sprintf("%04d", f+1) + ".obj"
		if err := WriteFileSafe(filepath.Join(dir, name), []byte(head+obj+tail)); err != nil {
			return f, err
		}
	}
	return n, nil
}
