package app

import (
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"forge/core"
	"forge/gfx"
)

// The Current model card on Home: a picture of the open model, its name and counts, and the buttons that act on it
// (Continue editing, Export, Watermark, Delete All). While no model is open the same card holds a drop zone.
//
// The picture is a live view of the model with the camera of the Orbit view and the same controls: drag with the right or
// middle button to look at it from another side, with the left button (or Shift and the right or middle one) to move
// it, turn the wheel to zoom (towards the mouse), click an axis of the widget to look along it. It starts at the best
// view the app finds for the model, which the Best view button (or 0) goes back to, and follows the model as it is edited. While the view is being moved it is drawn
// smaller so it keeps up, then once more at full quality; a model too large to draw gets the line drawing the Recent
// Models cards use.

const (
	homeStillMax = 1100                   // the longest side of the picture at rest, in pixels
	homeMoveMax  = 560                    // and while it is being moved by hand
	homeSettle   = 140 * time.Millisecond // the picture is sharp again this long after the last move
	homeFootH    = 32                     // dp: a row of buttons
	homePadDp    = 12
)

// homeView keeps what the picture needs between frames.
type homeView struct {
	m      *core.Model
	rev    uint64
	sc     *shotScene
	ok     bool // the model can be drawn (no vertex is out of range)
	img    *image.RGBA
	key    string
	seg    [][4]uint8
	segRev uint64
	segM   *core.Model

	// the camera: the same kind of view the Orbit editor has, and where it goes to show the model well
	cv     *canvasView
	home   homeHome
	anim   homeAnim
	camKey string
	moved  time.Time
}

func ftoa(f float32) string { return strconv.FormatFloat(float64(f), 'f', 4, 32) }

// HomeCamera is where the camera of the picture on Home is: the turn, the tilt and the zoom (1 is the best view as it
// was framed). The preview tests use it.
func (a *App) HomeCamera() (yaw, pitch, zoom float32) {
	v := &a.hv
	if v.cv == nil || !v.home.set {
		return 0, 0, 1
	}
	zoom = 1
	if v.home.scale > 0 && v.cv.vp.Width == v.home.width {
		zoom = v.cv.vp.Scale / v.home.scale
	}
	return v.cv.cam.yaw, v.cv.cam.pitch, zoom
}

// HomeBest is the angle the picture on Home counts as the best view of the model. The preview tests use it.
func (a *App) HomeBest() (yaw, pitch float32) { return a.hv.home.yaw, a.hv.home.pitch }

// HomeAtBest says whether the camera of the picture on Home is at the best view, as framed.
func (a *App) HomeAtBest() bool {
	v := &a.hv
	return v.cv != nil && v.atHome(v.cv.vp.Width, v.cv.vp.Height)
}

// modelName is what the card calls the open model: the file it came from, or a plain word.
func (a *App) modelName() string {
	if len(a.S.Held) > 0 {
		return baseName(a.S.Held[0].Path)
	}
	return "Untitled model"
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[i+1:]
		}
	}
	return p
}

// continueScreen is the editor the Continue editing button leads to: the one the person was in, or Vertices.
func (a *App) continueScreen() Screen {
	if s := a.continueTarget(); s != ScrHome {
		return s
	}
	return ScrNodes
}

// homeMainMin is the least height at which the Current model card shows its buttons.
func (a *App) homeMainMin(started bool) float32 {
	u := a.UI
	foot := u.dp(homeFootH)
	if started {
		foot = 2*u.dp(homeFootH) + u.dp(8)
	}
	return u.dp(hHead+1) + 2*u.dp(homePadDp) + foot
}

