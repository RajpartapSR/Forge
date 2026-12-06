package app

import (
	"image"
	"time"

	"forge/gfx"
)

// First-run setup: Welcome, Your files, Notifications. A short loading screen
// with a circular spinner separates the sections.

const (
	welcomeWait  = 12 // seconds before "I Agree & Continue" unlocks
	setupSteps   = 5
	setupExit    = 260 * time.Millisecond // the page that is being left fades and slides away
	setupHandoff = 800 * time.Millisecond // the last page dissolves into Home
)

// cardItem is one card of the setup pages: an icon tile with a title and a few lines. With a screen set it is a
// link to that page.
type cardItem struct {
	id          string
	icon        *gfx.Icon
	title, text string
	scr         Screen
	act         string // what the card does when it ends setup ("new", "import"); empty for a plain card or a page link
}

type infoItem struct {
	icon        *gfx.Icon
	label, text string
	danger      bool
}

type welcomeState struct {
	stage    int
	start    time.Time // when the current stage appeared
	going    bool      // the page is being left for page next
	goAt     time.Time
	next     int
	dir      float32 // +1 going on, -1 going back
	testSent bool
	agreed   bool      // the agree button was pressed once: coming back to Welcome does not lock it again
	finish   time.Time // set when the last page is done: Home takes over on this frame
	after    string    // what to start once Home is there ("new", "import" or "")
	fx, fy   float32   // where the circle that opens Home starts
	tws      map[string]*twVal
	fit      fitState
}

// setupLay is how tightly a setup page is packed: k scales everything (like a smaller display scale) and g
// shrinks the gaps, the logo, the cards and the buttons. The page takes the roomiest one that fits the window.
type setupLay struct{ k, g float32 }

var setupLays = []setupLay{{1, 1}, {1, 0.75}, {1, 0.5}, {0.93, 0.45}, {0.86, 0.4}, {0.79, 0.35}, {0.72, 0.3}}

type fitKey struct {
	w, h  int
	stage int
	sc    float32
	test  bool
}

type fitState struct {
	key fitKey
	idx int
	set bool
}

const (
	enterDur   = 560 * time.Millisecond // how long one piece of a page takes to arrive
	enterStep  = 85 * time.Millisecond  // the delay between neighboring pieces
	enterTotal = 1500 * time.Millisecond
)

const standaloneText = "Forge is provided as a standalone development and editing tool and does not contain, provide, or distribute any assets, textures, models, or other proprietary resources. Users are responsible for supplying and working with assets that they have the appropriate rights or authorization to use."

const filesText1 = "Forge works with model files on your computer. It opens your model files (.xml, .obj, .stl, .ply, .off, .glb and .gltf) and .forge projects, and saves your exports wherever you choose in the Save window."
const filesText2 = "Your work is also kept automatically in the Forge data folder below. Forge works fully offline."
const notifyText1 = "Forge shows a Windows notification when an export is saved. It tells you the file name and exactly where it was saved, so you can find it quickly."
const notifyText2 = "Notifications are optional. If you turn them off in Windows Settings, everything in Forge works the same."

// goStage leaves the page for another one: the page fades and slides away, then the next one arrives piece by piece.
func (a *App) goStage(next int, now time.Time) {
	w := &a.welcome
	if w.going || !w.finish.IsZero() || next == w.stage || next < 0 || next >= setupSteps {
		return
	}
	w.going, w.next, w.goAt = true, next, now
	w.dir = 1
	if next < w.stage {
		w.dir = -1
	}
	if !a.animOn() {
		w.goAt = now.Add(-setupExit) // no animation: the change is made at once
	}
}

// finishSetup ends the setup: Home takes the window and the last page dissolves into it, with no edge and no shape
// crossing the screen. Whatever the button asked for (a new model, an import) starts when Home is in place.
func (a *App) finishSetup(W, H float32) {
	w := &a.welcome
	u := a.UI
	now := u.In.Now
	after := w.after
	pal := setupPalette(u.Th)
	a.revVia(pal.bgTop.Mix(pal.bgBot, 0.5), setupHandoff)
	a.S.Accepted = true
	a.saveSettings()
	a.scr = ScrHome
	a.welcome = welcomeState{}
	a.deco.leave = now
	a.start.reveal = now // the page's cards rise into place as the last page dissolves
	a.afterSetup = after
	a.drawShell(W, H)
	a.drawDecoExit(W, H)
}

// afterSetupTick starts what the last page asked for, once the last page has dissolved and Home stands still.
func (a *App) afterSetupTick() {
	if a.afterSetup == "" || a.rev.on || a.scr != ScrHome {
		return
	}
	act := a.afterSetup
	a.afterSetup = ""
	switch act {
	case "new":
		a.newModel()
	case "import":
		a.pickModel()
	}
}

