package app

import (
	"image"
	"time"

	"forge/gfx"
)

// SetScale sets the device pixels per dp (1.0 at 96 dpi).
func (a *App) SetScale(s float32) {
	if s < 0.75 {
		s = 0.75
	}
	a.Scale = s
}

func (a *App) theme() *Theme {
	return a.themed(a.baseTheme())
}

// baseTheme is the dark or the light theme, as the settings and Windows say.
func (a *App) baseTheme() *Theme {
	switch a.S.Theme {
	case "dark":
		return a.darkTh
	case "light":
		return a.lightTh
	}
	if time.Since(a.darkCheck) > time.Second {
		a.dark = a.Host.SystemDark()
		a.darkCheck = time.Now()
	}
	if a.dark {
		return a.darkTh
	}
	return a.lightTh
}

// DismissMenus closes an open menu (the window host calls it when the title bar is pressed, since the press does not
// reach the app as a click).
func (a *App) DismissMenus() { a.menuOpen = false }

// TitleDrag says whether a press at (mx, my) in window pixels grabs the window by its title bar.
func (a *App) TitleDrag(mx, my float32) bool { return a.UI.TitleDrag(mx, my) }

// Chrome returns the title-bar colors: the app's own accent instead of the system's.
func (a *App) Chrome() Chrome { return chromeOf(a.theme()) }

// Frame processes one input event and, when draw is set, paints the window.
func (a *App) Frame(c *gfx.Canvas, in *Input, draw bool) (time.Duration, Cursor) {
	u := a.UI
	c.Skip = !draw
	a.now = in.Now
	u.Th = a.theme()
	a.look.still = a.S.NoAnim
	a.psum, a.ptog = nil, nil // set again by the editors each frame (propskit.go)
	a.propsRailOn = false     // set again by the editor that shows a Properties panel (propswidth.go)
	u.Sc = a.Scale
	a.drain()
	a.syncStarted()
	orig := in // the real input: the intro hides it from the app, but the window buttons keep working
	phase := a.splashStep(in)
	if phase == splashFading && !a.launchDone {
		// the splash is about to hand over to the start screen: it does so through a loading screen, which is already
		// there under the fading picture
		a.launchDone = true
		// with a model already open (Forge was closed with work in it) the same loading screen hands over to Home, unless
		// a file was passed to Forge, which has its own loading screen
		if a.S.Accepted && a.scr == ScrHome && (!a.S.Started || len(a.splash.files) == 0) {
			a.beginLoad(loadLaunch, "")
		}
	}
	if phase != splashOff {
		// while the intro plays the app gets no input (a click skips the intro instead)
		in = &Input{MX: -1, MY: -1, Now: in.Now}
	} else if files := a.splash.files; len(files) > 0 {
		in.Files, a.splash.files = append(files, in.Files...), nil // files passed at launch are opened once the intro is over
	}
	if a.toast != nil && in.Now.After(a.toast.Until.Add(toastOut)) {
		a.toast = nil
		a.toastBox = [4]float32{}
	}
	if phase == splashOnly {
		u.beginFrame(c, in, true)
		a.warmUnderApp(c, in.Now)
		a.drawSplash(float32(c.Width()), float32(c.Height()), in.Now)
		a.drawSplashBar(float32(c.Width()), orig)
		u.realIn = orig
		u.endFrame()
		return u.wake, CursorArrow
	}
	modal := a.dlg != nil || a.busy != "" || a.menuOpen || a.wmOpen || a.hpop != "" || a.hlOpen || a.palOpen || a.ksOpen || a.start.loading || a.expChoose || a.tt.open || a.tt.rec || !a.crash.fire.IsZero()
	if modal && !a.wasModal {
		a.toast = nil // a message from before must not sit over the buttons of the window that just opened
	}
	a.wasModal = modal
	// the message is drawn after everything else, so what lies under it would take a click meant for its button
	// first; with the pointer on the message the rest of the window is blocked, as under a window
	under := a.toast != nil && a.toastBox[2] > 0 && in.MX >= a.toastBox[0] && in.MX < a.toastBox[0]+a.toastBox[2] &&
		in.MY >= a.toastBox[1] && in.MY < a.toastBox[1]+a.toastBox[3]
	u.beginFrame(c, in, modal || under)
	if a.scr != ScrWelcome && !a.isInfo() && !modal && u.focus == "" {
		a.historyKeys(in)
	}
	a.paletteKeys(in, modal)
	if a.fx.pending {
		a.fxCapture(c, in.Now)
	}
	c.Clear(u.Th.Bg)
	W, H := float32(c.Width()), float32(c.Height())
	for _, cv := range []*canvasView{a.nodes.canvasView, a.tris.canvasView} {
		cv.symOn, cv.symAxis, cv.symAt = a.sym.On, a.sym.Axis, a.sym.About
		cv.ghost, cv.ghostName = a.snap.ghost, a.snap.cmpName
	}

	// A file handed to Forge (dropped, opened from Explorer, or passed to a window that was already open) waits here until
	// Forge can take it: after the Welcome steps and while no loading screen or window is up. Opening it at once would
	// lose it behind the launch loading screen, and the app would open with nothing imported.
	if len(in.Files) > 0 {
		a.pendingFiles = append(a.pendingFiles, in.Files...)
		in.Files = nil
	}
	if len(a.pendingFiles) > 0 {
		if a.S.Accepted && !modal {
			files := a.pendingFiles
			a.pendingFiles = nil
			a.handleDrop(files)
		} else {
			u.Wake(100 * time.Millisecond)
		}
	}

	a.ttBefore(in)
	if a.scr == ScrWelcome {
		a.drawWelcome(W, H)
		if a.scr == ScrWelcome { // (when the steps just finished, the shell has drawn its own bar)
			a.drawBareBar(W)
		}
	} else {
		a.drawShell(W, H)
		a.drawDecoExit(W, H)
	}
	a.drawReveal() // an unfinished circle (theme, accent, the hand-over to Home) paints the old look outside itself
	a.revCapture() // the picture the next change of theme or accent starts from
	a.afterSetupTick()
	a.drawOverlays(W, H)
	a.noteScreen()
	a.tipNote()
	a.crashTick(in.Now)
	if a.mb != nil && a.scr != ScrManual {
		a.mb.release() // the screenshots are decoded only while the book is open
	}
	if phase == splashFading {
		a.drawSplash(W, H, in.Now)
		a.drawSplashBar(W, orig)
	}
	u.realIn = orig
	u.endFrame()
	if a.sym.On {
		a.M.SymSync(&a.sym)
	}
	a.snapAuto(in.Now)
	a.autosave(in.Now)
	if a.toast != nil {
		u.Wake(time.Until(a.toast.Until) + 20*time.Millisecond)
	}
	return u.wake, u.Cursor
}

