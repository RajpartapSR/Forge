package gfx

import (
	"image"
	"image/draw"
	"math"
)

// Texture is a picture prepared for FillTriangleTex: the picture and a chain of half-size copies of it
// (mip maps), so a picture drawn small is read from a copy of about the right size.
type Texture struct {
	Mips []*image.RGBA // Mips[0] is the largest; the colors are not premultiplied
}

// NewTexture prepares a picture. Pictures larger than maxSide are used at a reduced size (0 means no limit).
func NewTexture(src image.Image, maxSide int) *Texture {
	b := src.Bounds()
	var base *image.RGBA
	switch s := src.(type) {
	case *image.NRGBA:
		base = &image.RGBA{Pix: append([]uint8(nil), s.Pix...), Stride: s.Stride, Rect: image.Rect(0, 0, b.Dx(), b.Dy())}
		if b.Min != (image.Point{}) {
			cp := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
			draw.Draw(cp, cp.Bounds(), src, b.Min, draw.Src)
			base = &image.RGBA{Pix: cp.Pix, Stride: cp.Stride, Rect: cp.Rect}
		}
	default:
		cp := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(cp, cp.Bounds(), src, b.Min, draw.Src)
		base = &image.RGBA{Pix: cp.Pix, Stride: cp.Stride, Rect: cp.Rect}
	}
	t := &Texture{Mips: []*image.RGBA{base}}
	for {
		last := t.Mips[len(t.Mips)-1]
		w, h := last.Rect.Dx(), last.Rect.Dy()
		if w == 1 && h == 1 {
			break
		}
		t.Mips = append(t.Mips, halve(last))
	}
	if maxSide > 0 {
		for len(t.Mips) > 1 && (t.Mips[0].Rect.Dx() > maxSide || t.Mips[0].Rect.Dy() > maxSide) {
			t.Mips = t.Mips[1:]
		}
	}
	return t
}

// halve makes the next mip map: every pixel is the average of a 2x2 block (weighted by opacity).
func halve(s *image.RGBA) *image.RGBA {
	w, h := s.Rect.Dx(), s.Rect.Dy()
	nw, nh := max(1, w/2), max(1, h/2)
	d := image.NewRGBA(image.Rect(0, 0, nw, nh))
	halveRect(s, d, image.Rect(0, 0, nw, nh))
	return d
}

// halveRect recomputes the pixels of d inside r from the next larger mip map s.
func halveRect(s, d *image.RGBA, r image.Rectangle) {
	w, h := s.Rect.Dx(), s.Rect.Dy()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			var cr, cg, cb, ca, n uint32
			for j := 0; j < 2; j++ {
				for i := 0; i < 2; i++ {
					sx, sy := min(w-1, x*2+i), min(h-1, y*2+j)
					o := sy*s.Stride + sx*4
					pa := uint32(s.Pix[o+3])
					cr += uint32(s.Pix[o]) * pa
					cg += uint32(s.Pix[o+1]) * pa
					cb += uint32(s.Pix[o+2]) * pa
					ca += pa
					n++
				}
			}
			o := y*d.Stride + x*4
			if ca > 0 {
				d.Pix[o], d.Pix[o+1], d.Pix[o+2] = uint8(cr/ca), uint8(cg/ca), uint8(cb/ca)
			} else {
				d.Pix[o], d.Pix[o+1], d.Pix[o+2] = 0, 0, 0
			}
			d.Pix[o+3] = uint8(ca / n)
		}
	}
}