// homeCurrent draws the card.
func (a *App) homeCurrent(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	by := a.hCard(x, y, w, h, "Current model", IconBox)
	pad, g, bh := u.dp(homePadDp), u.dp(8), u.dp(homeFootH)
	started := a.S.Started
	side := w >= u.dp(430)

	// the footer: the name and counts on the left, the buttons on the right (or under them when the card is narrow)
	var footH float32
	switch {
	case started && side:
		footH = 2*bh + g
	case started:
		footH = 2*bh + g + u.dp(40)
	default:
		footH = bh
	}
	footY := y + h - pad - footH
	clW := minf(maxf(w*0.5, u.dp(250)), u.dp(320))
	clW = minf(clW, w-2*pad)
	if !side {
		clW = w - 2*pad
	}
	cx := x + w - pad - clW
	if started {
		if side {
			a.homeInfo(x+pad, footY, cx-(x+pad)-u.dp(14), footH, 3)
		} else {
			a.homeInfo(x+pad, footY, w-2*pad, u.dp(36), 2)
		}
		btnY := footY
		if !side {
			btnY += u.dp(40)
		}
		if u.Button("h-cont", cx, btnY, clW, bh, "Continue editing", BtnFilled, nil, true) {
			a.go_(a.continueScreen())
		}
		a.modelButtons(cx, btnY+bh+g, clW, bh, false)
	} else {
		a.modelButtons(x+w-pad-minf(clW, w-2*pad), footY, minf(clW, w-2*pad), bh, false)
	}

	// the picture, or the drop zone, in what is left
	px, py := x+pad, by+pad
	pw, ph := w-2*pad, footY-u.dp(10)-py
	if !started {
		ph = footY - u.dp(8) - py
	}
	if ph < u.dp(40) {
		return
	}
	if started {
		a.homePreview(px, py, pw, ph)
		return
	}
	a.homeDrop(px, py, pw, ph)
	_ = c
	_ = th
}

// homeInfo writes the model's name, counts and size in up to lines lines.
func (a *App) homeInfo(x, y, w, h float32, lines int) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	nf, sf := u.F(6, 15), u.F(4, 12.5)
	n, t := a.M.Counts()
	rows := []struct {
		s string
		f *gfx.Face
		c gfx.Color
	}{
		{a.modelName(), nf, th.Text},
		{plural(n, "vertex", "vertices") + " · " + plural(t, "face", "faces"), sf, th.Muted},
		{"Size X x Y: " + strings.ReplaceAll(a.sizeText(), "  ", " "), sf, th.Muted},
	}
	if lines < len(rows) {
		rows = rows[:lines]
		if lines == 2 { // narrow: the size joins the counts when it fits
			if both := rows[1].s + " · " + a.sizeText(); sf.Width(both) <= w {
				rows[1].s = both
			}
		}
	}
	total := float32(0)
	for _, r := range rows {
		total += r.f.Ascent + r.f.Descent + u.dp(2)
	}
	ty := y + (h-total)/2
	for i, r := range rows {
		shown := r.f.Fit(r.s, w)
		c.Text(r.f, shown, x, ty+r.f.Ascent, r.c)
		if i == 0 {
			a.kindChip(x+r.f.Width(shown)+u.dp(10), ty+(r.f.Ascent+r.f.Descent)/2, x+w, a.M.Kind())
		}
		ty += r.f.Ascent + r.f.Descent + u.dp(2)
	}
}

// kindChip draws the model kind as a small rounded label that opens the Model Kind window. With no kind it is a faint
// "+ Kind" outline. It is skipped when there is no room before right.
func (a *App) kindChip(x, midY, right float32, kind string) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	f := u.F(4, 12)
	label := kind
	if label == "" {
		label = "+ Kind"
	}
	h := f.Ascent + f.Descent + u.dp(6)
	w := f.Width(label) + u.dp(18)
	if x+w > right {
		return
	}
	y := midY - h/2
	hover, _, clicked := u.behave("h-kind", x, y, w, h, true)
	if kind == "" {
		edge := th.Stroke
		if hover {
			edge = th.Accent
		}
		c.StrokeRoundRect(x, y, w, h, h/2, 1, edge)
		c.Text(f, label, x+u.dp(9), y+u.dp(3)+f.Ascent, th.Muted)
	} else {
		bg := th.Accent.WithAlpha(0xdd) // the same solid pill as on the recent cards
		if hover {
			bg = th.Accent
		}
		c.FillRoundRect(x, y, w, h, h/2, bg)
		c.Text(f, label, x+u.dp(9), y+u.dp(3)+f.Ascent, th.OnAccent)
	}
	if clicked {
		a.OpenKind()
	}
}

