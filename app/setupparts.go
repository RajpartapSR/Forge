package app

import (
	"fmt"
	"image"
	"math"
	"time"

	"forge/gfx"
)

// The parts the first-run pages are built from: animated values, the controls of the appearance page, the step
// rail, the small picture of Home, the notification sample, the animated check of the last page and the circular
// reveal that hands the window from one look to another.

// ---------------------------------------------------------------- animated values

// twVal is one animated number: it glides from where it was to where it is now heading.
type twVal struct {
	from, to float32
	t0       time.Time
}

const twDur = 280 * time.Millisecond

func (t *twVal) at(now time.Time, dur time.Duration) float32 {
	return lerp(t.from, t.to, easeInOut(float32(now.Sub(t.t0))/float32(dur)))
}

// tw returns the animated value with that id: the first time it is seen it simply is the target, and when the target
// changes it glides there. The page keeps redrawing while it moves.
func (a *App) tw(id string, target float32, dur time.Duration) float32 {
	w := &a.welcome
	now := a.UI.In.Now
	if w.tws == nil {
		w.tws = map[string]*twVal{}
	}
	t := w.tws[id]
	if t == nil {
		w.tws[id] = &twVal{from: target, to: target, t0: now}
		return target
	}
	if t.to != target {
		t.from, t.to, t.t0 = t.at(now, dur), target, now
	}
	v := t.at(now, dur)
	if now.Sub(t.t0) < dur {
		a.UI.Wake(16 * time.Millisecond)
	} else {
		v = target
	}
	return v
}

// mixCol is a straight blend of two colors.
func mixCol(a, b gfx.Color, t float32) gfx.Color { return a.Mix(b, clamp01(t)) }

// ---------------------------------------------------------------- the card with a header

// setupSectionHeight is how tall a section card is for a body of the given height: the heading line, then the body with
// the same space above and below it.
func (a *App) setupSectionHeight(bodyH float32) float32 {
	return a.UI.dp(34) + a.setupSectionPad() + bodyH + a.setupSectionPad()
}

// setupSectionPad is the space between a section's heading line and its body, and under the body.
func (a *App) setupSectionPad() float32 { return a.UI.dp(16) * 0.75 }

// setupSection draws a card with a header row (an icon and a title) and a body, and returns its height. The body is
// drawn by body(x, y, w) inside the card; bodyH is how tall it is. With c.Skip set nothing is drawn.
func (a *App) setupSection(base, p setupPal, x, y, w float32, title string, ic *gfx.Icon, bodyH float32, body func(bx, by, bw float32)) float32 {
	u, c := a.UI, a.UI.C
	hh := u.dp(34)
	pad := u.dp(16)
	h := a.setupSectionHeight(bodyH)
	if a.measuring {
		return h
	}
	u.note("sec-"+title, x, y, w, h) // so the spacing can be measured
	u.setupCardFaded(base, x, y, w, h, false, p.opacity())
	c.FillRectF(x+u.dp(16), y+hh, w-u.dp(32), 1, p.cardEdge)
	is := u.dp(16)
	c.DrawIcon(ic, x+pad, y+(hh-is)/2, is, p.tileFg)
	f := u.F(6, 13)
	c.Text(f, title, x+pad+is+u.dp(8), y+hh/2+(f.Ascent-f.Descent)/2, p.text)
	body(x+pad, y+hh+a.setupSectionPad(), w-2*pad)
	return h
}

// ---------------------------------------------------------------- controls

