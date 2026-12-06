package app

import (
	"image"
	"math"
	"sort"
	"strings"
	"time"

	"forge/core"
	"forge/gfx"
)

// The UV editor: a flat view of the picture with the texture coordinates of the faces laid over it. Corners can
// be selected and dragged, and the panel on the right makes coordinates from the shape (projections, automatic
// unwrapping) or moves, scales, rotates and flips them.

var uvModeNames = [4]string{"Planar", "Box", "Cylinder", "Sphere"}

type uvAxis struct {
	axis int // model axis (0 X, 1 Y, 2 Z)
	view string
	name string
}

var uvAxes = [3]uvAxis{{2, "Top", "Z axis"}, {1, "Front", "Y axis"}, {0, "Side", "X axis"}}

type uvEditor struct {
	*canvasView
	sel     map[core.UVRef]bool
	checked bool // the drag in progress has already made its undo step
	hidePic bool // do not draw the picture behind the faces
	mode    int  // projection: index into uvModeNames
	axis    int  // projection axis, as a model axis
	stretch bool // projection fills the picture instead of keeping the proportions
	angle   string
	gap     string
	mvU     string
	mvV     string
	scl     string
	rot     string
	scope   []int // the faces the tools work on (set every frame)
	picked  bool  // the scope is the faces selected in Faces (otherwise every shown face)
	mat     int   // the material whose picture is shown
	paint   *paintState
}

func newUVEditor() *uvEditor {
	cv := newCanvasView()
	cv.vp.MinScale, cv.vp.MaxScale = 30, 60000
	return &uvEditor{canvasView: cv, sel: map[core.UVRef]bool{}, mode: 1, axis: 2, paint: newPaintState(),
		angle: "66", gap: "0.02", mvU: "0.1", mvV: "0", scl: "2", rot: "90"}
}

// shown says whether a face is drawn for the picture that is open.
func (e *uvEditor) shown(t *core.Triangle) bool {
	return t.HasUV && (e.mat == 0 || t.Mat == e.mat || t.Mat == 0)
}

// refs lists the selected corners in a fixed order.
func (e *uvEditor) refs() []core.UVRef {
	out := make([]core.UVRef, 0, len(e.sel))
	for r := range e.sel {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tri != out[j].Tri {
			return out[i].Tri < out[j].Tri
		}
		return out[i].Corner < out[j].Corner
	})
	return out
}

// clean forgets selected corners whose face is gone (deleted, or gone after an undo).
func (e *uvEditor) clean(m *core.Model) {
	if len(e.sel) == 0 {
		return
	}
	m.Lock()
	for r := range e.sel {
		if t := m.Triangles[r.Tri]; t == nil || !t.HasUV {
			delete(e.sel, r)
		}
	}
	m.Unlock()
}

func (e *uvEditor) selectFace(k int) {
	e.sel[core.UVRef{Tri: k, Corner: 0}] = true
	e.sel[core.UVRef{Tri: k, Corner: 1}] = true
	e.sel[core.UVRef{Tri: k, Corner: 2}] = true
}

func (e *uvEditor) faceSelected(k int) bool {
	return e.sel[core.UVRef{Tri: k, Corner: 0}] && e.sel[core.UVRef{Tri: k, Corner: 1}] && e.sel[core.UVRef{Tri: k, Corner: 2}]
}

func (e *uvEditor) selectAll(m *core.Model) {
	e.sel = map[core.UVRef]bool{}
	m.Lock()
	for _, k := range e.scope {
		if t := m.Triangles[k]; t != nil && e.shown(t) {
			e.selectFace(k)
		}
	}
	m.Unlock()
}

// uvScope lists the faces the picture tools work on: the faces selected in Faces, or every shown face when none is.
func (a *App) uvScope() (ids []int, picked bool) {
	m, h := a.M, a.tris.hide
	m.Lock()
	defer m.Unlock()
	for k := range a.tris.set {
		if m.Triangles[k] != nil && !h.effT[k] {
			ids = append(ids, k)
		}
	}
	if len(ids) > 0 {
		sort.Ints(ids)
		return ids, true
	}
	for k := range m.Triangles {
		if !h.effT[k] {
			ids = append(ids, k)
		}
	}
	sort.Ints(ids)
	return ids, false
}

// uvMaterial is the material chosen in the Material panel (0 when there is none).
func (a *App) uvMaterial() (num, w, h int) {
	list := a.M.MaterialList()
	if len(list) == 0 {
		return 0, 0, 0
	}
	ts := a.texs
	for _, mi := range list {
		if mi.Num == ts.sel {
			return mi.Num, mi.Mat.W, mi.Mat.H
		}
	}
	ts.sel = list[0].Num
	return list[0].Num, list[0].Mat.W, list[0].Mat.H
}

// ---------------------------------------------------------------- hit testing