// homePreview draws the model in the rect and lets the mouse move the camera. The camera is the one of the Orbit view,
// with the same controls: the right or middle button turns, Shift with them (or the left button) moves, the wheel zooms
// at the pointer, the orientation widget turns to an axis and 7, 1, 3 and 0 pick Top, Front, Side and the best view.
func (a *App) homePreview(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	c.FillRoundRect(x, y, w, h, u.dp(5), th.Stroke)
	c.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(5)-1, th.Canvas)
	f := u.F(4, 12.5)
	say := func(s string) {
		c.Text(f, f.Fit(s, w-u.dp(16)), x+(w-minf(f.Width(s), w-u.dp(16)))/2, y+h/2+(f.Ascent-f.Descent)/2, th.Muted)
	}
	n, tris := a.M.Counts()
	if n == 0 {
		say("Nothing to show yet")
		return
	}
	v := &a.hv
	rev := a.M.Rev()
	if tris > previewFaces { // too large to draw: the line drawing
		if v.segM != a.M || v.segRev != rev || v.seg == nil {
			v.seg, v.segM, v.segRev = thumbSegments(a.M), a.M, rev
		}
		if len(v.seg) == 0 {
			say("No preview for a model this large")
			return
		}
		c.PushClip(imageRect(x, y, w, h))
		drawThumb(c, v.seg, x, y, w, h, u.dp(1.2), th.Helper.WithAlpha(0xe0))
		c.PopClip()
		return
	}
	newModel := v.m != a.M
	changed := newModel || v.rev != rev
	if changed || v.sc == nil { // the model changed (an edit, Undo, a new file): draw it again
		v.m, v.rev, v.img, v.key = a.M, rev, nil, ""
		v.sc = a.newScene()
		_, v.ok = a.ttBounds()
	}
	if !v.ok {
		say("Some vertices are too far from the center to draw")
		return
	}
	now := u.In.Now
	ix, iy, iw, ih := x+1, y+1, w-2, h-2
	cv := v.camera()
	oldW, oldH := cv.vp.Width, cv.vp.Height
	cv.setRect(u, ix, iy, iw, ih)

	// where the camera starts: the best view of the model, framed. It follows the model while nobody has moved it.
	switch {
	case v.home.set == false || newModel:
		a.homeFrame(v)
	case changed && v.atHome(oldW, oldH):
		a.homeFrame(v)
	case (oldW != cv.vp.Width || oldH != cv.vp.Height) && oldW > 0:
		if v.atHome(oldW, oldH) {
			a.homeFrame(v)
		} else { // the middle of the picture stays where it was
			cv.vp.OffX += (oldW - cv.vp.Width) / (2 * cv.vp.Scale)
			cv.vp.OffY += (oldH - cv.vp.Height) / (2 * cv.vp.Scale)
		}
	}
	a.homeStep(v, now)

	// the way back to the best view
	bw := u.F(4, 12.5).Width("Best view") + u.dp(40)
	bx, by, bh := x+w-u.dp(8)-bw, y+h-u.dp(8)-u.dp(26), u.dp(26)
	atHome := v.atHome(cv.vp.Width, cv.vp.Height)
	cv.hole = image.Rectangle{}
	if !atHome {
		cv.hole = image.Rect(round(bx), round(by), round(bx+bw), round(by+bh))
	}
	cv.interact(u, "h-view", ix, iy, iw, ih, nil)
	cv.stepGlide(u)
	a.homeKeys3d(v, x, y, w, h, now)

	key3 := ftoa(cv.cam.yaw) + "," + ftoa(cv.cam.pitch) + "," + ftoa(cv.vp.Scale) + "," + ftoa(cv.vp.OffX) + "," + ftoa(cv.vp.OffY)
	if key3 != v.camKey {
		v.camKey, v.moved = key3, now
	}
	moving := !now.IsZero() && !v.moved.IsZero() && now.Sub(v.moved) < homeSettle
	if moving {
		u.Wake(homeSettle - now.Sub(v.moved) + time.Millisecond) // one more frame, sharp
	}
	long := maxf(w, h)
	limit := float32(homeStillMax)
	if moving {
		limit = homeMoveMax
		switch {
		case tris > 25000:
			limit = 320
		case tris > 12000:
			limit = 420
		}
	}
	k := float32(1)
	if long > limit {
		k = limit / long
	}
	rw, rh := maxInt(int(float32(int(w-2))*k), 16), maxInt(int(float32(int(h-2))*k), 16)
	ss := 1
	if !moving && tris <= 12000 {
		ss = 2
	}
	key := itoa(rw) + "x" + itoa(rh) + "|" + itoa(ss) + "|" + itoa(int(th.Canvas.R)) + "|" + key3
	if !c.Skip && (v.img == nil || v.key != key) { // a frame that only runs the buttons draws nothing
		sc := v.sc
		sc.manual = true
		sc.mScale = cv.vp.Scale * u.Sc * float32(rw*ss) / (w - 2)
		sc.mOffX, sc.mOffY = cv.vp.OffX, cv.vp.OffY
		v.img = shrinkOpaque(a.shotRender(sc, rw, rh, ss, cv.cam.yaw, cv.cam.pitch, false, bgTheme))
		v.key = key
	}
	c.DrawImageRounded(v.img, imageRect(x+1, y+1, w-2, h-2), round(u.dp(4)))

	// the orientation widget, where the Orbit view has it
	if iw > u.dp(220) && ih > u.dp(160) {
		r := u.dp(36)
		c.PushClip(imageRect(ix, iy, iw, ih))
		cv.drawOrbitGizmo(u, ix+iw-r-u.dp(18), iy+r+u.dp(14), r)
		c.PopClip()
	}
	if !atHome {
		if u.Button("h-viewreset", bx, by, bw, bh, "Best view", BtnTonal, IconFrame, true) {
			a.homeReset(v, now)
		}
	}
	if w >= u.dp(300) && h >= u.dp(120) {
		hf := u.F(4, 11.5)
		hint := "Right-drag to turn · Left-drag to move · Scroll to zoom"
		if hf.Width(hint) > w-u.dp(24)-bw {
			hint = "Right-drag to turn · Scroll to zoom"
		}
		a2 := uint8(0x90)
		if cv.pressing {
			a2 = 0x30
		}
		c.Text(hf, hf.Fit(hint, w-u.dp(24)-bw), x+u.dp(12), y+h-u.dp(10), th.Muted.WithAlpha(a2))
	}
}

