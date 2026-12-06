package app

import (
	"fmt"
	"image"
	"strings"
	"sync"
	"time"

	"forge/gfx"
)

// The installer wizard. It uses the same toolkit and look as the app; the
// window host (cmd/setup) does the real work through SetupHost.

type SetupMode int

const (
	SetupInstall SetupMode = iota
	SetupUninstall
)

// SetupOptions are the choices made on the first page.
type SetupOptions struct {
	Dir        string
	Desktop    bool
	StartMenu  bool
	RemoveData bool // uninstall only: also delete the saved project folder
}

// SetupHost is what the installer needs from the operating system.
type SetupHost interface {
	Host
	DefaultDir() string
	// Existing reports an earlier installation.
	Existing() (dir, version string, ok bool)
	BrowseFolder(start string) (string, bool)
	DiskNeedMB() int
	// Install and Uninstall run on a background goroutine and report progress (0..1).
	Install(o SetupOptions, progress func(frac float32, msg string)) error
	Uninstall(o SetupOptions, progress func(frac float32, msg string)) error
	Launch(dir string)
}

type setupStage int

const (
	stAgree setupStage = iota
	stOptions
	stWorking
	stDone
	stFailed
)

// minWork keeps the progress screen up long enough to read, even though the
// copy itself takes a fraction of a second.
const minWork = 2400 * time.Millisecond

type Setup struct {
	UI      *UI
	Host    SetupHost
	Mode    SetupMode
	Version string
	Scale   float32

	darkTh, lightTh *Theme
	dark            bool
	darkCheck       time.Time
	ForceTheme      string // "dark" / "light" (tests); empty follows Windows

	now        time.Time // time of the current frame
	stage      setupStage
	tab        int  // agreement page: 0 terms, 1 privacy, 2 open-source notices
	agreed     bool // the agreement box is ticked
	opts       SetupOptions
	launch     bool
	inited     bool
	existing   bool
	exDir      string
	exVer      string
	startedAt  time.Time
	mu         sync.Mutex
	real       float32
	label      string
	err        error
	finished   bool
	resultDir  string
	removeData bool
}

func NewSetup(h SetupHost, assets *Assets, mode SetupMode, version string) *Setup {
	s := &Setup{Host: h, Mode: mode, Version: version, Scale: 1, darkTh: DarkTheme(), lightTh: LightTheme(), launch: true}
	s.UI = NewUI(assets, s.darkTh)
	s.UI.Host = h
	return s
}

func (s *Setup) SetScale(sc float32) {
	if sc < 0.75 {
		sc = 0.75
	}
	s.Scale = sc
}

func (s *Setup) theme() *Theme {
	switch s.ForceTheme {
	case "dark":
		return s.darkTh
	case "light":
		return s.lightTh
	}
	if time.Since(s.darkCheck) > time.Second {
		s.dark = s.Host.SystemDark()
		s.darkCheck = time.Now()
	}
	if s.dark {
		return s.darkTh
	}
	return s.lightTh
}

// TitleDrag says whether a press at (mx, my) in window pixels grabs the window by its title bar.
func (s *Setup) TitleDrag(mx, my float32) bool { return s.UI.TitleDrag(mx, my) }

// Chrome returns the title-bar colors (the app panel color).
func (s *Setup) Chrome() Chrome { return chromeOf(s.theme()) }

// Busy is true while files are being copied or removed; the host then ignores close requests.
func (s *Setup) Busy() bool { return s.stage == stWorking }

func (s *Setup) init() {
	s.inited = true
	s.opts = SetupOptions{Dir: s.Host.DefaultDir(), Desktop: true, StartMenu: true}
	if d, v, ok := s.Host.Existing(); ok {
		s.existing, s.exDir, s.exVer = true, d, v
		if s.Mode == SetupInstall {
			s.opts.Dir = d
		}
	}
	s.stage = stOptions
	if s.Mode == SetupInstall {
		s.stage = stAgree
	}
	if s.Mode == SetupUninstall {
		s.opts.Dir = s.exDir
		if s.opts.Dir == "" {
			s.opts.Dir = s.Host.DefaultDir()
		}
	}
}

// ValidSetupDir checks a Windows folder path typed by the user.
func ValidSetupDir(d string) bool {
	d = strings.TrimSpace(d)
	if len(d) < 4 || len(d) > 220 || strings.ContainsAny(d, "<>\"|?*") {
		return false
	}
	drive := ((d[0] >= 'A' && d[0] <= 'Z') || (d[0] >= 'a' && d[0] <= 'z')) && d[1] == ':' && (d[2] == '\\' || d[2] == '/')
	unc := strings.HasPrefix(d, `\\`) && len(d) > 4
	if !drive && !unc {
		return false
	}
	return !strings.Contains(d[2:], ":")
}

