package core

import (
	"math"
	"sort"
)

// m34 is a 3x4 matrix (a turn, a scale and a move), row by row.
type m34 [12]float32

var ident34 = m34{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0}

// mul is a after b (b is applied to a point first).
func mul34(a, b m34) m34 {
	var r m34
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			r[i*4+j] = a[i*4]*b[j] + a[i*4+1]*b[4+j] + a[i*4+2]*b[8+j]
		}
		r[i*4+3] = a[i*4]*b[3] + a[i*4+1]*b[7] + a[i*4+2]*b[11] + a[i*4+3]
	}
	return r
}

func (m m34) apply(x, y, z float32) (float32, float32, float32) {
	return m[0]*x + m[1]*y + m[2]*z + m[3], m[4]*x + m[5]*y + m[6]*z + m[7], m[8]*x + m[9]*y + m[10]*z + m[11]
}

func trans34(x, y, z float32) m34 { return m34{1, 0, 0, x, 0, 1, 0, y, 0, 0, 1, z} }

func scale34(x, y, z float32) m34 { return m34{x, 0, 0, 0, 0, y, 0, 0, 0, 0, z, 0} }

// euler34 turns about X, then Y, then Z (degrees).
func euler34(rx, ry, rz float32) m34 {
	sx, cx := sincos(rx)
	sy, cy := sincos(ry)
	sz, cz := sincos(rz)
	// Rz * Ry * Rx
	return m34{
		cz * cy, cz*sy*sx - sz*cx, cz*sy*cx + sz*sx, 0,
		sz * cy, sz*sy*sx + cz*cx, sz*sy*cx - cz*sx, 0,
		-sy, cy * sx, cy * cx, 0,
	}
}

func sincos(deg float32) (float32, float32) {
	s, c := math.Sincos(float64(deg) * math.Pi / 180)
	return float32(s), float32(c)
}

// ChanMatrix is the transform a channel's values make about a pivot.
func ChanMatrix(pos, rot, scl, pivot V3) m34 {
	m := mul34(trans34(pivot[0], pivot[1], pivot[2]), mul34(euler34(rot[0], rot[1], rot[2]), scale34(scl[0], scl[1], scl[2])))
	m = mul34(m, trans34(-pivot[0], -pivot[1], -pivot[2]))
	return mul34(trans34(pos[0], pos[1], pos[2]), m)
}

// Rig is a clip prepared against a mesh: which vertices each channel moves and where its pivot is. Build a new one
// whenever the mesh or the clip's channels change.
type Rig struct {
	Clip     *Clip
	sets     [][]int
	owner    map[int]int // vertex -> the last channel that has it
	piv      []V3
	wholePiv V3
	cacheAt  map[int]int // vertex -> position in the cache's IDs
	local    []m34
	world    []m34
}

// NewRig prepares clip c for the mesh nodes. sets gives the vertices of each channel (same length as c.Chans); nil
// means use the channel's own stored vertices.
func NewRig(c *Clip, nodes map[int]*DataNode, sets [][]int) *Rig {
	r := &Rig{Clip: c, owner: map[int]int{}}
	r.sets = make([][]int, len(c.Chans))
	r.piv = make([]V3, len(c.Chans))
	r.local = make([]m34, len(c.Chans))
	r.world = make([]m34, len(c.Chans))
	for i, ch := range c.Chans {
		set := ch.IDs
		if sets != nil && i < len(sets) && sets[i] != nil {
			set = sets[i]
		}
		var keep []int
		for _, id := range set {
			if nodes[id] != nil {
				keep = append(keep, id)
				r.owner[id] = i
			}
		}
		r.sets[i] = keep
		if ch.Custom {
			r.piv[i] = ch.Pivot
		} else {
			r.piv[i] = centerOf(nodes, keep)
		}
	}
	if c.Whole.Custom {
		r.wholePiv = c.Whole.Pivot
	} else {
		all := make([]int, 0, len(nodes))
		for id := range nodes {
			all = append(all, id)
		}
		r.wholePiv = centerOf(nodes, all)
	}
	if c.Cache != nil {
		r.cacheAt = make(map[int]int, len(c.Cache.IDs))
		for i, id := range c.Cache.IDs {
			r.cacheAt[id] = i
		}
	}
	return r
}

