package app

import (
	"image"
	"math"
	"sort"
	"time"

	"forge/core"
	"forge/gfx"
)

// Painting straight on the model. The Paint screen shows the textured mesh; the left mouse button puts the brush
// on whatever face is under the pointer. The brush is a circle on the screen, and every face of the same picture
// that lies under the circle is painted where it is covered, so a stroke runs on across the edges between faces.
// Strokes use the paint state, panels and undo of the UV editor: they change the same pictures.

type paint3D struct {
	*canvasView
	mat    int // the picture of the stroke (1 is the first)
	hoverX float32
	hoverY float32
}

func newPaint3D() *paint3D {
	e := &paint3D{canvasView: newCanvasView()}
	e.depthSort = true
	return e
}

// pface is a face as it is on the screen now.
type pface struct {
	id   int
	t    *core.Triangle
	x, y [3]float32 // corners in window pixels
	d    [3]float32 // how close the corners are to the viewer
	avg  float32
}

// faces lists the faces that are drawn, from the farthest to the nearest, in the order the view draws them (the
// last one covers the others). The model must be locked.
func (e *paint3D) faces(m *core.Model) []pface {
	out := make([]pface, 0, len(m.Triangles))
	for id, t := range m.Triangles {
		if e.hide.effT[id] {
			continue
		}
		var n [3]*core.DataNode
		ok := true
		for i := 0; i < 3; i++ {
			if n[i] = m.Nodes[t.IDs[i]]; n[i] == nil {
				ok = false
			}
		}
		if !ok {
			continue
		}
		f := pface{id: id, t: t}
		for i := 0; i < 3; i++ {
			f.x[i], f.y[i], f.d[i] = e.px(n[i]), e.py(n[i]), e.depth(n[i])
			f.avg += f.d[i] / 3
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].avg != out[j].avg {
			return out[i].avg < out[j].avg
		}
		return out[i].id < out[j].id
	})
	return out
}

// bary gives the barycentric coordinates of (px, py) in the triangle (it is not clamped to the triangle).
func bary(x0, y0, x1, y1, x2, y2, px, py float32) (l0, l1, l2 float32, ok bool) {
	det := (y1-y2)*(x0-x2) + (x2-x1)*(y0-y2)
	if det > -1e-9 && det < 1e-9 {
		return 0, 0, 0, false
	}
	l0 = ((y1-y2)*(px-x2) + (x2-x1)*(py-y2)) / det
	l1 = ((y2-y0)*(px-x2) + (x0-x2)*(py-y2)) / det
	return l0, l1, 1 - l0 - l1, true
}

// hit3 is what is under a point of the screen: the nearest face, and where on it.
type hit3 struct {
	f     *pface
	b     [3]float32
	depth float32
}

// hitAt finds the face that is drawn on top at a point of the screen.
func hitAt(fs []pface, px, py float32) (hit3, bool) {
	const eps = -1e-4
	for i := len(fs) - 1; i >= 0; i-- {
		f := &fs[i]
		if px < min3(f.x[0], f.x[1], f.x[2]) || px > max3(f.x[0], f.x[1], f.x[2]) || py < min3(f.y[0], f.y[1], f.y[2]) || py > max3(f.y[0], f.y[1], f.y[2]) {
			continue
		}
		l0, l1, l2, ok := bary(f.x[0], f.y[0], f.x[1], f.y[1], f.x[2], f.y[2], px, py)
		if !ok || l0 < eps || l1 < eps || l2 < eps {
			continue
		}
		return hit3{f: f, b: [3]float32{l0, l1, l2}, depth: l0*f.d[0] + l1*f.d[1] + l2*f.d[2]}, true
	}
	return hit3{}, false
}

// texel is where a hit is on the face's picture, in pixels (y downwards, not wrapped).
func (h hit3) texel(w, ht int) (float32, float32) {
	t := h.f.t
	u := h.b[0]*t.UV[0][0] + h.b[1]*t.UV[1][0] + h.b[2]*t.UV[2][0]
	v := h.b[0]*t.UV[0][1] + h.b[1]*t.UV[1][1] + h.b[2]*t.UV[2][1]
	return u * float32(w), (1 - v) * float32(ht)
}