// Frame processes one input event and, when draw is set, paints the window.
func (s *Setup) Frame(c *gfx.Canvas, in *Input, draw bool) (time.Duration, Cursor) {
	u := s.UI
	if !s.inited {
		s.init()
	}
	s.now = in.Now
	c.Skip = !draw
	u.Th = s.theme()
	u.Sc = s.Scale
	u.beginFrame(c, in, false)
	c.Clear(u.Th.Bg)
	s.tick(in.Now)
	s.draw(float32(c.Width()), float32(c.Height()))
	u.endFrame()
	return u.wake, u.Cursor
}

// tick moves from the progress page to the result once the work is done.
func (s *Setup) tick(now time.Time) {
	if s.stage != stWorking {
		return
	}
	s.mu.Lock()
	fin, err := s.finished, s.err
	s.mu.Unlock()
	if !fin {
		return
	}
	if err != nil {
		s.stage = stFailed
		return
	}
	if now.Sub(s.startedAt) >= minWork {
		s.stage = stDone
	}
}

func (s *Setup) start() {
	s.stage = stWorking
	s.startedAt = s.now
	s.mu.Lock()
	s.real, s.label, s.err, s.finished = 0, "Getting ready...", nil, false
	s.mu.Unlock()
	o := s.opts
	o.Dir = strings.TrimSpace(o.Dir)
	s.resultDir = o.Dir
	s.removeData = o.RemoveData
	mode := s.Mode
	go func() {
		defer func() {
			if r := recover(); r != nil {
				s.mu.Lock()
				s.err, s.finished = fmt.Errorf("unexpected error: %v", r), true
				s.mu.Unlock()
				s.Host.Wake()
			}
		}()
		prog := func(f float32, m string) {
			s.mu.Lock()
			if f > s.real {
				s.real = f
			}
			if m != "" {
				s.label = m
			}
			s.mu.Unlock()
			s.Host.Wake()
		}
		var err error
		if mode == SetupUninstall {
			err = s.Host.Uninstall(o, prog)
		} else {
			err = s.Host.Install(o, prog)
		}
		s.mu.Lock()
		s.err, s.finished = err, true
		if err == nil {
			s.real = 1
		}
		s.mu.Unlock()
		s.Host.Wake()
	}()
}

// ---------------------------------------------------------------- drawing

// step returns the index of the current page in the step tabs and the tab names.
func (s *Setup) steps() (int, []string) {
	if s.Mode == SetupUninstall {
		i := 0
		switch s.stage {
		case stWorking:
			i = 1
		case stDone, stFailed:
			i = 2
		}
		return i, []string{"Options", "Uninstall", "Finish"}
	}
	i := 0
	switch s.stage {
	case stOptions:
		i = 1
	case stWorking:
		i = 2
	case stDone, stFailed:
		i = 3
	}
	return i, []string{"License", "Options", "Install", "Finish"}
}

// panel draws a panel (header bar plus body box) and returns the y below it.
func (s *Setup) panel(title string, x, y, w, bodyH float32, build func(bx, by, bw float32)) float32 {
	u := s.UI
	hh := u.PanelTitle(x, y, w, title)
	y += hh
	pad := u.dp(panelPad)
	h := bodyH + 2*pad
	u.PanelBody(x, y, w, h)
	u.C.PushClip(roundRectOf(x+1, y, w-2, h-1))
	build(x+pad, y+pad, w-2*pad)
	u.C.PopClip()
	return y + h + u.dp(8)
}