// UpdateRegion copies the pixels of src inside r (picture pixels) into the largest picture and refreshes the
// smaller copies, so a picture that is being painted on can be drawn at once. It does nothing unless the picture
// is held at full size (it was not shrunk) and src has the same size.
func (t *Texture) UpdateRegion(src *image.NRGBA, r image.Rectangle) {
	m0 := t.Mips[0]
	if src.Rect.Dx() != m0.Rect.Dx() || src.Rect.Dy() != m0.Rect.Dy() {
		return
	}
	r = r.Intersect(image.Rect(0, 0, m0.Rect.Dx(), m0.Rect.Dy()))
	if r.Empty() {
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(m0.Pix[y*m0.Stride+r.Min.X*4:y*m0.Stride+r.Max.X*4], src.Pix[y*src.Stride+r.Min.X*4:y*src.Stride+r.Max.X*4])
	}
	for l := 1; l < len(t.Mips); l++ {
		// the pixels of this level that read from the changed ones, one pixel wider to be safe
		r = image.Rect(r.Min.X/2, r.Min.Y/2, (r.Max.X+1)/2, (r.Max.Y+1)/2).Intersect(t.Mips[l].Rect)
		if r.Empty() {
			break
		}
		halveRect(t.Mips[l-1], t.Mips[l], r)
	}
}

func (t *Texture) Width() int  { return t.Mips[0].Rect.Dx() }
func (t *Texture) Height() int { return t.Mips[0].Rect.Dy() }

// Sample reads the picture at (u, v) (v grows downwards here; the picture repeats) from the mip map nearest to
// the given size in pixels.
func (t *Texture) Sample(u, v float32, size int) Color {
	l := 0
	for l < len(t.Mips)-1 && t.Mips[l].Rect.Dx() > size && t.Mips[l].Rect.Dy() > size {
		l++
	}
	m := t.Mips[l]
	w, h := m.Rect.Dx(), m.Rect.Dy()
	fu := float64(u) - math.Floor(float64(u))
	fv := float64(v) - math.Floor(float64(v))
	x, y := min(w-1, int(fu*float64(w))), min(h-1, int(fv*float64(h)))
	o := y*m.Stride + x*4
	return Color{m.Pix[o], m.Pix[o+1], m.Pix[o+2], m.Pix[o+3]}
}

