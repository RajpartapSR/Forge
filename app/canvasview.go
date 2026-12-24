package app

import (
	"image"
	"math"

	"forge/core"
	"forge/gfx"
)

// canvasView is the zoomable drawing area shared by the editors and the
// export preview. The viewport works in dp so zoom limits stay the same on
// every display scale.
type canvasView struct {
	ghost      [][6]float32 // a snapshot shown behind the model (snapshots.go)
	ghostName  string
	symOn      bool    // live symmetry is on: the mirror plane is drawn (set by the app each frame)
	symAxis    int     // the axis the plane cuts across
	symAt      float32 // where the plane is on that axis
	vp         *Viewport
	grid       bool
	fit        bool
	pressing   bool
	btn        int
	pressX     float32
	pressShift bool // Shift was down when the button went down (it may be let go before the button is)
	pressY     float32
	lastX      float32
	lastY      float32
	panning    bool
	nodeDrag   bool
	boxMode    bool // a plain drag on empty space draws a selection box instead of panning
	boxing     bool // a selection box is being dragged
	boxMoved   bool
	dragMoved  bool
	ox, oy, sc float32
	view       int             // 0 Top, 1 Front, 2 Side, 3 Orbit (see views.go)
	cam        *orbitCam       // the Orbit view's camera
	hide       *hideState      // what is hidden (shared by the editors)
	refs       *refSet         // reference pictures behind the mesh (shared by the editors)
	tex        *texState       // display mode and prepared pictures for textured faces (shared by the editors)
	orbiting   bool            // the mouse is turning the Orbit camera
	hole       image.Rectangle // a patch of canvas that belongs to a button laid over it
	depthSort  bool            // draw the straight views back to front too (the Paint screen picks what it shows)
	look       *viewLook       // Clean View and other looks shared by the editors
	frameIDs   []int           // vertices the view is to be zoomed to on the next frame (Mesh > Frame Selected)
	gizmo      [3]float32      // where the orientation widget of the Orbit view was drawn: x, y, radius (0 when it was not)
}

func newCanvasView() *canvasView {
	vp := NewViewport()
	vp.MinScale = 0.002 // the editors can zoom far out, so a model thousands of units wide still fits
	return &canvasView{vp: vp, fit: true, cam: newOrbitCam(), hide: newHideState()}
}

type canvasHooks struct {
	startDrag func(mx, my float32) bool // screen coords, return true to drag a node
	dragBy    func(dx, dy float32)      // model units
	endDrag   func()
	tap       func(mx, my float32)
	box       func(x0, y0, x1, y1 float32, add bool) // a selection box (screen coords); add = Shift held
}

func (cv *canvasView) sx(x float32) float32 { return cv.ox + cv.vp.SX(x)*cv.sc }
func (cv *canvasView) sy(y float32) float32 { return cv.oy + cv.vp.SY(y)*cv.sc }

// nodeWorld converts a screen point to model coordinates.
func (cv *canvasView) wx(px float32) float32 { return cv.vp.WX((px - cv.ox) / cv.sc) }
func (cv *canvasView) wy(py float32) float32 { return cv.vp.WY((py - cv.oy) / cv.sc) }

func (cv *canvasView) setRect(u *UI, x, y, w, h float32) {
	cv.ox, cv.oy, cv.sc = x, y, u.Sc
	cv.vp.Width, cv.vp.Height = w/u.Sc, h/u.Sc
}

