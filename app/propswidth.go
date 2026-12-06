package app

import (
	"time"
)

// The Properties panel can be made wider or narrower by dragging the seam between it and the viewport (double-click
// the seam to bring back the usual width). Dragging never closes it: the panel stops at the narrowest width that still
// shows its header with the arrow, and only a click on that arrow shrinks it to its column of tab icons. Then only the
// icons are left and the viewport takes the room; a click on an icon (or on the arrow in the header, or a drag of the
// seam out of the icons) brings the panel back with that tab open. The width and the shrunk state are kept between
// runs.
const (
	propsMinW    = 232 // dp: the narrowest the panel is with its contents
	propsMaxW    = 600 // dp
	propsGripW   = 4   // dp: how far the grip reaches into the viewport and the panel
	propsSplitID = "props-split"
)

// PropsWidthDefault, when above zero, is the usual width in dp of the Properties panel of the Vertices, Faces, UV
// and Paint editors. The preview tests set it so their pixel positions do not depend on the design of the panel.
var PropsWidthDefault float32

// propsPanelW is the width of the Properties panel in pixels for an editor that is cw wide, laid out from cx, with
// def as its usual width. It also runs the grip along the panel's left edge; withGrip is false where the panel is
// not shown (Clean View).
func (a *App) propsPanelW(cx, cy, cw, ch, def float32, withGrip bool) float32 {
	u := a.UI
	clampW := func(w float32) float32 {
		max := cw - u.dp(260) // the viewport keeps at least this much
		if max > u.dp(propsMaxW) {
			max = u.dp(propsMaxW)
		}
		if w > max {
			w = max
		}
		if w < u.dp(propsMinW) {
			w = u.dp(propsMinW)
		}
		if max < u.dp(190) { // a window too narrow for both: the panel keeps a workable width
			w = u.dp(190)
		}
		return w
	}
	if PropsWidthDefault > 0 && def != u.dp(330) {
		def = u.dp(PropsWidthDefault)
	}
	a.propsDef = def
	w := def
	if a.S.PropsW > 0 {
		w = u.dp(a.S.PropsW)
	}
	w = clampW(w)
	if withGrip {
		w = a.propsGrip(cx, cy, cw, ch, w, clampW)
	}
	full := w
	a.propsRailOn = withGrip && a.S.PropsRail
	if a.propsRailOn {
		w = u.dp(propRailW)
	}
	if withGrip {
		w = a.propsGlide(w, full)
	} else {
		a.propsAnim = false
	}
	a.propsWidthNow = w
	return w
}

// The panel opens and closes in a short sequence rather than all at once.
//
//	closing: the sections fold away from the bottom up, then the panel narrows to the icon column (the narrowing
//	         starts while the last sections are still leaving), then the icons fade in
//	opening: the panel widens (empty at first), then its sections come in from the top down, one after the other
//
// While it widens or narrows the open layout is drawn at its full size and clipped to the width the panel has (see
// propsRegion), so it slides like a drawer instead of being squeezed. The fading is a veil in the panel's own color
// laid over the contents in thin bands (propsVeil), each band one step behind the one above or below it.
const (
	propsFoldMS    = 200 // closing: the sections fold away
	propsNarrowAt  = 130 // closing: the panel starts to narrow this long after that began
	propsGlideMS   = 300 // how long the panel takes to change its width
	propsIconsInMS = 220 // closing: the icons fade in once the panel is narrow
	propsShowAt    = 180 // opening: the sections start to come in this long after the panel began to widen
	propsShowMS    = 340 // opening: how long the sections take to come in
	propsBandDP    = 6   // dp: the height of one band of the veil
	propsStagger   = 0.9 // how much of the fade is spent waiting for the bands before it (0 = all at once)
)

// propsGlide makes the panel open and close in that sequence: when the panel is shrunk to its icons or brought back,
// the width and the contents follow the timeline above (a drag, a window resize or a change of screen still take
// effect at once). full is the width the open panel has; target is the width it is going to.
func (a *App) propsGlide(target, full float32) float32 {
	u := a.UI
	now := u.In.Now
	toggled := a.propsPrevRail != a.S.PropsRail
	a.propsPrevRail = a.S.PropsRail
	a.propsVeilWant = false
	dragging := u.active == propsSplitID
	if dragging || !a.animOn() || a.propsShown <= 0 {
		a.propsAnim, a.propsSeq = false, false
		a.propsShown = target
		a.propsFullW = full
		return target
	}
	if toggled {
		a.propsSeq = true
		a.propsT0 = now
		a.propsFrom = a.propsShown
		a.propsClosing = a.S.PropsRail
	}
	if !a.propsSeq {
		a.propsAnim = false
		a.propsShown = target
		a.propsFullW = full
		return target
	}
	el := float32(now.Sub(a.propsT0)) / float32(time.Millisecond)
	end := float32(propsShowAt + propsShowMS)
	if a.propsClosing {
		end = propsNarrowAt + propsGlideMS + propsIconsInMS
	}
	if el >= end {
		a.propsAnim, a.propsSeq = false, false
		a.propsShown = target
		a.propsFullW = full
		return target
	}
	u.Wake(16 * time.Millisecond)
	a.propsFullW = full
	a.propsVeilWant = true
	if a.propsClosing {
		narrowEnd := float32(propsNarrowAt + propsGlideMS)
		if el < narrowEnd { // the sections fold away, the panel narrows
			a.propsAnim = true
			a.propsRailOn = false // the open layout is shown on the way to the icons
			g := easeInOut(clamp01((el - propsNarrowAt) / propsGlideMS))
			a.propsShown = a.propsFrom + (target-a.propsFrom)*g
			a.propsVeilHide, a.propsVeilK = true, clamp01(el/propsFoldMS)
			return a.propsShown
		}
		a.propsAnim = false // the icons fade in
		a.propsShown = target
		a.propsVeilHide, a.propsVeilK = false, clamp01((el-narrowEnd)/propsIconsInMS)
		return target
	}
	a.propsVeilHide, a.propsVeilK = false, clamp01((el-propsShowAt)/propsShowMS)
	if el < propsGlideMS { // the panel widens, empty at first
		a.propsAnim = true
		a.propsRailOn = false
		g := easeOutCubic(clamp01(el / propsGlideMS))
		a.propsShown = a.propsFrom + (target-a.propsFrom)*g
		return a.propsShown
	}
	a.propsAnim = false
	a.propsShown = target
	return target
}