func (s *Setup) draw(W, H float32) {
	u, c, th := s.UI, s.UI.C, s.UI.Th
	top := u.dp(topBarH)
	gap := u.dp(seamGap)
	footH := u.dp(46)
	footY := H - footH

	// ---- title bar: the mark and name, the step tabs and the window's own buttons (caption.go)
	c.FillRectF(0, 0, W, top, th.Header) // no line under it: the bar flows into the page, as in the app itself
	title := "Install Forge"
	name := "Install"
	if s.Mode == SetupUninstall {
		title, name = "Uninstall Forge", "Uninstall"
	} else if s.existing {
		title, name = "Update Forge", "Update"
	}
	btnL := u.drawCaptionButtons(W, top, captionOpts{maxBtn: false, ink: th.Text})
	nameX := u.drawBrand(0, top, "Forge Setup", th.Text)
	cur, labels := s.steps()
	sf := u.F(5, 13)
	tabs := make([]float32, len(labels))
	total := float32(0)
	for i, l := range labels {
		tabs[i] = sf.Width(l) + u.dp(40)
		total += tabs[i] + u.dp(2)
	}
	tx := (W - total) / 2
	if lim := btnL - u.dp(12) - total; tx > lim {
		tx = lim
	}
	if min := nameX + u.dp(12); tx < min {
		tx = min
	}
	th2 := top - u.dp(5)
	for i, l := range labels {
		if i == cur {
			c.FillRoundRect(tx, top-th2, tabs[i], th2+u.dp(6), u.dp(5), th.TabActive)
		}
		col := th.Muted
		if i == cur {
			col = th.Text
		}
		n := itoa(i + 1)
		nf := u.F(6, 11)
		c.FillCircle(tx+u.dp(14), top-th2+th2/2-u.dp(1), u.dp(8), col.WithAlpha(0x30))
		c.Text(nf, n, tx+u.dp(14)-nf.Width(n)/2, top-th2+th2/2-u.dp(1)+(nf.Ascent-nf.Descent)/2, col)
		c.Text(sf, l, tx+u.dp(28), top-th2+th2/2-u.dp(1)+(sf.Ascent-sf.Descent)/2, col)
		tx += tabs[i] + u.dp(2)
	}

	// ---- editor region on the seam color, with its header strip
	c.FillRectF(0, top, W, footY-top, th.Header)
	rx, ry, rw, rh := gap, top+gap, W-2*gap, footY-top-2*gap
	c.FillRectF(rx, ry, rw, rh, th.Bg)

	hdrIcon, hdrTitle := IconDoc, "License Agreement"
	switch s.stage {
	case stOptions:
		hdrIcon, hdrTitle = IconFolder, "Options"
	case stWorking:
		hdrIcon, hdrTitle = IconSliders, "Working"
	case stDone:
		hdrIcon, hdrTitle = IconCheck, "Finished"
	case stFailed:
		hdrIcon, hdrTitle = IconInfo, "Problem"
	}
	hb := u.beginHeader(rx, ry, rw)
	hb.heading(hdrIcon, hdrTitle)
	by := ry + u.dp(headerH)
	bh := rh - u.dp(headerH)

	cw := rw - 2*u.dp(24)
	if cw > u.dp(640) {
		cw = u.dp(640)
	}
	x0 := (W - cw) / 2
	centered := func(f *gfx.Face, str string, y float32, col gfx.Color) float32 {
		u.Text(f, str, (W-f.Width(str))/2, y+f.Ascent, col)
		return f.Ascent + f.Descent
	}

	// ---- bottom bar with the version on the left and the buttons on the right
	btnH := u.dp(30)
	btnY := footY + (footH-btnH)/2
	btnR := W - u.dp(12)
	bw := u.dp(120)
	// The agreement page shows the version and, when it fits between that and the buttons, the studio line. Every
	// page after it, and every page of the uninstaller, carries the studio line alone. nb is how many buttons the
	// page has.
	footer := func(nb int) {
		c.FillRectF(0, footY, W, footH, th.Header)
		c.FillRectF(0, footY, W, 1, th.Seam)
		tile := u.dp(18)
		dx := u.dp(12)
		if s.stage == stAgree {
			f := u.F(4, 12)
			vt := "Forge  \u00b7  Version " + s.Version
			u.Text(f, vt, dx, footY+footH/2+(f.Ascent-f.Descent)/2, th.Muted)
			dx += f.Width(vt) + u.dp(22)
			limit := btnR - float32(nb)*bw - float32(nb-1)*u.dp(8) - u.dp(16)
			if dx+u.devByWidth(tile, true) > limit {
				return
			}
		}
		u.DrawDevBy(dx, footY+footH/2, tile, true, 255)
	}

	switch s.stage {
	case stAgree:
		y := by + u.dp(12)
		tabX := x0
		for i, nm := range []string{"Terms of Use", "Privacy Policy", "License & Branding", "Open-Source Notices"} {
			w := u.F(5, 13.5).Width(nm) + u.dp(34)
			kind := BtnTonal
			if i == s.tab {
				kind = BtnFilled
			}
			if u.Button(fmt.Sprintf("tab%d", i), tabX, y, w, btnH, nm, kind, nil, true) {
				s.tab = i
			}
			tabX += w + u.dp(3)
		}
		y += btnH + u.dp(12)
		cardH := by + bh - u.dp(52) - y
		u.Card(x0, y, cw, cardH)
		s.drawAgreement(x0, y, cw, cardH)
		u.Checkbox("agree", x0, by+bh-u.dp(40), cw, "I have read and agree to the Terms of Use and the Privacy Policy", &s.agreed)
		footer(2)
		if u.Button("next", btnR-bw, btnY, bw, btnH, "Next", BtnFilled, nil, s.agreed) {
			s.stage = stOptions
		}
		if u.Button("cancel", btnR-2*bw-u.dp(8), btnY, bw, btnH, "Cancel", BtnTonal, nil, true) {
			s.Host.Quit()
		}

	case stOptions:
		sub := "A lightweight 3D model editor, 64-bit Windows 10 / 11"
		if s.Mode == SetupUninstall {
			sub = "This removes Forge from your computer."
		}
		y := by + u.dp(12)
		// intro banner
		bnH := u.dp(64)
		u.Card(x0, y, cw, bnH)
		lg := u.dp(40)
		u.DrawLogo(x0+u.dp(12), y+(bnH-lg)/2, lg, 255)
		hf, bf := u.F(7, 18), u.F(4, 12.5)
		ty := y + (bnH-(hf.Ascent+hf.Descent+u.dp(2)+bf.Ascent+bf.Descent))/2
		u.Text(hf, title, x0+u.dp(64), ty+hf.Ascent, th.Text)
		u.Text(u.F(5, 12), "Version "+s.Version, x0+u.dp(64)+hf.Width(title)+u.dp(10), ty+hf.Ascent, th.Muted)
		subW := cw - u.dp(76)
		u.Text(bf, bf.Fit(sub, subW), x0+u.dp(64), ty+hf.Ascent+hf.Descent+u.dp(2)+bf.Ascent, th.Muted)
		y += bnH + u.dp(10)
		if s.Mode == SetupUninstall {
			s.drawUninstallOptions(x0, y, cw)
		} else {
			s.drawInstallOptions(x0, y, cw)
		}

		footer(2)
		if s.Mode == SetupInstall && u.Button("back", btnR-3*bw-2*u.dp(8), btnY, bw, btnH, "Back", BtnTonal, nil, true) {
			s.stage = stAgree
		}
		valid := s.Mode == SetupUninstall || ValidSetupDir(s.opts.Dir)
		kind := BtnFilled
		if s.Mode == SetupUninstall {
			kind = BtnDanger
		}
		if u.Button("go", btnR-bw, btnY, bw, btnH, name, kind, nil, valid) {
			s.start()
		}
		if u.Button("cancel", btnR-2*bw-u.dp(8), btnY, bw, btnH, "Cancel", BtnTonal, nil, true) {
			s.Host.Quit()
		}

	case stWorking:
		s.mu.Lock()
		real, label := s.real, s.label
		s.mu.Unlock()
		el := float32(u.In.Now.Sub(s.startedAt)) / float32(minWork)
		frac := real
		if el < frac {
			frac = el
		}
		if frac > 1 {
			frac = 1
		}
		cy := by + bh*0.36
		r := u.dp(28)
		u.Spinner(W/2, cy, r, u.dp(4.5))
		y := cy + r + u.dp(28)
		verb := "Installing Forge"
		if s.Mode == SetupUninstall {
			verb = "Removing Forge"
		} else if s.existing {
			verb = "Updating Forge"
		}
		y += centered(u.F(7, 20), verb, y, th.Text) + u.dp(6)
		y += centered(u.F(4, 13), label, y, th.Muted) + u.dp(22)
		pw := u.dp(420)
		if pw > cw {
			pw = cw
		}
		px := (W - pw) / 2
		ph := u.dp(18)
		c.FillRoundRect(px, y, pw, ph, u.dp(4), th.Stroke)
		c.FillRoundRect(px+1, y+1, pw-2, ph-2, u.dp(3), th.Field)
		if fw := (pw - 2) * frac; fw > u.dp(4) {
			c.FillRoundRect(px+1, y+1, fw, ph-2, u.dp(3), th.Accent)
		}
		pf := u.F(6, 11.5)
		pt := fmt.Sprintf("%d%%", int(frac*100+0.5))
		c.Text(pf, pt, px+pw/2-pf.Width(pt)/2, y+ph/2+(pf.Ascent-pf.Descent)/2, th.Text)
		footer(0)
		u.Wake(16 * time.Millisecond)

	case stDone, stFailed:
		ok := s.stage == stDone
		cy := by + bh*0.27
		r := u.dp(32)
		bg, fg := th.Accent, th.OnAccent
		ic := IconCheck
		if !ok {
			bg, fg, ic = th.Danger, gfx.RGB(0xffffff), IconClose
		}
		c.FillCircle(W/2, cy, r, bg)
		c.DrawIcon(ic, W/2-r*0.55, cy-r*0.55, r*1.1, fg)
		y := cy + r*1.7 + u.dp(20)
		head := "Forge is installed"
		sub := "Forge " + s.Version + " is ready to use."
		switch {
		case !ok:
			head = "Setup could not finish"
		case s.Mode == SetupUninstall:
			head, sub = "Forge has been removed", "Thanks for using Forge."
			if !s.removeData {
				sub += " Your saved projects were kept."
			}
		case s.existing:
			head = "Forge is up to date"
		}
		y += centered(u.F(7, 24), head, y, th.Text) + u.dp(8)
		if ok {
			y += centered(u.F(4, 14), sub, y, th.Muted) + u.dp(6)
			if s.Mode == SetupInstall {
				f := u.F(4, 12.5)
				p := f.Fit("Installed to "+s.resultDir, cw)
				y += centered(f, p, y, th.Muted) + u.dp(14)
				lw := u.F(5, 13.5).Width("Open Forge now") + u.dp(40)
				u.Checkbox("launch", (W-lw)/2, y, lw, "Open Forge now", &s.launch)
			}
		} else {
			s.mu.Lock()
			msg := s.err
			s.mu.Unlock()
			text := "An unknown problem stopped setup."
			if msg != nil {
				text = msg.Error()
			}
			f := u.F(4, 13.5)
			mw := cw - u.dp(40)
			c.PushClip(image.Rect(0, 0, c.Width(), round(footY)))
			lh := (f.Ascent + f.Descent) * 1.4
			for i, ln := range u.Lines(f, text, mw) {
				u.Text(f, ln, (W-f.Width(ln))/2, y+float32(i)*lh+f.Ascent, th.Body)
			}
			c.PopClip()
		}
		footer(1 + b2i(!ok))
		if ok {
			lbl := "Finish"
			if s.Mode == SetupUninstall {
				lbl = "Close"
			}
			if u.Button("finish", btnR-bw, btnY, bw, btnH, lbl, BtnFilled, nil, true) {
				if s.Mode == SetupInstall && s.launch {
					s.Host.Launch(s.resultDir)
				}
				s.Host.Quit()
			}
		} else {
			if u.Button("retry", btnR-bw, btnY, bw, btnH, "Try again", BtnFilled, nil, true) {
				s.stage = stOptions
			}
			if u.Button("close", btnR-2*bw-u.dp(8), btnY, bw, btnH, "Close", BtnTonal, nil, true) {
				s.Host.Quit()
			}
		}
	}
}