// interact handles mouse input inside the canvas rectangle.
func (cv *canvasView) interact(u *UI, id string, x, y, w, h float32, hk *canvasHooks) {
	in := u.In
	u.note(id, x, y, w, h)
	cv.setRect(u, x, y, w, h)
	over := u.Over(x, y, w, h) && (u.active == "" || u.active == id) && !(image.Pt(round(in.MX), round(in.MY)).In(cv.hole))
	onGizmo := false
	if over && cv.gizmo[2] > 0 && !cv.pressing { // the orientation widget takes the mouse itself
		gx, gy := in.MX-cv.gizmo[0], in.MY-cv.gizmo[1]
		if gx*gx+gy*gy <= cv.gizmo[2]*cv.gizmo[2] {
			over, onGizmo = false, true
			u.Cursor = CursorArrow
		}
	}
	if over || onGizmo {
		u.Cursor = CursorArrow
		if in.Wheel != 0 {
			f := float32(math.Pow(1.14, float64(in.Wheel)))
			cv.vp.ZoomAt(f, (in.MX-x)/u.Sc, (in.MY-y)/u.Sc)
			in.Wheel = 0
		}
	}
	for b := 0; b < 3; b++ {
		if over && in.Pressed[b] && !cv.pressing {
			cv.pressing, cv.btn = true, b
			cv.pressX, cv.pressY = in.MX, in.MY
			cv.pressShift = in.Shift
			cv.lastX, cv.lastY = in.MX, in.MY
			cv.panning = b != 0
			cv.orbiting = false
			if b != 0 && cv.view == orbitView && !in.Shift {
				cv.panning, cv.orbiting = false, true // middle or right button turns the camera; Shift pans
			}
			cv.nodeDrag, cv.dragMoved, cv.boxing, cv.boxMoved = false, false, false, false
			u.active = id
			if b == 0 && hk != nil {
				if !in.Shift && hk.startDrag != nil && hk.startDrag(in.MX, in.MY) {
					cv.nodeDrag = true
				} else if hk.box != nil && (in.Shift || cv.boxMode) {
					cv.boxing = true
				}
			}
			u.focus = ""
		}
	}
	if cv.pressing {
		if !in.Down[cv.btn] || in.Released[cv.btn] {
			if cv.nodeDrag && hk != nil && hk.endDrag != nil {
				hk.endDrag()
			}
			// Shift counts if it was down when the button went down, even when it is let go a moment before the button
			// is: a quick Shift+click often ends that way
			shift := in.Shift
			in.Shift = shift || cv.pressShift
			if cv.boxing && cv.boxMoved && hk != nil && hk.box != nil {
				hk.box(minf(cv.pressX, in.MX), minf(cv.pressY, in.MY), maxf(cv.pressX, in.MX), maxf(cv.pressY, in.MY), in.Shift)
			} else if cv.btn == 0 && !cv.panning && !cv.dragMoved && hk != nil && hk.tap != nil {
				hk.tap(cv.pressX, cv.pressY)
			}
			in.Shift = shift
			cv.pressing, cv.nodeDrag, cv.panning, cv.boxing, cv.boxMoved, cv.orbiting = false, false, false, false, false, false
			if u.active == id {
				u.active = ""
			}
		} else {
			dx, dy := in.MX-cv.lastX, in.MY-cv.lastY
			if cv.orbiting {
				const perDp = 0.009 // radians per dp of mouse travel
				cv.orbitBy(-dx/u.Sc*perDp, dy/u.Sc*perDp)
				cv.lastX, cv.lastY = in.MX, in.MY
				u.Cursor = CursorMove
			} else if cv.nodeDrag {
				if !cv.dragMoved {
					ddx, ddy := in.MX-cv.pressX, in.MY-cv.pressY
					if ddx*ddx+ddy*ddy > u.dp(4)*u.dp(4) {
						cv.dragMoved = true
						dx, dy = ddx, ddy
					}
				}
				if cv.dragMoved && hk.dragBy != nil && (dx != 0 || dy != 0) {
					hk.dragBy(dx/u.Sc/cv.vp.Scale, -dy/u.Sc/cv.vp.Scale)
				}
				if cv.dragMoved {
					cv.lastX, cv.lastY = in.MX, in.MY
				}
			} else {
				if cv.boxing && !cv.boxMoved {
					ddx, ddy := in.MX-cv.pressX, in.MY-cv.pressY
					if ddx*ddx+ddy*ddy > u.dp(4)*u.dp(4) {
						cv.boxMoved = true
					}
				}
				if !cv.panning && !cv.boxing {
					ddx, ddy := in.MX-cv.pressX, in.MY-cv.pressY
					if ddx*ddx+ddy*ddy > u.dp(4)*u.dp(4) {
						cv.panning = true
						cv.lastX, cv.lastY = in.MX, in.MY
						dx, dy = 0, 0
					}
				}
				if cv.panning && (dx != 0 || dy != 0) {
					cv.vp.Pan(-dx/u.Sc, -dy/u.Sc)
					cv.lastX, cv.lastY = in.MX, in.MY
				}
				if cv.panning {
					u.Cursor = CursorMove
				}
			}
		}
	}
}

