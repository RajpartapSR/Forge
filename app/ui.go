package app

import (
	"image"
	"math"
	"time"

	"forge/gfx"
)

// UI is a small immediate-mode toolkit: every frame the screens call widget
// functions which both react to the current input event and draw themselves.
type UI struct {
	C    *gfx.Canvas
	Th   *Theme
	A    *Assets
	Sc   float32 // device pixels per dp
	In   *Input
	Host Host

	hot, active, focus string
	Cursor             Cursor
	wake               time.Duration // earliest time the UI wants another frame (0 = none)
	modal, inModal     bool
	tip                string // a tooltip waiting to be painted on top (see Tooltip)
	tipX, tipY         float32
	tipLast            string    // the label the pointer is resting on, once it has been asked for
	tipHX, tipHY       float32   // where the pointer began to rest
	tipSince           time.Time // when it began to rest

	texts      map[string]*textState
	scrolls    map[string]*scrollState
	tabs       []string
	focusTo    string
	tabPending bool
	prevField  string
	Submit     string // id of a text field that got Enter this frame
	wraps      map[wrapKey][]string
	rects      map[string][4]float32 // where widgets were last drawn (for the screenshot generator and tests)
	noDrag     [][4]float32          // parts of the title bar that are buttons or tabs, not a place to grab the window
	realIn     *Input                // the input as the window gave it, set for the frame while the intro hides it (frame.go)
	stuck      int                   // holds dropped by endFrame (see StuckReleases)
	stuckIDs   []string              // which widgets they were (the first few; for the tests)
	capH       float32               // height of the title bar in pixels (0: this window has none)
}

type wrapKey struct {
	face *gfx.Face
	w    int
	s    string
}

func NewUI(a *Assets, th *Theme) *UI {
	return &UI{A: a, Th: th, Sc: 1, texts: map[string]*textState{}, scrolls: map[string]*scrollState{}, wraps: map[wrapKey][]string{}}
}

func (u *UI) dp(v float32) float32 { return v * u.Sc }

// Wake asks for another frame after d.
func (u *UI) Wake(d time.Duration) {
	if u.wake == 0 || d < u.wake {
		u.wake = d
	}
}

func (u *UI) beginFrame(c *gfx.Canvas, in *Input, modal bool) {
	u.C, u.In = c, in
	u.Cursor = CursorArrow
	u.wake = 0
	u.modal, u.inModal = modal, false
	u.Submit = ""
	u.tabs = u.tabs[:0]
	u.prevField = ""
	u.noDrag = u.noDrag[:0]
}

// endFrame finishes pending focus moves.
func (u *UI) endFrame() {
	// Nothing may keep "the mouse is held on this widget" once every button is up: a widget that was not drawn on the
	// frame of the release would never hear it, and the whole window would stop answering the mouse.
	in := u.In
	if u.realIn != nil { // the intro swaps the app's input for an empty one: the buttons that were really held count
		in = u.realIn
	}
	u.realIn = nil
	if u.active != "" && in != nil && !in.Down[0] && !in.Down[1] && !in.Down[2] {
		if len(u.stuckIDs) < 64 {
			u.stuckIDs = append(u.stuckIDs, u.active)
		}
		u.active = ""
		u.stuck++
	}
	if u.tabPending && len(u.tabs) > 0 {
		u.tabPending = false
		u.focusTo = u.tabs[0]
	}
}

func (u *UI) blocked() bool { return u.modal && !u.inModal }

// Face helpers: weight 4=regular 5=medium 6=semibold 7=bold.
func (u *UI) F(weight int, dp float32) *gfx.Face {
	px := dp * u.Sc
	switch weight {
	case 5:
		return u.A.Medium.At(px)
	case 6:
		return u.A.SemiBold.At(px)
	case 7:
		return u.A.Bold.At(px)
	}
	return u.A.Regular.At(px)
}