// setupSegments draws a row of choices with a highlight that slides to the one picked. It returns the index clicked, or -1.
func (a *App) setupSegments(id string, p setupPal, x, y, w, h float32, labels []string, cur int) int {
	u, c := a.UI, a.UI.C
	if a.measuring {
		return -1
	}
	r := u.dp(9)
	c.FillRoundRect(x, y, w, h, r, p.cardEdge)
	c.FillRoundRect(x+1, y+1, w-2, h-2, r-1, p.field)
	n := float32(len(labels))
	sw := (w - u.dp(6)) / n
	pos := a.tw(id+"-hl", float32(cur), 260*time.Millisecond)
	hx := x + u.dp(3) + pos*sw
	// the sliding highlight
	c.FillRoundRect(hx, y+u.dp(3), sw, h-u.dp(6), r-u.dp(3), p.btnTop.Mix(p.btnBot, 0.5))
	f := u.F(6, 13)
	clicked := -1
	for i, s := range labels {
		bx := x + u.dp(3) + float32(i)*sw
		hover, down, click := u.behave(id+"-"+itoa(i), bx, y, sw, h, true)
		on := clamp01(1 - float32(math.Abs(float64(pos-float32(i)))))
		col := mixCol(p.body, p.btnInk, on)
		if hover && on < 0.5 && !down {
			col = p.text
		}
		c.Text(f, s, bx+(sw-f.Width(s))/2, y+h/2+(f.Ascent-f.Descent)/2, col)
		if click {
			clicked = i
		}
	}
	return clicked
}

// setupSwitch draws a label with an on/off switch at the right end. It returns true when it was clicked.
func (a *App) setupSwitch(id string, p setupPal, x, y, w, h float32, label string, on bool) bool {
	u, c := a.UI, a.UI.C
	if a.measuring {
		return false
	}
	hover, down, clicked := u.behave(id, x, y, w, h, true)
	f := u.F(5, 13.5)
	col := p.text
	if hover {
		col = p.eyebrow
	}
	c.Text(f, label, x, y+h/2+(f.Ascent-f.Descent)/2, col)
	tw, th := u.dp(38), u.dp(22)
	tx, ty := x+w-tw, y+(h-th)/2
	k := a.tw(id+"-k", boolF(on), 200*time.Millisecond)
	op := p.opacity()
	fa := func(col gfx.Color) gfx.Color { return col.WithAlpha(uint8(float32(col.A) * op)) }
	track := fa(mixCol(p.dotOff.Mix(p.mute, 0.25), p.btnTop.Mix(p.btnBot, 0.5), k))
	c.FillRoundRect(tx, ty, tw, th, th/2, track)
	kd := th - u.dp(6)
	if down {
		kd += u.dp(2)
	}
	kx := tx + u.dp(3) + k*(tw-u.dp(6)-kd)
	c.FillCircle(kx+kd/2, ty+th/2+u.dp(0.6), kd/2+u.dp(0.8), gfx.RGBA(0x000000, uint8(float32(0x24)*op)))
	c.FillCircle(kx+kd/2, ty+th/2, kd/2, fa(white))
	return clicked
}

// setupSwatches draws the accent swatches in a row and returns the id of the one clicked ("" for none). The ring of the
// picked swatch grows around it and the old one's shrinks away.
func (a *App) setupSwatches(p setupPal, x, cy, w float32) (string, float32, float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	n := float32(len(accentDefs))
	d := u.dp(26)
	gap := (w - n*d) / (n - 1)
	if gap > u.dp(16) {
		gap = u.dp(16)
	}
	if gap < u.dp(5) {
		gap = u.dp(5)
		d = (w - (n-1)*gap) / n
	}
	picked := ""
	for i, def := range accentDefs {
		sx := x + float32(i)*(d+gap)
		col := def.Light
		if th.Dark {
			col = def.Dark
		}
		sel := def.ID == a.S.Accent
		k := a.tw("sw-"+def.ID, boolF(sel), 320*time.Millisecond)
		if a.measuring {
			continue
		}
		hover, down, clicked := u.behave("acc-"+def.ID, sx-u.dp(4), cy-d/2-u.dp(4), d+u.dp(8), d+u.dp(8), true)
		r := d / 2
		if hover {
			r += u.dp(1.5)
		}
		if down {
			r -= u.dp(1)
		}
		cx := sx + d/2
		if k > 0.01 { // the ring around the swatch in use
			rr := r + u.dp(3.5) + (1-k)*u.dp(5)
			c.StrokeRoundRect(cx-rr, cy-rr, 2*rr, 2*rr, rr, u.dp(2), p.text.WithAlpha(uint8(float32(p.text.A)*k)))
		}
		op := p.opacity()
		c.FillCircle(cx, cy, r, col.WithAlpha(uint8(float32(col.A)*op)))
		if k > 0.01 {
			is := d * 0.56 * (0.6 + 0.4*k)
			c.DrawIcon(IconCheck, cx-is/2, cy-is/2, is, gfx.RGB(0x14100c).WithAlpha(uint8(255*k*op)))
		}
		if hover {
			u.Tooltip(def.Name)
		}
		if clicked {
			picked = def.ID
			pickX, pickY = cx, cy
		}
	}
	return picked, pickX, pickY
}