func (a *App) drawWelcome(W, H float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	w := &a.welcome
	now := u.In.Now
	p := setupPalette(th)
	if w.start.IsZero() {
		w.start = now
	}
	if w.going && !now.Before(w.goAt.Add(setupExit)) {
		w.going = false
		w.stage, w.start, w.testSent = w.next, now, false
	}
	a.setupBackdrop(W, H, p)

	// pick the roomiest layout that fits the window, so nothing has to be scrolled to
	sc0 := u.Sc
	bar := u.dp(topBarH) // the page lives below the window's title bar
	measure := func(l setupLay) float32 {
		saved, skip := u.In, c.Skip
		u.In, c.Skip, a.measuring = &Input{MX: -1, MY: -1, Now: now}, true, true
		h := a.welcomePage(W, H, p, l, 0)
		u.In, c.Skip, a.measuring = saved, skip, false
		return h
	}
	minTop := func(l setupLay) float32 { return u.dp(34) * l.k * (0.4 + 0.6*l.g) }
	key := fitKey{round(W), round(H), w.stage, sc0, w.testSent}
	if !w.fit.set || w.fit.key != key {
		idx := len(setupLays) - 1
		for i, l := range setupLays {
			if measure(l)+2*minTop(l) <= H-bar {
				idx = i
				break
			}
		}
		w.fit = fitState{key, idx, true}
	}
	lay := setupLays[w.fit.idx]
	total := measure(lay)
	top := (H - bar - total) / 2
	if top < minTop(lay) {
		top = minTop(lay)
	}
	top += bar
	// only a window too small even for the tightest layout scrolls
	off := u.BeginScroll("welcome", 0, 0, W, H)
	a.welcomePage(W, H, p, lay, top-off)
	u.EndScroll("welcome", 0, 0, W, H, total+2*top-bar)
	if !w.finish.IsZero() {
		a.finishSetup(W, H)
	}
}

// setupDots draws the progress dots (the rail does this job when the window is wide); cur is the section shown.
func (a *App) setupDots(p setupPal, W, y float32, cur int, k float32) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	d, gap := u.dp(8), u.dp(8)
	ac := th.Accent.WithAlpha(uint8(255 * k))
	done := th.Accent.WithAlpha(uint8(0x80 * k))
	total := float32(setupSteps)*d + float32(setupSteps-1)*gap + u.dp(14)
	sx := (W - total) / 2
	for i := 0; i < setupSteps; i++ {
		switch {
		case i == cur:
			c.FillRoundRect(sx, y, d+u.dp(14), d, d/2, ac)
			sx += d + u.dp(14) + gap
		case i < cur:
			c.FillCircle(sx+d/2, y+d/2, d/2, done)
			sx += d + gap
		default:
			c.FillCircle(sx+d/2, y+d/2, d/2, p.dotOff)
			sx += d + gap
		}
	}
	return d
}

// navBtnW is the width, in dp, of Back and Continue: the two are equal so they read as one group.
const navBtnW = 168

type btnSpec struct {
	id, label string
	icon      *gfx.Icon
	primary   bool
	w         float32 // in dp
}