// Over reports whether the pointer is inside the rectangle and inside the clip.
func (u *UI) Over(x, y, w, h float32) bool {
	if u.blocked() {
		return false
	}
	px, py := int(u.In.MX), int(u.In.MY)
	if !image.Pt(px, py).In(u.C.Clip()) {
		return false
	}
	return u.In.MX >= x && u.In.MX < x+w && u.In.MY >= y && u.In.MY < y+h
}

// note remembers where a widget was drawn.
func (u *UI) note(id string, x, y, w, h float32) {
	if u.rects == nil {
		u.rects = map[string][4]float32{}
	}
	u.rects[id] = [4]float32{x, y, w, h}
}

// behave implements hover/press/click for a rectangular widget.
func (u *UI) behave(id string, x, y, w, h float32, enabled bool) (hover, down, clicked bool) {
	u.note(id, x, y, w, h)
	if !enabled {
		return false, false, false
	}
	hover = u.Over(x, y, w, h) && (u.active == "" || u.active == id)
	if hover {
		u.hot = id
		u.Cursor = CursorHand
		if u.In.Pressed[0] {
			u.active = id
		}
	}
	if u.active == id {
		down = u.In.Down[0] && !u.In.Released[0]
		if u.In.Released[0] {
			clicked = hover
			u.active = ""
		}
	}
	return
}

// ---------------------------------------------------------------- text helpers

func (u *UI) Text(face *gfx.Face, s string, x, baseline float32, col gfx.Color) {
	u.C.Text(face, s, x, baseline, col)
}

// TextTop draws a line with its top at y; returns the line height.
func (u *UI) TextTop(face *gfx.Face, s string, x, y float32, col gfx.Color) float32 {
	u.C.Text(face, s, x, y+face.Ascent, col)
	return face.Ascent + face.Descent
}

// Lines wraps text (cached).
func (u *UI) Lines(face *gfx.Face, s string, w float32) []string {
	k := wrapKey{face, int(w), s}
	if l, ok := u.wraps[k]; ok {
		return l
	}
	l := face.Wrap(s, w)
	if len(u.wraps) > 4000 {
		u.wraps = map[wrapKey][]string{}
	}
	u.wraps[k] = l
	return l
}

// Para draws wrapped text and returns its height. lineMul is the line height factor.
func (u *UI) Para(face *gfx.Face, s string, x, y, w float32, col gfx.Color, lineMul float32) float32 {
	lh := (face.Ascent + face.Descent) * lineMul
	lines := u.Lines(face, s, w)
	for i, ln := range lines {
		u.C.Text(face, ln, x, y+float32(i)*lh+face.Ascent+(lh-(face.Ascent+face.Descent))/2, col)
	}
	return lh * float32(len(lines))
}

func (u *UI) ParaHeight(face *gfx.Face, s string, w, lineMul float32) float32 {
	lh := (face.Ascent + face.Descent) * lineMul
	return lh * float32(len(u.Lines(face, s, w)))
}

// ---------------------------------------------------------------- shapes

func (u *UI) Card(x, y, w, h float32) {
	r := u.dp(4)
	u.C.FillRoundRect(x, y, w, h, r, u.Th.Stroke)
	u.C.FillRoundRect(x+1, y+1, w-2, h-2, r-1, u.Th.Card)
}

// Tile draws the icon of a list row, centered in a square of the given size. The icon stands on the card itself, with no
// square behind it; a warning (danger) is told by the icon's color.
func (u *UI) Tile(x, y, size float32, ic *gfx.Icon, danger bool) {
	bg, fg := u.Th.Card, u.Th.PillText
	if danger {
		fg = u.Th.Danger // the icon alone, in the warning color: no square behind it
	}
	is := size * 0.6
	if duo := duoOf(ic); duo != nil && !danger {
		// the outline keeps the pill ink; the detail takes the accent, kept readable on the tile
		ink := u.Th.Text.Mix(bg, 0.1)
		ac := ensureContrast(u.Th.AccentText, ink, 3.2, bg)
		ds := size * 0.68
		if size < u.dp(30) {
			ds = size * 0.78 // a small tile gets a larger glyph so the detail stays readable
		}
		u.C.DrawIconDuo(duo, x+(size-ds)/2, y+(size-ds)/2, ds, ink, ac)
		return
	}
	u.C.DrawIcon(ic, x+(size-is)/2, y+(size-is)/2, is, fg)
}