// where the last swatch was clicked: the accent change spreads from there
var pickX, pickY float32

// ---------------------------------------------------------------- the step rail

var setupStepNames = []string{"Welcome", "Appearance", "Your files", "Notifications", "Done"}

// railHeight is how tall the rail is.
func (a *App) railHeight(g float32) float32 {
	u := a.UI
	return u.dp(34+26) + float32(setupSteps)*u.dp(44)*(0.62+0.38*g)
}

// setupRail draws the column of steps at the left. Every step already done can be clicked to go back to it. It
// returns the step clicked, or -1.
func (a *App) setupRail(p setupPal, x, y, w, g float32, stage int) int {
	u, c := a.UI, a.UI.C
	if a.measuring {
		return -1
	}
	// the head: the mark and the words under which the steps sit
	logo := u.dp(34)
	u.DrawLogo(x, y, logo, uint8(255*p.opacity()))
	f1, f2 := u.F(7, 16), u.F(4, 11.5)
	u.Text(f1, "Forge", x+logo+u.dp(10), y+u.dp(15), p.text)
	u.Text(f2, "First-time setup", x+logo+u.dp(10), y+u.dp(30), p.mute)
	y += logo + u.dp(26)

	pos := a.tw("rail", float32(stage), 560*time.Millisecond)
	rowH := u.dp(44) * (0.62 + 0.38*g)
	dot := u.dp(26)
	nf := u.F(6, 12)
	lf := u.F(5, 13.5)
	clicked := -1
	for i, name := range setupStepNames {
		ry := y + float32(i)*rowH
		cx, cy := x+dot/2, ry+rowH/2
		// the line down to the next step fills as the page moves on
		if i < len(setupStepNames)-1 {
			fill := clamp01(pos - float32(i))
			c.FillRectF(cx-u.dp(0.75), cy+dot/2+u.dp(2), u.dp(1.5), rowH-dot-u.dp(4), p.cardEdge)
			if fill > 0 {
				c.FillRectF(cx-u.dp(0.75), cy+dot/2+u.dp(2), u.dp(1.5), (rowH-dot-u.dp(4))*fill, p.deco)
			}
		}
		done := clamp01(pos - float32(i))                              // 1 once the step is behind us
		now := clamp01(1 - float32(math.Abs(float64(pos-float32(i))))) // 1 while it is the current one
		canGo := i < stage
		hover := false
		if canGo {
			var click bool
			hover, _, click = u.behave("r-step-"+itoa(i), x-u.dp(6), ry+u.dp(2), w+u.dp(12), rowH-u.dp(4), true)
			if click {
				clicked = i
			}
		}
		// the dot: a ring and a number while it is ahead or current, a filled disc with a check once done
		c.FillCircle(cx, cy, dot/2, mixCol(p.cardEdge, p.deco, maxf(done, now)))
		c.FillCircle(cx, cy, dot/2-u.dp(1.6), mixCol(p.card, p.deco, done))
		if done > 0.5 {
			is := dot * 0.62
			c.DrawIcon(IconCheck, cx-is/2, cy-is/2, is, p.btnInk.WithAlpha(uint8(255*clamp01((done-0.5)*2))))
		} else {
			s := itoa(i + 1)
			numCol := mixCol(p.mute, p.eyebrow, now)
			c.Text(nf, s, cx-nf.Width(s)/2, cy+(nf.Ascent-nf.Descent)/2, numCol)
		}
		col := mixCol(p.mute, p.text, maxf(now, done*0.55))
		if hover {
			col = p.text
		}
		c.Text(lf, name, x+dot+u.dp(14), cy+(lf.Ascent-lf.Descent)/2, col)
	}
	return clicked
}