func (e *uvEditor) cornerAt(m *core.Model, mx, my float32) (core.UVRef, bool) {
	best, bd := core.UVRef{}, float32(1e30)
	lim := 8 * e.sc
	lim *= lim
	m.Lock()
	defer m.Unlock()
	for _, k := range e.scope {
		t := m.Triangles[k]
		if t == nil || !e.shown(t) {
			continue
		}
		for c := 0; c < 3; c++ {
			dx, dy := e.sx(t.UV[c][0])-mx, e.sy(t.UV[c][1])-my
			if d := dx*dx + dy*dy; d < lim && d < bd {
				best, bd = core.UVRef{Tri: k, Corner: c}, d
			}
		}
	}
	return best, bd < 1e29
}

func (e *uvEditor) faceAt(m *core.Model, mx, my float32) int {
	m.Lock()
	defer m.Unlock()
	hit := -1
	for _, k := range e.scope {
		t := m.Triangles[k]
		if t == nil || !e.shown(t) {
			continue
		}
		if contains(e.sx(t.UV[0][0]), e.sy(t.UV[0][1]), e.sx(t.UV[1][0]), e.sy(t.UV[1][1]), e.sx(t.UV[2][0]), e.sy(t.UV[2][1]), mx, my) {
			hit = k
		}
	}
	return hit
}

func (e *uvEditor) cornersIn(m *core.Model, x0, y0, x1, y1 float32) []core.UVRef {
	var out []core.UVRef
	m.Lock()
	defer m.Unlock()
	for _, k := range e.scope {
		t := m.Triangles[k]
		if t == nil || !e.shown(t) {
			continue
		}
		for c := 0; c < 3; c++ {
			px, py := e.sx(t.UV[c][0]), e.sy(t.UV[c][1])
			if px >= x0 && px <= x1 && py >= y0 && py <= y1 {
				out = append(out, core.UVRef{Tri: k, Corner: c})
			}
		}
	}
	return out
}

// targets are the corners the transform buttons work on: the selected ones, or all that are shown.
func (e *uvEditor) targets(m *core.Model) (refs []core.UVRef, all bool) {
	if len(e.sel) > 0 {
		return e.refs(), false
	}
	m.Lock()
	defer m.Unlock()
	for _, k := range e.scope {
		if t := m.Triangles[k]; t != nil && e.shown(t) {
			refs = append(refs, core.UVRef{Tri: k, Corner: 0}, core.UVRef{Tri: k, Corner: 1}, core.UVRef{Tri: k, Corner: 2})
		}
	}
	return refs, true
}

// ---------------------------------------------------------------- the screen