// SectionLabel draws a small heading.
func (u *UI) SectionLabel(s string, x, y float32) float32 {
	f := u.F(6, 13)
	u.C.Text(f, s, x, y+f.Ascent, u.Th.Text)
	return f.Ascent + f.Descent
}

// PanelTitle draws a panel header bar that does not collapse and returns its height.
func (u *UI) PanelTitle(x, y, w float32, title string) float32 {
	h := u.dp(26)
	u.C.FillRoundRect(x, y, w, h, u.dp(4), u.Th.Stroke)
	u.C.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(4)-1, u.Th.PanelHead)
	f := u.F(6, 13)
	u.C.Text(f, f.Fit(title, w-u.dp(20)), x+u.dp(10), y+h/2+(f.Ascent-f.Descent)/2, u.Th.Text)
	return h
}

// PanelBody draws the body box that sits under a panel header.
func (u *UI) PanelBody(x, y, w, h float32) {
	u.C.FillRoundRect(x, y-u.dp(4), w, h+u.dp(4), u.dp(4), u.Th.Stroke)
	u.C.FillRoundRect(x+1, y-u.dp(4), w-2, h+u.dp(3), u.dp(3), u.Th.Card)
	u.C.FillRectF(x+1, y-u.dp(4), w-2, u.dp(5), u.Th.Card)
}

// PanelHeader draws a collapsible panel header and flips *open when clicked.
// It returns the header height.
func (u *UI) PanelHeader(id string, x, y, w float32, title string, open *bool) float32 {
	h := u.dp(26)
	hover, down, clicked := u.behave(id, x, y, w, h, true)
	bg := u.Th.PanelHead
	if down {
		bg = bg.Mix(u.Th.Row, 0.6)
	} else if hover {
		bg = bg.Mix(u.Th.Row, 0.35)
	}
	u.C.FillRoundRect(x, y, w, h, u.dp(4), u.Th.Stroke)
	u.C.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(4)-1, bg)
	ic := IconChevron
	if *open {
		ic = IconExpand
	}
	is := u.dp(16)
	u.C.DrawIcon(ic, x+u.dp(6), y+(h-is)/2, is, u.Th.Muted)
	f := u.F(6, 13)
	u.C.Text(f, f.Fit(title, w-u.dp(34)), x+u.dp(26), y+h/2+(f.Ascent-f.Descent)/2, u.Th.Text)
	if clicked {
		*open = !*open
	}
	return h
}

// ---------------------------------------------------------------- buttons

type BtnKind int

const (
	BtnFilled BtnKind = iota
	BtnTonal
	BtnOutlined
	BtnText
	BtnDanger
)

// Button draws a button and reports clicks.
func (u *UI) Button(id string, x, y, w, h float32, label string, kind BtnKind, icon *gfx.Icon, enabled bool) bool {
	hover, down, clicked := u.behave(id, x, y, w, h, enabled)
	th := u.Th
	var bg, fg gfx.Color
	border := th.Stroke
	radius := u.dp(4)
	switch kind {
	case BtnFilled:
		bg, fg = th.Accent, th.OnAccent
		if down {
			bg = th.AccentPressed
		} else if hover {
			bg = th.Accent.Mix(gfx.RGB(0xffffff), 0.12)
		}
	case BtnTonal, BtnOutlined:
		bg, fg = th.Row, th.Text
		if down {
			bg = th.Accent
			fg = th.OnAccent
		} else if hover {
			bg = th.RowPressed
		}
	case BtnDanger:
		bg, fg = th.Danger, gfx.RGB(0xffffff)
		if th.Dark {
			bg = gfx.RGB(0xb5453c)
		}
		if down || hover {
			bg = th.DangerPressed
		}
	case BtnText:
		bg, fg = gfx.Color{}, th.Text
		border = gfx.Color{}
		if down {
			bg = th.Accent
			fg = th.OnAccent
		} else if hover {
			bg = th.Row
		}
	}
	if !enabled {
		bg, fg = th.Row.Mix(th.Card, 0.55), th.Muted.WithAlpha(0xa0)
		if kind == BtnText {
			bg = gfx.Color{}
		}
	}
	if border.A != 0 && bg.A != 0 {
		u.C.FillRoundRect(x, y, w, h, radius, border)
		u.C.FillRoundRect(x+1, y+1, w-2, h-2, radius-1, bg)
	} else if bg.A != 0 {
		u.C.FillRoundRect(x, y, w, h, radius, bg)
	}
	fs := float32(13.5)
	if h < u.dp(30) {
		fs = 13
	}
	f := u.F(5, fs)
	tw := f.Width(label)
	iw := float32(0)
	isz := u.dp(16)
	if h >= u.dp(36) {
		isz = u.dp(18)
	}
	if icon != nil {
		iw = isz + u.dp(7)
	}
	sx := x + (w-tw-iw)/2
	if icon != nil {
		u.C.DrawIcon(icon, sx, y+(h-isz)/2, isz, fg)
	}
	u.C.Text(f, label, sx+iw, y+h/2+(f.Ascent-f.Descent)/2, fg)
	return clicked
}