func wrapi(v, n int) int {
	v %= n
	if v < 0 {
		v += n
	}
	return v
}

// dab3 puts one dab of the brush on the picture: a circle of radius rs (window pixels) round (cx, cy). Each face
// of the picture whose part under the circle is about as near as the point hit (depth d0) is painted there.
func (a *App) dab3(fs []pface, cx, cy, rs, d0 float32, mt *core.Material, num int) {
	e, p := a.p3, a.uv.paint
	im := p.work
	w, h := im.Rect.Dx(), im.Rect.Dy()
	if w < 1 || h < 1 {
		return
	}
	perPx := float32(1)
	if s := e.vp.Scale * e.sc; s > 0 {
		perPx = 1 / s
	}
	tol := rs*perPx*1.5 + 1e-4
	for i := range fs {
		f := &fs[i]
		t := f.t
		if t.Mat != num || !t.HasUV {
			continue
		}
		if f.x[0] > cx+rs && f.x[1] > cx+rs && f.x[2] > cx+rs || f.x[0] < cx-rs && f.x[1] < cx-rs && f.x[2] < cx-rs ||
			f.y[0] > cy+rs && f.y[1] > cy+rs && f.y[2] > cy+rs || f.y[0] < cy-rs && f.y[1] < cy-rs && f.y[2] < cy-rs {
			continue
		}
		// the corners on the picture, in pixels
		var tx, ty [3]float32
		for k := 0; k < 3; k++ {
			tx[k], ty[k] = t.UV[k][0]*float32(w), (1-t.UV[k][1])*float32(h)
		}
		// the part of the picture the square round the circle covers on this face
		lo := [2]float32{3e38, 3e38}
		hi := [2]float32{-3e38, -3e38}
		okc := true
		for _, c := range [4][2]float32{{cx - rs, cy - rs}, {cx + rs, cy - rs}, {cx - rs, cy + rs}, {cx + rs, cy + rs}} {
			l0, l1, l2, ok := bary(f.x[0], f.y[0], f.x[1], f.y[1], f.x[2], f.y[2], c[0], c[1])
			if !ok {
				okc = false
				break
			}
			X, Y := l0*tx[0]+l1*tx[1]+l2*tx[2], l0*ty[0]+l1*ty[1]+l2*ty[2]
			lo[0], hi[0] = minf(lo[0], X), maxf(hi[0], X)
			lo[1], hi[1] = minf(lo[1], Y), maxf(hi[1], Y)
		}
		if !okc {
			continue // seen edge-on
		}
		x0 := int(math.Floor(float64(maxf(lo[0], min3(tx[0], tx[1], tx[2])-1))))
		x1 := int(math.Ceil(float64(minf(hi[0], max3(tx[0], tx[1], tx[2])+1))))
		y0 := int(math.Floor(float64(maxf(lo[1], min3(ty[0], ty[1], ty[2])-1))))
		y1 := int(math.Ceil(float64(minf(hi[1], max3(ty[0], ty[1], ty[2])+1))))
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		// how many pixels each edge is from the opposite corner, to let the paint reach a little past the edge
		area := (tx[1]-tx[0])*(ty[2]-ty[0]) - (tx[2]-tx[0])*(ty[1]-ty[0])
		if area > -1e-6 && area < 1e-6 {
			continue
		}
		if area < 0 {
			area = -area
		}
		var hgt [3]float32
		for k := 0; k < 3; k++ {
			j, l := (k+1)%3, (k+2)%3
			ln := float32(math.Hypot(float64(tx[l]-tx[j]), float64(ty[l]-ty[j])))
			hgt[k] = area / maxf(ln, 1e-6)
		}
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				qx, qy := float32(x)+0.5, float32(y)+0.5
				l0, l1, l2, ok := bary(tx[0], ty[0], tx[1], ty[1], tx[2], ty[2], qx, qy)
				if !ok || l0*hgt[0] < -0.75 || l1*hgt[1] < -0.75 || l2*hgt[2] < -0.75 {
					continue
				}
				sx, sy := l0*f.x[0]+l1*f.x[1]+l2*f.x[2], l0*f.y[0]+l1*f.y[1]+l2*f.y[2]
				dx, dy := sx-cx, sy-cy
				k := p.falloff(float32(math.Sqrt(float64(dx*dx+dy*dy))) / rs)
				if k <= 0 {
					continue
				}
				if dd := l0*f.d[0] + l1*f.d[1] + l2*f.d[2]; dd < d0-tol || dd > d0+tol {
					continue // another surface, in front of or behind the one being painted
				}
				wx, wy := wrapi(x, w), wrapi(y, h)
				p.blend(im, wx, wy, float64(k))
				p.dirty = p.dirty.Union(image.Rect(wx, wy, wx+1, wy+1))
			}
		}
	}
}