// begin clears the canvas and applies the pending fit; call before drawing the model.
func (cv *canvasView) begin(u *UI, m *core.Model, x, y, w, h float32) {
	cv.setRect(u, x, y, w, h)
	if cv.tex != nil {
		cv.tex.newFrame()
	}
	c := u.C
	c.PushClip(image.Rect(round(x), round(y), round(x+w), round(y+h)))
	c.FillRectF(x, y, w, h, u.Th.Canvas)
	if !finite(cv.vp.OffX) || !finite(cv.vp.OffY) || !finite(cv.vp.Scale) || cv.vp.Scale <= 0 {
		cv.vp.CenterOrigin() // never keep a view that cannot be drawn
	}
	if !cv.cleanOn() {
		cv.drawReference(u)
	}
	if cv.view == orbitView {
		cv.stepGlide(u)
	} else {
		cv.cam.glide.on = false // a turn left over from the Orbit view must not snap the camera when it comes back
	}
	if len(cv.frameIDs) > 0 {
		ids := cv.frameIDs
		cv.frameIDs, cv.fit = nil, false
		cv.frameNodes(m, ids)
	}
	if cv.fit {
		cv.fit = false
		if cv.view == orbitView {
			cv.aimAtMesh(m)
		}
		if n, _ := m.Counts(); n > 1 {
			if b, ok := cv.planeBounds(m); ok {
				cv.vp.Fit(b[0], b[1], b[2], b[3])
			} else {
				cv.vp.CenterOrigin()
			}
		} else {
			cv.vp.CenterOrigin()
		}
	}
}

func finite(f float32) bool { return !math.IsNaN(float64(f)) && !math.IsInf(float64(f), 0) }

// drawGrid draws the viewport grid: faint lines every grid step, brighter ones every fifth line.
// With snapping on the lines are drawn brighter, because they are what vertices snap to.
func (cv *canvasView) drawGrid(u *UI) {
	if cv.cleanOn() {
		return
	}
	if cv.view == orbitView {
		cv.drawFloor(u)
		return
	}
	vp, th := cv.vp, u.Th
	step := vp.GridStep()
	px := step * vp.Scale * cv.sc
	if px < 3 {
		return
	}
	c := u.C
	minor, major := th.GridMinor, th.GridMajor
	if cv.grid {
		minor, major = th.GridMajor, th.GridMajor.Mix(th.Text, 0.25)
	}
	w, h := cv.vp.Width*cv.sc, cv.vp.Height*cv.sc
	if !finite(vp.OffX) || !finite(vp.OffY) || !finite(vp.Scale) || vp.Scale <= 0 {
		return // a broken view must never turn into an endless loop
	}
	maxLines := int(math.Max(float64(w), float64(h))/float64(px)) + 4 // the grid never has more lines than fit on the screen
	first := FirstLine(vp.OffX, step)
	for k := 0; k < maxLines; k++ {
		wx := first + float32(k)*step
		sx := cv.sx(wx)
		if sx >= cv.ox+w {
			break
		}
		col := minor
		if int(math.Round(float64(wx/step)))%5 == 0 {
			col = major
		}
		c.VLine(round(sx), round(cv.oy), round(cv.oy+h), col)
	}
	firstY := FirstLine(vp.OffY, step)
	for k := 0; k < maxLines; k++ {
		wy := firstY + float32(k)*step
		sy := cv.sy(wy)
		if sy <= cv.oy {
			break
		}
		col := minor
		if int(math.Round(float64(wy/step)))%5 == 0 {
			col = major
		}
		c.HLine(round(cv.ox), round(cv.ox+w), round(sy), col)
	}
}