func centerOf(nodes map[int]*DataNode, ids []int) V3 {
	if len(ids) == 0 {
		return V3{}
	}
	lo := V3{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}
	hi := V3{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
	for _, id := range ids {
		n := nodes[id]
		if n == nil {
			continue
		}
		p := V3{n.X, n.Y, n.Z}
		for i := 0; i < 3; i++ {
			lo[i], hi[i] = float32(math.Min(float64(lo[i]), float64(p[i]))), float32(math.Max(float64(hi[i]), float64(p[i])))
		}
	}
	if math.IsInf(float64(lo[0]), 0) {
		return V3{}
	}
	return V3{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}
}

// Set returns the vertices channel i moves in this rig.
func (r *Rig) Set(i int) []int { return r.sets[i] }

// Pivot is where channel i turns (i = -1 for the whole mesh).
func (r *Rig) Pivot(i int) V3 {
	if i < 0 {
		return r.wholePiv
	}
	return r.piv[i]
}

// Matrices computes every channel's world transform at a frame.
func (r *Rig) matrices(f float32) (whole m34) {
	c := r.Clip
	p, ro, s := c.Whole.At(f)
	if c.Whole.Muted {
		p, ro, s = V3{}, V3{}, V3{1, 1, 1}
	}
	whole = ChanMatrix(p, ro, s, r.wholePiv)
	for i, ch := range c.Chans {
		if ch.Muted || len(ch.Keys) == 0 {
			r.local[i] = ident34
		} else {
			p, ro, s := ch.At(f)
			r.local[i] = ChanMatrix(p, ro, s, r.piv[i])
		}
		parent := whole
		if ch.Parent >= 0 && ch.Parent < i {
			parent = r.world[ch.Parent]
		}
		r.world[i] = mul34(parent, r.local[i])
	}
	return whole
}

// WorldOf is channel i's world matrix at a frame (i = -1 for the whole mesh): call after Pose or Matrices for that frame.
func (r *Rig) Matrix(i int, f float32) [12]float32 {
	w := r.matrices(f)
	if i < 0 {
		return w
	}
	return r.world[i]
}

// ParentMatrix is the world matrix of channel i's parent at a frame (the whole mesh's when it has none).
func (r *Rig) ParentMatrix(i int, f float32) [12]float32 {
	w := r.matrices(f)
	if i >= 0 && i < len(r.Clip.Chans) {
		if p := r.Clip.Chans[i].Parent; p >= 0 && p < i {
			return r.world[p]
		}
	}
	return w
}

// Pose writes the mesh as it looks at a frame into out (one entry per vertex of rest; entries for vertices that
// are gone are removed). rest is never changed.
func (r *Rig) Pose(f float32, rest map[int]*DataNode, out map[int]*DataNode) {
	for id := range out {
		if rest[id] == nil {
			delete(out, id)
		}
	}
	for id, n := range rest {
		o := out[id]
		if o == nil {
			o = &DataNode{}
			out[id] = o
		}
		o.ID, o.Name, o.X, o.Y, o.Z = n.ID, n.Name, n.X, n.Y, n.Z
	}
	c := r.Clip
	for id, v := range c.Verts {
		if o := out[id]; o != nil {
			d := v.At(f)
			o.X += d[0]
			o.Y += d[1]
			o.Z += d[2]
		}
	}
	if pc := c.Cache; pc != nil && pc.Frames > 0 {
		ff := f
		if ff < 0 {
			ff = 0
		}
		if ff > float32(pc.Frames-1) {
			ff = float32(pc.Frames - 1)
		}
		i0 := int(ff)
		i1 := i0 + 1
		if i1 > pc.Frames-1 {
			i1 = pc.Frames - 1
		}
		w := ff - float32(i0)
		n := len(pc.IDs)
		a, b := pc.Data[i0*n*3:(i0+1)*n*3], pc.Data[i1*n*3:(i1+1)*n*3]
		for k, id := range pc.IDs {
			if o := out[id]; o != nil {
				o.X += a[k*3] + (b[k*3]-a[k*3])*w
				o.Y += a[k*3+1] + (b[k*3+1]-a[k*3+1])*w
				o.Z += a[k*3+2] + (b[k*3+2]-a[k*3+2])*w
			}
		}
	}
	whole := r.matrices(f)
	moved := !c.Whole.Muted && len(c.Whole.Keys) > 0
	for id, o := range out {
		m := whole
		if i, ok := r.owner[id]; ok {
			m = r.world[i]
		} else if !moved {
			continue
		}
		o.X, o.Y, o.Z = m.apply(o.X, o.Y, o.Z)
	}
}

// Bounds is the box and the middle of everything the clip moves, over the whole clip (sampled every step frames).
func (r *Rig) Bounds(rest map[int]*DataNode, step int) (lo, hi V3, ok bool) {
	if step < 1 {
		step = 1
	}
	out := map[int]*DataNode{}
	first := true
	for f := 0; f <= r.Clip.Frames; f += step {
		r.Pose(float32(f), rest, out)
		for _, n := range out {
			p := V3{n.X, n.Y, n.Z}
			for i := 0; i < 3; i++ {
				if first || p[i] < lo[i] {
					lo[i] = p[i]
				}
				if first || p[i] > hi[i] {
					hi[i] = p[i]
				}
			}
			first = false
		}
		if f+step > r.Clip.Frames && f != r.Clip.Frames {
			f = r.Clip.Frames - step // make sure the last frame is sampled too
		}
	}
	return lo, hi, !first
}

// SortedIDs is the vertex numbers of nodes, ascending.
func SortedIDs(nodes map[int]*DataNode) []int {
	ids := make([]int, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	return ids
}

// RotationEuler gives the X, Y, Z turn (degrees, applied in that order) of the turn part of a matrix.
func RotationEuler(m [12]float32) V3 {
	sy := -m[8]
	if sy > 1 {
		sy = 1
	}
	if sy < -1 {
		sy = -1
	}
	y := math.Asin(float64(sy))
	var x, z float64
	if math.Abs(float64(sy)) < 0.99999 {
		x = math.Atan2(float64(m[9]), float64(m[10]))
		z = math.Atan2(float64(m[4]), float64(m[0]))
	} else {
		x = math.Atan2(float64(-m[6]), float64(m[5]))
		z = 0
	}
	d := 180 / math.Pi
	return V3{float32(x * d), float32(y * d), float32(z * d)}
}

// TurnMatrix is a pure turn about X, Y, Z (degrees) as a matrix.
func TurnMatrix(rx, ry, rz float32) [12]float32 { return euler34(rx, ry, rz) }

// MatMul multiplies two 3x4 matrices (b first).
func MatMul(a, b [12]float32) [12]float32 { return mul34(a, b) }

// MatApply moves a point.
func MatApply(m [12]float32, x, y, z float32) (float32, float32, float32) {
	return m34(m).apply(x, y, z)
}

// MatInverse inverts a matrix made of turns, scales and moves. ok is false when it cannot be inverted.
func MatInverse(m [12]float32) (inv [12]float32, ok bool) {
	a, b, c := float64(m[0]), float64(m[1]), float64(m[2])
	d, e, f := float64(m[4]), float64(m[5]), float64(m[6])
	g, h, i := float64(m[8]), float64(m[9]), float64(m[10])
	det := a*(e*i-f*h) - b*(d*i-f*g) + c*(d*h-e*g)
	if math.Abs(det) < 1e-12 {
		return ident34, false
	}
	id := 1 / det
	r := [9]float64{
		(e*i - f*h) * id, (c*h - b*i) * id, (b*f - c*e) * id,
		(f*g - d*i) * id, (a*i - c*g) * id, (c*d - a*f) * id,
		(d*h - e*g) * id, (b*g - a*h) * id, (a*e - b*d) * id,
	}
	tx, ty, tz := float64(m[3]), float64(m[7]), float64(m[11])
	for row := 0; row < 3; row++ {
		inv[row*4] = float32(r[row*3])
		inv[row*4+1] = float32(r[row*3+1])
		inv[row*4+2] = float32(r[row*3+2])
		inv[row*4+3] = float32(-(r[row*3]*tx + r[row*3+1]*ty + r[row*3+2]*tz))
	}
	return inv, true
}
