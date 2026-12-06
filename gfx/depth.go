package gfx

import "image"

// Depth testing for triangle fills. The Orbit view normally paints faces from the farthest to the nearest, which is
// wrong where big faces cross or wrap round each other. While a turntable is recorded the fills compare depth per
// pixel instead: turn it on with SetDepth, tell each triangle its depth plane with DepthPlane, and switch it off with
// SetDepth(nil, 0).

// SetDepth makes FillTriangle and FillTriangleTex compare depth with buf (w floats per row, one per pixel of the
// canvas; bigger is nearer). A nil buf turns the test off.
func (c *Canvas) SetDepth(buf []float32, w int) { c.zbuf, c.zw = buf, w }

// DepthPlane sets the depth of the next triangle: z = a + dx*x + dy*y at pixel centers.
func (c *Canvas) DepthPlane(a, dx, dy float32) {
	c.za, c.zdx, c.zdy = a, dx, dy
	// Two faces that meet at an edge have the same depth there up to rounding, which would let the one drawn
	// first win along the edge by chance (a dotted line). Within the rounding noise the one drawn last wins.
	w := float32(c.zw)
	c.zeps = 6e-7 * (abs32f(a) + abs32f(dx)*w + abs32f(dy)*w)
}

// ClearDepth empties the depth buffer inside r (nothing drawn yet there).
func (c *Canvas) ClearDepth(r image.Rectangle) {
	if c.zbuf == nil {
		return
	}
	r = r.Intersect(c.Img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := c.zbuf[y*c.zw+r.Min.X : y*c.zw+r.Max.X]
		for i := range row {
			row[i] = -3.4e38
		}
	}
}

// spanZ fills one row of a triangle, keeping only pixels that are nearer than what is there.
func (c *Canvas) spanZ(y, xs, xe int, col Color) {
	pix, stride := c.Img.Pix, c.Img.Stride
	fy := float32(y) + 0.5
	base := c.za + c.zdy*fy
	a, ia := uint32(col.A), 255-uint32(col.A)
	for x := xs; x <= xe; x++ {
		zi := y*c.zw + x
		z := base + c.zdx*(float32(x)+0.5)
		if z < c.zbuf[zi]-c.zeps {
			continue
		}
		c.zbuf[zi] = z
		o := y*stride + x*4
		if col.A == 255 {
			pix[o], pix[o+1], pix[o+2], pix[o+3] = col.R, col.G, col.B, 255
			continue
		}
		pix[o] = uint8((uint32(col.R)*a + uint32(pix[o])*ia + 127) / 255)
		pix[o+1] = uint8((uint32(col.G)*a + uint32(pix[o+1])*ia + 127) / 255)
		pix[o+2] = uint8((uint32(col.B)*a + uint32(pix[o+2])*ia + 127) / 255)
		pix[o+3] = 255
	}
}

// LineZ draws a one pixel line, but only where it is not hidden behind something nearer: the line's depth is the
// plane set by DepthPlane plus bias. It does not change the depth buffer.
func (c *Canvas) LineZ(x0, y0, x1, y1 float32, col Color, bias float32) {
	if c.zbuf == nil {
		c.LineFast(x0, y0, x1, y1, col)
		return
	}
	if c.Skip {
		return
	}
	dx, dy := x1-x0, y1-y0
	n := int(max(abs32f(dx), abs32f(dy))) + 1
	if n > 8192 {
		return
	}
	cl := c.clip
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		x, y := int(x0+dx*t), int(y0+dy*t)
		if x < cl.Min.X || x >= cl.Max.X || y < cl.Min.Y || y >= cl.Max.Y {
			continue
		}
		z := c.za + c.zdx*(float32(x)+0.5) + c.zdy*(float32(y)+0.5) + bias
		if z <= c.zbuf[y*c.zw+x] {
			continue
		}
		o := y*c.Img.Stride + x*4
		c.Img.Pix[o], c.Img.Pix[o+1], c.Img.Pix[o+2], c.Img.Pix[o+3] = col.R, col.G, col.B, 255
	}
}

func abs32f(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