// homeHome is where the camera goes to show the model well: the best view, framed.
type homeHome struct {
	set               bool
	yaw, pitch        float32
	scale, offX, offY float32
	width, height     float32 // the size of the view (in dp) it was framed for
	model             *core.Model
}

// camera is the picture's camera: the same kind of view the Orbit editor has, so it is driven by the same code.
func (v *homeView) camera() *canvasView {
	if v.cv == nil {
		v.cv = newCanvasView()
		v.cv.view = orbitView
	}
	return v.cv
}

// atHome says whether the camera is where homeFrame left it (for a view of the given size).
func (v *homeView) atHome(w, h float32) bool {
	cv, hm := v.cv, &v.home
	if cv == nil || !hm.set || w != hm.width || h != hm.height {
		return cv == nil || !hm.set
	}
	if v.anim.on {
		return false
	}
	near := func(a, b float32) bool { return abs32(a-b) < 1e-3 }
	return near(cv.cam.yaw, hm.yaw) && near(cv.cam.pitch, hm.pitch) &&
		abs32(cv.vp.Scale-hm.scale) <= 1e-3*hm.scale &&
		abs32(cv.vp.OffX-hm.offX)*hm.scale < 0.5 && abs32(cv.vp.OffY-hm.offY)*hm.scale < 0.5
}

// homeTarget is the angle and the framing of the best view for the model, in the camera's view as it is now.
func (a *App) homeTarget(v *homeView) (yaw, pitch, scale, offX, offY float32) {
	cv := v.camera()
	yaw, pitch, _ = bestView(a.M)
	sy, sp := cv.cam.yaw, cv.cam.pitch
	s0, x0, y0 := cv.vp.Scale, cv.vp.OffX, cv.vp.OffY
	cv.cam.yaw, cv.cam.pitch = yaw, pitch
	if b, ok := cv.planeBounds(a.M); ok {
		cv.vp.Fit(b[0], b[1], b[2], b[3])
	}
	scale, offX, offY = cv.vp.Scale, cv.vp.OffX, cv.vp.OffY
	cv.cam.yaw, cv.cam.pitch = sy, sp
	cv.vp.Scale, cv.vp.OffX, cv.vp.OffY = s0, x0, y0
	return
}

