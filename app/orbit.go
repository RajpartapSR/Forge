package app

import (
	"image"
	"math"
	"sort"
	"sync"

	"forge/core"
	"forge/gfx"
)

// The drawing that belongs to the Orbit view: a floor grid, the three axes, the orientation widget and faces
// painted back to front with a little shading so the shape reads as solid.

// drawFloor draws a square grid on the Z = 0 plane around the origin.
func (cv *canvasView) drawFloor(u *UI) {
	vp, th := cv.vp, u.Th
	step := vp.GridStep()
	if step*vp.Scale*cv.sc < 3 {
		return
	}
	const half = 10 // lines on each side of the origin
	c := u.C
	line := func(x0, y0, x1, y1 float32, col gfx.Color) {
		h0, v0, _ := cv.cam.project(x0, y0, 0)
		h1, v1, _ := cv.cam.project(x1, y1, 0)
		c.LineFast(cv.sx(h0), cv.sy(v0), cv.sx(h1), cv.sy(v1), col)
	}
	L := float32(half) * step
	for i := -half; i <= half; i++ {
		col := th.GridMinor
		if i%5 == 0 {
			col = th.GridMajor
		}
		f := float32(i) * step
		line(-L, f, L, f, col)
		line(f, -L, f, L, col)
	}
}

// drawOrbitAxes draws the X, Y and Z axes through the origin, the far half of each one fainter.
func (cv *canvasView) drawOrbitAxes(u *UI) {
	c := u.C
	L := cv.vp.GridStep() * 10
	w := maxf(1, u.Sc)
	for a := 0; a < 3; a++ {
		var p [3]float32
		p[a] = L
		h1, v1, _ := cv.cam.project(p[0], p[1], p[2])
		h0, v0, _ := cv.cam.project(-p[0], -p[1], -p[2])
		col := u.axisColor(a)
		if a == 2 { // Z points up: draw it from the floor
			h0, v0 = 0, 0
		}
		c.Line(cv.sx(h0), cv.sy(v0), cv.sx(h1), cv.sy(v1), w, col.WithAlpha(0xd0))
	}
}

// drawOrbitGizmo is the orientation widget of the Orbit view: three arms that turn with the camera. Clicking the end
// of an arm turns the camera to look along that axis (the + ends look from that side, the small ones from the other).
func (cv *canvasView) drawOrbitGizmo(u *UI, gx, gy, r float32) {
	c, th := u.C, u.Th
	cv.gizmo = [3]float32{gx, gy, r}
	arm := r - u.dp(11)
	dot := u.dp(8.5)
	lf := u.F(7, 11.5)
	ink := gfx.RGB(0x101010)
	type end struct {
		a    int
		h, v float32
		d    float32
		neg  bool
		x, y float32
	}
	var ends []end
	for a := 0; a < 3; a++ {
		var p [3]float32
		p[a] = 1
		h, v, d := cv.cam.project(p[0], p[1], p[2])
		ends = append(ends, end{a: a, h: h, v: v, d: d}, end{a: a, h: -h, v: -v, d: -d, neg: true})
	}
	sort.Slice(ends, func(i, j int) bool { return ends[i].d < ends[j].d }) // far ones first
	for i := range ends {
		ends[i].x, ends[i].y = gx+ends[i].h*arm, gy-ends[i].v*arm
	}
	// the end under the pointer: the nearest one wins where two overlap
	hit := -1
	in := u.In
	if !u.blocked() && !cv.pressing && (u.active == "" || len(u.active) > 3 && u.active[:3] == "gz-") {
		for i := len(ends) - 1; i >= 0; i-- {
			e := ends[i]
			rr := dot
			if e.neg {
				rr = u.dp(7)
			}
			dx, dy := in.MX-e.x, in.MY-e.y
			if dx*dx+dy*dy <= rr*rr && image.Pt(round(in.MX), round(in.MY)).In(c.Clip()) {
				hit = i
				break
			}
		}
	}
	over := in.MX >= gx-r && in.MX <= gx+r && in.MY >= gy-r && in.MY <= gy+r && (in.MX-gx)*(in.MX-gx)+(in.MY-gy)*(in.MY-gy) <= r*r
	bgA := uint8(0x16)
	if over {
		bgA = 0x26
	}
	c.FillCircle(gx, gy, r, th.Text.WithAlpha(bgA))
	for i, e := range ends {
		col := u.axisColor(e.a)
		hot := i == hit
		if e.neg {
			if hot {
				c.FillCircle(e.x, e.y, u.dp(7), col)
				c.Text(lf, "-"+axisNames[e.a], e.x-lf.Width("-"+axisNames[e.a])/2, e.y+(lf.Ascent-lf.Descent)/2, ink)
			} else {
				c.FillCircle(e.x, e.y, u.dp(4.5), col.WithAlpha(0x78))
			}
			continue
		}
		c.Line(gx, gy, e.x, e.y, u.dp(1.6), col)
		if hot {
			c.FillCircle(e.x, e.y, dot+u.dp(2.5), col.WithAlpha(0x70))
		}
		c.FillCircle(e.x, e.y, dot, col)
		c.Text(lf, axisNames[e.a], e.x-lf.Width(axisNames[e.a])/2, e.y+(lf.Ascent-lf.Descent)/2, ink)
	}
	if hit >= 0 {
		e := ends[hit]
		id := "gz-" + axisNames[e.a]
		if e.neg {
			id += "-"
		}
		rr := dot
		if e.neg {
			rr = u.dp(7)
		}
		_, _, clicked := u.behave(id, e.x-rr, e.y-rr, 2*rr, 2*rr, true)
		u.Cursor = CursorHand
		if clicked {
			yaw, pitch := axisViewAngles(e.a, e.neg)
			cv.glideTo(yaw, pitch, in.Now, cv.look == nil || !cv.look.still)
		}
	}
}