// ---------------------------------------------------------------- shell

func (a *App) go_(s Screen) {
	a.syncStarted()
	if s == a.scr {
		return
	}
	if !a.S.Started && a.S.Accepted && s != ScrHome { // the editors open once there is a model to work on
		return
	}
	a.UI.focus = ""
	a.back = a.back[:0] // choosing a screen from the tabs starts over: Go back no longer leads to where Help was opened
	a.fxRequest(a.scr, s)
	if s == ScrExport {
		a.exp.refreshOffsets(a.M)
		a.exp.fitOnOpen = true
	}
	if s == ScrNodes {
		a.nodes.fit = true
	}
	if s == ScrTris {
		a.tris.fit = true
	}
	if s == ScrUV {
		a.uv.fit = true
	}
	if s == ScrPaint {
		a.p3.fit = true
	}
	a.scr = s
}

// openInfo opens a Help page. Go back from any Help page returns to where the user was before the first one: moving
// from one Help page to another does not add a step, so the way back never passes through the pages in between.
func (a *App) openInfo(s Screen) {
	if a.scr != s && !isInfoScreen(a.scr) {
		a.back = append(a.back, a.scr)
	}
	a.UI.ScrollTo("info", 0)
	a.fxRequest(a.scr, s)
	a.scr = s
	a.startInfoLoading(s)
}