// end draws the axes, the view overlay text and the orientation gizmo, then closes the clip.
func (cv *canvasView) end(u *UI, mode, readout string) {
	c, th := u.C, u.Th
	cv.gizmo = [3]float32{} // set again below when the orientation widget is drawn
	w, h := cv.vp.Width*cv.sc, cv.vp.Height*cv.sc
	if cv.cleanOn() { // only the model: no axes, text or gizmo
		cv.drawBox(u)
		c.PopClip()
		return
	}
	if cv.view == orbitView {
		cv.drawOrbitAxes(u)
	} else {
		ax, ay := round(cv.sx(0)), round(cv.sy(0))
		t := maxi(1, int(u.Sc+0.5))
		c.FillRect(image.Rect(ax, round(cv.oy), ax+t, round(cv.oy+h)), u.axisColor(cv.vdef().v))
		c.FillRect(image.Rect(round(cv.ox), ay, round(cv.ox+w), ay+t), u.axisColor(cv.vdef().h))
		if cv.symOn {
			cv.drawSymPlane(u, w, h)
		}
	}

	// overlay text, top left
	tc := th.Text.WithAlpha(0xd8)
	f1, f2 := u.F(5, 13), u.F(4, 12)
	bx, by := cv.ox+u.dp(12), cv.oy+u.dp(10)
	c.Text(f1, mode, bx, by+f1.Ascent, tc)
	if readout != "" {
		c.Text(f2, readout, bx, by+f1.Ascent+f1.Descent+u.dp(3)+f2.Ascent, th.Text.WithAlpha(0xa0))
	}
	if len(cv.ghost) > 0 {
		gy := by + f1.Ascent + f1.Descent + u.dp(3)
		if readout != "" {
			gy += f2.Ascent + f2.Descent + u.dp(3)
		}
		c.Text(f2, "Comparing with “"+cv.ghostName+"” (grey)", bx, gy+f2.Ascent, th.AccentText)
	}

	// orientation gizmo, top right (the editor looks straight down the Z axis)
	r := u.dp(36)
	if w > u.dp(220) && h > u.dp(160) {
		if cv.view == orbitView {
			cv.drawOrbitGizmo(u, cv.ox+w-r-u.dp(18), cv.oy+r+u.dp(14), r)
		} else {
			u.drawAxisGizmoFor(cv.ox+w-r-u.dp(18), cv.oy+r+u.dp(14), r, 1, cv.vdef())
		}
	}
	cv.drawBox(u)
	c.PopClip()
}

// nodeHalf is half the on-screen size of a vertex: small, so the model stays in view; it follows the zoom a little
// but stays within tight limits. (A click still finds a vertex from a few pixels away: see nearestNode.)
func (cv *canvasView) nodeHalf(u *UI) float32 {
	h := cv.vp.Scale * 0.2 * cv.sc
	if lo := 1.0 * cv.sc; h < lo {
		h = lo
	}
	if hi := 1.8 * cv.sc; h > hi {
		h = hi
	}
	return h
}

// picturesShown says that faces are painted with colors from their pictures (the Color and Textured modes on a
// model that has pictures). The straight views then draw back to front as well: faces are otherwise painted in the
// order of their numbers, and the far side of a model could cover the near side.
func (cv *canvasView) picturesShown() bool {
	return cv.tex != nil && cv.tex.mode != texSolid && cv.tex.has
}

// drawTriangles draws the faces and then the links of the model (see linksui.go).
func (cv *canvasView) drawTriangles(u *UI, m *core.Model, selected pickSet) {
	cv.drawFaces(u, m, selected)
	cv.drawLinks(u, m)
}