// IconButton is a square icon-only button with a hover highlight.
func (u *UI) IconButton(id string, x, y, size float32, ic *gfx.Icon, col gfx.Color) bool {
	hover, down, clicked := u.behave(id, x, y, size, size, true)
	if down {
		u.C.FillRoundRect(x, y, size, size, u.dp(4), u.Th.Accent)
	} else if hover {
		u.C.FillRoundRect(x, y, size, size, u.dp(4), u.Th.Row)
	}
	is := size * 0.6
	u.C.DrawIcon(ic, x+(size-is)/2, y+(size-is)/2, is, col)
	return clicked
}

// Row is a clickable list row: icon tile, title, subtitle, chevron.
func (u *UI) Row(id string, x, y, w float32, title, sub string, ic *gfx.Icon, danger bool) bool {
	return u.RowBadge(id, x, y, w, title, sub, ic, danger, "")
}

// RowBadge is Row with a count shown before the chevron.
func (u *UI) RowBadge(id string, x, y, w float32, title, sub string, ic *gfx.Icon, danger bool, badge string) bool {
	h := u.dp(72)
	hover, down, clicked := u.behave(id, x, y, w, h, true)
	if down {
		u.C.FillRect(image.Rect(round(x), round(y), round(x+w), round(y+h)), u.Th.PillBg)
	} else if hover {
		u.C.FillRect(image.Rect(round(x), round(y), round(x+w), round(y+h)), u.Th.Row.WithAlpha(0x90))
	}
	pad := u.dp(16)
	ts := u.dp(40)
	u.Tile(x+pad, y+(h-ts)/2, ts, ic, danger)
	tx := x + pad + ts + u.dp(14)
	tcol := u.Th.Text
	if danger {
		tcol = u.Th.Danger
	}
	f1, f2 := u.F(6, 14.5), u.F(4, 12.5)
	maxw := w - (tx - x) - u.dp(44)
	if badge != "" {
		bf := u.F(6, 14)
		bwid := bf.Width(badge)
		u.C.Text(bf, badge, x+w-pad-u.dp(22)-u.dp(8)-bwid, y+h/2+(bf.Ascent-bf.Descent)/2, u.Th.PillText)
		maxw -= bwid + u.dp(12)
	}
	if sub == "" {
		u.C.Text(f1, f1.Fit(title, maxw), tx, y+h/2+(f1.Ascent-f1.Descent)/2, tcol)
	} else {
		total := f1.Ascent + f1.Descent + u.dp(3) + f2.Ascent + f2.Descent
		ty := y + (h-total)/2
		u.C.Text(f1, f1.Fit(title, maxw), tx, ty+f1.Ascent, tcol)
		u.C.Text(f2, f2.Fit(sub, maxw), tx, ty+f1.Ascent+f1.Descent+u.dp(3)+f2.Ascent, u.Th.Muted)
	}
	cs := u.dp(20)
	u.C.DrawIcon(IconChevron, x+w-pad-cs+u.dp(4), y+(h-cs)/2, cs, u.Th.Muted)
	return clicked
}