// welcomePage draws one setup page at the given layout, starting top pixels down, and returns how tall it is. With
// c.Skip set it only measures. The page arrives piece by piece when its section has just appeared, and fades away
// when it is left.
func (a *App) welcomePage(W, H float32, base setupPal, lay setupLay, top float32) float32 {
	u, c := a.UI, a.UI.C
	w := &a.welcome
	now := u.In.Now
	sc0 := u.Sc
	u.Sc = sc0 * lay.k
	defer func() { u.Sc = sc0 }()
	g := lay.g
	vg := func(v float32) float32 { return u.dp(v) * g } // vertical gaps shrink in tight layouts

	p := base // the palette of the piece being drawn (faded while it arrives or leaves)

	// the rail of steps at the left, when the window is wide and tall enough for it
	railW := u.dp(232)
	railH := a.railHeight(g)
	showRail := W >= u.dp(960) && railH+2*(u.dp(topBarH)+u.dp(8)) <= H
	var x0, mw float32
	if showRail {
		x0 = u.dp(40) + railW + u.dp(40)
		mw = W - x0 - u.dp(48)
	} else {
		x0 = u.dp(24)
		mw = W - 2*u.dp(24)
	}
	cw := mw
	if cw > u.dp(980) {
		cw = u.dp(980)
	}
	x := x0 + (mw-cw)/2
	mid := x + cw/2 // the middle of the page's content
	pad := u.dp(20) * (0.6 + 0.4*g)
	wide := cw >= u.dp(700)
	bf := u.F(4, 14.5)

	// the entrance: piece i starts i steps after the page appeared; leaving takes every piece away together
	el := now.Sub(w.start)
	entering := !a.measuring && el < enterTotal
	ex := float32(0)
	if w.going && !a.measuring {
		ex = easeInCubic(float32(now.Sub(w.goAt)) / float32(setupExit))
		u.Wake(16 * time.Millisecond)
	}
	lead := 60 * time.Millisecond
	if w.stage == 0 {
		lead = 140 * time.Millisecond
	}
	reveal := func(i float32) (k, dy float32) {
		k = 1
		if entering {
			d := lead + time.Duration(float32(enterStep)*i)
			k = easeOutCubic(float32(el-d) / float32(enterDur))
			dy = (1 - k) * u.dp(22)
		}
		if ex > 0 {
			k *= 1 - ex
			dy -= w.dir * ex * u.dp(16)
		}
		return k, dy
	}
	piece := func(i float32) float32 { // sets the palette for a piece and returns how far it is still below its place
		k, dy := reveal(i)
		p = base.faded(k)
		return dy
	}
	if entering {
		u.Wake(16 * time.Millisecond)
	}

	eyebrow := func(s string, y float32, left bool, lx float32) float32 {
		f := u.F(5, 13)
		wd := f.Width(s)
		ex0 := mid - wd/2
		if left {
			ex0 = lx
		}
		u.Text(f, s, ex0, y+f.Ascent, p.mute)
		return f.Ascent + f.Descent
	}
	centered := func(f *gfx.Face, s string, y float32, col gfx.Color) float32 {
		u.Text(f, s, mid-f.Width(s)/2, y+f.Ascent, col)
		return f.Ascent + f.Descent
	}

	// cardRow draws a row of cards (stacked when asked or when the window is narrow). A card with a page set opens it, a
	// card with an act ends setup and starts that. Its cards arrive one after the other, starting at piece idx.
	cardRow := func(rx, rcw, y float32, items []cardItem, idx float32, stack bool) float32 {
		n := len(items)
		gap := u.dp(16) * (0.6 + 0.4*g)
		colW := rcw
		row := rcw >= u.dp(700) && !stack
		if row {
			colW = (rcw - gap*float32(n-1)) / float32(n)
		}
		tsz := u.dp(52) * (0.75 + 0.25*g)
		tf, df := u.F(7, 16.5), u.F(4, 13.5)
		hasLink := false
		for _, it := range items {
			if it.scr != 0 || it.act != "" {
				hasLink = true
			}
		}
		chev := float32(0)
		if hasLink {
			chev = u.dp(30)
		}
		textW := colW - 2*pad - tsz - u.dp(16) - chev
		hOf := func(it cardItem) float32 {
			h := tf.Ascent + tf.Descent + u.dp(5)*g + u.ParaHeight(df, it.text, textW, 1.4)
			if h < tsz {
				h = tsz
			}
			return h + 2*pad
		}
		rowH := float32(0)
		for _, it := range items {
			if h := hOf(it); h > rowH {
				rowH = h
			}
		}
		y0 := y
		for i, it := range items {
			dy := piece(idx + 0.5*float32(i))
			ix, iy, h := rx, y+dy, rowH
			if row {
				ix = rx + float32(i)*(colW+gap)
			} else {
				h = hOf(it)
				y += h + gap
			}
			lift, down, clicked := false, false, false
			if it.scr != 0 || it.act != "" {
				lift, down, clicked = u.behave(it.id, ix, iy, colW, h, true)
			}
			if down {
				iy += u.dp(1)
			}
			u.setupCardFaded(base, ix, iy, colW, h, lift, p.opacity())
			u.setupTile(p, ix+pad, iy+(h-tsz)/2, tsz, it.icon)
			tx := ix + pad + tsz + u.dp(16)
			bodyH := tf.Ascent + tf.Descent + u.dp(5)*g + u.ParaHeight(df, it.text, textW, 1.4)
			ty := iy + (h-bodyH)/2
			u.Text(tf, it.title, tx, ty+tf.Ascent, p.text)
			u.Para(df, it.text, tx, ty+tf.Ascent+tf.Descent+u.dp(5)*g, textW, p.mute, 1.4)
			if it.scr != 0 || it.act != "" {
				cs := u.dp(22)
				col := p.mute
				if lift {
					col = p.eyebrow
				}
				c.DrawIcon(IconChevron, ix+colW-pad-cs+u.dp(6), iy+(h-cs)/2, cs, col)
				if clicked && !w.going {
					if it.scr != 0 {
						a.openInfo(it.scr)
					} else {
						a.beginFinish(it.act, ix+colW/2, iy+h/2)
					}
				}
			}
		}
		if row {
			return rowH
		}
		return y - y0 - gap
	}

	// infoCard is the wide card with two text blocks side by side (stacked when narrow).
	infoCard := func(y float32, items []infoItem, extra float32, drawExtra func(x, y, w float32)) float32 {
		n := len(items)
		gap := u.dp(32)
		iw := cw - 2*pad
		colW := iw
		if wide {
			colW = (iw - gap*float32(n-1)) / float32(n)
		}
		lf := u.F(6, 12)
		lh := lf.Ascent + lf.Descent + u.dp(6)*g
		bodyH := func(it infoItem) float32 { return lh + u.ParaHeight(bf, it.text, colW, 1.45) }
		var h float32
		if wide {
			for _, it := range items {
				if bh := bodyH(it); bh > h {
					h = bh
				}
			}
		} else {
			for i, it := range items {
				h += bodyH(it)
				if i > 0 {
					h += u.dp(22) * g
				}
			}
		}
		total := 2*pad + h
		if extra > 0 {
			total += u.dp(18)*g + extra
		}
		u.setupCardFaded(base, x, y, cw, total, false, p.opacity())
		cx0, cy0 := x+pad, y+pad
		for _, it := range items {
			u.Text(lf, it.label, cx0, cy0+lf.Ascent, p.eyebrow)
			u.Para(bf, it.text, cx0, cy0+lh, colW, p.body, 1.45)
			if wide {
				cx0 += colW + gap
			} else {
				cy0 += bodyH(it) + u.dp(22)*g
			}
		}
		if extra > 0 {
			drawExtra(x+pad, y+total-pad-extra, iw)
		}
		return total
	}

	// header is the tile with the step, the title and a line under it: beside the tile on a wide page, under it on a
	// narrow one
	hdrLeft := func(y float32, ic *gfx.Icon, step int, title, sub string, left bool) float32 {
		tile := u.dp(64) * (0.72 + 0.28*g)
		tf := 0.85 + 0.15*g
		eb := "Step " + itoa(step) + " of " + itoa(setupSteps)
		k := float32(1)
		if entering {
			k = easeOutBack(float32(el-lead) / float32(650*time.Millisecond))
		}
		ts := tile * (0.7 + 0.3*clamp01(k))
		if left {
			f1, f2 := u.F(7, 30*tf), u.F(4, 14.5)
			ef := u.F(5, 13)
			th := ef.Ascent + ef.Descent + vg(6) + f1.Ascent + f1.Descent + vg(4) + f2.Ascent + f2.Descent
			hh := tile
			if th > hh {
				hh = th
			}
			u.setupTile(p, x+tile/2-ts/2, y+hh/2-ts/2, ts, ic)
			tx := x + tile + u.dp(20)
			ty := y + (hh-th)/2
			u.Text(ef, eb, tx, ty+ef.Ascent, p.mute)
			ty += ef.Ascent + ef.Descent + vg(6)
			u.Text(f1, title, tx, ty+f1.Ascent, p.text)
			ty += f1.Ascent + f1.Descent + vg(4)
			u.Text(f2, sub, tx, ty+f2.Ascent, p.mute)
			return hh
		}
		t0 := y
		u.setupTile(p, mid-ts/2, y+(tile-ts)/2, ts, ic)
		y += tile + vg(20)
		y += eyebrow(eb, y, false, 0) + vg(8)
		y += centered(u.F(7, 30*tf), title, y, p.text) + vg(4)
		y += centered(u.F(4, 14.5), sub, y, p.mute)
		return y - t0
	}

	y := top
	// add draws one piece (its height comes back from f) and moves on
	add := func(idx float32, gapAfter float32, f func(y float32) float32) {
		dy := piece(idx)
		h := f(y + dy)
		y += h + gapAfter
	}
	// addRaw is add for a piece that arranges its own arrival (the cards of a row come one after the other)
	addRaw := func(gapAfter float32, f func(y float32) float32) {
		y += f(y) + gapAfter
	}
	bh := u.dp(52) * (0.82 + 0.18*g)
	tfs := 0.85 + 0.15*g // the headline gets a little smaller in tight layouts

	// buttons draws a row of buttons in the middle of the page and says which was pressed
	navR := float32(0) // the right edge of the content, when the page has set it
	buttons := func(y float32, specs []btnSpec) (int, float32, float32) {
		gap := u.dp(12) // close enough to read as a pair, far enough to read as two choices
		tot := gap * float32(len(specs)-1)
		for _, s := range specs {
			tot += u.dp(s.w)
		}
		sc := float32(1)
		if tot > cw {
			sc = (cw - gap*float32(len(specs)-1)) / (tot - gap*float32(len(specs)-1))
		}
		tot = gap * float32(len(specs)-1)
		for _, s := range specs {
			tot += u.dp(s.w) * sc
		}
		right := navR
		if right == 0 {
			right = x + cw
		}
		bx := right - tot // the group sits against the right edge of the page's content, as in the installer
		hit, hx, hy := -1, float32(0), float32(0)
		for i, s := range specs {
			bw := u.dp(s.w) * sc
			if a.setupButton(s.id, p, bx, y, bw, bh, s.label, s.icon, s.primary) && !w.going {
				hit, hx, hy = i, bx+bw/2, y+bh/2
			}
			bx += bw + gap
		}
		return hit, hx, hy
	}
	back := btnSpec{"s-back", "Back", IconChevronLeft, false, navBtnW}
	goBack := func(hit int) {
		if hit == 0 {
			a.goStage(w.stage-1, now)
		}
	}
	dots := func(idx float32) {
		if !showRail {
			add(idx, 0, func(y float32) float32 { return a.setupDots(p, W, y, w.stage, p.opacity()) })
		}
	}

	switch w.stage {
	case 0:
		logo := u.dp(92) * (0.72 + 0.28*g)
		if !c.Skip && !showRail {
			a.splash.landing = imageRect(mid-logo/2, y, logo, logo) // where the start-up logo lands
		} else if !c.Skip {
			a.splash.landing = imageRect(mid-logo/2, y, logo, logo)
		}
		u.DrawLogo(mid-logo/2, y, logo, uint8(255*(1-ex)))
		y += logo + vg(30)
		add(0, vg(22), func(y float32) float32 {
			y0 := y
			y += eyebrow("Step 1 of "+itoa(setupSteps), y, false, 0) + vg(10)
			y += centered(u.F(7, 38*tfs), "Set up Forge", y, p.text) + vg(6)
			y += centered(u.F(4, 16), "A lightweight 3D model editor", y, p.mute)
			return y - y0
		})
		addRaw(vg(16), func(y float32) float32 {
			return cardRow(x, cw, y, []cardItem{
				{"", IconNodes, "Edit vertices and faces", "Place vertices, move them with the mouse or exact values, and join them into triangle faces.", 0, ""},
				{"", IconXml, "Import and export", "Open model files, export scene files or meshes in several formats, or keep everything in a .forge project.", 0, ""},
			}, 1, false)
		})
		addRaw(vg(20), func(y float32) float32 {
			return cardRow(x, cw, y, []cardItem{
				{"w-priv", IconShield, "Privacy Policy", "How Forge treats your files and your information.", ScrPrivacy, ""},
				{"w-terms", IconDoc, "Terms of Use", "The rules for using Forge, your responsibilities, and how the software is provided.", ScrTerms, ""},
			}, 2, false)
		})
		add(3, vg(16), func(y float32) float32 {
			f := u.F(5, 13.5)
			lines := u.Lines(f, "By using Forge, you agree to the Terms of Use and the Privacy Policy.", cw)
			lh := f.Ascent + f.Descent + u.dp(3)
			for i, ln := range lines {
				u.Text(f, ln, mid-f.Width(ln)/2, y+float32(i)*lh+f.Ascent, p.mute)
			}
			return lh * float32(len(lines))
		})
		add(3.6, vg(18), func(y float32) float32 {
			// agree button: fills up while the timer runs
			left := welcomeWait - int(now.Sub(w.start)/time.Second)
			if left < 0 || w.agreed {
				left = 0
			}
			bw := u.dp(340)
			if bw > cw {
				bw = cw
			}
			bx := mid - bw/2
			if left == 0 {
				if a.setupButton("w-go", p, bx, y, bw, bh, "I Agree & Continue", IconCheck, true) && !w.going {
					w.agreed = true
					a.goStage(1, now)
				}
			} else {
				frac := float32(now.Sub(w.start)) / float32(welcomeWait*time.Second)
				if frac > 1 {
					frac = 1
				}
				rad := u.dp(13)
				c.FillRoundRect(bx, y, bw, bh, rad, p.cardEdge)
				c.FillRoundRect(bx+1, y+1, bw-2, bh-2, rad-1, p.card)
				c.PushClip(image.Rect(round(bx), round(y), round(bx+bw*frac), round(y+bh)))
				c.FillRoundRect(bx+1, y+1, bw-2, bh-2, rad-1, p.tileBg)
				c.PopClip()
				f := u.F(6, 14.5)
				s := "Continue in " + itoa(left) + "s"
				c.Text(f, s, bx+(bw-f.Width(s))/2, y+bh/2+(f.Ascent-f.Descent)/2, p.mute)
				u.Wake(33 * time.Millisecond)
			}
			return bh
		})
		// the studio's credit is shown on this page only
		add(4.2, vg(14), func(y float32) float32 {
			tile := u.dp(20)
			wdt := u.devByWidth(tile, true)
			if !a.measuring {
				u.note("w-credit", mid-wdt/2, y, wdt, tile)
			}
			u.DrawDevByColors(mid-wdt/2, y+tile/2, tile, true, uint8(255*p.opacity()), p.mute, p.text)
			return tile
		})
		dots(4.2)

	case 1:
		colW := u.dp(290)
		showPrev := cw >= u.dp(720) // room for the cards and a picture at least 400dp wide
		lx := x
		prevGap := u.dp(24)
		if !showPrev {
			colW = cw
			if colW > u.dp(520) {
				colW = u.dp(520)
			}
			lx = mid - colW/2
		}
		add(0, vg(22), func(y float32) float32 {
			return hdrLeft(y, IconSliders, 2, "Appearance", "Choose a theme and an accent color. Both can be changed later in Look & Feel on Home.", wide)
		})
		y0 := y
		sf := u.F(4, 12.5)
		nameF := u.F(7, 14.5)
		segH := u.dp(30) * (0.85 + 0.15*g)
		swH := u.dp(26)
		swGap := vg(20)            // the space above, between (half each side of the line) and below the two switches
		rowH := u.dp(22) + 2*swGap // a switch is 22dp tall
		gapC := vg(12)

		// every card is as tall as what is in it and the gaps between them are equal, so no card is padded out to
		// match another; the picture of Home beside them is sized to the same column
		themeNote := "System follows Windows and changes the moment it does."
		themeH := segH + vg(10) + u.ParaHeight(sf, themeNote, colW-2*u.dp(16), 1.4)
		def := accentByID(a.S.Accent)
		accH := swH + vg(12) + nameF.Ascent + nameF.Descent
		swiH := 2*rowH + 1 - 2*a.setupSectionPad() // the rows start right under the heading line and end at the card's edge
		secH := func(bodyH float32) float32 { return a.setupSectionHeight(bodyH) }
		colH := secH(themeH) + secH(accH) + secH(swiH) + 2*gapC

		// the picture sits beside the cards: as high as they are, but never wider than it needs to be
		pvBand := u.dp(34) // the line with its caption, as tall as a card's heading
		prevW := float32(0)
		if showPrev {
			prevW = (colH - pvBand - vg(8)) / homePictureRatio(W, H)
			if lim := cw - colW - prevGap; prevW > lim {
				prevW = lim
			}
			if prevW > u.dp(488) {
				prevW = u.dp(488)
			}
			// the choices and the picture sit as one block in the middle of the page, under the heading that starts at its edge
			if shift := (cw - (colW + prevGap + prevW)) / 2; shift > 0 {
				lx = x + shift
				x += shift
			}
		}
		navR = lx + colW
		if showPrev {
			navR += prevGap + prevW
		}

		// Theme
		dy := piece(1)
		hh := a.setupSection(base, p, lx, y+dy, colW, "Theme", IconSliders, themeH, func(bx, by, bw float32) {
			cur := map[string]int{"auto": 0, "light": 1, "dark": 2}[a.S.Theme]
			hit := a.setupSegments("t-seg", p, bx, by, bw, segH, []string{"System", "Light", "Dark"}, cur)
			u.Para(sf, themeNote, bx, by+segH+vg(10), bw, p.mute, 1.4)
			if hit >= 0 && !w.going {
				a.SetThemeMode([]string{"auto", "light", "dark"}[hit]) // a quiet cross-fade
			}
		})
		y += hh + gapC

		// Accent color
		dy = piece(1.6)
		hh = a.setupSection(base, p, lx, y+dy, colW, "Accent color", IconBrush, accH, func(bx, by, bw float32) {
			id, sx, sy := a.setupSwatches(p, bx+u.dp(3), by+swH/2, bw-u.dp(6))
			ty := by + swH + vg(12)
			u.Text(nameF, def.Name, bx, ty+nameF.Ascent, p.text)
			if id != "" && id != a.S.Accent && !w.going {
				a.SetAccentAt(id, sx, sy)
			}
		})
		y += hh + gapC

		// the two switches
		dy = piece(2.2)
		hh = a.setupSection(base, p, lx, y+dy, colW, "Also here on Home", IconHistory, swiH, func(bx, by, bw float32) {
			by -= a.setupSectionPad()
			if a.setupSwitch("sw-recent", p, bx, by, bw, rowH, "Recent models", a.recentOn()) && !w.going {
				a.SetRecentMode(!a.recentOn())
			}
			c.FillRectF(bx, by+rowH, bw, 1, p.cardEdge)
			if a.setupSwitch("sw-anim", p, bx, by+rowH+1, bw, rowH, "Transition animations", a.animOn()) && !w.going {
				a.SetAnimations(!a.animOn())
			}
		})
		y += hh
		leftEnd := y

		// the picture of Home: its caption on the line of the first card's heading, the picture right under it
		if showPrev {
			rx := lx + colW + prevGap
			dy = piece(1.2)
			lf := u.F(5, 12.5)
			if !c.Skip {
				c.DrawIcon(IconEye, rx, y0+dy+(pvBand-u.dp(14))/2, u.dp(14), p.tileFg)
				u.Text(lf, "Live preview: this is Home with your choices", rx+u.dp(22), y0+dy+pvBand/2+(lf.Ascent-lf.Descent)/2, p.mute)
			}
			py := y0 + pvBand + vg(8)
			ph := prevW * homePictureRatio(W, H) // as tall as Home is for this width: no empty grey underneath it
			if ph > leftEnd-py {
				ph = leftEnd - py
			}
			if !a.measuring {
				u.note("look-preview", rx, py+dy, prevW, ph) // so the proportions can be measured
			}
			a.miniHome(rx, py+dy, prevW, ph, p.opacity(), W)
		}
		y = leftEnd + vg(22) // the same distance as under the heading
		add(3, vg(18), func(y float32) float32 {
			hit, _, _ := buttons(y, []btnSpec{back, {"s-next", "Continue", nil, true, navBtnW}})
			goBack(hit)
			if hit == 1 {
				a.goStage(2, now)
			}
			return bh
		})
		dots(3.4)

	case 2:
		add(0, vg(22), func(y float32) float32 {
			return hdrLeft(y, IconFolder, 3, "Your files", "What Forge opens, where it saves, and what it keeps.", wide)
		})
		addRaw(vg(16), func(y float32) float32 {
			return cardRow(x, cw, y, []cardItem{
				{"", IconOpen, "Open", "Use Import on the Home page, or drag model files and .forge projects onto the window.", 0, ""},
				{"", IconExport, "Save", "Every export opens a Save window, so you pick the name and the folder.", 0, ""},
				{"", IconHistory, "Autosave", "Vertices and faces are saved as you work.", 0, ""},
			}, 1, false)
		})
		boxH := u.dp(46) * (0.8 + 0.2*g)
		add(2.6, vg(22), func(y float32) float32 {
			return infoCard(y, []infoItem{
				{nil, "Where your files go", filesText1, false},
				{nil, "What stays on this computer", filesText2, false},
			}, u.F(6, 12).Ascent+u.F(6, 12).Descent+u.dp(8)*g+boxH, func(ex0, ey, ew float32) {
				lf := u.F(6, 12)
				u.Text(lf, "Forge data folder", ex0, ey+lf.Ascent, p.mute)
				yy := ey + lf.Ascent + lf.Descent + u.dp(8)*g
				btnW := u.dp(150)
				if ew < u.dp(420) {
					btnW = u.dp(120)
				}
				fw := ew - btnW - u.dp(10)
				c.FillRoundRect(ex0, yy, fw, boxH, u.dp(11), p.cardEdge)
				c.FillRoundRect(ex0+1, yy+1, fw-2, boxH-2, u.dp(11)-1, p.field)
				pf := u.F(5, 13)
				c.Text(pf, pf.Fit(a.dataDir, fw-u.dp(24)), ex0+u.dp(12), yy+boxH/2+(pf.Ascent-pf.Descent)/2, p.body)
				if a.setupButton("s-folder", p, ex0+fw+u.dp(10), yy, btnW, boxH, "Open folder", IconFolder, false) && !w.going {
					a.Host.RevealFile(a.dataDir)
				}
			})
		})
		add(3.4, vg(18), func(y float32) float32 {
			hit, _, _ := buttons(y, []btnSpec{back, {"s-next", "Continue", nil, true, navBtnW}})
			goBack(hit)
			if hit == 1 {
				a.goStage(3, now)
			}
			return bh
		})
		dots(3.8)

	case 3:
		add(0, vg(22), func(y float32) float32 {
			return hdrLeft(y, IconBell, 4, "Notifications", "A quick heads-up whenever an export is saved.", wide)
		})
		cards := []cardItem{
			{"", IconXml, "The file name", "See exactly which file was just written, for example my-sword.xml.", 0, ""},
			{"", IconFolder, "Where it went", "The full folder path is in the notification.", 0, ""},
			{"", IconOpen, "One click to find it", "Click the notification, or the Show in folder button in Forge, to open it in Explorer.", 0, ""},
		}
		tipH := func(tw float32) float32 {
			return u.ParaHeight(u.F(4, 12.5), notifyText2, tw-u.dp(46), 1.4) + u.dp(22)
		}
		// minH lets the tip reach down to the bottom of the cards beside it, so the two columns end on one line
		drawTip := func(tx, ty, tw, minH float32) float32 {
			nat := tipH(tw)
			h := maxf(nat, minH)
			off := (h - nat) / 2
			if !c.Skip {
				c.FillRoundRect(tx, ty, tw, h, u.dp(10), p.tileBg.WithAlpha(uint8(float32(p.tileBg.A)*p.opacity())))
				c.DrawIcon(IconBell, tx+u.dp(14), ty+off+u.dp(11), u.dp(15), p.tileFg)
				u.Para(u.F(4, 12.5), notifyText2, tx+u.dp(38), ty+off+u.dp(11), tw-u.dp(50), p.body, 1.4)
			}
			return h
		}
		if cw >= u.dp(820) {
			colW := cw*0.58 - u.dp(14)
			rx := x + colW + u.dp(28)
			rw := cw - colW - u.dp(28)
			y0 := y
			var leftH float32
			addRaw(0, func(y float32) float32 {
				leftH = cardRow(x, colW, y, cards, 1, true)
				return leftH
			})
			// the sample and the tip at the right
			ry := y0 + piece(1.4)
			lf := u.F(5, 12.5)
			u.Text(lf, "What it looks like", rx, ry+lf.Ascent, p.mute)
			ry += lf.Ascent + lf.Descent + vg(12)
			ry += a.toastSample(p, rx, ry, rw) + vg(14)
			cf := u.F(4, 12.5)
			ry += u.Para(cf, notifyText1, rx, ry, rw, p.mute, 1.4) + vg(14)
			ry += drawTip(rx, ry, rw, y0+leftH-ry)
			if ry-y0 > leftH {
				y = y0 + (ry - y0)
			}
			y += vg(22)
		} else {
			addRaw(vg(16), func(y float32) float32 { return cardRow(x, cw, y, cards, 1, true) })
			add(2.6, vg(14), func(y float32) float32 { return a.toastSample(p, mid-minf(cw, u.dp(380))/2, y, minf(cw, u.dp(380))) })
			add(3, vg(22), func(y float32) float32 {
				tw := minf(cw, u.dp(520))
				return drawTip(mid-tw/2, y, tw, 0)
			})
		}
		add(3.6, vg(8), func(y float32) float32 {
			hit, hx, hy := buttons(y, []btnSpec{back, {"s-test", "Send a test notification", IconBell, false, 260}, {"s-done", "Continue", nil, true, navBtnW}})
			_, _ = hx, hy
			goBack(hit)
			if hit == 1 {
				a.Host.Notify("Forge", "Notifications are working. Export notifications look like this.", "")
				w.testSent = true
			}
			if hit == 2 {
				a.goStage(4, now)
			}
			return bh
		})
		if w.testSent {
			add(3.8, vg(8), func(y float32) float32 {
				return centered(u.F(4, 13), "Test sent. Look for it in the corner of your screen.", y, p.mute)
			})
		}
		dots(4)

	case 4:
		badge := u.dp(84) * (0.72 + 0.28*g)
		add(0, vg(26), func(y float32) float32 {
			a.setupDoneBadge(base, mid, y+badge/2, badge, el-lead, entering || ex == 0 && el < 3*time.Second)
			if ex > 0 && !c.Skip { // the badge goes with the rest of the page
				c.FillCircle(mid, y+badge/2, badge*0.62, base.bgTop.WithAlpha(uint8(255*ex)))
			}
			return badge
		})
		add(1, vg(22), func(y float32) float32 {
			y0 := y
			y += eyebrow("Step "+itoa(setupSteps)+" of "+itoa(setupSteps), y, false, 0) + vg(8)
			y += centered(u.F(7, 32*tfs), "Setup complete", y, p.text) + vg(4)
			y += centered(u.F(4, 15), "Home is ready. Start with a new model or bring one in.", y, p.mute)
			return y - y0
		})
		cw2 := minf(cw, u.dp(700))
		addRaw(vg(16), func(y float32) float32 {
			return cardRow(mid-cw2/2, cw2, y, []cardItem{
				{"d-new", IconAdd, "New Model", "Begin with an empty mesh and add vertices and faces.", 0, "new"},
				{"d-import", IconFolder, "Import Model", "Open a model or .forge file from your computer.", 0, "import"},
			}, 2, false)
		})
		add(3.6, vg(8), func(y float32) float32 {
			hit, hx, hy := buttons(y, []btnSpec{back, {"s-home", "Go to Home", IconCheck, true, 300}})
			goBack(hit)
			if hit == 1 {
				a.beginFinish("", hx, hy)
			}
			return bh
		})
		dots(4)
	}

	// the rail, drawn last so that the page's own layout decided where everything sits
	if showRail && !a.measuring {
		rp := base
		rp.fade = 0
		ry := (H - railH) * 0.36 // a little above the middle: the page itself is centered below the title bar
		if min := u.dp(topBarH) + u.dp(12); ry < min {
			ry = min
		}
		if st := a.setupRail(rp, u.dp(40), ry, railW, g, w.stage); st >= 0 && !w.going {
			a.goStage(st, now)
		}
	}
	return y - top
}

// beginFinish ends the setup from the last page: Home takes over (the button position is kept for the press ripple).
func (a *App) beginFinish(act string, fx, fy float32) {
	w := &a.welcome
	if w.going || !w.finish.IsZero() {
		return
	}
	w.finish, w.after, w.fx, w.fy = a.UI.In.Now, act, fx, fy
}
