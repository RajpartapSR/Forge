package gfx

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// Canvas is a software drawing surface with a clip rectangle.
type Canvas struct {
	// Skip turns every draw call into a no-op (used to run UI logic only).
	Skip    bool
	Img     *image.RGBA
	clip    image.Rectangle
	stack   []image.Rectangle
	ras     vector.Rasterizer
	cache   map[imgKey]*image.RGBA
	masks   map[maskKey]*image.Alpha
	fastBuf []uint8 // scratch picture for DrawImageRoundedFast

	zbuf         []float32 // optional depth test for triangle fills (depth.go)
	zw           int
	za, zdx, zdy float32
	zeps         float32 // depth noise: a pixel this close to what is there counts as a tie, and the later face wins
}

type imgKey struct {
	src  *image.RGBA
	w, h int
}

type maskKey struct{ w, h, r int }

func NewCanvas(w, h int) *Canvas {
	c := &Canvas{cache: map[imgKey]*image.RGBA{}, masks: map[maskKey]*image.Alpha{}}
	c.Resize(w, h)
	return c
}

func (c *Canvas) Resize(w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if c.Img == nil || c.Img.Bounds().Dx() != w || c.Img.Bounds().Dy() != h {
		c.Img = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	c.clip = c.Img.Bounds()
	c.stack = c.stack[:0]
}

func (c *Canvas) Width() int  { return c.Img.Bounds().Dx() }
func (c *Canvas) Height() int { return c.Img.Bounds().Dy() }

// PushClip intersects the clip with r; PopClip restores it.
func (c *Canvas) PushClip(r image.Rectangle) {
	c.stack = append(c.stack, c.clip)
	c.clip = c.clip.Intersect(r)
}

func (c *Canvas) PopClip() {
	n := len(c.stack)
	if n == 0 {
		return
	}
	c.clip = c.stack[n-1]
	c.stack = c.stack[:n-1]
}

func (c *Canvas) Clip() image.Rectangle { return c.clip }

// ResetClip lets drawing reach the whole canvas again.
func (c *Canvas) ResetClip() {
	c.clip = c.Img.Bounds()
	c.stack = c.stack[:0]
}

func (c *Canvas) Clear(col Color) {
	c.clip = c.Img.Bounds()
	c.stack = c.stack[:0]
	c.FillRect(c.Img.Bounds(), col)
}

// FillRect fills an integer rectangle (blended when the color is translucent).
func (c *Canvas) FillRect(r image.Rectangle, col Color) {
	if c.Skip {
		return
	}
	r = r.Intersect(c.clip)
	if r.Empty() || col.A == 0 {
		return
	}
	pix, stride := c.Img.Pix, c.Img.Stride
	if col.A == 255 {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			o := y*stride + r.Min.X*4
			for x := r.Min.X; x < r.Max.X; x++ {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = col.R, col.G, col.B, 255
				o += 4
			}
		}
		return
	}
	a := uint32(col.A)
	ia := 255 - a
	pr, pg, pb := uint32(col.R)*a, uint32(col.G)*a, uint32(col.B)*a
	for y := r.Min.Y; y < r.Max.Y; y++ {
		o := y*stride + r.Min.X*4
		for x := r.Min.X; x < r.Max.X; x++ {
			pix[o] = uint8((pr + uint32(pix[o])*ia + 127) / 255)
			pix[o+1] = uint8((pg + uint32(pix[o+1])*ia + 127) / 255)
			pix[o+2] = uint8((pb + uint32(pix[o+2])*ia + 127) / 255)
			pix[o+3] = 255
			o += 4
		}
	}
}

func (c *Canvas) FillRectF(x, y, w, h float32, col Color) {
	c.FillRect(image.Rect(round(x), round(y), round(x+w), round(y+h)), col)
}

func round(f float32) int {
	if f < 0 {
		return -int(-f + 0.5)
	}
	return int(f + 0.5)
}