// homeFrame puts the camera at the best view of the model at once.
func (a *App) homeFrame(v *homeView) {
	cv := v.camera()
	yaw, pitch, s, ox, oy := a.homeTarget(v)
	cv.cam.glide.on = false
	v.anim.on = false
	cv.cam.yaw, cv.cam.pitch = yaw, pitch
	cv.vp.Scale, cv.vp.OffX, cv.vp.OffY = s, ox, oy
	cv.aimAtMesh(a.M)
	v.home = homeHome{set: true, yaw: yaw, pitch: pitch, scale: s, offX: ox, offY: oy, width: cv.vp.Width, height: cv.vp.Height, model: a.M}
}

// homeReset takes the camera back to the best view, smoothly unless animations are off.
func (a *App) homeReset(v *homeView, now time.Time) {
	cv := v.camera()
	yaw, pitch, s, ox, oy := a.homeTarget(v)
	if !a.animOn() || now.IsZero() {
		a.homeFrame(v)
		return
	}
	cv.cam.glide.on = false
	cv.aimAtMesh(a.M)
	v.home = homeHome{set: true, yaw: yaw, pitch: pitch, scale: s, offX: ox, offY: oy, width: cv.vp.Width, height: cv.vp.Height, model: a.M}
	v.anim = homeAnim{on: true, t0: now,
		y0: cv.cam.yaw, p0: cv.cam.pitch, s0: cv.vp.Scale, x0: cv.vp.OffX, yy0: cv.vp.OffY,
		y1: cv.cam.yaw + wrapAngle(yaw-cv.cam.yaw), yT: yaw, p1: pitch, s1: s, x1: ox, yy1: oy}
}

// homeAnim is the smooth turn back to the best view.
type homeAnim struct {
	on                  bool
	t0                  time.Time
	y0, p0, s0, x0, yy0 float32
	y1, p1, s1, x1, yy1 float32
	yT                  float32 // the angle to end on, exactly
}

// homeStep moves the turn back to the best view along, asking for another frame while it runs.
func (a *App) homeStep(v *homeView, now time.Time) {
	an := &v.anim
	if !an.on {
		return
	}
	cv, u := v.camera(), a.UI
	if cv.pressing || cv.cam.glide.on { // the person took the camera over
		an.on = false
		return
	}
	k := clamp01(float32(now.Sub(an.t0)) / float32(camGlideTime*2))
	e := easeOutCubic(k)
	cv.cam.set(an.y0+(an.y1-an.y0)*e, an.p0+(an.p1-an.p0)*e)
	cv.vp.Scale = float32(math.Exp(float64(lerp(float32(math.Log(float64(an.s0))), float32(math.Log(float64(an.s1))), e))))
	cv.vp.OffX, cv.vp.OffY = lerp(an.x0, an.x1, e), lerp(an.yy0, an.yy1, e)
	if k >= 1 {
		an.on = false
		cv.cam.yaw, cv.cam.pitch = an.yT, an.p1
		cv.vp.Scale, cv.vp.OffX, cv.vp.OffY = an.s1, an.x1, an.yy1
		v.home.yaw, v.home.pitch = cv.cam.yaw, cv.cam.pitch
	} else {
		u.Wake(16 * time.Millisecond)
	}
}