func (a *App) drawUV(cx, cy, cw, ch float32) {
	u, th, m, e := a.UI, a.UI.Th, a.M, a.uv
	if a.texs != nil {
		a.texs.newFrame()
	}
	e.scope, e.picked = a.uvScope()
	e.mat, _, _ = a.uvMaterial()
	e.clean(m)

	gap := u.dp(seamGap)
	panelW := a.propsPanelW(cx, cy, cw, ch, u.dp(290+propRailW), true)
	rx, rw := cx, cw-panelW-gap

	header := func(hb *hbar) {
		hb.title(IconGrid, "UV")
		hb.sep()
		if hb.button("uv-undo", "Undo", IconUndo, false, m.CanUndo()) {
			a.undo()
		}
		if hb.button("uv-redo", "Redo", IconRedo, false, m.CanRedo()) {
			a.redo()
		}
		hb.sep()
		if hb.button("uv-all", "Select All", IconBox, false, true) {
			e.selectAll(m)
		}
		if hb.button("uv-linked", "Linked", IconNodes, false, true) {
			a.selectLinked()
		}
		if hb.button("uv-none", "Deselect", IconClose, false, len(e.sel) > 0) {
			e.sel = map[core.UVRef]bool{}
		}
		hb.sep()
		if hb.button("uv-pic", "Picture", IconEye, !e.hidePic, true) {
			e.hidePic = !e.hidePic
		}
		if hb.button("uv-paint", "Paint", IconBrush, e.paint.on, true) {
			a.setPaintMode(!e.paint.on)
		}
		if hb.button("uv-box", "Box Select", IconBox, e.boxMode, !e.paint.on) {
			e.boxMode = !e.boxMode
		}
		if hb.button("uv-frame", "Frame All", IconFrame, false, true) {
			e.fit = true
		}
	}
	dry := u.dryHeader(rx, cy, rw)
	header(dry)
	hrows := dry.rows()
	hh := u.dp(headerH) * float32(hrows)
	vx, vy, vw, vh := rx, cy+hh, rw, ch-hh
	header(u.beginHeaderRows(rx, cy, rw, hrows))

	hk := &canvasHooks{
		startDrag: func(mx, my float32) bool {
			if r, ok := e.cornerAt(m, mx, my); ok {
				if !e.sel[r] {
					e.sel = map[core.UVRef]bool{r: true}
				}
				e.checked = false
				return true
			}
			if k := e.faceAt(m, mx, my); k >= 0 {
				if !e.faceSelected(k) {
					e.sel = map[core.UVRef]bool{}
					e.selectFace(k)
				}
				e.checked = false
				return true
			}
			return false
		},
		dragBy: func(dx, dy float32) {
			if !e.checked {
				m.Checkpoint()
				e.checked = true
			}
			m.NudgeUV(e.refs(), dx, dy)
		},
		endDrag: func() { e.checked = false },
		box: func(x0, y0, x1, y1 float32, add bool) {
			if !add {
				e.sel = map[core.UVRef]bool{}
			}
			for _, r := range e.cornersIn(m, x0, y0, x1, y1) {
				e.sel[r] = true
			}
		},
		tap: func(mx, my float32) {
			add := u.In.Shift
			if r, ok := e.cornerAt(m, mx, my); ok {
				switch {
				case add && e.sel[r]:
					delete(e.sel, r)
				case add:
					e.sel[r] = true
				default:
					e.sel = map[core.UVRef]bool{r: true}
				}
				return
			}
			if k := e.faceAt(m, mx, my); k >= 0 {
				if !add {
					e.sel = map[core.UVRef]bool{}
				}
				e.selectFace(k)
				return
			}
			if !add {
				e.sel = map[core.UVRef]bool{}
			}
		},
	}
	if e.paint.on {
		hk = a.paintHooks()
	}
	e.interact(u, "cv-uv", vx, vy, vw, vh, hk)
	if e.paint.stroking {
		a.paintMove()
		u.Wake(8 * time.Millisecond)
	}
	if u.focus == "" && !u.blocked() {
		a.uvKeys()
	}

	e.draw(a, vx, vy, vw, vh)

	// properties
	px := cx + cw - panelW
	bx, by, bw, bh := a.propsRegion(px, cy, panelW, ch, "Properties")
	defer a.propsEnd()
	if a.propsRailOn {
		return
	}
	off := u.BeginScroll("props-uv", bx, by, bw, bh)
	pad := u.dp(8)
	x, w := bx+pad, bw-2*pad
	y := by + pad - off
	start := y
	y = a.uvScopePanel(x, y, w)
	if e.paint.on {
		y = a.uvPaintPanel(x, y, w)
	}
	y = a.matPanel(x, y, w)
	y = a.uvProjectPanel(x, y, w)
	y = a.uvUnwrapPanel(x, y, w)
	y = a.uvTransformPanel(x, y, w)
	if !e.paint.on {
		y = a.uvPaintPanel(x, y, w)
	}
	y = a.uvPicturePanel(x, y, w)
	tips := "Paint turns the left mouse button into a brush: pick a color, then paint straight on the picture. Brush, Eraser, Pick (takes a color from the picture) and Fill (floods an area of similar color) are in the Paint panel.\n\nClick a corner or a face to select it. Shift+click adds or removes. Drag selected corners to move them; drag empty space to pan. Box Select, or Shift+drag, selects every corner inside a box.\n\nArrow keys nudge the selection by one pixel of the picture (Shift: eight). L selects the whole island. Ctrl+A selects everything shown."
	tf := u.F(4, 12.5)
	th2 := u.ParaHeight(tf, tips, w-2*u.dp(panelPad), 1.4)
	y = a.panel("uv-tips", "Tips", x, y, w, th2, false, func(px, py, pw float32) {
		u.Para(tf, tips, px, py, pw, th.Muted, 1.4)
	})
	u.EndScroll("props-uv", bx, by, bw, bh, y-start+2*pad)
}

// uvKeys: Ctrl+A, L, Esc and the arrow keys.
func (a *App) uvKeys() {
	u, m, e := a.UI, a.M, a.uv
	for _, k := range u.In.Keys {
		if a.keyIs(k, "linked") {
			a.selectLinked()
			continue
		}
		switch k.Key {
		case KeyA:
			if k.Ctrl {
				e.selectAll(m)
			}
		case KeyEscape:
			e.sel = map[core.UVRef]bool{}
		case KeyLeft, KeyRight, KeyUp, KeyDown:
			if len(e.sel) == 0 {
				continue
			}
			_, tw, th := a.uvMaterial()
			if tw < 1 || th < 1 {
				tw, th = 256, 256
			}
			step := float32(1)
			if k.Shift {
				step = 8
			}
			var du, dv float32
			switch k.Key {
			case KeyLeft:
				du = -step / float32(tw)
			case KeyRight:
				du = step / float32(tw)
			case KeyUp:
				dv = step / float32(th)
			case KeyDown:
				dv = -step / float32(th)
			}
			m.CheckpointKey("uvnudge", u.In.Now)
			m.NudgeUV(e.refs(), du, dv)
		}
	}
}

// ---------------------------------------------------------------- painting