// HLine / VLine draw 1 device pixel (or w) thick axis aligned lines.
func (c *Canvas) HLine(x0, x1, y int, col Color) { c.FillRect(image.Rect(x0, y, x1, y+1), col) }
func (c *Canvas) VLine(x, y0, y1 int, col Color) { c.FillRect(image.Rect(x, y0, x+1, y1), col) }

// ---------------------------------------------------------------- paths

// Path collects a vector outline for fill/stroke.
type Path struct {
	ops []pathOp
}

type pathOp struct {
	kind int // 0 move,1 line,2 cubic,3 close
	p    [6]float32
}

func (p *Path) Reset() { p.ops = p.ops[:0] }
func (p *Path) Move(x, y float32) {
	p.ops = append(p.ops, pathOp{kind: 0, p: [6]float32{x, y}})
}
func (p *Path) Line(x, y float32) {
	p.ops = append(p.ops, pathOp{kind: 1, p: [6]float32{x, y}})
}
func (p *Path) Cubic(x1, y1, x2, y2, x, y float32) {
	p.ops = append(p.ops, pathOp{kind: 2, p: [6]float32{x1, y1, x2, y2, x, y}})
}
func (p *Path) Close() { p.ops = append(p.ops, pathOp{kind: 3}) }

func (p *Path) bounds() (minx, miny, maxx, maxy float32) {
	minx, miny, maxx, maxy = 1e30, 1e30, -1e30, -1e30
	add := func(x, y float32) {
		if x < minx {
			minx = x
		}
		if x > maxx {
			maxx = x
		}
		if y < miny {
			miny = y
		}
		if y > maxy {
			maxy = y
		}
	}
	for _, o := range p.ops {
		switch o.kind {
		case 0, 1:
			add(o.p[0], o.p[1])
		case 2:
			add(o.p[0], o.p[1])
			add(o.p[2], o.p[3])
			add(o.p[4], o.p[5])
		}
	}
	return
}

// FillPath fills the path with anti-aliasing. Opposite windings cut holes.
func (c *Canvas) FillPath(p *Path, col Color) {
	if c.Skip {
		return
	}
	if len(p.ops) == 0 || col.A == 0 {
		return
	}
	minx, miny, maxx, maxy := p.bounds()
	bb := image.Rect(int(floor(minx))-1, int(floor(miny))-1, int(floor(maxx))+2, int(floor(maxy))+2).Intersect(c.clip)
	if bb.Empty() {
		return
	}
	ox, oy := float32(bb.Min.X), float32(bb.Min.Y)
	c.ras.Reset(bb.Dx(), bb.Dy())
	for _, o := range p.ops {
		switch o.kind {
		case 0:
			c.ras.MoveTo(o.p[0]-ox, o.p[1]-oy)
		case 1:
			c.ras.LineTo(o.p[0]-ox, o.p[1]-oy)
		case 2:
			c.ras.CubeTo(o.p[0]-ox, o.p[1]-oy, o.p[2]-ox, o.p[3]-oy, o.p[4]-ox, o.p[5]-oy)
		case 3:
			c.ras.ClosePath()
		}
	}
	c.ras.Draw(c.Img, bb, image.NewUniform(color.NRGBA{col.R, col.G, col.B, col.A}), image.Point{})
}

func floor(f float32) float32 {
	i := float32(int(f))
	if i > f {
		i--
	}
	return i
}

var kappa float32 = 0.5522847498