// paint3Begin starts a stroke at a point of the screen. It reports false when there is nothing to paint there.
func (a *App) paint3Begin(mx, my float32) bool {
	e, p, m := a.p3, a.uv.paint, a.M
	m.Lock()
	fs := e.faces(m)
	h, ok := hitAt(fs, mx, my)
	var t *core.Triangle
	if ok {
		t = h.f.t
	}
	m.Unlock()
	if !ok {
		return false
	}
	if t.Mat < 1 || !t.HasUV {
		a.showToast("This face has no picture yet. Give it one in the UV tab (Material panel, then Project or Unwrap).", "", nil)
		return false
	}
	a.texs.sel = t.Mat
	num, mt, ok := a.paintTarget()
	if !ok {
		return false
	}
	e.mat = num
	p.stroking, p.lastX, p.lastY = true, mx, my
	p.dirty = image.Rectangle{}
	m.Lock()
	a.dab3(fs, mx, my, p.radius()*a.UI.Sc, h.depth, mt, num)
	m.Unlock()
	a.paintFlush()
	return true
}

// paint3Move carries the stroke on to the pointer.
func (a *App) paint3Move() {
	e, p, m, u := a.p3, a.uv.paint, a.M, a.UI
	if !p.stroking || p.workMat == nil {
		return
	}
	mx, my := u.In.MX, u.In.MY
	dx, dy := mx-p.lastX, my-p.lastY
	dist := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	rs := p.radius() * u.Sc
	step := maxf(1, rs*0.25)
	n := int(dist / step)
	if n < 1 {
		return
	}
	m.Lock()
	fs := e.faces(m)
	for i := 1; i <= n; i++ {
		f := float32(i) * step / dist
		x, y := p.lastX+dx*f, p.lastY+dy*f
		if h, ok := hitAt(fs, x, y); ok {
			a.dab3(fs, x, y, rs, h.depth, p.workMat, e.mat)
		}
	}
	m.Unlock()
	f := float32(n) * step / dist
	p.lastX, p.lastY = p.lastX+dx*f, p.lastY+dy*f
	a.paintFlush()
}

// paint3Tap picks a color or fills, for a click on the model.
func (a *App) paint3Tap(mx, my float32) {
	e, p, m := a.p3, a.uv.paint, a.M
	if p.tool != paintPick && p.tool != paintFill {
		return
	}
	m.Lock()
	h, ok := hitAt(e.faces(m), mx, my)
	var t *core.Triangle
	if ok {
		t = h.f.t
	}
	m.Unlock()
	if !ok {
		return
	}
	if t.Mat < 1 || !t.HasUV {
		a.showToast("This face has no picture yet. Give it one in the UV tab first.", "", nil)
		return
	}
	a.texs.sel = t.Mat
	_, mt, ok := a.paintTarget()
	if !ok {
		return
	}
	fx, fy := h.texel(mt.W, mt.H)
	ix, iy := wrapi(int(math.Floor(float64(fx))), mt.W), wrapi(int(math.Floor(float64(fy))), mt.H)
	if p.tool == paintPick {
		c := p.work.NRGBAAt(ix, iy)
		c.A = 255
		p.setColor(c)
		return
	}
	a.fillPixels(ix, iy)
}