// ---------------------------------------------------------------- the picture of Home

// homePicture keeps the small copy of Home that the look page shows, so that it is drawn again only when something it
// shows has changed.
type homePicture struct {
	key string
	c   *gfx.Canvas
}

// homePictureRatio gives how tall the picture of Home is for its width: the window itself, so the picture is the
// whole window (title bar and all) in the shape it has now, within sensible limits.
func homePictureRatio(W, H float32) float32 {
	if W <= 0 {
		return 0.625
	}
	return clampf(H/W, 0.5, 0.9)
}

// miniHome draws a small copy of the window with Home in it, in the colors in use now, so the page shows what the
// choices do. It is the real thing: the same title bar, cards, rows and icons are drawn by the same code, laid out at
// the size of the window (winW pixels wide) and shown at the width given. The pointer is nowhere, so nothing in it reacts.
func (a *App) miniHome(x, y, w, h float32, fade float32, winW float32) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	s := w / winW
	pw, ph := round(w), round(h)
	if c.Skip || pw < 8 || ph < 8 {
		return float32(ph)
	}
	key := fmt.Sprintf("%d %d %v %s %s %v %v %v %v %v", pw, ph, th.Dark, a.S.Theme, a.S.Accent, a.recentOn(), a.S.RecentMode, a.animOn(), a.S.FxLine, u.Sc)
	pv := &a.pv
	if pv.c == nil || pv.key != key || pv.c.Img.Bounds().Dx() != pw || pv.c.Img.Bounds().Dy() != ph {
		pv.key = key
		pv.c = gfx.NewCanvas(pw, ph)
		a.paintHomePicture(pv.c, s)
	}
	r := u.dp(13) * s
	frame := th.Stroke.Mix(th.Text, 0.12)
	c.FillRoundRect(x-1, y-1, float32(pw)+2, float32(ph)+2, r+1, frame.WithAlpha(uint8(float32(frame.A)*fade)))
	c.DrawImageRoundedAlpha(pv.c.Img, image.Rect(round(x), round(y), round(x)+pw, round(y)+ph), round(r), uint8(255*fade))
	return float32(ph)
}

// paintHomePicture draws the real window with Home in it, scaled by s, onto an off-screen canvas. The pointer is taken away and
// everything the drawing touches (widget positions, hover state, tips, the wish for another frame) is put back.
func (a *App) paintHomePicture(off *gfx.Canvas, s float32) {
	u := a.UI
	saved := struct {
		c                  *gfx.Canvas
		in                 *Input
		sc                 float32
		hot, active, focus string
		cursor             Cursor
		wake               time.Duration
		tip                string
		rects              map[string][4]float32
		ntabs, nnd         int
		hero               float32
		hpop               string
		scr                Screen
		accepted           bool
		menuX, menuW       [5]float32
		askAt              time.Time
	}{u.C, u.In, u.Sc, u.hot, u.active, u.focus, u.Cursor, u.wake, u.tip, u.rects, len(u.tabs), len(u.noDrag), a.homeHeroBottom, a.hpop, a.scr, a.S.Accepted, a.menuX, a.menuW, a.askAt}
	u.C, u.Sc = off, saved.sc*s
	u.In = &Input{MX: -1, MY: -1, Now: saved.in.Now}
	u.rects = map[string][4]float32{}
	w, h := float32(off.Img.Bounds().Dx()), float32(off.Img.Bounds().Dy())
	off.FillRect(off.Img.Bounds(), u.Th.Bg)
	a.scr, a.S.Accepted = ScrHome, true  // the window as it will be once the setup is done
	a.askAt = u.In.Now.Add(-time.Minute) // with the suggestion in Recent Models already in place
	a.drawShell(w, h)
	a.scr, a.S.Accepted = saved.scr, saved.accepted
	a.menuX, a.menuW, a.askAt = saved.menuX, saved.menuW, saved.askAt
	u.C, u.In, u.Sc = saved.c, saved.in, saved.sc
	u.hot, u.active, u.focus, u.Cursor, u.wake, u.tip, u.rects = saved.hot, saved.active, saved.focus, saved.cursor, saved.wake, saved.tip, saved.rects
	if len(u.tabs) > saved.ntabs {
		u.tabs = u.tabs[:saved.ntabs]
	}
	if len(u.noDrag) > saved.nnd {
		u.noDrag = u.noDrag[:saved.nnd]
	}
	a.homeHeroBottom, a.hpop = saved.hero, saved.hpop
}