func (p *Path) RoundRect(x, y, w, h, r float32) {
	if r > w/2 {
		r = w / 2
	}
	if r > h/2 {
		r = h / 2
	}
	if r <= 0 {
		p.Move(x, y)
		p.Line(x+w, y)
		p.Line(x+w, y+h)
		p.Line(x, y+h)
		p.Close()
		return
	}
	k := r * kappa
	p.Move(x+r, y)
	p.Line(x+w-r, y)
	p.Cubic(x+w-r+k, y, x+w, y+r-k, x+w, y+r)
	p.Line(x+w, y+h-r)
	p.Cubic(x+w, y+h-r+k, x+w-r+k, y+h, x+w-r, y+h)
	p.Line(x+r, y+h)
	p.Cubic(x+r-k, y+h, x, y+h-r+k, x, y+h-r)
	p.Line(x, y+r)
	p.Cubic(x, y+r-k, x+r-k, y, x+r, y)
	p.Close()
}

// RoundRectCorners is a rectangle whose four corners have their own radii (top left, top right, bottom right, bottom left;
// 0 is a square corner).
func (p *Path) RoundRectCorners(x, y, w, h, tl, tr, br, bl float32) {
	lim := func(r float32) float32 {
		if m := minf32(w, h) / 2; r > m {
			r = m
		}
		if r < 0 {
			r = 0
		}
		return r
	}
	tl, tr, br, bl = lim(tl), lim(tr), lim(br), lim(bl)
	p.Move(x+tl, y)
	p.Line(x+w-tr, y)
	if tr > 0 {
		k := tr * kappa
		p.Cubic(x+w-tr+k, y, x+w, y+tr-k, x+w, y+tr)
	}
	p.Line(x+w, y+h-br)
	if br > 0 {
		k := br * kappa
		p.Cubic(x+w, y+h-br+k, x+w-br+k, y+h, x+w-br, y+h)
	}
	p.Line(x+bl, y+h)
	if bl > 0 {
		k := bl * kappa
		p.Cubic(x+bl-k, y+h, x, y+h-bl+k, x, y+h-bl)
	}
	p.Line(x, y+tl)
	if tl > 0 {
		k := tl * kappa
		p.Cubic(x, y+tl-k, x+tl-k, y, x+tl, y)
	}
	p.Close()
}

func (p *Path) Circle(cx, cy, r float32) {
	k := r * kappa
	p.Move(cx+r, cy)
	p.Cubic(cx+r, cy+k, cx+k, cy+r, cx, cy+r)
	p.Cubic(cx-k, cy+r, cx-r, cy+k, cx-r, cy)
	p.Cubic(cx-r, cy-k, cx-k, cy-r, cx, cy-r)
	p.Cubic(cx+k, cy-r, cx+r, cy-k, cx+r, cy)
	p.Close()
}

var scratch Path

func (c *Canvas) FillRoundRect(x, y, w, h, r float32, col Color) {
	if r <= 0 && col.A == 255 {
		c.FillRectF(x, y, w, h, col)
		return
	}
	scratch.Reset()
	scratch.RoundRect(x, y, w, h, r)
	c.FillPath(&scratch, col)
}

// FillRoundRectCorners fills a rectangle whose corners have their own radii (top left, top right, bottom right, bottom
// left).
func (c *Canvas) FillRoundRectCorners(x, y, w, h float32, r [4]float32, col Color) {
	if r == [4]float32{} && col.A == 255 {
		c.FillRectF(x, y, w, h, col)
		return
	}
	scratch.Reset()
	scratch.RoundRectCorners(x, y, w, h, r[0], r[1], r[2], r[3])
	c.FillPath(&scratch, col)
}

// StrokeRoundRectCorners draws an inside border of the given width on such a rectangle.
func (c *Canvas) StrokeRoundRectCorners(x, y, w, h float32, r [4]float32, width float32, col Color) {
	scratch.Reset()
	scratch.RoundRectCorners(x, y, w, h, r[0], r[1], r[2], r[3])
	iw, ih := w-2*width, h-2*width
	if iw > 0 && ih > 0 {
		var in Path
		var ir [4]float32
		for i, v := range r {
			if ir[i] = v - width; ir[i] < 0 {
				ir[i] = 0
			}
		}
		in.RoundRectCorners(x+width, y+width, iw, ih, ir[0], ir[1], ir[2], ir[3])
		rev := reversePath(&in)
		scratch.ops = append(scratch.ops, rev.ops...)
	}
	c.FillPath(&scratch, col)
}