func (a *App) paint3Hooks() *canvasHooks {
	p := a.uv.paint
	return &canvasHooks{
		startDrag: func(mx, my float32) bool {
			if p.tool == paintPick || p.tool == paintFill {
				return false
			}
			return a.paint3Begin(mx, my)
		},
		dragBy:  func(dx, dy float32) {},
		endDrag: func() { a.paintEnd() },
		tap:     func(mx, my float32) { a.paint3Tap(mx, my) },
	}
}

// drawBrushRing draws the size of the brush round a point.
func drawBrushRing(u *UI, cx, cy, rad float32) {
	c := u.C
	for _, col := range [2]gfx.Color{gfx.RGBA(0x000000, 0xb0), gfx.RGBA(0xffffff, 0xf0)} {
		width := 2.4 * u.Sc
		if col.R == 255 {
			width = 1.1 * u.Sc
		}
		for k := 0; k < 40; k++ {
			a0, a1 := float64(k)*math.Pi/20, float64(k+1)*math.Pi/20
			c.Line(cx+rad*float32(math.Cos(a0)), cy+rad*float32(math.Sin(a0)), cx+rad*float32(math.Cos(a1)), cy+rad*float32(math.Sin(a1)), width, col)
		}
	}
}

// ---------------------------------------------------------------- the screen

func (a *App) drawPaint(cx, cy, cw, ch float32) {
	u, th, m, e, p := a.UI, a.UI.Th, a.M, a.p3, a.uv.paint
	e.setView(a.view)
	e.depthSort = true
	// painting is only seen in the textured view; the mode chosen in the other editors is put back afterwards
	was := a.texs.mode
	a.texs.mode = texFull
	defer func() { a.texs.mode = was }()
	a.refreshHide()
	if u.focus == "" && !u.blocked() {
		a.viewKeys(u.In)
	}
	gap := u.dp(seamGap)
	panelW := a.propsPanelW(cx, cy, cw, ch, u.dp(290+propRailW), !a.look.clean)
	rx, rw := cx, cw-panelW-gap
	clean := a.look.clean
	if clean {
		rw = cw // no side panel in Clean View
	}

	header := func(hb *hbar) {
		hb.title(IconBrush, "Paint")
		hb.sep()
		if hb.button("p-undo", "Undo", IconUndo, false, m.CanUndo()) {
			a.undo()
		}
		if hb.button("p-redo", "Redo", IconRedo, false, m.CanRedo()) {
			a.redo()
		}
		hb.sep()
		a.viewButtons(hb, "p")
		hb.sep()
		if hb.button("p-frame", "Frame All", IconFrame, false, true) {
			e.fit = true
		}
		a.cleanButton(hb, "p")
	}
	dry := u.dryHeader(rx, cy, rw)
	header(dry)
	hrows := dry.rows()
	hh := u.dp(headerH) * float32(hrows)
	vx, vy, vw, vh := rx, cy+hh, rw, ch-hh
	header(u.beginHeaderRows(rx, cy, rw, hrows))

	e.interact(u, "cv-paint", vx, vy, vw, vh, a.paint3Hooks())
	if p.stroking {
		a.paint3Move()
		u.Wake(8 * time.Millisecond)
	}

	e.begin(u, m, vx, vy, vw, vh)
	e.drawGrid(u)
	m.Lock()
	e.drawTriangles(u, m, pickSet{})
	m.Unlock()

	// the size of the brush under the pointer
	if (p.tool == paintBrush || p.tool == paintEraser) && u.Over(vx, vy, vw, vh) && u.active == "" || p.stroking {
		drawBrushRing(u, u.In.MX, u.In.MY, p.radius()*u.Sc)
	}
	readout := "Mesh  |  Scale " + core.F2(e.vp.Scale)
	switch {
	case !a.hasTextures():
		readout = "No pictures on the model yet. Add one in the UV tab."
	case p.stroking:
		readout = "Painting"
	}
	e.end(u, e.modeName()+e.hiddenText(true), readout)
	if clean {
		return
	}

	// properties
	px := cx + cw - panelW
	bx, by, bw, bh := a.propsRegion(px, cy, panelW, ch, "Properties")
	defer a.propsEnd()
	if a.propsRailOn {
		return
	}
	off := u.BeginScroll("props-paint", bx, by, bw, bh)
	pad := u.dp(8)
	x, w := bx+pad, bw-2*pad
	y := by + pad - off
	start := y
	y = a.paintInfoPanel(x, y, w)
	y = a.uvPaintPanel(x, y, w)
	y = a.uvPicturePanel(x, y, w)
	tips := "Press on the model and drag to paint. Press on a face to choose the picture that the stroke paints on; only faces that use that picture are painted.\n\nPick takes the color under the pointer, and Fill floods the area of the picture of similar color.\n\nRight mouse button turns the camera (Orbit) or pans. Scroll to zoom: zoom in to paint small details.\n\nFaces need a picture and coordinates first: use the UV tab."
	tf := u.F(4, 12.5)
	th2 := u.ParaHeight(tf, tips, w-2*u.dp(panelPad), 1.4)
	y = a.panel("paint-tips", "Tips", x, y, w, th2, false, func(px, py, pw float32) {
		u.Para(tf, tips, px, py, pw, th.Muted, 1.4)
	})
	u.EndScroll("props-paint", bx, by, bw, bh, y-start+2*pad)
}