// drawFaces fills every face with its edges; the selected face is drawn last in the selection color.
func (cv *canvasView) drawFaces(u *UI, m *core.Model, selected pickSet) {
	c, th := u.C, u.Th
	w, h := cv.vp.Width*cv.sc+cv.ox, cv.vp.Height*cv.sc+cv.oy
	selFill := th.FaceFill.Mix(th.Orange, 0.7)
	draw := func(t *core.Triangle, fill, edge gfx.Color, sel bool) {
		a, b, d := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		if a == nil || b == nil || d == nil {
			return
		}
		x0, y0 := cv.px(a), cv.py(a)
		x1, y1 := cv.px(b), cv.py(b)
		x2, y2 := cv.px(d), cv.py(d)
		hi, lo := max3(x0, x1, x2), min3(x0, x1, x2)
		hy, ly := max3(y0, y1, y2), min3(y0, y1, y2)
		if hi < cv.ox || lo > w || hy < cv.oy || ly > h {
			return
		}
		if tex := cv.texLook(m, t); tex != nil {
			cv.drawTexFace(u, tex, t, [3][2]float32{{x0, y0}, {x1, y1}, {x2, y2}}, 256, sel)
			return
		}
		c.FillTriangle(x0, y0, x1, y1, x2, y2, fill)
		if hi-lo > 5*cv.sc || hy-ly > 5*cv.sc { // tiny faces are just a dot of fill color
			c.LineFast(x0, y0, x1, y1, edge)
			c.LineFast(x1, y1, x2, y2, edge)
			c.LineFast(x2, y2, x0, y0, edge)
		}
	}
	if cv.view == orbitView || cv.depthSort || cv.cleanOn() || cv.picturesShown() {
		cv.drawTrianglesOrbit(u, m, selected)
		return
	}
	fillA, selA := th.FaceFill, selFill
	if cv.refShown() { // a reference picture is behind the mesh: let it show through the faces
		fillA, selA = fillA.WithAlpha(130), selA.WithAlpha(150)
	}
	// always in the same order (by id), so overlapping faces look the same in every frame
	order := m.OrderedTriIDs()
	for _, k := range order {
		if !selected[k] && !cv.hide.effT[k] {
			draw(m.Triangles[k], fillA, th.FaceEdge, false)
		}
	}
	if len(selected) > 0 {
		for _, k := range order {
			if selected[k] && !cv.hide.effT[k] {
				draw(m.Triangles[k], selA, th.Orange, true)
			}
		}
	}
}

func max3(a, b, c float32) float32 {
	return float32(math.Max(float64(a), math.Max(float64(b), float64(c))))
}
func min3(a, b, c float32) float32 {
	return float32(math.Min(float64(a), math.Min(float64(b), float64(c))))
}

// vertex draws one vertex: a dark dot with a light ring, or an orange one with a white ring when selected.
func (cv *canvasView) vertex(u *UI, sx, sy, half float32, selected bool) {
	c, th := u.C, u.Th
	ring := float32(maxi(1, int(u.Sc+0.5)))
	if selected {
		half += ring
		c.FillRect(image.Rect(round(sx-half-ring), round(sy-half-ring), round(sx+half+ring), round(sy+half+ring)), gfx.RGB(0xffffff))
		c.FillRect(image.Rect(round(sx-half), round(sy-half), round(sx+half), round(sy+half)), th.Orange)
		return
	}
	c.FillRect(image.Rect(round(sx-half-ring), round(sy-half-ring), round(sx+half+ring), round(sy+half+ring)), th.VertRing)
	c.FillRect(image.Rect(round(sx-half), round(sy-half), round(sx+half), round(sy+half)), th.Vert)
}