// StrokeRoundRect draws an inside border of the given width.
func (c *Canvas) StrokeRoundRect(x, y, w, h, r, width float32, col Color) {
	scratch.Reset()
	scratch.RoundRect(x, y, w, h, r)
	// inner path with opposite winding (draw counter-clockwise)
	iw, ih, ir := w-2*width, h-2*width, r-width
	if ir < 0 {
		ir = 0
	}
	if iw > 0 && ih > 0 {
		var in Path
		in.RoundRect(x+width, y+width, iw, ih, ir)
		// reverse orientation by building mirrored order
		rev := reversePath(&in)
		scratch.ops = append(scratch.ops, rev.ops...)
	}
	c.FillPath(&scratch, col)
}

func reversePath(p *Path) *Path {
	// Mirror horizontally around the path's own center and reverse winding:
	// simplest robust way for rounded rects is to flip x coordinates, which
	// inverts the orientation of every contour.
	minx, _, maxx, _ := p.bounds()
	out := &Path{}
	for _, o := range p.ops {
		n := o
		for i := 0; i+1 < 6; i += 2 {
			n.p[i] = minx + maxx - o.p[i]
		}
		out.ops = append(out.ops, n)
	}
	return out
}

func (c *Canvas) FillCircle(cx, cy, r float32, col Color) {
	scratch.Reset()
	scratch.Circle(cx, cy, r)
	c.FillPath(&scratch, col)
}

// Line draws an anti-aliased line with round caps.
func (c *Canvas) Line(x0, y0, x1, y1, width float32, col Color) {
	// a long slanting line has a huge box round it, and the vector rasterizer pays for the whole box: walk the
	// strip along the line instead
	if dx, dy := x1-x0, y1-y0; dx*dy != 0 && (dx*dy > 4000 || dx*dy < -4000) && width < 24 {
		c.lineStrip(x0, y0, x1, y1, width/2, col)
		return
	}
	scratch.Reset()
	addSegment(&scratch, x0, y0, x1, y1, width/2, true)
	c.FillPath(&scratch, col)
}

// addSegment appends a counter-clockwise quad (and optional round caps).
func addSegment(p *Path, x0, y0, x1, y1, hw float32, caps bool) {
	dx, dy := x1-x0, y1-y0
	l := sqrt(dx*dx + dy*dy)
	if l < 1e-4 {
		if caps {
			p.Circle(x0, y0, hw)
		}
		return
	}
	nx, ny := -dy/l*hw, dx/l*hw
	p.Move(x0+nx, y0+ny)
	p.Line(x1+nx, y1+ny)
	p.Line(x1-nx, y1-ny)
	p.Line(x0-nx, y0-ny)
	p.Close()
	if caps {
		p.Circle(x0, y0, hw)
		p.Circle(x1, y1, hw)
	}
}

func sqrt(f float32) float32 {
	if f <= 0 {
		return 0
	}
	x := f
	for i := 0; i < 12; i++ {
		x = 0.5 * (x + f/x)
		if i == 0 && x > 1e18 {
			break
		}
	}
	return x
}

// ---------------------------------------------------------------- triangles

