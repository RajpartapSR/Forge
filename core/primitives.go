package core

import "math"

// Primitives are shapes you can drop into the mesh. They are built in a local frame (u right, v up, w toward
// the viewer) and placed on the axes of the current view, so a plane added in the Front view stands upright.

const (
	PrimPlane    = "plane"
	PrimCube     = "cube"
	PrimCylinder = "cylinder"
	PrimCone     = "cone"
	PrimSphere   = "sphere"
)

// PrimitiveNames lists the kinds in the order the editors show them.
var PrimitiveNames = []string{PrimPlane, PrimCube, PrimCylinder, PrimCone, PrimSphere}

type primMesh struct {
	pts  [][3]float64
	tris [][3]int
}

func (p *primMesh) add(x, y, z float64) int {
	p.pts = append(p.pts, [3]float64{x, y, z})
	return len(p.pts) - 1
}

func (p *primMesh) quad(a, b, c, d int) {
	p.tris = append(p.tris, [3]int{a, b, c}, [3]int{a, c, d})
}

func clampSeg(s, lo, hi int) int {
	if s < lo {
		return lo
	}
	if s > hi {
		return hi
	}
	return s
}

func buildPrimitive(kind string, size float64, seg int) *primMesh {
	p := &primMesh{}
	r := size / 2
	switch kind {
	case PrimPlane:
		seg = clampSeg(seg, 1, 32)
		idx := func(i, j int) int { return j*(seg+1) + i }
		for j := 0; j <= seg; j++ {
			for i := 0; i <= seg; i++ {
				p.add(-r+size*float64(i)/float64(seg), -r+size*float64(j)/float64(seg), 0)
			}
		}
		for j := 0; j < seg; j++ {
			for i := 0; i < seg; i++ {
				p.quad(idx(i, j), idx(i+1, j), idx(i+1, j+1), idx(i, j+1))
			}
		}
	case PrimCube:
		for k := 0; k < 8; k++ {
			s := func(bit int) float64 {
				if k&bit != 0 {
					return r
				}
				return -r
			}
			p.add(s(1), s(2), s(4))
		}
		p.quad(4, 5, 7, 6) // +Z
		p.quad(0, 2, 3, 1) // -Z
		p.quad(1, 3, 7, 5) // +X
		p.quad(0, 4, 6, 2) // -X
		p.quad(2, 6, 7, 3) // +Y
		p.quad(0, 1, 5, 4) // -Y
	case PrimCylinder, PrimCone:
		seg = clampSeg(seg, 3, 64)
		lo := make([]int, seg)
		for i := 0; i < seg; i++ {
			a := 2 * math.Pi * float64(i) / float64(seg)
			lo[i] = p.add(r*math.Cos(a), r*math.Sin(a), -r)
		}
		cb := p.add(0, 0, -r)
		if kind == PrimCylinder {
			hi := make([]int, seg)
			for i := 0; i < seg; i++ {
				a := 2 * math.Pi * float64(i) / float64(seg)
				hi[i] = p.add(r*math.Cos(a), r*math.Sin(a), r)
			}
			ct := p.add(0, 0, r)
			for i := 0; i < seg; i++ {
				j := (i + 1) % seg
				p.quad(lo[i], lo[j], hi[j], hi[i])
				p.tris = append(p.tris, [3]int{ct, hi[i], hi[j]}, [3]int{cb, lo[j], lo[i]})
			}
		} else {
			apex := p.add(0, 0, r)
			for i := 0; i < seg; i++ {
				j := (i + 1) % seg
				p.tris = append(p.tris, [3]int{lo[i], lo[j], apex}, [3]int{cb, lo[j], lo[i]})
			}
		}
	case PrimSphere:
		seg = clampSeg(seg, 4, 64)
		rings := seg / 2
		if rings < 2 {
			rings = 2
		}
		north := p.add(0, 0, r)
		ring := make([][]int, rings-1)
		for j := 1; j < rings; j++ {
			phi := math.Pi * float64(j) / float64(rings)
			ring[j-1] = make([]int, seg)
			for i := 0; i < seg; i++ {
				a := 2 * math.Pi * float64(i) / float64(seg)
				ring[j-1][i] = p.add(r*math.Sin(phi)*math.Cos(a), r*math.Sin(phi)*math.Sin(a), r*math.Cos(phi))
			}
		}
		south := p.add(0, 0, -r)
		for i := 0; i < seg; i++ {
			j := (i + 1) % seg
			p.tris = append(p.tris, [3]int{north, ring[0][i], ring[0][j]})
			last := ring[len(ring)-1]
			p.tris = append(p.tris, [3]int{south, last[j], last[i]})
			for k := 0; k+1 < len(ring); k++ {
				a, b, c, d := ring[k][i], ring[k][j], ring[k+1][j], ring[k+1][i]
				p.tris = append(p.tris, [3]int{a, d, c}, [3]int{a, c, b})
			}
		}
	default:
		return nil
	}
	return p
}

// permutationOdd reports whether mapping the local axes onto (h, v, d) turns the shape inside out.
func permutationOdd(h, v, d int) bool {
	inv := 0
	p := [3]int{h, v, d}
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			if p[i] > p[j] {
				inv++
			}
		}
	}
	return inv%2 == 1
}

// AddPrimitive adds a shape of the given size centered on c. h, v and d are the model axes (0 X, 1 Y, 2 Z)
// that the shape's right, up and toward-the-viewer directions follow. seg is the number of segments.
func (m *Model) AddPrimitive(kind string, size float32, seg int, c [3]float32, h, v, d int) Made {
	if size <= 0 {
		return Made{}
	}
	p := buildPrimitive(kind, float64(size), seg)
	if p == nil {
		return Made{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pushLocked()
	odd := permutationOdd(h, v, d)
	var out Made
	for _, q := range p.pts {
		var w [3]float32
		w[h], w[v], w[d] = c[h]+tidy(q[0]), c[v]+tidy(q[1]), c[d]+tidy(q[2])
		out.Nodes = append(out.Nodes, m.addNodeLocked(w[0], w[1], w[2], "def"))
	}
	for _, t := range p.tris {
		a, b, cc := out.Nodes[t[0]], out.Nodes[t[1]], out.Nodes[t[2]]
		if odd {
			b, cc = cc, b
		}
		out.Tris = append(out.Tris, m.addTriLocked(a, b, cc))
	}
	return out
}