// ---------------------------------------------------------------- the notification sample

// toastSample draws what the Windows notification of a saved export looks like and returns its height.
func (a *App) toastSample(p setupPal, x, y, w float32) float32 {
	u, c := a.UI, a.UI.C
	h := u.dp(96)
	if c.Skip {
		return h
	}
	bg, ink := gfx.RGB(0x2b2b2d), gfx.RGB(0xf2f2f2)
	if !p.dark {
		bg, ink = gfx.RGB(0xf9f9f9), gfx.RGB(0x1b1b1b)
	}
	k := p.opacity()
	f := func(col gfx.Color, a8 float32) gfx.Color { return col.WithAlpha(uint8(a8 * k)) }
	for i := 6; i >= 1; i-- {
		g := u.dp(float32(i) * 1.6)
		c.FillRoundRect(x-g, y-g+u.dp(8), w+2*g, h+2*g, u.dp(12)+g, gfx.RGBA(0x000000, uint8(float32(0x0a)*k)))
	}
	c.FillRoundRect(x, y, w, h, u.dp(12), f(gfx.RGB(0x808080), 90))
	c.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(12)-1, f(bg, 255))
	u.DrawLogo(x+u.dp(14), y+u.dp(11), u.dp(16), uint8(255*k))
	sf := u.F(4, 11.5)
	c.Text(sf, "Forge", x+u.dp(36), y+u.dp(23), f(ink, 170))
	c.Text(sf, "now", x+w-u.dp(14)-sf.Width("now"), y+u.dp(23), f(ink, 150))
	c.Text(u.F(7, 14), "Export saved", x+u.dp(14), y+u.dp(46), f(ink, 255))
	c.Text(u.F(4, 12.5), "my-sword.xml", x+u.dp(14), y+u.dp(64), f(ink, 215))
	pf := u.F(4, 11.5)
	c.Text(pf, pf.Fit(`C:\Users\You\Documents\Models`, w-u.dp(28)), x+u.dp(14), y+u.dp(81), f(ink, 150))
	return h
}

// ---------------------------------------------------------------- the check of the last page

// setupDoneBadge draws the badge of the last page: a flat accent square that eases in while a check is drawn into it.
// el is the time since the page appeared.
func (a *App) setupDoneBadge(p setupPal, cx, cy, size float32, el time.Duration, play bool) {
	u, c := a.UI, a.UI.C
	if c.Skip {
		return
	}
	t := float32(el) / float32(time.Millisecond)
	if !play {
		t = 5000
	}
	pop := easeOutCubic((t - 100) / 360)
	if t < 100 {
		pop = 0
	}
	if pop <= 0.001 {
		return
	}
	s := size * (0.85 + 0.15*pop)
	x0, y0 := cx-s/2, cy-s/2
	col := p.btnTop.Mix(p.btnBot, 0.5)
	c.FillRoundRect(x0, y0, s, s, s*0.22, col.WithAlpha(uint8(float32(col.A)*pop)))
	// the check: one stroke from the short arm to the long arm, drawn as a trail of round dots so that its ends and its
	// corner are perfectly round at any size
	k := easeOutCubic((t - 250) / 420)
	if k > 0 {
		pts := [3][2]float32{{0.285, 0.525}, {0.445, 0.685}, {0.735, 0.335}}
		l1 := float32(math.Hypot(float64(pts[1][0]-pts[0][0]), float64(pts[1][1]-pts[0][1])))
		l2 := float32(math.Hypot(float64(pts[2][0]-pts[1][0]), float64(pts[2][1]-pts[1][1])))
		total := (l1 + l2) * k
		sw := s * 0.092
		ink := p.btnInk
		step := sw * 0.18 / s
		for d := float32(0); d <= total+0.0001; d += step {
			var fx, fy float32
			if d <= l1 {
				m := d / l1
				fx, fy = lerp(pts[0][0], pts[1][0], m), lerp(pts[0][1], pts[1][1], m)
			} else {
				m := (d - l1) / l2
				fx, fy = lerp(pts[1][0], pts[2][0], m), lerp(pts[1][1], pts[2][1], m)
			}
			c.FillCircle(x0+fx*s, y0+fy*s, sw/2, ink)
		}
	}
	if play && t < 900 {
		u.Wake(16 * time.Millisecond)
	}
}