// FillTriangle fills a triangle without anti-aliasing (translucent colors blend over what is there) (fast path used
// by the model editors where thousands of faces are drawn per frame).
func (c *Canvas) FillTriangle(x0, y0, x1, y1, x2, y2 float32, col Color) {
	if c.Skip {
		return
	}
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
	for y := ymin; y <= ymax; y++ {
		fy := float32(y) + 0.5
		// long edge 0->2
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
		if c.zbuf != nil {
			c.spanZ(y, xs, xe, col)
			continue
		}
		o := y*stride + xs*4
		if col.A == 255 {
			for x := xs; x <= xe; x++ {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = col.R, col.G, col.B, 255
				o += 4
			}
			continue
		}
		a, ia := uint32(col.A), 255-uint32(col.A)
		for x := xs; x <= xe; x++ {
			pix[o] = uint8((uint32(col.R)*a + uint32(pix[o])*ia + 127) / 255)
			pix[o+1] = uint8((uint32(col.G)*a + uint32(pix[o+1])*ia + 127) / 255)
			pix[o+2] = uint8((uint32(col.B)*a + uint32(pix[o+2])*ia + 127) / 255)
			pix[o+3] = 255
			o += 4
		}
	}
}

func ceilf(f float32) float32 {
	i := float32(int(f))
	if i < f {
		i++
	}
	return i
}

// ---------------------------------------------------------------- images