func (s *Setup) drawInstallOptions(x0, y, cw float32) {
	u, c, th := s.UI, s.UI.C, s.UI.Th
	valid := ValidSetupDir(s.opts.Dir)
	hint := fmt.Sprintf("About %d MB of disk space. No administrator rights are needed.", s.Host.DiskNeedMB())
	hc := th.Muted
	if !valid {
		hint, hc = "Enter a full folder path such as C:\\Users\\You\\AppData\\Local\\Programs\\Forge", th.Danger
	}
	hf := u.F(4, 12.5)
	pad := u.dp(panelPad)
	iw := cw - 2*pad
	hh := u.ParaHeight(hf, hint, iw, 1.3)
	fh := u.dp(propFieldH)
	y = s.panel("Install Location", x0, y, cw, fh+u.dp(8)+hh, func(bx, by, bw float32) {
		btn := u.dp(104)
		u.TextField("dir", bx, by, bw-btn-u.dp(8), fh, &s.opts.Dir, TextOpts{Invalid: !valid, MaxLen: 220})
		if u.Button("browse", bx+bw-btn, by, btn, fh, "Browse", BtnTonal, IconFolder, true) {
			if d, ok := s.Host.BrowseFolder(s.opts.Dir); ok {
				s.opts.Dir = d
			}
		}
		u.Para(hf, hint, bx, by+fh+u.dp(8), bw, hc, 1.3)
	})
	y = s.panel("Shortcuts", x0, y, cw, 2*u.dp(28), func(bx, by, bw float32) {
		u.Checkbox("desk", bx, by, bw, "Create a desktop shortcut", &s.opts.Desktop)
		u.Checkbox("menu", bx, by+u.dp(28), bw, "Add Forge to the Start menu", &s.opts.StartMenu)
	})
	if s.existing {
		msg := "Forge " + s.exVer + " is already installed. Setup will update it and keep your saved projects."
		f := u.F(4, 12.5)
		h := u.ParaHeight(f, msg, cw-u.dp(46), 1.35) + u.dp(20)
		u.Card(x0, y, cw, h)
		c.DrawIcon(IconInfo, x0+u.dp(12), y+u.dp(10), u.dp(18), th.Muted)
		u.Para(f, msg, x0+u.dp(38), y+u.dp(10), cw-u.dp(46), th.Body, 1.35)
	}
}