func (e *uvEditor) draw(a *App, vx, vy, vw, vh float32) {
	u, th, m := a.UI, a.UI.Th, a.M
	c := u.C
	e.setRect(u, vx, vy, vw, vh)
	c.PushClip(image.Rect(round(vx), round(vy), round(vx+vw), round(vy+vh)))
	c.FillRectF(vx, vy, vw, vh, th.Canvas)
	if !finite(e.vp.OffX) || !finite(e.vp.OffY) || !finite(e.vp.Scale) || e.vp.Scale <= 0 {
		e.fit = true
	}
	if e.fit {
		e.fit = false
		lo, hi := [2]float32{0, 0}, [2]float32{1, 1}
		m.Lock()
		for _, k := range e.scope {
			if t := m.Triangles[k]; t != nil && e.shown(t) {
				for _, uv := range t.UV {
					for i := 0; i < 2; i++ {
						v := uv[i]
						if v < -3 {
							v = -3
						}
						if v > 4 {
							v = 4
						}
						lo[i], hi[i] = minf(lo[i], v), maxf(hi[i], v)
					}
				}
			}
		}
		m.Unlock()
		e.vp.Fit(lo[0], hi[0], lo[1], hi[1])
	}

	// the picture: dim copies around the square it belongs to, then the picture itself
	var tex *gfx.Texture
	name := "no picture"
	if mt := m.MaterialAt(e.mat); mt != nil {
		name = mt.Name
		if !e.hidePic {
			tex = a.texs.texture(mt)
		}
	}
	x0, y0, x1, y1 := e.sx(0), e.sy(1), e.sx(1), e.sy(0)
	quad := func(ax, ay, bx, by float32, ua, va, ub, vb float32, light int) {
		// the rectangle (ax,ay)-(bx,by) on screen shows picture coordinates (ua,va)-(ub,vb) (v up)
		c.FillTriangleTex(ax, ay, ua, 1-va, bx, ay, ub, 1-va, bx, by, ub, 1-vb, tex, light, gfx.Color{})
		c.FillTriangleTex(ax, ay, ua, 1-va, bx, by, ub, 1-vb, ax, by, ua, 1-vb, tex, light, gfx.Color{})
	}
	if tex != nil {
		quad(e.sx(-1), e.sy(2), e.sx(2), e.sy(-1), -1, 2, 2, -1, 70)
		// a checker behind the picture, so see-through parts can be told from dark ones
		checker(c, x0, y1, x1-x0, y0-y1, u.dp(10))
		quad(x0, y0, x1, y1, 0, 1, 1, 0, 256)
	} else {
		c.FillRectF(x0, y0, x1-x0, y1-y0, th.Card)
		if len(e.scope) > 0 && !e.hidePic {
			f := u.F(4, 12.5)
			msg := "No picture yet. Add one in the Material panel."
			if m.MaterialAt(e.mat) != nil {
				msg = ""
			}
			if msg != "" && x1-x0 > f.Width(msg)+u.dp(20) {
				u.Text(f, msg, (x0+x1)/2-f.Width(msg)/2, (y0+y1)/2+f.Ascent/2, th.Muted)
			}
		}
	}
	// guide lines every quarter, and the border of the picture
	t := float32(maxi(1, int(u.Sc+0.5)))
	for i := 1; i < 4; i++ {
		f := float32(i) / 4
		c.FillRectF(e.sx(f), y1, t, y0-y1, gfx.RGBA(0xffffff, 0x26))
		c.FillRectF(x0, e.sy(f), x1-x0, t, gfx.RGBA(0xffffff, 0x26))
	}
	bc := th.Text.WithAlpha(0xb0)
	c.FillRectF(x0-t, y1-t, x1-x0+2*t, t, bc)
	c.FillRectF(x0-t, y0, x1-x0+2*t, t, bc)
	c.FillRectF(x0-t, y1, t, y0-y1, bc)
	c.FillRectF(x1, y1, t, y0-y1, bc)

	// the faces
	m.Lock()
	var shown []*core.Triangle
	var ids []int
	for _, k := range e.scope {
		if tr := m.Triangles[k]; tr != nil && e.shown(tr) {
			shown = append(shown, tr)
			ids = append(ids, k)
		}
	}
	w, h := vw, vh
	onScreen := func(p [3][2]float32) bool {
		return !(max3(p[0][0], p[1][0], p[2][0]) < vx || min3(p[0][0], p[1][0], p[2][0]) > vx+w ||
			max3(p[0][1], p[1][1], p[2][1]) < vy || min3(p[0][1], p[1][1], p[2][1]) > vy+h)
	}
	halo := len(shown) < 1200 // the soft outline costs several times as much as a plain line
	line := gfx.RGBA(0xffffff, 0xd0)
	shadow := gfx.RGBA(0x000000, 0x80)
	if len(shown) > 20000 {
		line = gfx.RGBA(0xffffff, 0x90)
	}
	for pass := 0; pass < 2; pass++ { // plain faces first, selected faces on top
		for i, tr := range shown {
			sel := e.faceSelected(ids[i])
			if (pass == 1) != sel {
				continue
			}
			var p [3][2]float32
			for k := 0; k < 3; k++ {
				p[k] = [2]float32{e.sx(tr.UV[k][0]), e.sy(tr.UV[k][1])}
			}
			if !onScreen(p) {
				continue
			}
			if sel {
				c.FillTriangle(p[0][0], p[0][1], p[1][0], p[1][1], p[2][0], p[2][1], th.Orange.WithAlpha(0x40))
			}
			for k := 0; k < 3; k++ {
				ax, ay, bx, by := p[k][0], p[k][1], p[(k+1)%3][0], p[(k+1)%3][1]
				switch {
				case sel && halo:
					c.Line(ax, ay, bx, by, 1.4*u.Sc, th.Orange)
				case sel:
					c.LineFast(ax, ay, bx, by, th.Orange)
				case halo:
					c.Line(ax, ay, bx, by, 2.6*u.Sc, shadow)
					c.Line(ax, ay, bx, by, 1.1*u.Sc, line)
				default:
					c.LineFast(ax, ay, bx, by, line)
				}
			}
		}
	}
	// corners
	half := 2.4 * u.Sc
	if len(shown) < 4000 {
		for _, tr := range shown {
			for k := 0; k < 3; k++ {
				px, py := e.sx(tr.UV[k][0]), e.sy(tr.UV[k][1])
				if px < vx || px > vx+w || py < vy || py > vy+h {
					continue
				}
				c.FillRectF(px-half, py-half, 2*half, 2*half, gfx.RGBA(0x000000, 0xa0))
				c.FillRectF(px-half+u.Sc, py-half+u.Sc, 2*half-2*u.Sc, 2*half-2*u.Sc, gfx.RGBA(0xffffff, 0xf0))
			}
		}
	}
	for i := range ids {
		tr := shown[i]
		for k := 0; k < 3; k++ {
			if !e.sel[core.UVRef{Tri: ids[i], Corner: k}] {
				continue
			}
			px, py := e.sx(tr.UV[k][0]), e.sy(tr.UV[k][1])
			if px < vx-8 || px > vx+w+8 || py < vy-8 || py > vy+h+8 {
				continue
			}
			c.FillRectF(px-half-u.Sc, py-half-u.Sc, 2*half+2*u.Sc, 2*half+2*u.Sc, gfx.RGBA(0x000000, 0xc0))
			c.FillRectF(px-half, py-half, 2*half, 2*half, th.Orange)
		}
	}
	missing := 0
	for _, k := range e.scope {
		if tr := m.Triangles[k]; tr != nil && !tr.HasUV {
			missing++
		}
	}
	m.Unlock()

	// the size of the brush under the pointer
	if e.paint.on && (e.paint.tool == paintBrush || e.paint.tool == paintEraser) && u.Over(vx, vy, vw, vh) {
		if mt := m.MaterialAt(e.mat); mt != nil && mt.W > 0 {
			rad := e.paint.radius() * (x1 - x0) / float32(mt.W)
			cx, cy := u.In.MX, u.In.MY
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
	}

	// overlay text, top left
	tc := th.Text.WithAlpha(0xd8)
	f1, f2 := u.F(5, 13), u.F(4, 12)
	bx0, by0 := vx+u.dp(12), vy+u.dp(10)
	c.Text(f1, "UV  |  "+name, bx0, by0+f1.Ascent, tc)
	read := itoa(len(e.sel)) + " corners selected"
	if len(shown) == 0 {
		read = "No faces with coordinates here yet. Project or Unwrap them."
	} else if missing > 0 {
		read += "  |  " + plural(missing, "face has", "faces have") + " no coordinates yet"
	}
	c.Text(f2, read, bx0, by0+f1.Ascent+f1.Descent+u.dp(3)+f2.Ascent, th.Text.WithAlpha(0xa0))
	e.drawBox(u)
	c.PopClip()
}

// ---------------------------------------------------------------- panels

// segRow draws a row of choice buttons and returns the one clicked (-1 for none).
func (a *App) segRow(px, py, pw float32, id string, labels []string, cur int, enabled bool) int {
	return a.UI.Segments(id, px, py, pw, a.UI.dp(toolBtnH), labels, cur, enabled)
}

func (a *App) uvScopePanel(x, y, w float32) float32 {
	u, th, m, e := a.UI, a.UI.Th, a.M, a.uv
	cf := u.F(4, 12.5)
	n := len(e.scope)
	a.panelSumFor("uv-scope", plural(n, "face", "faces"), false)
	text := "Working on " + plural(n, "face", "faces") + "."
	if n == 0 {
		text = "There are no faces yet. Add faces in the Faces editor first."
	} else if e.picked {
		text = "Working on the " + plural(n, "face", "faces") + " selected in Faces."
	} else {
		text = "Nothing is selected in Faces, so the tools work on all " + plural(n, "face", "faces") + "."
	}
	m.Lock()
	missing := 0
	for _, k := range e.scope {
		if t := m.Triangles[k]; t != nil && !t.HasUV {
			missing++
		}
	}
	m.Unlock()
	if missing > 0 && n > 0 {
		text += "\n" + plural(missing, "face has", "faces have") + " no coordinates yet."
	}
	hgt := u.ParaHeight(cf, text, w-2*u.dp(panelPad), 1.35)
	btn, gap := u.dp(toolBtnH), u.dp(6)
	lab := cf.Ascent + cf.Descent + u.dp(5)
	extra := float32(0)
	if e.picked {
		extra += gap + btn
	}
	nParts := len(a.parts)
	if nParts > 0 {
		extra += gap + lab + float32((nParts+1)/2)*(btn+gap) - gap
	}
	return a.panel("uv-scope", "Faces", x, y, w, hgt+extra, true, func(px, py, pw float32) {
		u.Para(cf, text, px, py, pw, th.Body, 1.35)
		py += hgt
		if e.picked {
			py += gap
			if u.Button("uv-allfaces", px, py, pw, btn, "Use All Faces", BtnTonal, nil, true) {
				a.tris.clear()
			}
			py += btn
		}
		if nParts > 0 {
			py += gap
			u.Text(cf, "Faces of a part", px, py+cf.Ascent, th.Muted)
			py += lab
			half := (pw - gap) / 2
			for i, p := range a.parts {
				bx := px + float32(i%2)*(half+gap)
				by := py + float32(i/2)*(btn+gap)
				if u.Button("uv-part"+itoa(i), bx, by, half, btn, cf.Fit(p.name, half-u.dp(14)), BtnTonal, nil, len(a.partIDs(p)) > 0) {
					a.selectPartFaces(p)
				}
			}
		}
	})
}

func (a *App) uvProjectPanel(x, y, w float32) float32 {
	u, th, e := a.UI, a.UI.Th, a.uv
	cf := u.F(4, 12.5)
	btn, gap := u.dp(toolBtnH), u.dp(6)
	lab := cf.Ascent + cf.Descent + u.dp(5)
	hint := map[int]string{
		0: "Projects straight through the mesh, as seen from the chosen view.",
		1: "Every face is projected from the side it mostly faces. Each side shows the whole picture.",
		2: "Wraps the picture around the chosen axis. The flat ends are projected straight on.",
		3: "Wraps the picture around a point, like a globe, with the poles on the chosen axis.",
	}[e.mode]
	hh := u.ParaHeight(cf, hint, w-2*u.dp(panelPad), 1.3)
	body := 2*btn + gap + u.dp(4) + lab + btn + gap + u.dp(28) + gap + btn + gap + hh
	return a.panel("uv-project", "Project", x, y, w, body, true, func(px, py, pw float32) {
		half := (pw - gap) / 2
		for i, l := range uvModeNames {
			kind := BtnTonal
			if i == e.mode {
				kind = BtnFilled
			}
			bx := px + float32(i%2)*(half+gap)
			by := py + float32(i/2)*(btn+gap)
			if u.Button("uv-mode"+l, bx, by, half, btn, l, kind, nil, true) {
				e.mode = i
			}
		}
		py += 2*btn + gap + u.dp(4)
		caption := "Look from"
		if e.mode >= 2 {
			caption = "Around the"
		}
		u.Text(cf, caption, px, py+cf.Ascent, th.Muted)
		py += lab
		labels := make([]string, 3)
		cur := 0
		for i, ax := range uvAxes {
			labels[i] = ax.view
			if e.mode >= 2 {
				labels[i] = ax.name
			}
			if ax.axis == e.axis {
				cur = i
			}
		}
		if i := a.segRow(px, py, pw, "uv-axis", labels, cur, e.mode != 1); i >= 0 {
			e.axis = uvAxes[i].axis
		}
		py += btn + gap
		if e.mode <= 1 {
			u.Checkbox("uv-stretch", px, py, pw, "Stretch to fill the picture", &e.stretch)
		} else {
			u.Text(cf, "Fills the whole picture", px, py+u.dp(14)+cf.Ascent/2, th.Muted)
		}
		py += u.dp(28) + gap
		if u.Button("uv-project", px, py, pw, btn, "Project", BtnFilled, nil, len(e.scope) > 0) {
			a.uvProject()
		}
		py += btn + gap
		u.Para(cf, hint, px, py, pw, th.Muted, 1.3)
	})
}

func (a *App) uvUnwrapPanel(x, y, w float32) float32 {
	u, th, e := a.UI, a.UI.Th, a.uv
	cf := u.F(4, 12.5)
	btn, gap := u.dp(toolBtnH), u.dp(6)
	hint := "Cuts the faces into islands of similar direction and lays them side by side in the picture without overlapping."
	hh := u.ParaHeight(cf, hint, w-2*u.dp(panelPad), 1.3)
	body := 2*u.dp(propRowH) + btn + gap + hh
	return a.panel("uv-unwrap", "Auto Unwrap", x, y, w, body, true, func(px, py, pw float32) {
		a.propField(px, py, pw, "Angle", "uv-angle", &e.angle, TextOpts{Filter: NumberRune})
		py += u.dp(propRowH)
		a.propField(px, py, pw, "Gap", "uv-gap", &e.gap, TextOpts{Filter: NumberRune})
		py += u.dp(propRowH)
		if u.Button("uv-unwrap", px, py, pw, btn, "Unwrap", BtnFilled, nil, len(e.scope) > 0) {
			a.uvUnwrap()
		}
		py += btn + gap
		u.Para(cf, hint, px, py, pw, th.Muted, 1.3)
	})
}

func (a *App) uvTransformPanel(x, y, w float32) float32 {
	u, th, e := a.UI, a.UI.Th, a.uv
	cf := u.F(4, 12.5)
	btn, gap := u.dp(toolBtnH), u.dp(6)
	row := u.dp(propRowH)
	hint := "Works on the selected corners, or on everything shown when none is selected."
	hh := u.ParaHeight(cf, hint, w-2*u.dp(panelPad), 1.3)
	body := 4*row + 5*(btn+gap) + hh
	return a.panel("uv-transform", "Transform", x, y, w, body, true, func(px, py, pw float32) {
		half := (pw - gap) / 2
		a.propField(px, py, pw, "Move U", "uv-mu", &e.mvU, TextOpts{Filter: NumberRune})
		py += row
		a.propField(px, py, pw, "Move V", "uv-mv", &e.mvV, TextOpts{Filter: NumberRune})
		py += row
		if u.Button("uv-move", px, py, pw, btn, "Move", BtnTonal, nil, true) {
			a.uvMove()
		}
		py += btn + gap
		a.propField(px, py, pw, "Scale", "uv-scale", &e.scl, TextOpts{Filter: NumberRune})
		py += row
		if u.Button("uv-scalebtn", px, py, pw, btn, "Scale", BtnTonal, nil, true) {
			a.uvScale()
		}
		py += btn + gap
		a.propField(px, py, pw, "Rotate", "uv-rotate", &e.rot, TextOpts{Filter: NumberRune})
		py += row
		if u.Button("uv-rotbtn", px, py, pw, btn, "Rotate (degrees)", BtnTonal, nil, true) {
			a.uvRotate()
		}
		py += btn + gap
		if u.Button("uv-flipu", px, py, half, btn, "Flip U", BtnTonal, nil, true) {
			a.uvFlip(0)
		}
		if u.Button("uv-flipv", px+half+gap, py, half, btn, "Flip V", BtnTonal, nil, true) {
			a.uvFlip(1)
		}
		py += btn + gap
		if u.Button("uv-fit", px, py, pw, btn, "Fit to Picture", BtnTonal, nil, true) {
			a.uvFit()
		}
		py += btn + gap
		u.Para(cf, hint, px, py, pw, th.Muted, 1.3)
	})
}

// ---------------------------------------------------------------- actions

func (a *App) uvWhere() string {
	if a.uv.picked {
		return "the selected faces"
	}
	return "all faces"
}

func (a *App) uvProject() {
	e, m := a.uv, a.M
	ids, _ := a.uvScope()
	if len(ids) == 0 {
		a.showToast("There are no faces to project.", "", nil)
		return
	}
	mat, tw, th := a.uvMaterial()
	n := m.ProjectUV(ids, core.ProjOpts{Mode: core.ProjMode(e.mode), Axis: e.axis, Stretch: e.stretch, TexW: tw, TexH: th, Mat: mat})
	if n == 0 {
		a.showToast("Nothing was projected.", "", nil)
		return
	}
	e.sel = map[core.UVRef]bool{}
	e.fit = true
	msg := uvModeNames[e.mode] + " projection on " + plural(n, "face", "faces") + "."
	if mat == 0 {
		msg += " Add a picture to see it."
	}
	a.showToast(msg, "Undo", a.undo)
}

func (a *App) uvUnwrap() {
	e, m := a.uv, a.M
	ids, _ := a.uvScope()
	if len(ids) == 0 {
		a.showToast("There are no faces to unwrap.", "", nil)
		return
	}
	ang, ok1 := core.ParseFloat(strings.TrimSpace(e.angle))
	gap, ok2 := core.ParseFloat(strings.TrimSpace(e.gap))
	if !ok1 || !ok2 {
		a.showToast("Type a number in the Angle and Gap boxes first.", "", nil)
		return
	}
	mat, tw, th := a.uvMaterial()
	n := m.AutoUnwrap(ids, core.UnwrapOpts{Angle: ang, Margin: gap, TexW: tw, TexH: th, Mat: mat})
	if n == 0 {
		a.showToast("Nothing was unwrapped.", "", nil)
		return
	}
	e.sel = map[core.UVRef]bool{}
	e.fit = true
	a.showToast("Unwrapped "+plural(len(ids), "face", "faces")+" into "+plural(n, "island", "islands")+".", "Undo", a.undo)
}

func (a *App) uvTargets() []core.UVRef {
	refs, _ := a.uv.targets(a.M)
	if len(refs) == 0 {
		a.showToast("There are no coordinates to change yet. Project or Unwrap the faces first.", "", nil)
	}
	return refs
}

func (a *App) uvMove() {
	du, ok1 := core.ParseFloat(strings.TrimSpace(a.uv.mvU))
	dv, ok2 := core.ParseFloat(strings.TrimSpace(a.uv.mvV))
	if !ok1 || !ok2 {
		a.showToast("Type numbers in the Move boxes first.", "", nil)
		return
	}
	if refs := a.uvTargets(); len(refs) > 0 {
		a.M.MoveUV(refs, du, dv)
	}
}

func (a *App) uvScale() {
	s, ok := core.ParseFloat(strings.TrimSpace(a.uv.scl))
	if !ok || s == 0 {
		a.showToast("Type a number other than 0 in the Scale box.", "", nil)
		return
	}
	if refs := a.uvTargets(); len(refs) > 0 {
		a.M.ScaleUV(refs, s, s)
	}
}

func (a *App) uvRotate() {
	d, ok := core.ParseFloat(strings.TrimSpace(a.uv.rot))
	if !ok {
		a.showToast("Type the angle in degrees in the Rotate box.", "", nil)
		return
	}
	_, tw, th := a.uvMaterial()
	if refs := a.uvTargets(); len(refs) > 0 {
		a.M.RotateUV(refs, d, tw, th)
	}
}

func (a *App) uvFlip(axis int) {
	if refs := a.uvTargets(); len(refs) > 0 {
		a.M.FlipUV(refs, axis)
	}
}

func (a *App) uvFit() {
	_, tw, th := a.uvMaterial()
	if refs := a.uvTargets(); len(refs) > 0 {
		a.M.FitUV(refs, a.uv.stretch, tw, th)
		a.uv.fit = true
	}
}

// UVCornerScreen is where a face corner is drawn in the UV editor, in window pixels (used by the tests).
func (a *App) UVCornerScreen(tri, corner int) (x, y float32, ok bool) {
	m := a.M
	m.Lock()
	defer m.Unlock()
	t := m.Triangles[tri]
	if t == nil || !t.HasUV || corner < 0 || corner > 2 {
		return 0, 0, false
	}
	return a.uv.sx(t.UV[corner][0]), a.uv.sy(t.UV[corner][1]), true
}

// UVSelected is the number of corners selected in the UV editor (used by the tests).
func (a *App) UVSelected() int { return len(a.uv.sel) }

// UVPoint is where a picture coordinate is drawn in the UV editor, in window pixels (used by the tests).
func (a *App) UVPoint(u, v float32) (x, y float32) { return a.uv.sx(u), a.uv.sy(v) }

// PaintColor is the color the brush paints with (used by the tests).
func (a *App) PaintColor() (r, g, b uint8) {
	c := a.uv.paint.col
	return c.R, c.G, c.B
}

// PaintOn says whether painting is switched on (used by the tests).
func (a *App) PaintOn() bool { return a.uv != nil && a.uv.paint.on }

// checker fills a rectangle with a light and dark gray chequer pattern (the cells are screen pixels), drawing only
// the part that is inside the window.
func checker(c *gfx.Canvas, x, y, w, h, cell float32) {
	if cell < 2 || w <= 0 || h <= 0 {
		return
	}
	x1, y1 := minf(x+w, float32(c.Width())), minf(y+h, float32(c.Height()))
	cx0, cy0 := maxf(x, 0), maxf(y, 0)
	if cx0 >= x1 || cy0 >= y1 {
		return
	}
	a, b := gfx.RGB(0x5a5a5e), gfx.RGB(0x3c3c40)
	i0, j0 := int((cx0-x)/cell), int((cy0-y)/cell)
	for j := j0; y+float32(j)*cell < y1; j++ {
		for i := i0; x+float32(i)*cell < x1; i++ {
			rx, ry := x+float32(i)*cell, y+float32(j)*cell
			rw, rh := minf(cell, x1-rx), minf(cell, y1-ry)
			col := a
			if (i+j)%2 == 1 {
				col = b
			}
			c.FillRectF(rx, ry, rw, rh, col)
		}
	}
}