// Checkbox draws a labelled check box.
func (u *UI) Checkbox(id string, x, y, w float32, label string, on *bool) bool {
	f := u.F(5, 13.5)
	bs := u.dp(16)
	h := u.dp(28)
	hover, _, clicked := u.behave(id, x, y, w, h, true)
	if clicked {
		*on = !*on
	}
	by := y + (h-bs)/2
	if *on {
		u.C.FillRoundRect(x, by, bs, bs, u.dp(3), u.Th.Accent)
		u.C.DrawIcon(IconCheck, x+u.dp(1), by+u.dp(1), bs-u.dp(2), u.Th.OnAccent)
	} else {
		bg := u.Th.Row
		if hover {
			bg = u.Th.RowPressed
		}
		u.C.FillRoundRect(x, by, bs, bs, u.dp(3), u.Th.Stroke)
		u.C.FillRoundRect(x+1, by+1, bs-2, bs-2, u.dp(2), bg)
	}
	u.C.Text(f, label, x+bs+u.dp(9), y+h/2+(f.Ascent-f.Descent)/2, u.Th.Text)
	return clicked
}

// Tooltip asks for a small label near the pointer (call after the widget). It is not painted at once: panels drawn
// later in the frame would cover it. drawTooltip paints it on top of everything at the end of the frame.
// TooltipDelay is how long the pointer has to rest on a control before its label shows.
const TooltipDelay = 700 * time.Millisecond

func (u *UI) Tooltip(s string) {
	u.tip, u.tipX, u.tipY = s, u.In.MX, u.In.MY
}

// drawTooltip paints the label asked for by Tooltip, above every panel, and forgets it.
func (u *UI) drawTooltip() {
	s := u.tip
	if s == "" {
		u.tipLast = ""
		return
	}
	u.tip = ""
	// the label shows only after the pointer has rested on the same thing for a moment; moving, pressing a button or
	// going to another control starts the wait again
	in := u.In
	moved := abs32(in.MX-u.tipHX) > u.dp(2) || abs32(in.MY-u.tipHY) > u.dp(2)
	if s != u.tipLast || moved || in.Down[0] || in.Down[1] || in.Down[2] {
		u.tipLast, u.tipHX, u.tipHY, u.tipSince = s, in.MX, in.MY, in.Now
	}
	if wait := TooltipDelay - in.Now.Sub(u.tipSince); wait > 0 {
		u.Wake(wait)
		return
	}
	u.C.ResetClip()
	f := u.F(5, 12)
	w := f.Width(s) + u.dp(16)
	h := f.Ascent + f.Descent + u.dp(10)
	x, y := u.tipX+u.dp(12), u.tipY+u.dp(18)
	if x+w > float32(u.C.Width())-4 {
		x = float32(u.C.Width()) - w - 4
	}
	if x < 4 {
		x = 4
	}
	if y+h > float32(u.C.Height()) {
		y = u.tipY - h - u.dp(6)
	}
	u.C.FillRoundRect(x-1, y+u.dp(2), w+2, h+2, u.dp(5), u.Th.Shadow)
	u.C.FillRoundRect(x-1, y-1, w+2, h+2, u.dp(4), u.Th.Seam)
	u.C.FillRoundRect(x, y, w, h, u.dp(3), u.Th.Dialog)
	u.C.Text(f, s, x+u.dp(8), y+u.dp(5)+f.Ascent, u.Th.Text)
}

// ---------------------------------------------------------------- scroll

type scrollState struct {
	y, content, view float32
	drag             bool
	dragOff          float32
}