// DrawImage scales src into r (cached per size) and blends it over the canvas.
func (c *Canvas) DrawImage(src *image.RGBA, r image.Rectangle) {
	if c.Skip {
		return
	}
	r2 := r.Intersect(c.clip)
	if r2.Empty() {
		return
	}
	k := imgKey{src, r.Dx(), r.Dy()}
	sc := c.cache[k]
	if sc == nil {
		sc = image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		xdraw.CatmullRom.Scale(sc, sc.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		if len(c.cache) > 64 {
			c.cache = map[imgKey]*image.RGBA{}
		}
		c.cache[k] = sc
	}
	draw.Draw(c.Img, r2, sc, image.Point{r2.Min.X - r.Min.X, r2.Min.Y - r.Min.Y}, draw.Over)
}

// DrawImageRounded is DrawImage with rounded corners.
func (c *Canvas) DrawImageRounded(src *image.RGBA, r image.Rectangle, radius int) {
	c.DrawImageRoundedAlpha(src, r, radius, 255)
}

// DrawImageRoundedAlpha is DrawImageRounded drawn at the given opacity (0..255).
func (c *Canvas) DrawImageRoundedAlpha(src *image.RGBA, r image.Rectangle, radius int, alpha uint8) {
	if alpha == 0 {
		return
	}
	if c.Skip {
		return
	}
	r2 := r.Intersect(c.clip)
	if r2.Empty() {
		return
	}
	k := imgKey{src, r.Dx(), r.Dy()}
	sc := c.cache[k]
	if sc == nil {
		sc = image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		xdraw.CatmullRom.Scale(sc, sc.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		if len(c.cache) > 64 {
			c.cache = map[imgKey]*image.RGBA{}
		}
		c.cache[k] = sc
	}
	mk := maskKey{r.Dx(), r.Dy(), radius}
	m := c.masks[mk]
	if m == nil {
		m = image.NewAlpha(image.Rect(0, 0, r.Dx(), r.Dy()))
		var ras vector.Rasterizer
		ras.Reset(r.Dx(), r.Dy())
		var p Path
		p.RoundRect(0, 0, float32(r.Dx()), float32(r.Dy()), float32(radius))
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
		c.masks[mk] = m
	}
	sp := image.Point{r2.Min.X - r.Min.X, r2.Min.Y - r.Min.Y}
	if alpha < 255 {
		if len(c.masks) > 64 {
			c.masks = map[maskKey]*image.Alpha{}
		}
		t := image.NewRGBA(sc.Bounds()) // premultiplied, so every channel scales together
		for i, v := range sc.Pix {
			t.Pix[i] = uint8(uint16(v) * uint16(alpha) / 255)
		}
		sc = t
	}
	draw.DrawMask(c.Img, r2, sc, sp, m, sp, draw.Over)
}

// LineFast draws a 1 device pixel, non anti-aliased line (Bresenham, clipped).
// It is used for mesh edges, where thousands of segments are drawn per frame.
func (c *Canvas) LineFast(x0, y0, x1, y1 float32, col Color) {
	if c.Skip || col.A == 0 {
		return
	}
	cl := c.clip
	// trivial reject when the segment lies fully outside the clip on one side
	if (x0 < float32(cl.Min.X) && x1 < float32(cl.Min.X)) || (x0 >= float32(cl.Max.X) && x1 >= float32(cl.Max.X)) ||
		(y0 < float32(cl.Min.Y) && y1 < float32(cl.Min.Y)) || (y0 >= float32(cl.Max.Y) && y1 >= float32(cl.Max.Y)) {
		return
	}
	ix0, iy0, ix1, iy1 := int(floorf(x0)), int(floorf(y0)), int(floorf(x1)), int(floorf(y1))
	dx, dy := ix1-ix0, iy1-iy0
	sx, sy := 1, 1
	if dx < 0 {
		dx, sx = -dx, -1
	}
	if dy < 0 {
		dy, sy = -dy, -1
	}
	if dx > 20000 || dy > 20000 { // absurd zoom levels: skip rather than spin
		return
	}
	pix, stride := c.Img.Pix, c.Img.Stride
	a := uint32(col.A)
	ia := 255 - a
	err := dx - dy
	for {
		if ix0 >= cl.Min.X && ix0 < cl.Max.X && iy0 >= cl.Min.Y && iy0 < cl.Max.Y {
			o := iy0*stride + ix0*4
			if a == 255 {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = col.R, col.G, col.B, 255
			} else {
				pix[o] = uint8((uint32(col.R)*a + uint32(pix[o])*ia + 127) / 255)
				pix[o+1] = uint8((uint32(col.G)*a + uint32(pix[o+1])*ia + 127) / 255)
				pix[o+2] = uint8((uint32(col.B)*a + uint32(pix[o+2])*ia + 127) / 255)
				pix[o+3] = 255
			}
		}
		if ix0 == ix1 && iy0 == iy1 {
			return
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			ix0 += sx
		}
		if e2 < dx {
			err += dx
			iy0 += sy
		}
	}
}

func floorf(f float32) float32 {
	i := float32(int(f))
	if i > f {
		i--
	}
	return i
}

// DrawImageRoundedFast is DrawImageRoundedAlpha for pictures whose size changes in every frame (an animation).
// It scales with a quick filter and cuts the corners with a little arithmetic, and it remembers nothing, so
// there is no cache to rebuild with each new size.
func (c *Canvas) DrawImageRoundedFast(src *image.RGBA, r image.Rectangle, radius int, alpha uint8) {
	if alpha == 0 || c.Skip || r.Dx() < 1 || r.Dy() < 1 {
		return
	}
	r2 := r.Intersect(c.clip)
	if r2.Empty() {
		return
	}
	w, h := r.Dx(), r.Dy()
	need := w * h * 4
	if cap(c.fastBuf) < need {
		c.fastBuf = make([]uint8, need)
	}
	sc := &image.RGBA{Pix: c.fastBuf[:need], Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	xdraw.ApproxBiLinear.Scale(sc, sc.Bounds(), src, src.Bounds(), xdraw.Src, nil)
	rad := float32(radius)
	if m := float32(minInt(w, h)) / 2; rad > m {
		rad = m
	}
	al := float32(alpha) / 255
	for y := 0; y < h; y++ {
		row := sc.Pix[y*sc.Stride : y*sc.Stride+w*4]
		cy := float32(y) + 0.5
		dy := float32(0)
		if cy < rad {
			dy = rad - cy
		} else if cy > float32(h)-rad {
			dy = cy - (float32(h) - rad)
		}
		for x := 0; x < w; x++ {
			f := al
			if dy > 0 || alpha < 255 || rad > 0 {
				cx := float32(x) + 0.5
				dx := float32(0)
				if cx < rad {
					dx = rad - cx
				} else if cx > float32(w)-rad {
					dx = cx - (float32(w) - rad)
				}
				if dx > 0 && dy > 0 {
					d := float32(math.Sqrt(float64(dx*dx + dy*dy)))
					cov := rad - d + 0.5
					if cov <= 0 {
						f = 0
					} else if cov < 1 {
						f *= cov
					}
				}
			}
			if f < 1 {
				o := x * 4
				row[o] = uint8(float32(row[o])*f + 0.5)
				row[o+1] = uint8(float32(row[o+1])*f + 0.5)
				row[o+2] = uint8(float32(row[o+2])*f + 0.5)
				row[o+3] = uint8(float32(row[o+3])*f + 0.5)
			}
		}
	}
	sp := image.Point{r2.Min.X - r.Min.X, r2.Min.Y - r.Min.Y}
	draw.Draw(c.Img, r2, sc, sp, draw.Over)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// lineStrip draws an anti-aliased line with round ends by looking only at the pixels near it: each pixel is
// covered by how far it lies inside half the width from the segment.
func (c *Canvas) lineStrip(x0, y0, x1, y1, hw float32, col Color) {
	if c.Skip || col.A == 0 {
		return
	}
	cl := c.clip
	// the line is walked along its longer direction; swap turns x and y round so the code is written once
	swap := absf(y1-y0) > absf(x1-x0)
	if swap {
		x0, y0, x1, y1 = y0, x0, y1, x1
	}
	dx, dy := x1-x0, y1-y0
	l2 := dx*dx + dy*dy
	if l2 < 1e-6 {
		return
	}
	slope := dy / dx
	half := (hw + 1) * sqrt(1+slope*slope)
	f := 0.5 * (absf(dx) + absf(dy)) / sqrt(l2) // half the pixel's size measured across the line
	lo, hi := cl.Min.X, cl.Max.X                // the along-line range that is inside the clip
	clMinA, clMaxA, clMinB, clMaxB := cl.Min.X, cl.Max.X, cl.Min.Y, cl.Max.Y
	if swap {
		clMinA, clMaxA, clMinB, clMaxB = cl.Min.Y, cl.Max.Y, cl.Min.X, cl.Max.X
	}
	lo, hi = clMinA, clMaxA
	xa, xb := minf32(x0, x1)-hw-1, maxf32(x0, x1)+hw+1
	if int(xa) > lo {
		lo = int(xa)
	}
	if int(xb)+1 < hi {
		hi = int(xb) + 1
	}
	pix, stride := c.Img.Pix, c.Img.Stride
	a := float32(col.A) / 255
	for xi := lo; xi < hi; xi++ {
		xc := float32(xi) + 0.5
		yc := y0 + (xc-x0)*slope
		ya, yb := int(yc-half)-1, int(yc+half)+1
		if ya < clMinB {
			ya = clMinB
		}
		if yb > clMaxB {
			yb = clMaxB
		}
		for yi := ya; yi < yb; yi++ {
			px, py := xc-x0, float32(yi)+0.5-y0
			t := (px*dx + py*dy) / l2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			ex, ey := px-t*dx, py-t*dy
			d := sqrt(ex*ex + ey*ey)
			// how much of the pixel's width across the line lies inside the line (the pixel is f wide each side)
			up, dn := d+f, d-f
			if up > hw {
				up = hw
			}
			if dn < -hw {
				dn = -hw
			}
			cov := (up - dn) / (2 * f)
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			al := cov * a
			var o int
			if swap {
				o = xi*stride + yi*4
			} else {
				o = yi*stride + xi*4
			}
			ia := 1 - al
			pix[o] = uint8(float32(col.R)*al + float32(pix[o])*ia + 0.5)
			pix[o+1] = uint8(float32(col.G)*al + float32(pix[o+1])*ia + 0.5)
			pix[o+2] = uint8(float32(col.B)*al + float32(pix[o+2])*ia + 0.5)
			pix[o+3] = 255
		}
	}
}

func absf(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

func minf32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxf32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