// startInfoLoading shows a short loading animation (under two seconds) while a page "opens".
func (a *App) startInfoLoading(s Screen) {
	d := 850 * time.Millisecond
	switch s {
	case ScrPrivacy, ScrTerms, ScrNotices:
		d = 1100 * time.Millisecond // the long documents
	}
	a.infoLabel = map[Screen]string{ScrManual: "Manual Book", ScrChanges: "Change Logs", ScrAbout: "About Us", ScrPrivacy: "Privacy Policy", ScrTerms: "Terms of Use", ScrNotices: "Open-Source Notices", ScrCrash: "Crash Reports", ScrFormats: "File Formats", ScrLicense: "License & Branding"}[s]
	a.infoUntil = a.UI.In.Now.Add(d)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		p--
		b[p] = '-'
	}
	return string(b[p:])
}

// ---------------------------------------------------------------- overlays

func (a *App) drawOverlays(W, H float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	in := u.In
	a.popTick("menu", a.menuOpen)
	a.drawMenuDropdown(W, H)

	// toast
	if a.toast != nil {
		t := a.toast
		f := u.F(5, 14)
		tw := f.Width(t.Text)
		bw := float32(0)
		bf := u.F(6, 14)
		if t.Action != "" {
			bw = bf.Width(t.Action) + u.dp(28)
		}
		w := tw + u.dp(40) + bw
		if w > W-u.dp(32) {
			w = W - u.dp(32)
		}
		h := u.dp(40)
		x, y := (W-w)/2, H-h-u.dp(statusBar)-u.dp(14)
		// the motion: up from under the status bar, and back down at the end
		if t.first.IsZero() {
			t.first = in.Now
		}
		k := float32(1)
		if a.animOn() {
			if d := in.Now.Sub(t.first); d < toastIn {
				k = easeOutCubic(float32(d) / float32(toastIn))
			}
			if d := in.Now.Sub(t.Until); d > 0 {
				k = minf(k, 1-easeOutCubic(minf(1, float32(d)/float32(toastOut))))
			}
			if k < 1 {
				u.Wake(16 * time.Millisecond)
			}
		} else if in.Now.After(t.Until) {
			k = 0
		}
		y += (1 - k) * (h + u.dp(24))
		c.PushClip(imageRect(0, 0, W, H-u.dp(statusBar)))
		bg, fg := th.Dialog, th.Text
		a.toastBox = [4]float32{x, y, w, h}
		c.FillRoundRect(x-1, y+u.dp(2), w+2, h+2, u.dp(7), th.Shadow)
		c.FillRoundRect(x-1, y-1, w+2, h+2, u.dp(5), th.Seam)
		c.FillRoundRect(x, y, w, h, u.dp(4), bg)
		c.Text(f, f.Fit(t.Text, w-bw-u.dp(36)), x+u.dp(18), y+h/2+(f.Ascent-f.Descent)/2, fg)
		if t.Action != "" {
			bx := x + w - bw - u.dp(8)
			prev := u.inModal
			u.inModal = true
			hover, _, clicked := u.behave("toastact", bx, y+u.dp(6), bw, h-u.dp(12), true)
			u.inModal = prev
			if hover {
				c.FillRoundRect(bx, y+u.dp(5), bw, h-u.dp(10), u.dp(3), th.Accent.WithAlpha(0x60))
			}
			ac := th.PillText
			c.Text(bf, t.Action, bx+u.dp(14), y+h/2+(bf.Ascent-bf.Descent)/2, ac)
			if clicked {
				a.toast = nil
				if t.OnAct != nil {
					t.OnAct()
				}
			}
		}
		c.PopClip()
	}

	a.popTick("wm", a.wmOpen)
	a.popTick("hpop", a.hpop != "")
	a.popTick("health", a.hlOpen)
	a.popTick("pal", a.palOpen)
	a.popTick("shortcuts", a.ksOpen)
	a.popTick("choose", a.expChoose)
	a.popTick("tt", a.tt.open)
	dlgOpen := a.dlg != nil || a.busy != ""
	a.popTick("dlg", dlgOpen)
	a.drawWatermark(W, H)
	a.drawHomePop(W, H)
	a.drawHealth(W, H)
	a.drawPalette(W, H)
	a.drawShortcuts(W, H)
	a.drawExportChooser(W, H)
	a.drawTurntable(W, H)
	a.drawCrashFire(W, H)

	// dialog / busy
	if dlgOpen {
		u.inModal = true
		a.popScrim(W, H, a.popK("dlg"))
		dw := u.dp(420)
		if dw > W-u.dp(32) {
			dw = W - u.dp(32)
		}
		pad := u.dp(24)
		tf, mf := u.F(6, 17), u.F(4, 13.5)
		var title, msg string
		var ic *gfx.Icon
		var dimg *image.RGBA
		danger := false
		if a.dlg != nil {
			title, msg, ic, danger = a.dlg.Title, a.dlg.Message, a.dlg.Icon, a.dlg.Danger
			dimg = a.dlg.Image
		} else {
			title, msg, ic = "Working on it", a.busy, IconFolder
		}
		mh := u.ParaHeight(mf, msg, dw-2*pad, 1.35)
		dh := pad + u.dp(44) + u.dp(16) + (tf.Ascent + tf.Descent) + u.dp(10) + mh + u.dp(22)
		if a.dlg != nil {
			dh += u.dp(32) + pad - u.dp(4)
		} else {
			dh += u.dp(6) + pad
		}
		dx, dy := (W-dw)/2, (H-dh)/2
		fx := a.popBegin("dlg", dx, dy, dw, dh)
		c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
		c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
		c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
		y := dy + pad
		if dimg != nil {
			// the site the link goes to, by its own icon
			is := u.dp(44)
			c.DrawImage(dimg, image.Rect(round(dx+pad), round(y), round(dx+pad+is), round(y+is)))
		} else {
			u.Tile(dx+pad, y, u.dp(44), ic, danger)
		}
		y += u.dp(44) + u.dp(16)
		c.Text(tf, title, dx+pad, y+tf.Ascent, th.Text)
		y += tf.Ascent + tf.Descent + u.dp(10)
		u.Para(mf, msg, dx+pad, y, dw-2*pad, th.Body, 1.35)
		y += mh + u.dp(22)
		if a.dlg != nil {
			d := a.dlg
			bh := u.dp(32)
			pf := u.F(5, 13.5)
			pw := pf.Width(d.Primary) + u.dp(32)
			px := dx + dw - pad - pw
			kind := BtnFilled
			if d.Danger {
				kind = BtnDanger
			}
			doPrimary := u.Button("dlg-ok", px, y, pw, bh, d.Primary, kind, nil, true)
			doCancel := false
			if d.Secondary != "" {
				sw := pf.Width(d.Secondary) + u.dp(32)
				doCancel = u.Button("dlg-cancel", px-u.dp(8)-sw, y, sw, bh, d.Secondary, BtnText, nil, true)
			}
			for _, k := range in.Keys {
				if k.Key == KeyEnter {
					doPrimary = true
				}
				if k.Key == KeyEscape {
					doCancel = true
				}
			}
			if doPrimary {
				a.dlg = nil
				if d.OnPrimary != nil {
					d.OnPrimary()
				}
			} else if doCancel {
				a.dlg = nil
				if d.OnSecondary != nil {
					d.OnSecondary()
				}
			}
		} else {
			// indeterminate progress bar
			bw := dw - 2*pad
			c.FillRoundRect(dx+pad, y, bw, u.dp(6), u.dp(3), th.Row)
			ph := float32(in.Now.UnixMilli()%1400) / 1400
			seg := bw * 0.35
			sx := dx + pad + (bw+seg)*ph - seg
			c.PushClip(image.Rect(round(dx+pad), round(y), round(dx+pad+bw), round(y+u.dp(6))))
			c.FillRoundRect(sx, y, seg, u.dp(6), u.dp(3), th.Accent)
			c.PopClip()
			u.Wake(16 * time.Millisecond)
		}
		a.popEnd(fx)
		u.inModal = false
	}
	a.drawPopClosing("wm", W, H)
	a.drawPopClosing("hpop", W, H)
	a.drawPopClosing("choose", W, H)
	a.drawPopClosing("dlg", W, H)
	a.drawPopClosing("health", W, H)
	a.drawPopClosing("pal", W, H)
	a.drawPopClosing("shortcuts", W, H)
	a.drawPopClosing("tt", W, H)
	a.drawPopClosing("cfire", W, H)
	a.drawPopClosingDim("menu", W, H, false)
	u.drawTooltip() // last, so a label is never hidden behind a window, a menu or a message
}

// ---------------------------------------------------------------- file drop

func (a *App) handleDrop(files []string) {
	for _, f := range files {
		a.importFile(f)
	}
}