// ---------------------------------------------------------------- circular reveal

// revealState hands the window from one look to another: the picture of the old look stays outside a circle that
// grows from the point that was clicked, and the new look shows inside it. Nothing is blended, so one color never
// passes through another on its way.
type revealState struct {
	last, snap []byte // the last finished picture of the window, and the picture being revealed from
	lastRect   image.Rectangle
	rect       image.Rectangle
	on         bool
	fade       bool // a plain cross-fade (the theme) instead of a circle (the accent)
	via        bool // the fade passes through one flat color (the hand-over to Home): the old look leaves, then the new one arrives
	viaCol     [3]uint8
	cx, cy     float32
	t0         time.Time
	dur        time.Duration
	maxR       float32
}

// revCapture keeps the picture of the window as it is now. The setup pages call it at the end of every frame on which a
// change of look can come.
func (a *App) revCapture() {
	c := a.UI.C
	if c.Skip || !a.animOn() {
		return
	}
	r := c.Img.Bounds()
	a.rev.last, a.rev.lastRect = grabInto(a.rev.last, c.Img, r), r
}

// revStart begins a reveal from the point (cx, cy), using the picture kept by revCapture as the old look.
func (a *App) revStart(cx, cy float32, dur time.Duration) {
	rv := &a.rev
	r := a.UI.C.Img.Bounds()
	if !a.animOn() || rv.lastRect != r || len(rv.last) != r.Dx()*r.Dy()*4 {
		return
	}
	rv.snap, rv.last = rv.last, rv.snap[:0]
	rv.rect, rv.on, rv.fade, rv.cx, rv.cy, rv.t0, rv.dur = r, true, false, cx, cy, a.UI.In.Now, dur
	W, H := float32(r.Dx()), float32(r.Dy())
	far := func(x, y float32) float32 { return float32(math.Hypot(float64(x-cx), float64(y-cy))) }
	rv.maxR = maxf(maxf(far(0, 0), far(W, 0)), maxf(far(0, H), far(W, H))) + 4
}

// revFade begins a quiet cross-fade from the picture kept by revCapture to the new look: the theme changes this way.
func (a *App) revFade(dur time.Duration) {
	rv := &a.rev
	r := a.UI.C.Img.Bounds()
	if !a.animOn() || rv.lastRect != r || len(rv.last) != r.Dx()*r.Dy()*4 {
		return
	}
	rv.snap, rv.last = rv.last, rv.snap[:0]
	rv.rect, rv.on, rv.fade, rv.via, rv.t0, rv.dur = r, true, true, false, a.UI.In.Now, dur
}

// revVia begins a hand-over that passes through the flat color col: the old look dissolves into it, then the new look
// arrives out of it, so two layouts are never on screen at once.
func (a *App) revVia(col gfx.Color, dur time.Duration) {
	a.revFade(dur)
	if a.rev.on {
		a.rev.via, a.rev.viaCol = true, [3]uint8{col.R, col.G, col.B}
	}
}

// Revealing says whether a reveal is running (the preview tests use it).
func (a *App) Revealing() bool { return a.rev.on }