func (s *Setup) drawUninstallOptions(x0, y, cw float32) {
	u, th := s.UI, s.UI.Th
	pf := u.F(5, 13.5)
	sf := u.F(4, 12.5)
	pad := u.dp(panelPad)
	iw := cw - 2*pad
	y = s.panel("Installed In", x0, y, cw, u.dp(24), func(bx, by, bw float32) {
		u.TextTop(pf, pf.Fit(s.opts.Dir, bw), bx, by+u.dp(3), th.Text)
	})
	note := "Your autosaved work is kept in %APPDATA%\\Forge. Leave this off to keep it for later."
	nh := u.ParaHeight(sf, note, iw-u.dp(26), 1.35)
	y = s.panel("Saved Data", x0, y, cw, u.dp(28)+nh+u.dp(4), func(bx, by, bw float32) {
		u.Checkbox("rmdata", bx, by, bw, "Also delete my saved project data", &s.opts.RemoveData)
		u.Para(sf, note, bx+u.dp(26), by+u.dp(28), bw-u.dp(26), th.Muted, 1.35)
	})
	msg := "Forge, its shortcuts and its entry in Installed apps will be removed. Files you exported are not touched."
	u.Para(u.F(4, 12.5), msg, x0+u.dp(2), y+u.dp(4), cw-u.dp(4), th.Muted, 1.4)
}