// BeginScroll starts a clipped scrolling region and returns the current offset.
func (u *UI) BeginScroll(id string, x, y, w, h float32) float32 {
	st := u.scrolls[id]
	if st == nil {
		st = &scrollState{}
		u.scrolls[id] = st
	}
	st.view = h
	if u.Over(x, y, w, h) && u.In.Wheel != 0 {
		st.y -= u.In.Wheel * u.dp(64)
		u.In.Wheel = 0
	}
	max := st.content - h
	if max < 0 {
		max = 0
	}
	if st.y > max {
		st.y = max
	}
	if st.y < 0 {
		st.y = 0
	}
	u.C.PushClip(image.Rect(round(x), round(y), round(x+w), round(y+h)))
	return st.y
}

// ScrollTo sets the offset (used e.g. to reset a page when it opens).
func (u *UI) ScrollTo(id string, y float32) {
	if st := u.scrolls[id]; st != nil {
		st.y = y
	} else {
		u.scrolls[id] = &scrollState{y: y}
	}
}

// EndScroll closes the region, draws the scrollbar and remembers the content height.
func (u *UI) EndScroll(id string, x, y, w, h, contentH float32) {
	u.C.PopClip()
	st := u.scrolls[id]
	st.content = contentH
	if contentH <= h+1 {
		return
	}
	bw := u.dp(5)
	bx := x + w - bw - u.dp(2)
	thumbH := h * h / contentH
	if thumbH < u.dp(32) {
		thumbH = u.dp(32)
	}
	maxScroll := contentH - h
	track := h - thumbH
	ty := y + track*st.y/maxScroll
	hover := u.Over(bx-u.dp(4), y, bw+u.dp(8), h)
	if hover && u.In.Pressed[0] && u.active == "" {
		if u.In.MY >= ty && u.In.MY <= ty+thumbH {
			st.drag, st.dragOff = true, u.In.MY-ty
		} else {
			st.y = (u.In.MY - y - thumbH/2) / track * maxScroll
			st.drag, st.dragOff = true, thumbH/2
		}
		u.active = id + "#bar"
	}
	if st.drag {
		if u.In.Down[0] {
			st.y = (u.In.MY - st.dragOff - y) / track * maxScroll
		} else {
			st.drag = false
			if u.active == id+"#bar" {
				u.active = ""
			}
		}
		if st.y < 0 {
			st.y = 0
		}
		if st.y > maxScroll {
			st.y = maxScroll
		}
	}
	col := u.Th.Muted.WithAlpha(0x60)
	if hover || st.drag {
		col = u.Th.Muted.WithAlpha(0xb0)
	}
	u.C.FillRoundRect(bx, ty, bw, thumbH, u.dp(2), col)
}

// Spinner draws a circular indeterminate progress indicator centered at (cx, cy).
func (u *UI) Spinner(cx, cy, r, thick float32) {
	c, th := u.C, u.Th
	t := float64(u.In.Now.UnixMilli()%100000) / 1000
	// track
	u.arc(cx, cy, r, thick, 0, 360, th.Row)
	rot := t * 360 / 1.6
	sweep := 40 + 220*(0.5-0.5*math.Cos(2*math.Pi*t/1.4))
	u.arc(cx, cy, r, thick, rot-90, rot-90+sweep, th.Accent)
	_ = c
	u.Wake(16 * time.Millisecond)
}

// arc strokes part of a circle (angles in degrees) with round ends.
func (u *UI) arc(cx, cy, r, thick float32, a0, a1 float64, col gfx.Color) {
	const step = 3.0
	n := int(math.Ceil((a1 - a0) / step))
	if n < 1 {
		n = 1
	}
	px, py := float32(0), float32(0)
	for i := 0; i <= n; i++ {
		a := (a0 + (a1-a0)*float64(i)/float64(n)) * math.Pi / 180
		x, y := cx+r*float32(math.Cos(a)), cy+r*float32(math.Sin(a))
		if i > 0 {
			u.C.Line(px, py, x, y, thick, col)
		}
		px, py = x, y
	}
	if a1-a0 < 359 {
		for _, a := range []float64{a0, a1} {
			rad := a * math.Pi / 180
			u.C.FillCircle(cx+r*float32(math.Cos(rad)), cy+r*float32(math.Sin(rad)), thick/2, col)
		}
	}
}