// FillTriangleTex fills a triangle with a picture. Each corner has a window position and a place in the
// picture (u across, v down, 0..1, repeating). light is a brightness factor in 1/256ths (256 keeps the colors);
// a tint with some alpha is blended over the picture. Partly see-through pixels are blended over what is already drawn. The picture is mapped without perspective, which is exact
// for the straight and Orbit views of this editor (both are parallel projections).
func (c *Canvas) FillTriangleTex(x0, y0, u0, v0, x1, y1, u1, v1, x2, y2, u2, v2 float32, t *Texture, light int, tint Color) {
	if c.Skip || t == nil || len(t.Mips) == 0 {
		return
	}
	det := (x1-x0)*(y2-y0) - (x2-x0)*(y1-y0)
	if det > -1e-6 && det < 1e-6 {
		return
	}
	inv := 1 / det
	// the picture position is a plane over the window: u = ru + dudx*(x-rx) + dudy*(y-ry)
	shiftU := float32(math.Floor(float64(min(u0, min(u1, u2)))))
	shiftV := float32(math.Floor(float64(min(v0, min(v1, v2)))))
	u0, u1, u2 = u0-shiftU, u1-shiftU, u2-shiftU
	v0, v1, v2 = v0-shiftV, v1-shiftV, v2-shiftV
	dudx := ((u1-u0)*(y2-y0) - (u2-u0)*(y1-y0)) * inv
	dudy := ((u2-u0)*(x1-x0) - (u1-u0)*(x2-x0)) * inv
	dvdx := ((v1-v0)*(y2-y0) - (v2-v0)*(y1-y0)) * inv
	dvdy := ((v2-v0)*(x1-x0) - (v1-v0)*(x2-x0)) * inv
	rx, ry, ru, rv := x0, y0, u0, v0
	w0, h0 := float32(t.Mips[0].Rect.Dx()), float32(t.Mips[0].Rect.Dy())
	rho := float32(math.Max(math.Hypot(float64(dudx*w0), float64(dvdx*h0)), math.Hypot(float64(dudy*w0), float64(dvdy*h0))))
	lvl := 0
	for rho >= 1.5 && lvl < len(t.Mips)-1 {
		rho /= 2
		lvl++
	}
	m := t.Mips[lvl]
	mw, mh := m.Rect.Dx(), m.Rect.Dy()
	fw, fh := float32(mw), float32(mh)
	if y1 < y0 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	if y2 < y0 {
		x0, y0, x2, y2 = x2, y2, x0, y0
	}
	if y2 < y1 {
		x1, y1, x2, y2 = x2, y2, x1, y1
	}
	cl := c.clip
	ymin := int(ceilf(y0 - 0.5))
	ymax := int(ceilf(y2-0.5)) - 1
	if ymin < cl.Min.Y {
		ymin = cl.Min.Y
	}
	if ymax >= cl.Max.Y {
		ymax = cl.Max.Y - 1
	}
	if ymin > ymax {
		return
	}
	pix, stride := c.Img.Pix, c.Img.Stride
	tp, ts := m.Pix, m.Stride
	ta := int(tint.A)
	for y := ymin; y <= ymax; y++ {
		fy := float32(y) + 0.5
		xa := x0 + (x2-x0)*(fy-y0)/(y2-y0)
		var xb float32
		if fy < y1 {
			if y1 == y0 {
				xb = x1
			} else {
				xb = x0 + (x1-x0)*(fy-y0)/(y1-y0)
			}
		} else {
			if y2 == y1 {
				xb = x1
			} else {
				xb = x1 + (x2-x1)*(fy-y1)/(y2-y1)
			}
		}
		if xa > xb {
			xa, xb = xb, xa
		}
		xs := int(ceilf(xa - 0.5))
		xe := int(ceilf(xb-0.5)) - 1
		if xs < cl.Min.X {
			xs = cl.Min.X
		}
		if xe >= cl.Max.X {
			xe = cl.Max.X - 1
		}
		if xs > xe {
			continue
		}
		px := float32(xs) + 0.5
		su := (ru + dudx*(px-rx) + dudy*(fy-ry)) * fw
		sv := (rv + dvdx*(px-rx) + dvdy*(fy-ry)) * fh
		dsu, dsv := dudx*fw, dvdx*fh
		o := y*stride + xs*4
		for x := xs; x <= xe; x++ {
			iu, iv := int(su), int(sv)
			if su < 0 {
				iu = 0 // only rounding noise at the very edge of the triangle can be below zero
			}
			if sv < 0 {
				iv = 0
			}
			iu %= mw
			iv %= mh
			p := (iv*ts + iu*4)
			su += dsu
			sv += dsv
			al := int(tp[p+3])
			if al == 0 {
				o += 4
				continue
			}
			if c.zbuf != nil {
				zi := y*c.zw + x
				z := c.za + c.zdx*(float32(x)+0.5) + c.zdy*fy
				if z < c.zbuf[zi]-c.zeps {
					o += 4
					continue
				}
				c.zbuf[zi] = z
			}
			r, g, b := int(tp[p])*light>>8, int(tp[p+1])*light>>8, int(tp[p+2])*light>>8
			if ta > 0 {
				r = (r*(255-ta) + int(tint.R)*ta) / 255
				g = (g*(255-ta) + int(tint.G)*ta) / 255
				b = (b*(255-ta) + int(tint.B)*ta) / 255
			}
			if r > 255 {
				r = 255
			}
			if g > 255 {
				g = 255
			}
			if b > 255 {
				b = 255
			}
			if al < 255 {
				// partly see-through (a soft edge, or a faded brush stroke): blend over what is behind
				r = (r*al + int(pix[o])*(255-al)) / 255
				g = (g*al + int(pix[o+1])*(255-al)) / 255
				b = (b*al + int(pix[o+2])*(255-al)) / 255
			}
			pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r), uint8(g), uint8(b), 255
			o += 4
		}
	}
}
