package gfx

import "image"

// BuildMips returns src and then smaller copies, each half the size of the one before (an average of 2x2
// pixels), down to a few pixels. Drawing an image far smaller than it is from the right copy keeps it smooth
// without sampling every pixel.
func BuildMips(src *image.RGBA) []*image.RGBA {
	out := []*image.RGBA{src}
	cur := src
	for {
		w, h := cur.Bounds().Dx()/2, cur.Bounds().Dy()/2
		if w < 4 || h < 4 {
			return out
		}
		next := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			r0 := (2*y)*cur.Stride + 0
			r1 := (2*y+1)*cur.Stride + 0
			o := y * next.Stride
			for x := 0; x < w; x++ {
				for ch := 0; ch < 4; ch++ {
					s := uint32(cur.Pix[r0+8*x+ch]) + uint32(cur.Pix[r0+8*x+4+ch]) + uint32(cur.Pix[r1+8*x+ch]) + uint32(cur.Pix[r1+8*x+4+ch])
					next.Pix[o+4*x+ch] = uint8((s + 2) / 4)
				}
			}
		}
		out = append(out, next)
		cur = next
	}
}

// DrawMipImage draws the image in the rectangle (x0,y0)-(x1,y1), which may reach outside the canvas, at the
// given opacity (0..255), blended over what is already there and cut to the clip. It picks the smallest
// copy that is still at least as large as the drawing and samples it bilinearly. Pixels are premultiplied.
func (c *Canvas) DrawMipImage(mips []*image.RGBA, x0, y0, x1, y1 float32, opacity uint8) {
	if c.Skip || opacity == 0 || len(mips) == 0 || x1 <= x0 || y1 <= y0 {
		return
	}
	dw := x1 - x0
	lv := 0
	for lv+1 < len(mips) && float32(mips[lv+1].Bounds().Dx()) >= dw {
		lv++
	}
	src := mips[lv]
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	// the part of the rectangle that shows on the canvas
	vis := image.Rect(int(floor32(x0)), int(floor32(y0)), int(floor32(x1))+1, int(floor32(y1))+1).Intersect(c.clip)
	if vis.Empty() {
		return
	}
	// per column: the two source columns and the weight of the second (8 bit)
	type tap struct{ a, b, f int }
	cols := make([]tap, vis.Dx())
	fsw := float32(sw)
	for i := range cols {
		u := (float32(vis.Min.X+i)+0.5-x0)/dw*fsw - 0.5
		t := makeTap(u, sw)
		cols[i] = tap{t.a, t.b, t.f}
	}
	dh := y1 - y0
	fsh := float32(sh)
	k := uint32(opacity)
	pix, stride := c.Img.Pix, c.Img.Stride
	for y := vis.Min.Y; y < vis.Max.Y; y++ {
		v := (float32(y)+0.5-y0)/dh*fsh - 0.5
		t := makeTap(v, sh)
		ra, rb := t.a*src.Stride, t.b*src.Stride
		o := y*stride + vis.Min.X*4
		for _, cx := range cols {
			wx := uint32(cx.f)
			wy := uint32(t.f)
			var p [4]uint32
			for ch := 0; ch < 4; ch++ {
				top := uint32(src.Pix[ra+cx.a*4+ch])*(256-wx) + uint32(src.Pix[ra+cx.b*4+ch])*wx
				bot := uint32(src.Pix[rb+cx.a*4+ch])*(256-wx) + uint32(src.Pix[rb+cx.b*4+ch])*wx
				p[ch] = (top*(256-wy) + bot*wy) >> 16
			}
			inv := 255 - p[3]*k/255 // how much of what is underneath shows through
			pix[o] = uint8((uint32(pix[o])*inv + p[0]*k + 127) / 255)
			pix[o+1] = uint8((uint32(pix[o+1])*inv + p[1]*k + 127) / 255)
			pix[o+2] = uint8((uint32(pix[o+2])*inv + p[2]*k + 127) / 255)
			pix[o+3] = 255
			o += 4
		}
	}
}

func floor32(f float32) float32 {
	i := float32(int(f))
	if i > f {
		i--
	}
	return i
}

func makeTap(u float32, n int) (t struct{ a, b, f int }) {
	if u < 0 {
		u = 0
	}
	if u > float32(n-1) {
		u = float32(n - 1)
	}
	a := int(u)
	b := a + 1
	if b > n-1 {
		b = n - 1
	}
	t.a, t.b, t.f = a, b, int((u-float32(a))*256)
	if t.f > 255 {
		t.f = 255
	}
	return
}