// homeKeys3d is 7 (Top), 1 (Front), 3 (Side) and 0 (the best view) while the pointer is over the picture, as in the editors.
func (a *App) homeKeys3d(v *homeView, x, y, w, h float32, now time.Time) {
	u := a.UI
	in := u.In
	if len(in.Keys) == 0 || u.focus != "" || !u.Over(x, y, w, h) || u.blocked() {
		return
	}
	cv := v.camera()
	for _, k := range in.Keys {
		switch {
		case a.keyIs(k, "view-top"):
			yaw, pitch := axisViewAngles(2, false)
			cv.glideTo(yaw, pitch, now, a.animOn())
			v.anim.on = false
		case a.keyIs(k, "view-front"):
			yaw, pitch := axisViewAngles(1, true)
			cv.glideTo(yaw, pitch, now, a.animOn())
			v.anim.on = false
		case a.keyIs(k, "view-side"):
			yaw, pitch := axisViewAngles(0, false)
			cv.glideTo(yaw, pitch, now, a.animOn())
			v.anim.on = false
		case a.keyIs(k, "view-orbit"):
			a.homeReset(v, now)
		}
	}
}

// homeDrop is the drop zone shown while no model is open: a dashed frame, a picture, and the two ways to start.
func (a *App) homeDrop(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	c.FillRoundRect(x, y, w, h, u.dp(6), th.Card.Mix(th.Row, 0.25))
	dash, gap := u.dp(9), u.dp(7)
	in := u.dp(6)
	col := th.Muted.WithAlpha(0x70)
	lw := u.dp(1.4)
	for px := x + in + u.dp(6); px < x+w-in-u.dp(6); px += dash + gap {
		e := minf(px+dash, x+w-in-u.dp(6))
		c.Line(px, y+in, e, y+in, lw, col)
		c.Line(px, y+h-in, e, y+h-in, lw, col)
	}
	for py := y + in + u.dp(6); py < y+h-in-u.dp(6); py += dash + gap {
		e := minf(py+dash, y+h-in-u.dp(6))
		c.Line(x+in, py, x+in, e, lw, col)
		c.Line(x+w-in, py, x+w-in, e, lw, col)
	}

	if a.start.loading && !a.S.FxLine { // under the shadowed load only the empty frame stays: no globe, words or buttons
		return
	}
	tf, sf, bf := u.F(7, 19), u.F(4, 12.5), u.F(5, 13.5)
	title, sub := "Drop a model here", "A model file or .forge project"
	hint := "Vertices, Faces, UV and Paint unlock once a model is open."
	iw := maxf(bf.Width("Import Model"), bf.Width("New Model")) + u.dp(44) // the two buttons are one width
	nw := iw
	bgap := u.dp(8)
	lineH := sf.Ascent + sf.Descent
	titleH := tf.Ascent + tf.Descent
	cx := x + w/2
	buttons := func(bx, by, bh float32) {
		if u.Button("h-import", bx, by, iw, bh, "Import Model", BtnFilled, nil, true) {
			a.pickModel()
		}
		if u.Button("h-new", bx+iw+bgap, by, nw, bh, "New Model", BtnTonal, nil, true) {
			a.newModel()
		}
	}
	// Nothing may ever overlap. The zone has three layouts and uses the first one that fits. A tall zone stacks the globe,
	// the title, the file types and the two buttons, with the note at the bottom. A short, wide zone puts the globe, the
	// words and the buttons side by side. A very short one keeps only the title and the buttons.
	bh := u.dp(34)
	hintOK := sf.Width(hint) <= w-u.dp(24)
	hintH := float32(0)
	if hintOK {
		hintH = lineH + u.dp(12)
	}
	minGlobe := u.dp(44)
	stackNeed := minGlobe + u.dp(10) + titleH + u.dp(4) + lineH + u.dp(10) + bh + hintH + u.dp(12)
	if stackNeed <= h {
		globe := minf(u.dp(96), h*0.26)
		sp := u.dp(14)
		total := func() float32 { return globe + sp + titleH + u.dp(4) + lineH + sp + bh + hintH }
		if total() > h-u.dp(20) { // tighter: closer gaps first, then a smaller globe
			sp = u.dp(10)
		}
		if total() > h-u.dp(20) {
			globe = maxf(minGlobe, globe-(total()-(h-u.dp(20))))
		}
		if total() > h-u.dp(8) {
			globe = maxf(minGlobe, globe-(total()-(h-u.dp(8))))
		}
		ty := y + maxf(u.dp(4), (h-total())/2)
		wireGlobe(c, cx, ty+globe/2, globe/2, u.dp(1.3), th.Muted.WithAlpha(0xa0))
		ty += globe + sp
		c.Text(tf, tf.Fit(title, w-u.dp(24)), cx-minf(tf.Width(title), w-u.dp(24))/2, ty+tf.Ascent, th.Text)
		ty += titleH + u.dp(4)
		c.Text(sf, sub, cx-sf.Width(sub)/2, ty+sf.Ascent, th.Muted)
		ty += lineH + sp
		buttons(cx-(iw+bgap+nw)/2, ty, bh)
		if hintOK {
			c.Text(sf, hint, cx-sf.Width(hint)/2, y+h-u.dp(16)-sf.Descent, th.Muted)
		}
		return
	}
	pad := u.dp(14)
	if bh > h-2*u.dp(6) {
		bh = maxf(u.dp(24), h-2*u.dp(6))
	}
	// side by side: [globe] [title, file types] [buttons]
	textW := maxf(tf.Width(title), sf.Width(sub))
	textH := titleH + u.dp(2) + lineH
	btnW := iw + bgap + nw
	gs := minf(h-2*u.dp(8), u.dp(64))
	gg := u.dp(16)
	rowW := func(withGlobe bool) float32 {
		rw := textW + gg + btnW
		if withGlobe {
			rw += gs + gg
		}
		return rw
	}
	if textH <= h-2*u.dp(4) && w >= rowW(false)+2*pad {
		withGlobe := gs >= u.dp(34) && w >= rowW(true)+2*pad
		rw := rowW(withGlobe)
		rx := cx - rw/2
		cy := y + h/2
		if withGlobe {
			wireGlobe(c, rx+gs/2, cy, gs/2, u.dp(1.2), th.Muted.WithAlpha(0xa0))
			rx += gs + gg
		}
		ty := cy - textH/2
		c.Text(tf, title, rx, ty+tf.Ascent, th.Text)
		c.Text(sf, sub, rx, ty+titleH+u.dp(2)+sf.Ascent, th.Muted)
		buttons(rx+textW+gg, cy-bh/2, bh)
		return
	}
	// very short or narrow: the title above the buttons, or the buttons alone
	if titleH+u.dp(8)+bh <= h-2*u.dp(4) {
		ty := y + (h-(titleH+u.dp(8)+bh))/2
		c.Text(tf, tf.Fit(title, w-u.dp(24)), cx-minf(tf.Width(title), w-u.dp(24))/2, ty+tf.Ascent, th.Text)
		buttons(cx-btnW/2, ty+titleH+u.dp(8), bh)
		return
	}
	buttons(cx-btnW/2, y+(h-bh)/2, bh)
}