// drawAgreement shows the selected document inside the card, with its own scrolling.
func (s *Setup) drawAgreement(x, y, w, h float32) {
	u, th := s.UI, s.UI.Th
	doc := &App{UI: u} // only its block renderer is used
	titles := []string{"Terms of Use", "Privacy Policy", "License & Branding", "Open-Source Notices"}
	sub := legalDates
	var blocks []blk
	switch s.tab {
	case 0:
		blocks = termsBlocks
	case 1:
		blocks = privacyBlocks
	case 2:
		blocks, sub = licenseBrandBlocks(), licenseSub
	default:
		blocks, sub = noticeBlocks(), "Software and fonts that Forge is built with"
	}
	id := fmt.Sprintf("agree%d", s.tab)
	pad := u.dp(20)
	iw := w - 2*pad - u.dp(10)
	vy, vh := y+u.dp(6), h-u.dp(12)
	off := u.BeginScroll(id, x+1, vy, w-2, vh)
	yy := y + u.dp(16) - off
	start := yy
	hf := u.F(7, 20)
	u.Text(hf, titles[s.tab], x+pad, yy+hf.Ascent, th.Text)
	yy += hf.Ascent + hf.Descent + u.dp(2)
	sf := u.F(4, 12.5)
	u.Text(sf, sub, x+pad, yy+sf.Ascent, th.Muted)
	yy += sf.Ascent + sf.Descent + u.dp(10)
	for _, b := range blocks {
		switch b.kind {
		case bIntro:
			yy += u.Para(u.F(4, 13.5), b.a, x+pad, yy, iw, th.Muted, 1.45) + u.dp(8)
		default:
			if b.kind == bCardHead {
				yy += u.dp(12)
			}
			doc.drawBlock(b, x+pad, yy, iw)
			yy += doc.blockHeight(b, iw)
		}
	}
	u.EndScroll(id, x+1, vy, w-2, vh, yy-start+u.dp(32))
}

// WidgetRect says where the widget with that id was last drawn (for the preview tests).
func (s *Setup) WidgetRect(id string) (x, y, w, h float32, ok bool) {
	r, ok := s.UI.rects[id]
	return r[0], r[1], r[2], r[3], ok
}