// drawReveal paints the old look back outside the circle. It runs after the page of the frame is drawn.
func (a *App) drawReveal() {
	rv := &a.rev
	u, c := a.UI, a.UI.C
	if !rv.on {
		return
	}
	if c.Skip {
		return
	}
	img := c.Img
	if img.Bounds() != rv.rect || len(rv.snap) != rv.rect.Dx()*rv.rect.Dy()*4 {
		rv.on = false
		return
	}
	p := clamp01(float32(u.In.Now.Sub(rv.t0)) / float32(rv.dur))
	if p >= 1 {
		rv.on = false
		rv.snap = rv.snap[:0]
		return
	}
	u.Wake(16 * time.Millisecond)
	if rv.fade && rv.via {
		pix := img.Pix
		if len(pix) < len(rv.snap) {
			return
		}
		const split = 0.12 // the old look is gone by now (the setup page has already faded out before the hand-over starts)
		if p < split {
			k := int(easeInOut(p/split)*256 + 0.5) // how much of the flat color
			for i := 0; i+3 < len(rv.snap); i += 4 {
				for j := 0; j < 3; j++ {
					pix[i+j] = uint8((int(rv.viaCol[j])*k + int(rv.snap[i+j])*(256-k)) >> 8)
				}
			}
			return
		}
		k := int(easeInOut((p-split)/(1-split))*256 + 0.5) // how much of Home
		for i := 0; i+3 < len(rv.snap); i += 4 {
			for j := 0; j < 3; j++ {
				pix[i+j] = uint8((int(pix[i+j])*k + int(rv.viaCol[j])*(256-k)) >> 8)
			}
		}
		return
	}
	if rv.fade { // every pixel: the new look over the old one, the old one fading out
		k := int(easeInOut(p)*256 + 0.5)
		pix := img.Pix
		if len(pix) < len(rv.snap) {
			return
		}
		for i := 0; i+3 < len(rv.snap); i += 4 {
			pix[i] = uint8((int(pix[i])*k + int(rv.snap[i])*(256-k)) >> 8)
			pix[i+1] = uint8((int(pix[i+1])*k + int(rv.snap[i+1])*(256-k)) >> 8)
			pix[i+2] = uint8((int(pix[i+2])*k + int(rv.snap[i+2])*(256-k)) >> 8)
		}
		return
	}
	r := rv.maxR * easeInOut(easeOutCubic(p)*0.35+p*0.65)
	W, H := rv.rect.Dx(), rv.rect.Dy()
	feather := float32(2.5)
	for y := 0; y < H; y++ {
		dy := float32(y) + 0.5 - rv.cy
		row := img.Pix[y*img.Stride : y*img.Stride+W*4]
		src := rv.snap[y*W*4 : (y+1)*W*4]
		d2 := (r+feather)*(r+feather) - dy*dy
		if d2 <= 0 { // the whole row is outside the circle
			copy(row, src)
			continue
		}
		half := float32(math.Sqrt(float64(d2)))
		xa, xb := int(rv.cx-half), int(rv.cx+half)+1
		if xa < 0 {
			xa = 0
		}
		if xb > W {
			xb = W
		}
		if xa > 0 {
			copy(row[:xa*4], src[:xa*4])
		}
		if xb < W {
			copy(row[xb*4:], src[xb*4:])
		}
		// the thin band along the edge of the circle is blended so that it is smooth
		for x := xa; x < xb; x++ {
			dx := float32(x) + 0.5 - rv.cx
			d := float32(math.Sqrt(float64(dx*dx + dy*dy)))
			if d <= r-feather || d >= r+feather+0.001 {
				if d > r+feather {
					copy(row[x*4:x*4+4], src[x*4:x*4+4])
				}
				continue
			}
			k := (d - (r - feather)) / (2 * feather) // 0 inside, 1 outside
			o := x * 4
			for ch := 0; ch < 3; ch++ {
				row[o+ch] = uint8(float32(row[o+ch])*(1-k) + float32(src[o+ch])*k + 0.5)
			}
		}
	}
}

// ---------------------------------------------------------------- small helpers
