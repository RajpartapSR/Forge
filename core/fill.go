package core

import "math"

// maxClipRim is the longest rim that is cut into faces ear by ear. Longer rims (rare, and slow to search) get a fan
// round a new vertex in the middle instead.
const maxClipRim = 400

// clipRim cuts a closed rim of 3D points into triangles without adding points. The points must be in the order the
// new faces should wind. It works like ear clipping on the rim flattened along its average direction: of all the
// corners that can be cut off without crossing another part of the rim it takes the one giving the roundest face, so
// a flat square becomes two even faces and a curved rim does not get long thin slivers. It reports false when the rim
// cannot be cut cleanly (it crosses itself, folds back on itself, or has no area) so the caller can fall back.
func clipRim(p [][3]float64) ([][3]int, bool) {
	n := len(p)
	if n < 3 || n > maxClipRim {
		return nil, false
	}
	// average direction of the rim (Newell), so the flattening works for a rim in any plane
	var nx, ny, nz float64
	for i := 0; i < n; i++ {
		a, b := p[i], p[(i+1)%n]
		nx += (a[1] - b[1]) * (a[2] + b[2])
		ny += (a[2] - b[2]) * (a[0] + b[0])
		nz += (a[0] - b[0]) * (a[1] + b[1])
	}
	nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if nl < 1e-12 {
		return nil, false
	}
	nx, ny, nz = nx/nl, ny/nl, nz/nl
	// two axes across the rim's plane
	ux, uy, uz := 1.0, 0.0, 0.0
	if math.Abs(nx) > 0.9 {
		ux, uy, uz = 0, 1, 0
	}
	vx, vy, vz := ny*uz-nz*uy, nz*ux-nx*uz, nx*uy-ny*ux
	vl := math.Sqrt(vx*vx + vy*vy + vz*vz)
	vx, vy, vz = vx/vl, vy/vl, vz/vl
	ux, uy, uz = vy*nz-vz*ny, vz*nx-vx*nz, vx*ny-vy*nx
	q := make([][2]float64, n)
	var scale float64
	for i, a := range p {
		q[i] = [2]float64{a[0]*ux + a[1]*uy + a[2]*uz, a[0]*vx + a[1]*vy + a[2]*vz}
	}
	for i := range q {
		for k := 0; k < 2; k++ {
			if d := math.Abs(q[i][k] - q[0][k]); d > scale {
				scale = d
			}
		}
	}
	eps := scale * scale * 1e-9
	cross := func(a, b, c [2]float64) float64 {
		return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
	}
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	var out [][3]int
	for len(idx) > 3 {
		m := len(idx)
		best, bestScore := -1, -1.0
		for i := 0; i < m; i++ {
			a, b, c := idx[(i+m-1)%m], idx[i], idx[(i+1)%m]
			if cross(q[a], q[b], q[c]) <= eps { // a reflex or flat corner cannot be cut off
				continue
			}
			clear := true
			for _, o := range idx {
				if o == a || o == b || o == c {
					continue
				}
				// a point sitting on a corner of the face (a rim that touches itself) blocks it as well
				if cross(q[a], q[b], q[o]) >= -eps && cross(q[b], q[c], q[o]) >= -eps && cross(q[c], q[a], q[o]) >= -eps {
					clear = false
					break
				}
			}
			if !clear {
				continue
			}
			s := minAngle(q[a], q[b], q[c])
			if s > bestScore {
				best, bestScore = i, s
			}
		}
		if best < 0 {
			return nil, false
		}
		out = append(out, [3]int{idx[(best+m-1)%m], idx[best], idx[(best+1)%m]})
		idx = append(idx[:best], idx[best+1:]...)
	}
	if cross(q[idx[0]], q[idx[1]], q[idx[2]]) <= eps {
		return nil, false
	}
	out = append(out, [3]int{idx[0], idx[1], idx[2]})
	return out, true
}

// minAngle is the smallest corner of a flat triangle in radians (0 for a sliver).
func minAngle(a, b, c [2]float64) float64 {
	ang := func(p, q, r [2]float64) float64 {
		ux, uy := q[0]-p[0], q[1]-p[1]
		vx, vy := r[0]-p[0], r[1]-p[1]
		l := math.Hypot(ux, uy) * math.Hypot(vx, vy)
		if l == 0 {
			return 0
		}
		cs := (ux*vx + uy*vy) / l
		return math.Acos(math.Max(-1, math.Min(1, cs)))
	}
	return math.Min(ang(a, b, c), math.Min(ang(b, c, a), ang(c, a, b)))
}