// paintInfoPanel names the picture that is painted on.
func (a *App) paintInfoPanel(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	cf := u.F(4, 12.5)
	num, mw, mh := a.uvMaterial()
	if num == 0 {
		msg := "No pictures yet. Add a picture in the UV tab and give faces coordinates, or make a blank one in the Picture panel below."
		hgt := u.ParaHeight(cf, msg, w-2*u.dp(panelPad), 1.3)
		btn := u.dp(toolBtnH)
		return a.panel("paint-info", "Painting On", x, y, w, hgt+btn+u.dp(6), true, func(px, py, pw float32) {
			u.Para(cf, msg, px, py, pw, th.Muted, 1.3)
			if u.Button("paint-gouv", px, py+hgt+u.dp(6), pw, btn, "Open UV Tab", BtnTonal, nil, true) {
				a.go_(ScrUV)
			}
		})
	}
	mt := a.M.MaterialAt(num)
	a.panelSumFor("paint-info", itoa(mw)+" x "+itoa(mh)+" px", false)
	row := u.dp(44)
	return a.panel("paint-info", "Painting On", x, y, w, row, true, func(px, py, pw float32) {
		if mt == nil {
			return
		}
		ts2 := u.dp(32)
		if tex := a.texs.texture(mt); tex != nil {
			a.texThumb(tex, px, py+u.dp(2), ts2)
		}
		f1 := u.F(6, 13)
		tx := px + ts2 + u.dp(10)
		maxw := pw - ts2 - u.dp(10)
		u.Text(f1, f1.Fit(mt.Name, maxw), tx, py+u.dp(2)+f1.Ascent, th.Text)
		sub := itoa(mw) + " x " + itoa(mh) + " px"
		u.Text(cf, cf.Fit(sub, maxw), tx, py+u.dp(2)+f1.Ascent+f1.Descent+u.dp(2)+cf.Ascent, th.Muted)
	})
}

// PaintScreenPoint is where a point of the model is drawn on the Paint screen, in window pixels (used by the tests).
func (a *App) PaintScreenPoint(x, y, z float32) (float32, float32) {
	h, v, _ := a.p3.projectPoint(x, y, z)
	return a.p3.sx(h), a.p3.sy(v)
}