// wireGlobe draws a sphere as a few lines of latitude and longitude.
func wireGlobe(c *gfx.Canvas, cx, cy, r, lw float32, col gfx.Color) {
	const seg = 40
	ellipse := func(rx, ry, oy float32) {
		var px, py float32
		for i := 0; i <= seg; i++ {
			a := 2 * math.Pi * float64(i) / seg
			x, y := cx+rx*float32(math.Cos(a)), cy+oy+ry*float32(math.Sin(a))
			if i > 0 {
				c.Line(px, py, x, y, lw, col)
			}
			px, py = x, y
		}
	}
	ellipse(r, r, 0)
	for i := -2; i <= 2; i++ {
		k := float32(i) / 3
		rr := r * float32(math.Sqrt(float64(1-k*k)))
		ellipse(rr, rr*0.3, r*k)
	}
	for j := 1; j <= 3; j++ {
		ellipse(r*float32(j)/4, r, 0)
	}
}

// SetHomeAngleForTest turns the picture on Home to an angle (the preview tests use it).
func (a *App) SetHomeAngleForTest(yaw, pitch float32) {
	if v := &a.hv; v.cv != nil {
		v.cv.cam.yaw, v.cv.cam.pitch = yaw, pitch
	}
}

// MarkProjectSavedForTest says the model is as it was when saved as a project of this name (the preview tests use it).
func (a *App) MarkProjectSavedForTest(name string) { a.projRev, a.projName = a.M.Rev(), name }