// nearestNode finds the node closest to the screen point within the pick radius. Vertices that lie on top of each
// other on the screen (a cube seen from the front has two on every corner) are told apart by depth: the one nearer
// the viewer is picked, so a click gets the vertex you can see rather than the one with the lower number.
func (cv *canvasView) nearestNode(u *UI, m *core.Model, mx, my float32) int {
	return cv.nearestNodeWithin(u, m, mx, my, u.dp(20))
}

// nearestNodeWithin is nearestNode with its own pick radius (the Place tool only takes a vertex it is right on).
func (cv *canvasView) nearestNodeWithin(u *UI, m *core.Model, mx, my, pick float32) int {
	type cand struct {
		id    int
		d     float32 // distance squared on the screen
		depth float32
	}
	var list []cand
	bd := float32(math.MaxFloat32)
	for id, n := range m.Nodes {
		if cv.hide.effN[id] {
			continue
		}
		dx, dy := cv.px(n)-mx, cv.py(n)-my
		if abs32(dx) < pick && abs32(dy) < pick {
			d := dx*dx + dy*dy
			list = append(list, cand{id, d, cv.depth(n)})
			if d < bd {
				bd = d
			}
		}
	}
	if len(list) == 0 {
		return -1
	}
	// vertices as close to the pointer as the nearest one, give or take a pixel and a half, compete on depth
	lim := float32(math.Sqrt(float64(bd))) + 1.5*cv.sc
	lim *= lim
	best := -1
	var bDepth, bDist float32
	for _, c := range list {
		if c.d > lim {
			continue
		}
		switch {
		case best < 0:
		case c.depth > bDepth+1e-4:
		case c.depth >= bDepth-1e-4 && (c.d < bDist || (c.d == bDist && c.id < best)):
		default:
			continue
		}
		best, bDepth, bDist = c.id, c.depth, c.d
	}
	return best
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// drawAxisGizmo paints the little X / Y / Z orientation widget; k (0..1) fades and scales it in.
func (u *UI) drawAxisGizmo(gx, gy, r, k float32) { u.drawAxisGizmoFor(gx, gy, r, k, views[0]) }

// drawAxisGizmoFor draws the widget for a view: its two on-screen axes as arms and its depth axis in the middle.
func (u *UI) drawAxisGizmoFor(gx, gy, r, k float32, vd viewDef) {
	c, th := u.C, u.Th
	colH, colV, colD := u.axisColor(vd.h), u.axisColor(vd.v), u.axisColor(vd.d)
	r *= k
	al := func(col gfx.Color, f float32) gfx.Color { col.A = uint8(float32(col.A) * f * k); return col }
	c.FillCircle(gx, gy, r, al(th.Text.WithAlpha(0x16), 1))
	arm := r - u.dp(11)*k
	dot := u.dp(8.5) * k
	small := u.dp(4.5) * k
	c.Line(gx, gy, gx+arm, gy, u.dp(1.6), al(colH, 1))
	c.Line(gx, gy, gx, gy-arm, u.dp(1.6), al(colV, 1))
	c.FillCircle(gx-arm, gy, small, al(colH.WithAlpha(0x90), 1))
	c.FillCircle(gx, gy+arm, small, al(colV.WithAlpha(0x90), 1))
	lf := u.F(7, 11.5)
	ink := gfx.RGB(0x101010)
	ink.A = uint8(255 * k)
	letter := func(cx, cy float32, col gfx.Color, s string) {
		c.FillCircle(cx, cy, dot, al(col, 1))
		if k > 0.6 {
			c.Text(lf, s, cx-lf.Width(s)/2, cy+(lf.Ascent-lf.Descent)/2, ink)
		}
	}
	letter(gx+arm, gy, colH, axisNames[vd.h])
	letter(gx, gy-arm, colV, axisNames[vd.v])
	c.FillCircle(gx, gy, dot-u.dp(1), al(colD, 1))
	if k > 0.6 {
		dn := axisNames[vd.d]
		c.Text(lf, dn, gx-lf.Width(dn)/2, gy+(lf.Ascent-lf.Descent)/2, ink)
	}
}
