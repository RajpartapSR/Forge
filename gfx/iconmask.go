package gfx

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"golang.org/x/image/vector"
)

// Icons that carry strokes or two tones are drawn from coverage masks: each part is rendered once, at a whole pixel
// size, with exact edge coverage, and kept. Strokes are measured against the nearest point on the line (so joints and
// round caps never double up or cancel), and the icon is placed on a whole pixel so its lines stay crisp.

type iconMaskKey struct {
	ic   *Icon
	part int
	size int
}

var (
	iconMaskMu    sync.Mutex
	iconMaskCache = map[iconMaskKey]*image.Alpha{}
)

const iconMaskPad = 2

// needsMask reports whether the icon is drawn from masks.
func (ic *Icon) needsMask() bool {
	for _, p := range ic.Parts {
		if p.Stroke > 0 || p.Accent {
			return true
		}
	}
	return false
}

// partMask returns the coverage of one part for an icon drawn size pixels wide; the mask is (size+2*pad) square and the
// icon starts at (pad, pad).
func partMask(ic *Icon, part, size int) *image.Alpha {
	k := iconMaskKey{ic, part, size}
	iconMaskMu.Lock()
	if m, ok := iconMaskCache[k]; ok {
		iconMaskMu.Unlock()
		return m
	}
	iconMaskMu.Unlock()
	n := size + 2*iconMaskPad
	m := image.NewAlpha(image.Rect(0, 0, n, n))
	pt := ic.Parts[part]
	s := float32(size) / 24
	var p Path
	subs := parsePathData(pt.Data, &p, iconMaskPad, iconMaskPad, s)
	if pt.Stroke == 0 {
		var ras vector.Rasterizer
		ras.Reset(n, n)
		for _, o := range p.ops {
			switch o.kind {
			case 0:
				ras.MoveTo(o.p[0], o.p[1])
			case 1:
				ras.LineTo(o.p[0], o.p[1])
			case 2:
				ras.CubeTo(o.p[0], o.p[1], o.p[2], o.p[3], o.p[4], o.p[5])
			case 3:
				ras.ClosePath()
			}
		}
		ras.Draw(m, m.Bounds(), image.Opaque, image.Point{})
	} else {
		strokeMask(m, subs, pt.Stroke*s/2)
	}
	iconMaskMu.Lock()
	if len(iconMaskCache) > 4000 {
		iconMaskCache = map[iconMaskKey]*image.Alpha{}
	}
	iconMaskCache[k] = m
	iconMaskMu.Unlock()
	return m
}

// strokeMask fills m with the union of round-capped lines of half width hw along every subpath.
func strokeMask(m *image.Alpha, subs []subpath, hw float32) {
	b := m.Bounds()
	dist := make([]float32, b.Dx()*b.Dy())
	for i := range dist {
		dist[i] = 1e9
	}
	seg := func(x0, y0, x1, y1 float32) {
		minx, maxx := math.Min(float64(x0), float64(x1))-float64(hw)-1, math.Max(float64(x0), float64(x1))+float64(hw)+1
		miny, maxy := math.Min(float64(y0), float64(y1))-float64(hw)-1, math.Max(float64(y0), float64(y1))+float64(hw)+1
		ix0, ix1 := int(math.Floor(minx)), int(math.Ceil(maxx))
		iy0, iy1 := int(math.Floor(miny)), int(math.Ceil(maxy))
		if ix0 < 0 {
			ix0 = 0
		}
		if iy0 < 0 {
			iy0 = 0
		}
		if ix1 > b.Dx() {
			ix1 = b.Dx()
		}
		if iy1 > b.Dy() {
			iy1 = b.Dy()
		}
		dx, dy := x1-x0, y1-y0
		l2 := dx*dx + dy*dy
		for y := iy0; y < iy1; y++ {
			for x := ix0; x < ix1; x++ {
				px, py := float32(x)+0.5-x0, float32(y)+0.5-y0
				t := float32(0)
				if l2 > 1e-9 {
					t = (px*dx + py*dy) / l2
					if t < 0 {
						t = 0
					} else if t > 1 {
						t = 1
					}
				}
				ex, ey := px-t*dx, py-t*dy
				d := ex*ex + ey*ey
				if d < dist[y*b.Dx()+x] {
					dist[y*b.Dx()+x] = d
				}
			}
		}
	}
	for _, sp := range subs {
		pts := sp.pts
		if len(pts) == 1 {
			seg(pts[0][0], pts[0][1], pts[0][0], pts[0][1])
		}
		for i := 0; i+1 < len(pts); i++ {
			seg(pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1])
		}
		if sp.closed && len(pts) > 1 {
			seg(pts[len(pts)-1][0], pts[len(pts)-1][1], pts[0][0], pts[0][1])
		}
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			d2 := dist[y*b.Dx()+x]
			if d2 > (hw+1)*(hw+1) {
				continue
			}
			cov := hw + 0.5 - float32(math.Sqrt(float64(d2)))
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			m.Pix[y*m.Stride+x] = uint8(cov*255 + 0.5)
		}
	}
}

// drawIconMasks draws a stroked or two-tone icon from its masks at a whole pixel position and size.
func (c *Canvas) drawIconMasks(ic *Icon, x, y, size float32, ink, accent Color) {
	sz := int(size + 0.5)
	if sz < 4 {
		sz = 4
	}
	ox := int(math.Floor(float64(x+(size-float32(sz))/2) + 0.5))
	oy := int(math.Floor(float64(y+(size-float32(sz))/2) + 0.5))
	for i, pt := range ic.Parts {
		col := ink
		if pt.Accent {
			col = accent
		}
		if col.A == 0 {
			continue
		}
		m := partMask(ic, i, sz)
		dst := image.Rect(ox-iconMaskPad, oy-iconMaskPad, ox-iconMaskPad+m.Bounds().Dx(), oy-iconMaskPad+m.Bounds().Dy())
		d2 := dst.Intersect(c.clip)
		if d2.Empty() {
			continue
		}
		draw.DrawMask(c.Img, d2, image.NewUniform(color.NRGBA{col.R, col.G, col.B, col.A}), image.Point{},
			m, image.Point{d2.Min.X - dst.Min.X, d2.Min.Y - dst.Min.Y}, draw.Over)
	}
}