// propsVeil lays the veil over the panel's contents (see propsGlide); propsEnd calls it once the sections are drawn.
func (a *App) propsVeil() {
	if !a.propsVeilWant || !a.propsVeilSet {
		return
	}
	a.propsVeilSet = false
	u := a.UI
	x, y, w, h := a.propsVeilR[0], a.propsVeilR[1], a.propsVeilR[2], a.propsVeilR[3]
	if w <= 0 || h <= 0 {
		return
	}
	n := int(h/u.dp(propsBandDP)) + 1
	if n < 2 {
		n = 2
	}
	bh := h / float32(n)
	bg := u.Th.Bg
	for i := 0; i < n; i++ {
		ord := float32(i) / float32(n-1) // 0 at the top
		if a.propsVeilHide {
			ord = 1 - ord // the bottom goes first
		}
		p := clamp01(a.propsVeilK*(1+propsStagger) - ord*propsStagger)
		p = p * p * (3 - 2*p)
		vis := p
		if a.propsVeilHide {
			vis = 1 - p
		}
		al := int(255*(1-vis) + 0.5)
		if al <= 0 {
			continue
		}
		u.C.FillRectF(x, y+bh*float32(i), w, bh+1, bg.WithAlpha(uint8(al)))
	}
}

// expandProps brings the shrunk panel back to its last width.
func (a *App) expandProps() {
	if a.S.PropsRail {
		a.S.PropsRail = false
		a.saveSettings()
	}
}

// collapseProps shrinks the panel to its tab icons.
func (a *App) collapseProps() {
	if !a.S.PropsRail {
		a.S.PropsRail = true
		a.UI.focus = ""
		a.saveSettings()
	}
}

// PropsRail says whether the Properties panel is shrunk to its tab icons. The preview tests use it.
func (a *App) PropsRail() bool { return a.S.PropsRail }

// propsGrip handles the mouse on the seam in front of the panel and returns the (possibly new) width.
func (a *App) propsGrip(cx, cy, cw, ch, w float32, clampW func(float32) float32) float32 {
	u, in := a.UI, a.UI.In
	gap := u.dp(seamGap)
	px := cx + cw - w
	hx, hw := px-gap-u.dp(propsGripW), gap+2*u.dp(propsGripW)
	u.note(propsSplitID, hx, cy, hw, ch)
	if u.blocked() {
		return w
	}
	hover := u.Over(hx, cy, hw, ch) && (u.active == "" || u.active == propsSplitID)
	rail := u.dp(propRailW)
	if a.S.PropsRail {
		px = cx + cw - rail
		hx = px - gap - u.dp(propsGripW)
		u.note(propsSplitID, hx, cy, hw, ch)
		hover = u.Over(hx, cy, hw, ch) && (u.active == "" || u.active == propsSplitID)
	}
	if hover && in.Pressed[0] && u.active == "" {
		u.active = propsSplitID
		a.gripX, a.gripW = in.MX, w
		if a.S.PropsRail {
			a.gripW = rail
		}
		if in.DoubleClick {
			a.S.PropsW = 0
			a.S.PropsRail = false
			a.saveSettings()
			u.active = ""
			return clampW(a.propsDef)
		}
		u.focus = ""
	}
	dragging := u.active == propsSplitID
	if dragging {
		if in.Down[0] && !in.Released[0] {
			raw := a.gripW + (a.gripX - in.MX)
			switch {
			case a.S.PropsRail && raw >= u.dp(propsMinW): // pulled out of the icons
				a.S.PropsRail = false
				w = clampW(raw)
				a.S.PropsW = w / u.Sc
			case a.S.PropsRail:
				w = rail
			default:
				w = clampW(raw)
				a.S.PropsW = w / u.Sc
			}
			u.Wake(16 * time.Millisecond)
		} else {
			u.active = ""
			dragging = false
			a.saveSettings()
		}
	}
	if hover || dragging {
		u.Cursor = CursorSizeWE
		px = cx + cw - w
		if a.S.PropsRail {
			px = cx + cw - rail
		}
		col := u.Th.Accent
		if !dragging {
			col = u.Th.Accent.WithAlpha(0xa0)
		}
		u.C.FillRectF(px-gap-u.dp(1), cy, gap+u.dp(1), ch, col)
	}
	return w
}