// liveDepth is the depth buffer the faces of the viewport are drawn with; one buffer serves every pane in turn.
var (
	liveDepth   []float32
	liveDepthMu sync.Mutex
)

// drawTrianglesOrbit paints the faces from the farthest to the nearest. Faces turned towards the camera are a
// little lighter; selected faces keep the selection color.
func (cv *canvasView) drawTrianglesOrbit(u *UI, m *core.Model, selected pickSet) {
	c, th := u.C, u.Th
	t := cv.toward()
	clean := cv.cleanOn()
	var light [3]float32
	if clean {
		selected = nil
		light = cv.lightDir()
	}
	type item struct {
		id    int
		depth float32
		shade float32
	}
	items := make([]item, 0, len(m.Triangles))
	for id, tr := range m.Triangles {
		if cv.hide.effT[id] {
			continue
		}
		a, b, d := m.Nodes[tr.IDs[0]], m.Nodes[tr.IDs[1]], m.Nodes[tr.IDs[2]]
		if a == nil || b == nil || d == nil {
			continue
		}
		e1 := [3]float32{b.X - a.X, b.Y - a.Y, b.Z - a.Z}
		e2 := [3]float32{d.X - a.X, d.Y - a.Y, d.Z - a.Z}
		n := [3]float32{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
		ln := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])))
		var sh float32
		if ln > 0 {
			sh = abs32(n[0]*t[0]+n[1]*t[1]+n[2]*t[2]) / ln
			if clean { // light the side that faces the viewer
				facing := float32(1)
				if n[0]*t[0]+n[1]*t[1]+n[2]*t[2] < 0 {
					facing = -1
				}
				sh = maxf((n[0]*light[0]+n[1]*light[1]+n[2]*light[2])*facing/ln, 0)
			}
		}
		items = append(items, item{id, (cv.depth(a) + cv.depth(b) + cv.depth(d)) / 3, sh})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].depth != items[j].depth {
			return items[i].depth < items[j].depth
		}
		return items[i].id < items[j].id
	})
	w, h := cv.vp.Width*cv.sc+cv.ox, cv.vp.Height*cv.sc+cv.oy
	selFill := th.FaceFill.Mix(th.Orange, 0.7)
	// Sorting whole faces by their middle cannot get big flat faces right (the top and the side of a cube swap
	// where they meet), so every pixel is compared by depth instead and the order of drawing no longer matters.
	zOn := true
	zbuf := &liveDepth
	if cv.look != nil && cv.look.tt.on {
		zbuf = &cv.look.tt.z // a turntable keeps its own
	} else {
		liveDepthMu.Lock()
		defer liveDepthMu.Unlock()
	}
	zw, zh := c.Img.Bounds().Dx(), c.Img.Bounds().Dy()
	if len(*zbuf) != zw*zh {
		*zbuf = make([]float32, zw*zh)
	}
	c.SetDepth(*zbuf, zw)
	c.ClearDepth(image.Rect(round(cv.ox), round(cv.oy), round(w), round(h)))
	defer c.SetDepth(nil, 0)
	for _, it := range items {
		tr := m.Triangles[it.id]
		a, b, d := m.Nodes[tr.IDs[0]], m.Nodes[tr.IDs[1]], m.Nodes[tr.IDs[2]]
		x0, y0 := cv.px(a), cv.py(a)
		x1, y1 := cv.px(b), cv.py(b)
		x2, y2 := cv.px(d), cv.py(d)
		hi, lo := max3(x0, x1, x2), min3(x0, x1, x2)
		hy, ly := max3(y0, y1, y2), min3(y0, y1, y2)
		if hi < cv.ox || lo > w || hy < cv.oy || ly > h {
			continue
		}
		var bias float32
		if zOn {
			d0, d1, d2 := cv.depth(a), cv.depth(b), cv.depth(d)
			det := (x1-x0)*(y2-y0) - (x2-x0)*(y1-y0)
			if det > -1e-6 && det < 1e-6 {
				continue
			}
			dzx := ((d1-d0)*(y2-y0) - (d2-d0)*(y1-y0)) / det
			dzy := ((d2-d0)*(x1-x0) - (d1-d0)*(x2-x0)) / det
			c.DepthPlane(d0-dzx*x0-dzy*y0, dzx, dzy)
			bias = 0.5*(abs32(dzx)+abs32(dzy)) + 1e-4
		}
		if tex := cv.texLook(m, tr); tex != nil {
			lv := 150 + int(130*it.shade)
			switch {
			case clean:
				lv = 130 + int(150*it.shade)
			case cv.view != orbitView:
				lv = 256 // a straight view looks at the picture itself: no shading, so its colors are true
			}
			cv.drawTexFace(u, tex, tr, [3][2]float32{{x0, y0}, {x1, y1}, {x2, y2}}, lv, selected[it.id])
			continue
		}
		fill, edge := th.FaceFill.Mix(th.Text, 0.06+0.16*it.shade), th.FaceEdge
		if clean {
			fill = cleanFill(th.FaceFill, it.shade)
			edge = fill // the line only closes the hairline seams between neighbors
		}
		if selected[it.id] {
			fill, edge = selFill, th.Orange
		}
		if zOn {
			// grown by a third of a pixel, so neighbors overlap and no hairline gaps open between them
			mx, my := (x0+x1+x2)/3, (y0+y1+y2)/3
			grow := func(x, y float32) (float32, float32) {
				dx, dy := x-mx, y-my
				l := float32(math.Sqrt(float64(dx*dx + dy*dy)))
				if l < 1e-3 {
					return x, y
				}
				return x + dx/l*0.35, y + dy/l*0.35
			}
			gx0, gy0 := grow(x0, y0)
			gx1, gy1 := grow(x1, y1)
			gx2, gy2 := grow(x2, y2)
			c.FillTriangle(gx0, gy0, gx1, gy1, gx2, gy2, fill)
			if !clean && (hi-lo > 5*cv.sc || hy-ly > 5*cv.sc) {
				c.LineZ(x0, y0, x1, y1, edge, bias)
				c.LineZ(x1, y1, x2, y2, edge, bias)
				c.LineZ(x2, y2, x0, y0, edge, bias)
			}
			continue
		}
		c.FillTriangle(x0, y0, x1, y1, x2, y2, fill)
		if hi-lo > 5*cv.sc || hy-ly > 5*cv.sc {
			c.LineFast(x0, y0, x1, y1, edge)
			c.LineFast(x1, y1, x2, y2, edge)
			c.LineFast(x2, y2, x0, y0, edge)
		}
	}
}
