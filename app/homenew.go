package app

import (
	"image"
	"path/filepath"
	"strings"
	"time"

	"forge/core"
	"forge/gfx"
)

// Home.
//
// One page that always fits the window, whatever its size, without scrolling. It is made of cards:
//
//	Start        New Model, Import Model and (when a session is waiting) Continue where you left off; with the drop zone
//	             on the page it is only Continue, and gone when none is waiting
//	Look & Feel  theme, accent color and every other way to make Forge your own
//	Help         Manual Book, What's new, Report a problem, Discord Server and GitHub Repository
//	Edit Mode    Vertices, Faces, UV and Paint
//	Current      the open model: a picture, its counts, Continue editing, Export, Watermark and Delete All (a drop zone
//	             while no model is open)
//	Recent       the models you imported or exported, as cards with a small preview
//
// The cards are laid out in two columns (Start, Look & Feel and Help on the left; Edit Mode, the Current model and
// Recent Models on the right). When the window is short, the cards that can shrink do: Look & Feel first loses its less used
// rows (they stay one click away in a window), then turns into a single button that opens that window; Help does the
// same. Recent Models takes whatever height is left and shows as many cards as
// fit, with "Show all" for the rest. Only a window far smaller than the smallest one Forge allows falls back to a
// single scrolling column.

const (
	hHead = 30 // dp: the header strip of a card
	hIn   = 12 // dp: the room between the edge of a card and what is in it, on every side
	hGap  = 8  // dp: the room between things inside a card

	hRowW = 52 // dp: a row of the Start card

	lkAll   = 0 // Look & Feel with every row
	lkCore  = 1 // the three rows used most, and a button for the rest
	lkBtn   = 2 // one button that opens a window
	lkSlim  = 3 // the same button, a little lower
	hpCard  = 0
	hpBtn   = 1 // a button that opens the same list in a window (only the one-column fallback)
	hpTight = 2 // the same card with slimmer rows
)

// ---------------------------------------------------------------- small pieces

// hCard draws a card with a header strip and returns the y where its body starts.
func (a *App) hCard(x, y, w, h float32, title string, ic *gfx.Icon) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	r := u.dp(6)
	c.FillRoundRect(x, y, w, h, r, th.Stroke)
	c.FillRoundRect(x+1, y+1, w-2, h-2, r-1, th.Card)
	hh := u.dp(hHead)
	c.FillRoundRect(x+1, y+1, w-2, hh, r-1, th.PanelHead)
	c.FillRectF(x+1, y+1+hh-r, w-2, r, th.PanelHead)
	c.FillRectF(x+1, y+hh, w-2, 1, th.Stroke)
	is := u.dp(16)
	if duo := duoOf(ic); duo != nil {
		ds := u.dp(18)
		c.DrawIconDuo(duo, x+u.dp(hIn-1), y+(hh-ds)/2+0.5, ds, th.Text.Mix(th.PanelHead, 0.25), ensureContrast(th.AccentText, th.Text, 3.2, th.PanelHead))
	} else {
		c.DrawIcon(ic, x+u.dp(hIn), y+(hh-is)/2+0.5, is, th.Muted)
	}
	f := u.F(6, 13)
	c.Text(f, f.Fit(title, w-u.dp(hIn+32)), x+u.dp(hIn+23), y+hh/2+(f.Ascent-f.Descent)/2+0.5, th.Text)
	return y + hh + 1
}

// hPlain draws a card without a header.
func (a *App) hPlain(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	r := u.dp(6)
	c.FillRoundRect(x, y, w, h, r, th.Stroke)
	c.FillRoundRect(x+1, y+1, w-2, h-2, r-1, th.Card)
}

type hrow struct {
	id, title, sub string
	icon           *gfx.Icon
	primary        bool        // the tile is filled with the accent
	seg            [][4]uint8  // a line drawing instead of the icon
	trail          *gfx.Icon   // the small icon at the right end
	off            bool        // dimmed, no clicks
	tip            string      // shown while the pointer is over a dimmed row
	badge          string      // a short word at the right end
	alt            string      // the title when the full one does not fit
	subAlt         []string    // shorter versions of the line under it, longest first, for narrow rows
	img            *image.RGBA // a picture (the Discord mark) instead of the icon
	wrap           bool        // the line under the title may take two lines instead of being cut
	_              struct{}
}

// hRow draws one row of a list card: a tile, a title, a line under it and a small icon at the end.
func (a *App) hRow(r hrow, x, y, w, h float32) bool {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	hover, down, clicked := u.behave(r.id, x, y, w, h, !r.off)
	switch {
	case down:
		c.FillRectF(x, y, w, h, th.Row)
	case hover:
		c.FillRectF(x, y, w, h, th.Row.WithAlpha(0xa0))
	}
	ts := minf(u.dp(36), h-u.dp(10))
	tx := x + u.dp(hIn-1) // the row sits inside the card's 1px edge
	ty := y + (h-ts)/2
	switch {
	case r.off:
		c.DrawIcon(r.icon, tx+ts*0.2, ty+ts*0.2, ts*0.6, th.Muted.WithAlpha(0x90))
	case r.img != nil:
		c.DrawImage(r.img, image.Rect(round(tx), round(ty), round(tx+ts), round(ty+ts)))
	case r.seg != nil:
		c.FillRoundRect(tx, ty, ts, ts, u.dp(4), th.Canvas)
		c.PushClip(imageRect(tx, ty, ts, ts))
		drawThumb(c, r.seg, tx, ty, ts, ts, u.dp(1), th.Helper.WithAlpha(0xe0))
		c.PopClip()
	case r.primary:
		c.DrawIcon(r.icon, tx+ts*0.2, ty+ts*0.2, ts*0.6, th.AccentText) // the main action's icon in the accent, on the card itself
	default:
		u.Tile(tx, ty, ts, r.icon, false)
	}
	f1, f2 := u.F(6, 13.5), u.F(4, 12)
	textX := tx + ts + u.dp(11)
	right := x + w - u.dp(hIn-1)
	if r.trail != nil {
		is := u.dp(14)
		c.DrawIcon(r.trail, right-is, y+(h-is)/2, is, th.Muted)
		right -= is + u.dp(6)
	}
	if r.badge != "" {
		bf := u.F(6, 13)
		bw := bf.Width(r.badge)
		c.Text(bf, r.badge, right-bw, y+h/2+(bf.Ascent-bf.Descent)/2, th.AccentText)
		right -= bw + u.dp(8)
	}
	tw := right - textX
	if r.alt != "" && f1.Width(r.title) > tw {
		r.title = r.alt
	}
	if r.sub != "" && f2.Width(r.sub) > tw { // the longest of the shorter lines that fits, so no line ends in dots
		for _, s := range r.subAlt {
			if f2.Width(s) <= tw {
				r.sub = s
				break
			}
		}
	}
	tcol, scol := th.Text, th.Muted
	if r.off {
		tcol, scol = th.Muted, th.Muted.WithAlpha(0xa0)
	}
	if r.sub == "" {
		c.Text(f1, f1.Fit(r.title, tw), textX, y+h/2+(f1.Ascent-f1.Descent)/2, tcol)
		return clicked
	}
	if r.wrap {
		lines := u.Lines(f2, r.sub, tw)
		if len(lines) > 3 {
			lines = lines[:3]
		}
		lh := f2.Ascent + f2.Descent
		total := f1.Ascent + f1.Descent + u.dp(2) + lh*float32(len(lines))
		by := y + (h-total)/2
		c.Text(f1, f1.Fit(r.title, tw), textX, by+f1.Ascent, tcol)
		for i, ln := range lines {
			c.Text(f2, ln, textX, by+f1.Ascent+f1.Descent+u.dp(2)+lh*float32(i)+f2.Ascent, scol)
		}
		return clicked
	}
	total := f1.Ascent + f1.Descent + u.dp(2) + f2.Ascent + f2.Descent
	by := y + (h-total)/2
	c.Text(f1, f1.Fit(r.title, tw), textX, by+f1.Ascent, tcol)
	c.Text(f2, f2.Fit(r.sub, tw), textX, by+f1.Ascent+f1.Descent+u.dp(2)+f2.Ascent, scol)
	return clicked
}

// hIconButton is a small square button with only an icon, a tooltip and an optional dim state.
func (a *App) hIconButton(id string, x, y, s float32, ic *gfx.Icon, tip string, danger, on bool) bool {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	hover, down, clicked := u.behave(id, x, y, s, s, on)
	bg, fg := th.Row, th.Text
	edge := th.Stroke
	if danger {
		fg = th.Danger
		edge = th.Danger.WithAlpha(0x90)
	}
	switch {
	case !on:
		bg, fg = th.Row.Mix(th.Card, 0.55), th.Muted.WithAlpha(0xa0)
		edge = th.Stroke
	case down:
		bg, fg = th.Accent, th.OnAccent
		if danger {
			bg, fg = th.DangerPressed, gfx.RGB(0xffffff)
		}
	case hover:
		bg = th.RowPressed
	}
	c.FillRoundRect(x, y, s, s, u.dp(4), edge)
	c.FillRoundRect(x+1, y+1, s-2, s-2, u.dp(4)-1, bg)
	is := s * 0.56
	c.DrawIcon(ic, x+(s-is)/2, y+(s-is)/2, is, fg)
	if tip != "" && on && u.Over(x, y, s, s) { // a dimmed button says nothing
		u.Tooltip(tip)
	}
	return clicked
}

// ---------------------------------------------------------------- what the buttons do

// newModel starts an empty model. When one is open (or a saved session is waiting) it asks before replacing it.
func (a *App) newModel() {
	if a.start.loading {
		return
	}
	if a.S.Started {
		if n, t := a.M.Counts(); n+t > 0 {
			a.dlg = &Dialog{
				Icon: IconAdd, Title: "Start a new model?", Danger: true,
				Message: "This replaces the model you have open (" + plural(n, "vertex", "vertices") + " and " + plural(t, "face", "faces") +
					") with an empty one, together with its reference pictures and snapshots. It cannot be brought back, so export it first if you want to keep it.",
				Primary: "Start new model", Secondary: "Cancel",
				OnPrimary: func() { a.beginLoad(loadCreate, "") },
			}
			return
		}
		a.beginLoad(loadCreate, "")
		return
	}
	a.replaceSessionThen("A new model", func() { a.beginLoad(loadCreate, "") })
}

// claimNewSession is called when an import is about to put its model in: from the start screen the saved session is
// replaced by it (the user has agreed to that already).
func (a *App) claimNewSession() {
	if !a.S.Started {
		a.dropSavedSession()
	}
}

func (a *App) openHomePop(kind string) {
	a.hpop = kind
	a.UI.ScrollTo("hpop", 0)
}

// OpenHomePop opens one of Home's windows ("look", "help", "contact" or "recent"). The preview tests use it.
func (a *App) OpenHomePop(kind string) { a.openHomePop(kind) }

// HomePop says which of Home's windows is open ("" for none). The preview tests use it.
func (a *App) HomePop() string { return a.hpop }

// ---------------------------------------------------------------- Start

// startRows is how many rows the Start card has. With the drop zone on the page (zone), New Model and Import Model are
// there and the card is only Continue where you left off, or gone when no session is waiting.
func (a *App) startRows(zone bool) int {
	n := 2
	if zone {
		n = 0
	}
	if a.SessionPending() {
		n++
	}
	return n
}

func (a *App) startH(rh float32, zone bool) float32 {
	n := a.startRows(zone)
	if n == 0 {
		return 0
	}
	return a.UI.dp(hHead+1) + float32(n)*rh
}

func (a *App) homeStart(x, y, w, rh float32, zone bool) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	h := a.startH(rh, zone)
	if h == 0 {
		return
	}
	by := a.hCard(x, y, w, h, "Start", IconDoc)
	hasModel := a.S.Started
	subNew, altNew := "Begin with an empty mesh", []string{"Start empty"}
	if hasModel {
		subNew, altNew = "Replace the open model", []string{"Replace open model", "Start over"}
	}
	var rows []hrow
	if !zone {
		rows = []hrow{
			{id: "h-new", title: "New Model", sub: subNew, subAlt: altNew, icon: IconAdd, primary: true, trail: IconChevron},
			{id: "h-import", title: "Import Model", sub: "Open a model or .forge project", subAlt: []string{"Open a model or project", "Open a model file"}, icon: IconFolder, trail: IconChevron},
		}
	}
	if a.SessionPending() {
		sub := plural(a.sess.nodes, "vertex", "vertices") + " · " + plural(a.sess.tris, "face", "faces")
		if w := recentWhen(a.sess.at, u.In.Now); w != "" {
			sub += " · " + w
		}
		short := plural(a.sess.nodes, "vertex", "vertices") + " · " + plural(a.sess.tris, "face", "faces")
		rows = append(rows, hrow{id: "h-continue", title: "Continue where you left off", alt: "Continue", sub: sub, subAlt: []string{short, plural(a.sess.tris, "face", "faces")}, icon: IconHistory, seg: a.sess.seg, trail: IconChevron})
	}
	for i, r := range rows {
		ry := by + float32(i)*rh
		if i > 0 {
			c.FillRectF(x+1+u.dp(hIn-1), ry, w-2-2*u.dp(hIn-1), 1, th.Stroke)
		}
		if a.hRow(r, x+1, ry+boolF(i > 0), w-2, rh-boolF(i > 0)) {
			switch r.id {
			case "h-new":
				a.newModel()
			case "h-import":
				a.pickModel()
			case "h-continue":
				a.startContinue()
			}
		}
	}
}

func boolF(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// ---------------------------------------------------------------- Look & Feel

const (
	lkThemeH  = 44
	lkAccentH = 40
	lkSwitchH = 34
	lkMoreH   = 36
	lkPadTop  = 6 // with the room above the first row's control, the same as lkPadBot with the room under the last one
	lkPadBot  = 9
)

func (a *App) lookBodyH(v int) float32 {
	u := a.UI
	switch v {
	case lkAll:
		return u.dp(lkPadTop + lkPadBot + lkThemeH + lkAccentH + 5*lkSwitchH) // Recent models, the two transition switches, Keyboard shortcuts, Properties panel width
	case lkCore:
		return u.dp(lkPadTop + lkPadBot + lkThemeH + lkAccentH + lkSwitchH + lkMoreH)
	}
	return 0
}

func (a *App) lookH(v int) float32 {
	if v == lkBtn {
		return a.UI.dp(44)
	}
	if v == lkSlim {
		return a.UI.dp(38)
	}
	return a.UI.dp(hHead+1) + a.lookBodyH(v)
}

// lookBody draws the choices (x and w already have the card's side padding taken off) and returns their height. p is
// the start of the widget names: the card and the window can be on screen together, so they must not share names.
// v says which rows: lkAll, or lkCore with a "More options" button at the end.
func (a *App) lookBody(x, y, w float32, v int, p string) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	lf := u.F(5, 13)
	labW := u.dp(56)
	mid := func(ry, rh float32) float32 { return ry + rh/2 + (lf.Ascent-lf.Descent)/2 }
	y0 := y
	y += u.dp(lkPadTop)

	// theme
	rh := u.dp(lkThemeH)
	c.Text(lf, "Theme", x, mid(y, rh), th.Body)
	cur := a.themeSegIndex()
	if g := u.Segments(p+"theme", x+labW, y+(rh-u.dp(30))/2, w-labW, u.dp(30), []string{"System", "Light", "Dark"}, cur, true); g >= 0 {
		a.SetThemeMode([]string{"auto", "light", "dark"}[g])
	}
	y += rh

	// accent color
	rh = u.dp(lkAccentH)
	c.Text(lf, "Accent", x, mid(y, rh), th.Body)
	n := float32(len(accentDefs))
	avail := w - labW
	gap := u.dp(8)
	d := (avail - (n-1)*gap) / n
	if d > u.dp(24) {
		d = u.dp(24)
		gap = (avail - n*d) / (n - 1)
		if gap > u.dp(12) {
			gap = u.dp(12)
		}
	}
	if d < u.dp(14) {
		d = u.dp(14)
	}
	sx := x + labW
	cy := y + rh/2
	for i, def := range accentDefs {
		px := sx + float32(i)*(d+gap)
		col := def.Light
		if th.Dark {
			col = def.Dark
		}
		hover, down, clicked := u.behave(p+"ac-"+def.ID, px-u.dp(2), cy-d/2-u.dp(2), d+u.dp(4), d+u.dp(4), true)
		r := d / 2
		if hover {
			r += u.dp(1)
		}
		if down {
			r -= u.dp(1)
		}
		c.FillCircle(px+d/2, cy, r, col)
		if def.ID == a.S.Accent {
			rr := r + u.dp(3.5)
			c.StrokeRoundRect(px+d/2-rr, cy-rr, 2*rr, 2*rr, rr, u.dp(1.6), th.Text)
		}
		if hover {
			u.Tooltip(def.Name)
		}
		if clicked {
			a.SetAccent(def.ID)
		}
	}
	y += rh

	sh := u.dp(lkSwitchH)
	on := a.recentOn()
	if u.Switch(p+"recent", x, y, w, sh, "Recent models", &on) {
		a.SetRecentMode(on)
	}
	y += sh
	if v == lkCore {
		if u.Button(p+"more", x, y+u.dp(3), w, u.dp(lkMoreH-6), "More options...", BtnTonal, IconSliders, true) {
			a.openHomePop("look")
		}
		return y + u.dp(lkMoreH) + u.dp(lkPadBot-3) - y0
	}
	an := a.animOn()
	if u.Switch(p+"anim", x, y, w, sh, "Transition animations", &an) {
		a.SetAnimations(an)
	}
	y += sh
	ln := a.S.FxLine
	if u.Switch(p+"line", x, y, w, sh, "Transition line", &ln) {
		a.SetTransitionLine(ln)
	}
	y += sh
	// keyboard shortcuts
	bh := u.dp(26)
	bw := u.lookButtonW() // the two buttons of the list are one width
	c.Text(lf, lf.Fit("Keyboard shortcuts", w-bw-u.dp(10)), x, mid(y, sh), th.Body)
	if u.Button(p+"keys", x+w-bw, y+(sh-bh)/2, bw, bh, "Customize", BtnTonal, nil, true) {
		a.hpop = ""
		a.OpenShortcuts()
	}
	y += sh
	// properties panel width
	c.Text(lf, lf.Fit("Properties panel width", w-bw-u.dp(10)), x, mid(y, sh), th.Body)
	rw := bw
	if u.Button(p+"pw", x+w-rw, y+(sh-bh)/2, rw, bh, "Reset", BtnTonal, nil, a.S.PropsW != 0) {
		a.S.PropsW = 0
		a.saveSettings()
		a.showToast("The Properties panel is back to its usual width.", "", nil)
	}
	y += sh
	return y + u.dp(lkPadBot) - y0
}

// lookButtonW is the width of the Customize and Reset buttons in Look & Feel.
func (u *UI) lookButtonW() float32 {
	bf := u.F(5, 13)
	return maxf(bf.Width("Customize"), bf.Width("Reset")) + u.dp(24)
}

// lookMinW is the narrowest a card with every Look & Feel row can be: the longest label and the control beside it with
// a clear gap between, and the three theme buttons with room round their names.
func (u *UI) lookMinW() float32 {
	lf := u.F(5, 13)
	row := lf.Width("Properties panel width") + u.dp(12) + u.lookButtonW()
	seg := u.dp(56) + 3*(lf.Width("System")+u.dp(20))
	return maxf(row, seg) + 2*u.dp(hIn)
}

func (a *App) homeLook(x, y, w float32, v int) {
	u := a.UI
	if v == lkBtn || v == lkSlim {
		a.homeBtnCard("h-look", "Look & Feel", "Theme, accent color and more", IconSliders, "look", x, y, w, a.lookH(v))
		return
	}
	h := a.lookH(v)
	by := a.hCard(x, y, w, h, "Look & Feel", IconSliders)
	pad := u.dp(hIn)
	a.lookBody(x+pad, by, w-2*pad, v, "lk-")
}

// homeBtnCard is a card that is one button: it opens one of the windows.
func (a *App) homeBtnCard(id, title, sub string, ic *gfx.Icon, pop string, x, y, w, h float32) {
	a.hPlain(x, y, w, h)
	if a.hRow(hrow{id: id, title: title, sub: "", icon: ic, trail: IconChevron}, x+1, y+1, w-2, h-2) {
		a.openHomePop(pop)
	}
	_ = sub
}

// ---------------------------------------------------------------- Help

const hpRowH = 32

func (a *App) helpH(v int, w float32) float32 {
	u := a.UI
	if v == hpBtn {
		return u.dp(44)
	}
	rh := u.dp(hpRowH)
	if v == hpTight {
		rh = u.dp(hpRowH - 6)
	}
	return u.dp(hHead+1) + 5*rh + u.dp(4)
}

// discordRow is the Discord Server entry of Help & Community.
func (a *App) discordRow(id string) hrow {
	return hrow{id: id, title: discordTitle, img: a.A.Discord, trail: IconChevron}
}

// githubRow is the GitHub Repository entry of Help & Community, below the Discord Server.
func (a *App) githubRow(id string) hrow {
	return hrow{id: id, title: githubTitle, img: a.githubIcon(), trail: IconChevron}
}

// helpRows draws Manual Book, What's new, Report a problem and Discord Server, the first three rh high, and returns
// their height.
func (a *App) helpRows(x, y, w, rh float32) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	rows := []hrow{
		{id: "hp-manual", title: "Manual Book", icon: IconBook, trail: IconChevron},
		{id: "hp-changes", title: "What's new", icon: IconHistory, trail: IconChevron},
		{id: "hp-report", title: "Report a problem", icon: IconReport, trail: IconChevron},
		a.discordRow("hp-discord"),
		a.githubRow("hp-github"),
	}
	ry := y
	for i, r := range rows {
		h := rh
		if i > 0 {
			c.FillRectF(x+u.dp(hIn-1), ry, w-2*u.dp(hIn-1), 1, th.Stroke)
		}
		if a.hRow(r, x, ry, w, h) {
			a.helpDo(r.id)
		}
		ry += h
	}
	return ry - y
}

func (a *App) helpDo(id string) {
	switch id {
	case "hp-manual":
		a.hpop = ""
		a.openInfo(ScrManual)
	case "hp-changes":
		a.hpop = ""
		a.openInfo(ScrChanges)
	case "hp-report":
		a.openHomePop("contact")
	case "hp-discord":
		a.openDiscord()
	case "hp-github":
		a.openGitHub()
	}
}

func (a *App) homeHelp(x, y, w float32, v int) {
	u := a.UI
	if v == hpBtn {
		a.homeBtnCard("h-help", "Help & Community", "", IconHelp, "help", x, y, w, u.dp(44))
		return
	}
	h := a.helpH(v, w)
	by := a.hCard(x, y, w, h, "Help & Community", IconHelp)
	rh := u.dp(hpRowH)
	if v == hpTight {
		rh = u.dp(hpRowH - 6)
	}
	a.helpRows(x+1, by, w-2, rh)
}

// ---------------------------------------------------------------- Edit Mode and This Model

type editDef struct {
	id, title, desc string
	icon            *gfx.Icon
	scr             Screen
}

var editDefs = []editDef{
	{"h-nodes", "Vertices", "Add, grab and move vertices", IconNodes, ScrNodes},
	{"h-tris", "Faces", "Join vertices into faces", IconTri, ScrTris},
	{"h-uv", "UV", "Lay a picture on the mesh", IconGrid, ScrUV},
	{"h-paint", "Paint", "Paint straight on the model", IconBrush, ScrPaint},
}

func (a *App) editCount(i int) (int, bool) {
	n, t := a.M.Counts()
	switch i {
	case 0:
		return n, true
	case 1:
		return t, true
	}
	return 0, false
}

func (a *App) editTile(i int, x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	d := editDefs[i]
	on := a.S.Started
	hover, down, clicked := u.behave(d.id, x, y, w, h, on)
	edge, fill := th.Stroke, th.Card.Mix(th.Row, 0.45)
	switch {
	case !on:
		fill = th.Card.Mix(th.Row, 0.18)
	case down:
		edge, fill = th.Accent, th.Row
	case hover:
		edge, fill = th.Accent, th.Card.Mix(th.Row, 0.8)
	}
	c.FillRoundRect(x, y, w, h, u.dp(5), edge)
	c.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(5)-1, fill)
	tcol := th.Text
	if !on {
		tcol = th.Muted
	}
	cnt, hasCnt := a.editCount(i)
	cs := ""
	if hasCnt && on {
		cs = itoa(cnt)
	}
	roomy := h >= u.dp(92) && w >= u.dp(110)
	var (
		ts, lh, k float32
		f, df, cf *gfx.Face
		descLines []string
		most      int
	)
	if roomy {
		k = 1
		if h >= u.dp(176) {
			k = 1.3
		}
		ts = u.dp(30) * k
		f, df, cf = u.F(6, 13.5+2*(k-1)*5), u.F(4, 12.5), u.F(7, 15+4*(k-1)*5)
		lh = (df.Ascent + df.Descent) * 1.3
		descLines = u.Lines(df, d.desc, w-2*u.dp(hIn))
		if len(descLines) > 3 {
			descLines = descLines[:3]
		}
		// a tile that is not tall enough for the whole explanation gives up icon size first. All four tiles are laid
		// out for the tallest explanation among them, so they line up. When even the smallest icon leaves no room for
		// every line, the tile does not show a cut-off sentence: it is the compact tile, and the explanation is the
		// tooltip.
		fixed := f.Ascent + f.Descent + u.dp(3) + u.dp(7)*k
		avail := h - 2*u.dp(hIn)
		most = 1
		for _, o := range editDefs {
			if n := minInt(len(u.Lines(df, o.desc, w-2*u.dp(hIn))), 3); n > most {
				most = n
			}
		}
		for ts > u.dp(22) && ts+fixed+lh*float32(most) > avail {
			ts = maxf(u.dp(22), ts-u.dp(2))
		}
		if ts+fixed+lh*float32(most) > avail {
			roomy = false
		}
	}
	if on && hover && !roomy { // the explanation is only a tooltip when the tile has no room to show it
		u.Tooltip(d.desc)
	}
	if roomy { // room for the explanation
		in := u.dp(hIn)
		block := ts + u.dp(7)*k + f.Ascent + f.Descent + u.dp(3) + lh*float32(most)
		oy := y + maxf(in, (h-block)/2)
		// the icon stands on the card by itself, with its left edge on the left edge of the name and the explanation under
		// it
		gs := ts * 0.8
		gy := oy + (ts-gs)/2
		if !on {
			c.DrawIcon(d.icon, x+in, gy, gs, th.Muted.WithAlpha(0x90))
		} else if duo := duoOf(d.icon); duo != nil {
			ink := th.Text.Mix(fill, 0.1)
			c.DrawIconDuo(duo, x+in, gy, gs, ink, ensureContrast(th.AccentText, ink, 3.2, fill))
		} else {
			c.DrawIcon(d.icon, x+in, gy, gs, th.PillText)
		}
		if cs != "" {
			c.Text(cf, cs, x+w-in-cf.Width(cs), oy+ts/2+(cf.Ascent-cf.Descent)/2, th.AccentText)
		}
		ty := oy + ts + u.dp(7)*k
		c.Text(f, f.Fit(d.title, w-2*in), x+in, ty+f.Ascent, tcol)
		ty += f.Ascent + f.Descent + u.dp(3)
		for j, ln := range descLines {
			c.Text(df, ln, x+in, ty+float32(j)*lh+df.Ascent, th.Muted)
		}
	} else { // a compact tile: the icon, the name and the count, centered
		f := u.F(5, 12.5)
		cf := u.F(6, 12)
		is := minf(u.dp(22), h*0.36)
		lines := f.Ascent + f.Descent
		total := is + u.dp(4) + lines
		if cs != "" && h >= u.dp(70) {
			total += cf.Ascent + cf.Descent + u.dp(1)
		}
		ty := y + (h-total)/2
		ic := th.PillText
		if !on {
			ic = th.Muted.WithAlpha(0x90)
		}
		c.DrawIcon(d.icon, x+(w-is)/2, ty, is, ic)
		ty += is + u.dp(4)
		c.Text(f, f.Fit(d.title, w-u.dp(8)), x+(w-minf(f.Width(d.title), w-u.dp(8)))/2, ty+f.Ascent, tcol)
		if cs != "" && h >= u.dp(70) {
			ty += lines + u.dp(1)
			c.Text(cf, cs, x+(w-cf.Width(cs))/2, ty+cf.Ascent, th.AccentText)
		}
	}
	if clicked {
		a.go_(d.scr)
	}
}

// editGrid says how many columns and rows the four Edit Mode tiles take in a card w wide.
func (a *App) editGrid(w float32) (cols, rows int, tw float32) {
	u := a.UI
	bw := w - 2*u.dp(hIn)
	cols = 4
	if bw < 4*u.dp(62)+3*u.dp(8) {
		cols = 2
	}
	rows = 4 / cols
	tw = (bw - float32(cols-1)*u.dp(8)) / float32(cols)
	return
}

// editWant is how tall the Edit Mode card needs to be in a card w wide: tall enough for the explanation under each
// tile when the tiles are wide enough to show it, or (tight) for the compact tiles.
func (a *App) editWant(w float32, tight bool) float32 {
	u := a.UI
	cols, rows, tw := a.editGrid(w)
	_ = cols
	tile := u.dp(70)
	if tight {
		tile = u.dp(57)
	} else if tw >= u.dp(110) {
		f, df := u.F(6, 13.5), u.F(4, 12.5)
		lh := (df.Ascent + df.Descent) * 1.3
		most := 0
		for _, d := range editDefs {
			if n := len(u.Lines(df, d.desc, tw-2*u.dp(hIn))); n > most {
				most = n
			}
		}
		most = minInt(most, 3)
		tile = maxf(u.dp(92), 2*u.dp(hIn)+u.dp(30)+u.dp(7)+f.Ascent+f.Descent+u.dp(3)+lh*float32(most))
	}
	return u.dp(hHead+1) + 2*u.dp(hIn) + float32(rows)*tile + float32(rows-1)*u.dp(hGap)
}

func (a *App) homeEdit(x, y, w, h float32) {
	u := a.UI
	by := a.hCard(x, y, w, h, "Edit Mode", IconSliders)
	pad, g := u.dp(hIn), u.dp(hGap)
	bx := x + pad
	by += pad
	bh := y + h - pad - by // the same room under the tiles as above them and beside them
	cols, rows, tw := a.editGrid(w)
	th2 := (bh - float32(rows-1)*g) / float32(rows)
	for i := range editDefs {
		a.editTile(i, bx+float32(i%cols)*(tw+g), by+float32(i/cols)*(th2+g), tw, th2)
	}
}

func (a *App) sizeText() string {
	if !a.S.Started {
		return "-"
	}
	if b, ok := a.M.Bounds(); ok {
		return core.F2(b[1]-b[0]) + "  x  " + core.F2(b[3]-b[2])
	}
	return "-"
}

func (a *App) modelButtons(x, y, w, h float32, iconsOnly bool) {
	u := a.UI
	on := a.S.Started
	g := u.dp(8) // as far apart as the rows of the card
	if iconsOnly {
		g = u.dp(6)
		for i, b := range []struct {
			id  string
			ic  *gfx.Icon
			tip string
			dng bool
			on  bool
		}{
			{"h-exp", IconExport, "Export", false, on},
			{"h-mark", IconDoc, "Watermark", false, true},
			{"h-clear", IconTrash, "Delete All", true, on},
		} {
			if a.hIconButton(b.id, x+float32(i)*(h+g), y, h, b.ic, b.tip, b.dng, b.on) {
				a.modelDo(b.id)
			}
		}
		return
	}
	delW := h
	// Export and Watermark are one width. When the longer label with its icon would be tight in that width, the icons go
	// and the names get the room.
	f := u.F(5, 13)
	room := w - delW - 2*g
	ew := room / 2
	mw := room - ew
	ie, im := IconExport, IconDoc
	if f.Width("Watermark")+u.dp(12)+u.dp(18)+u.dp(7) > mw { // less than 6 dp each side of the longest label
		ie, im = nil, nil
	}
	if u.Button("h-exp", x, y, ew, h, "Export", BtnTonal, ie, on) {
		a.modelDo("h-exp")
	}
	if u.Button("h-mark", x+ew+g, y, mw, h, "Watermark", BtnTonal, im, true) {
		a.modelDo("h-mark")
	}
	if a.hIconButton("h-clear", x+w-delW, y, h, IconTrash, "Delete All", true, on) {
		a.modelDo("h-clear")
	}
}

func (a *App) modelDo(id string) {
	switch id {
	case "h-exp":
		a.openExportChooser() // the Export Model window opens right here: no trip through an editor first
	case "h-mark":
		a.OpenWatermark()
	case "h-clear":
		a.confirmClear()
	}
}

// homeModelStrip is the open model as one thin row: the counts and three icon buttons.
func (a *App) homeModelStrip(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	a.hPlain(x, y, w, h)
	n, t := a.M.Counts()
	s := "No model open yet"
	bs := h - u.dp(14)
	bx := x + w - u.dp(8) - 3*bs - 2*u.dp(6)
	f := u.F(5, 13)
	if a.S.Started {
		s = plural(n, "vertex", "vertices") + " · " + plural(t, "face", "faces")
		if full := s + " · " + a.sizeText(); f.Width(full) <= bx-x-u.dp(22) {
			s = full
		}
	}
	tx := x + u.dp(12)
	room := bx - tx - u.dp(10)
	if a.S.Started && f.Width(s) > room {
		// the counts do not fit on one line: one under the other, not cut off
		sf := u.F(5, 12.5)
		l1, l2 := plural(n, "vertex", "vertices"), plural(t, "face", "faces")
		lh := sf.Ascent + sf.Descent
		top := y + (h-2*lh)/2
		c.Text(sf, sf.Fit(l1, room), tx, top+sf.Ascent, th.Text)
		c.Text(sf, sf.Fit(l2, room), tx, top+lh+sf.Ascent, th.Text)
	} else {
		c.Text(f, f.Fit(s, room), tx, y+h/2+(f.Ascent-f.Descent)/2, th.Text)
	}
	a.modelButtons(bx, y+(h-bs)/2, 3*bs, bs, true)
}

// ---------------------------------------------------------------- Recent Models

// recentCardH is the height in dp of a card in the Recent Models column: a square preview with the name beside it.
const (
	recentCardH   = 72 // dp: a card of the Recent Models list wants to be this tall
	recentCardMin = 60
	recentCardMax = 78
	recentShow    = 4 // cards in view at once; the rest scroll
	keyRowH       = 34
	keyStripH     = 52
)

const recentAskText = "Forge can remember files you import or export and show them here as small cards. Stored only on this computer."

const recentAsk = "Forge can remember the files you import or export and show them here as small preview cards. It keeps only each file's location, its counts and a line drawing of the shape, on this computer. Turn it off any time."

// recentWant is how tall the Recent Models card wants to be at this width: just enough for the suggestion while the
// person has not chosen, the shortcuts and a line to turn the list on again while it is off, and room for four cards
// as models come in (the rest scroll).
func (a *App) recentWant(w float32) float32 {
	u := a.UI
	head := u.dp(hHead + 1)
	in := u.dp(hIn)
	switch a.S.RecentMode {
	case "on":
	case "off":
		return head + u.dp(4) + 5*u.dp(keyRowH) + u.dp(hGap) + u.dp(keyStripH) + in
	default:
		tf, hf := u.F(6, 15), u.F(4, 12.5)
		para := u.ParaHeight(hf, recentAskText, w-4*in, 1.3)
		return head + 2*in + in + tf.Ascent + tf.Descent + u.dp(8) + para + u.dp(14) + u.dp(32) + in
	}
	n := minInt(len(a.S.Recent), maxRecent)
	if n == 0 {
		return head + u.dp(96)
	}
	g := u.dp(hGap)
	rows := minInt(n, recentShow) // four show at once, the rest scroll (one card to a row)
	return head + 2*in + float32(rows)*u.dp(recentCardH) + float32(rows-1)*g
}

// recentItem draws one remembered file, as a card with a preview (grid) or as a row (list). It returns true when the
// list changed under it (the entry was taken off), so the caller stops drawing.
func (a *App) recentItem(i int, e RecentEntry, x, y, w, h float32, grid bool, p string) bool {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	now := u.In.Now
	mine := strings.HasPrefix(u.active, p+"recent") || strings.HasPrefix(u.active, p+"rc-")
	inView := a.rcView.Empty() || (u.In.MX >= float32(a.rcView.Min.X) && u.In.MX < float32(a.rcView.Max.X) && u.In.MY >= float32(a.rcView.Min.Y) && u.In.MY < float32(a.rcView.Max.Y))
	over := u.Over(x, y, w, h) && (u.active == "" || mine) && inView
	edge, fill := th.Stroke, th.Card.Mix(th.Row, 0.3)
	if over {
		edge, fill = th.Accent, th.Card.Mix(th.Row, 0.7)
	}
	c.FillRoundRect(x, y, w, h, u.dp(5), edge)
	c.FillRoundRect(x+1.5, y+1.5, w-3, h-3, u.dp(5)-1, fill)
	nf, pf := u.F(5, 13), u.F(4, 12)
	var tx, tw float32
	var bx, by, ib float32
	ib = u.dp(24)
	if grid {
		thumbH := h - u.dp(62)
		pw := w - u.dp(16)
		c.FillRoundRect(x+u.dp(8), y+u.dp(8), pw, thumbH-u.dp(8), u.dp(4), th.Canvas)
		a.recentThumb(e, x+u.dp(8), y+u.dp(8), pw, thumbH-u.dp(8))
		if e.Kind != "" {
			kh := a.kindPillH()
			a.kindPill(x+u.dp(14), y+thumbH-u.dp(6)-kh, pw-u.dp(12), e.Kind)
		}
		bx, by = x+w-u.dp(12)-ib, y+u.dp(12)
		ty := y + thumbH + u.dp(6)
		tx, tw = x+u.dp(12), w-u.dp(24)
		c.Text(nf, nf.Fit(filepath.Base(e.Path), tw), tx, ty+nf.Ascent, th.Text)
		counts := plural(e.Nodes, "vertex", "vertices") + " · " + plural(e.Tris, "face", "faces")
		c.Text(pf, pf.Fit(counts, tw), tx, ty+u.dp(18)+pf.Ascent, th.Muted)
		c.Text(pf, pf.Fit(recentWhen(e.At, now), tw), tx, ty+2*u.dp(18)+pf.Ascent, th.Muted)
	} else {
		in := u.dp(8) // the room around the picture, the same on every side of it
		ts := h - 2*in
		c.FillRoundRect(x+in, y+in, ts, ts, u.dp(4), th.Canvas)
		a.recentThumb(e, x+in, y+in, ts, ts)
		bx, by = x+w-in-ib, y+(h-ib)/2
		tx = x + in + ts + u.dp(12)
		tw = w - (tx - x) - in
		nameW := tw
		tall := h >= u.dp(recentCardMin)
		if tall { // the two buttons sit at the top right and only the name makes room for them
			by = y + in
		}
		if over {
			nameW -= 2*ib + u.dp(4)
			if !tall {
				tw = nameW
			}
		}
		counts := plural(e.Nodes, "vertex", "vertices") + " · " + plural(e.Tris, "face", "faces")
		if tall { // a tall card: the name, the counts and the time, one under the other
			lh := pf.Ascent + pf.Descent + u.dp(2)
			total := nf.Ascent + nf.Descent + u.dp(3) + 2*lh
			ty := y + (h-total)/2
			c.Text(nf, nf.Fit(filepath.Base(e.Path), nameW), tx, ty+nf.Ascent, th.Text)
			ty += nf.Ascent + nf.Descent + u.dp(3)
			c.Text(pf, pf.Fit(counts, tw), tx, ty+pf.Ascent, th.Muted)
			when := pf.Fit(recentWhen(e.At, now), tw)
			c.Text(pf, when, tx, ty+lh+pf.Ascent, th.Muted)
			if e.Kind != "" {
				wx := pf.Width(when) + u.dp(8)
				a.kindPill(tx+wx, ty+lh+(pf.Ascent+pf.Descent)/2-a.kindPillH()/2, tw-wx, e.Kind)
			}
		} else {
			if e.Kind != "" && !over {
				if kw := a.kindPill(0, -1000, tw/2, e.Kind); kw > 0 { // measure first
					tw -= kw + u.dp(8)
					a.kindPill(tx+tw+u.dp(8), y+(h-a.kindPillH())/2, kw+1, e.Kind)
				}
			}
			total := nf.Ascent + nf.Descent + u.dp(1) + pf.Ascent + pf.Descent
			ty := y + (h-total)/2
			c.Text(nf, nf.Fit(filepath.Base(e.Path), tw), tx, ty+nf.Ascent, th.Text)
			c.Text(pf, pf.Fit(counts+" · "+recentWhen(e.At, now), tw), tx, ty+nf.Ascent+nf.Descent+u.dp(1)+pf.Ascent, th.Muted)
		}
	}
	hit := false
	if over {
		if u.IconButton(p+"rc-x"+itoa(i), bx, by, ib, IconClose, th.Text) {
			a.forgetRecent(e.Path)
			return true
		}
		if u.IconButton(p+"rc-show"+itoa(i), bx-ib-u.dp(4), by, ib, IconFolder, th.Text) {
			a.Host.RevealFile(e.Path)
		}
		hit = u.active != "" && !mine
	}
	if _, _, clicked := u.behave(p+"recent"+itoa(i), x, y, w, h, !hit && inView); clicked {
		a.hpop = ""
		a.openRecent(e.Path)
		return true
	}
	return false
}

// tagFill draws a small label as the solid accent pill every tag in the app shares (the model kind, the format on an
// export card, the repeat count of a problem report, a version badge): the accent fill with the text that sits on it.
func (u *UI) tagFill(f *gfx.Face, label string, x, y, w, h float32) {
	u.C.FillRoundRect(x, y, w, h, h/2, u.Th.Accent.WithAlpha(0xdd))
	u.C.Text(f, label, x+(w-f.Width(label))/2, y+h/2+(f.Ascent-f.Descent)/2, u.Th.OnAccent)
}

// kindPillH is the height of the small kind label on a recent card.
func (a *App) kindPillH() float32 {
	u := a.UI
	f := u.F(4, 11)
	return f.Ascent + f.Descent + u.dp(4)
}

// kindPill draws the kind label of a recent card as a small accent pill at x, y and returns its width. It draws nothing
// (and returns 0) when the label would not fit in maxW; a y far above the screen only measures.
func (a *App) kindPill(x, y, maxW float32, kind string) float32 {
	u := a.UI
	f := u.F(4, 11)
	w := f.Width(kind) + u.dp(14)
	if w > maxW {
		if maxW < u.dp(48) {
			return 0
		}
		kind = f.Fit(kind, maxW-u.dp(14))
		w = f.Width(kind) + u.dp(14)
	}
	if y > -500 {
		u.tagFill(f, kind, x, y, w, a.kindPillH())
	}
	return w
}

func (a *App) recentThumb(e RecentEntry, x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	if seg := a.thumbFor(e); len(seg) > 0 {
		c.PushClip(imageRect(x, y, w, h))
		drawThumb(c, seg, x, y, w, h, u.dp(1.1), th.Helper.WithAlpha(0xe0))
		c.PopClip()
		return
	}
	is := minf(u.dp(32), h*0.6)
	c.DrawIcon(IconDoc, x+(w-is)/2, y+(h-is)/2, is, th.Muted.WithAlpha(0x90))
}

// homeRecent is the Recent Models card. It takes the room it is given: a list of cards with a small preview each (four in
// view, the rest scroll), a button when there is hardly any room. While the list is not on it is the suggestion (before
// the person chose) or the shortcuts (after they said no).
func (a *App) homeRecent(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	if a.S.RecentMode != "on" {
		if a.S.RecentMode == "off" && h >= u.dp(172) {
			a.homeKeys(x, y, w, h)
			return
		}
		a.homeRecentAskIn(x, y, w, h)
		return
	}
	a.askAt = time.Time{}
	by := a.hCard(x, y, w, h, "Recent Models", IconHistory)
	hh := u.dp(hHead)
	n := minInt(len(a.S.Recent), maxRecent)
	pad := u.dp(hIn)
	g := u.dp(hGap)

	// the header's right end: "Clear list" (shorter in a narrow card) and the count
	hf := u.F(5, 13)         // the font of the button
	right := x + w - u.dp(4) // the button's own margin brings its words in line with the card's other edges
	clearWord := "Clear list"
	cf := u.F(4, 12)
	count := plural(n, "model", "models")
	titleEnd := x + u.dp(hIn+23) + u.F(6, 13).Width("Recent Models") + u.dp(12)
	if right-(hf.Width(clearWord)+cf.Width(count)+u.dp(30)) < titleEnd {
		clearWord = "Clear"
	}
	if n > 0 {
		cw := hf.Width(clearWord) + u.dp(16)
		if u.Button("st-recent-clear", right-cw, y+u.dp(4), cw, hh-u.dp(7), clearWord, BtnText, nil, true) {
			a.clearRecent()
			return
		}
		right -= cw
		if right-cf.Width(count)-u.dp(6) > titleEnd {
			c.Text(cf, count, right-cf.Width(count)-u.dp(6), y+hh/2+(cf.Ascent-cf.Descent)/2, th.Muted)
		}
	}
	bx, bw := x+pad, w-2*pad
	by += pad
	bh := y + h - pad - by
	if n == 0 {
		f, sf := u.F(5, 14), u.F(4, 12.5)
		msg, sub := "No recent models yet", "Models you import or export show up here."
		c.Text(f, f.Fit(msg, bw), x+(w-minf(f.Width(msg), bw))/2, by+bh/2-u.dp(2), th.Text)
		if bh > u.dp(48) {
			c.Text(sf, sf.Fit(sub, bw), x+(w-minf(sf.Width(sub), bw))/2, by+bh/2+u.dp(6)+sf.Ascent, th.Muted)
		}
		return
	}

	// the cards: a small preview with the name beside it, sized so that four show comfortably; the rest scroll
	if bh < u.dp(84) {
		if u.Button("h-recent-open", bx, by, bw, minf(bh, u.dp(32)), "Show recent models ("+itoa(n)+")", BtnTonal, IconHistory, true) {
			a.openHomePop("recent")
		}
		return
	}
	cols := 1
	if bw >= u.dp(520) {
		cols = 2
	}
	cols = minInt(cols, n)
	cw := (bw - float32(cols-1)*g) / float32(cols)
	ch := clampf((bh-float32(recentShow-1)*g)/float32(recentShow), u.dp(recentCardMin), u.dp(recentCardMax))
	rows := (n + cols - 1) / cols
	content := float32(rows)*ch + float32(rows-1)*g
	if content > bh+1 {
		sw := u.dp(8) // room for the scroll bar
		cw = (bw - sw - float32(cols-1)*g) / float32(cols)
	}
	off := u.BeginScroll("home-recent", bx, by, bw, bh)
	a.rcView = imageRect(bx, by, bw, bh)
	defer func() { a.rcView = image.Rectangle{} }()
	for i := 0; i < n; i++ {
		ix := bx + float32(i%cols)*(cw+g)
		iy := by - off + float32(i/cols)*(ch+g)
		if iy+ch < by || iy > by+bh { // out of sight
			continue
		}
		if a.recentItem(i, a.S.Recent[i], ix, iy, cw, ch, false, "st-") {
			u.EndScroll("home-recent", bx, by, bw, bh, content)
			return
		}
	}
	u.EndScroll("home-recent", bx, by, bw, bh, content)
}

// homeKeys is the card in the place of Recent Models once the person has said no to it: the keys that do things in
// Forge (as they are set now), and a line to turn the list on after all.
func (a *App) homeKeys(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	by := a.hCard(x, y, w, h, "Shortcuts", IconKeys)
	hh := u.dp(hHead)
	in, g := u.dp(hIn), u.dp(hGap)
	bf := u.F(5, 13)
	cw := bf.Width("Customize") + u.dp(16)
	if u.Button("st-keys", x+w-u.dp(4)-cw, y+u.dp(4), cw, hh-u.dp(7), "Customize", BtnText, nil, true) {
		a.OpenShortcuts()
		return
	}

	// the line at the bottom: the list is off, and one button to turn it on
	sh := u.dp(keyStripH)
	sy := y + h - in - sh
	c.FillRoundRect(x+in, sy, w-2*in, sh, u.dp(6), th.Bg)
	tf := u.F(5, 13.5)
	onW := tf.Width("Turn on") + u.dp(28)
	if u.Button("st-rec-on", x+w-2*in-onW, sy+(sh-u.dp(28))/2, onW, u.dp(28), "Turn on", BtnFilled, nil, true) {
		a.SetRecentMode(true)
		a.showToast("Recent models is on. Models you import or export will appear here.", "", nil)
		return
	}
	// the heading alone, centered between the top and the bottom of the strip, the same room from its left edge as from the button's right
	textW := w - 4*in - onW - u.dp(8)
	c.Text(tf, tf.Fit("Recent models is off", textW), x+2*in, sy+sh/2+(tf.Ascent-tf.Descent)/2, th.Text)

	// the keys, a row each; they scroll when the card is short
	ly := by + u.dp(2)
	lh := sy - g - ly
	if lh < u.dp(keyRowH) {
		return
	}
	rowH := u.dp(keyRowH)
	n := len(shortcutDefs)
	if k := int(lh / rowH); float32(n)*rowH > lh+1 && k >= 1 { // too many for the card: the rows that show are whole ones
		rowH = lh / float32(k)
	}
	content := float32(n) * rowH
	left, right := x+in, x+w-in
	if content > lh+1 {
		right -= u.dp(6) // room for the scroll bar
	}
	off := u.BeginScroll("home-keys", x+1, ly, w-2, lh)
	kf, lab := u.F(5, 12), u.F(5, 13)
	for i, d := range shortcutDefs {
		ry := ly - off + float32(i)*rowH
		if ry+rowH < ly || ry > ly+lh {
			continue
		}
		if i > 0 {
			c.FillRectF(left, ry, right-left, 1, th.Stroke)
		}
		cy := ry + rowH/2
		parts := strings.Split(KeyText(a.shortcut(d.id)), "+")
		if parts[0] == "" {
			parts = nil
		}
		cr := right
		for k := len(parts) - 1; k >= 0; k-- {
			pw := kf.Width(parts[k]) + u.dp(14)
			ph := u.dp(22)
			c.FillRoundRect(cr-pw, cy-ph/2, pw, ph, u.dp(4), th.Stroke)
			c.FillRoundRect(cr-pw+1, cy-ph/2+1, pw-2, ph-2, u.dp(4)-1, th.Row)
			c.Text(kf, parts[k], cr-pw+(pw-kf.Width(parts[k]))/2, cy+(kf.Ascent-kf.Descent)/2, th.Text)
			cr -= pw + u.dp(4)
		}
		c.Text(lab, lab.Fit(d.label, cr-left-u.dp(4)), left, cy+(lab.Ascent-lab.Descent)/2, th.Body)
	}
	u.EndScroll("home-keys", x+1, ly, w-2, lh, content)
}

// homeRecentAskIn brings the suggestion in: after a beat it fades up and settles into place instead of being there from
// the first frame. It starts afresh each time Home comes on screen (or the list is turned off again).
func (a *App) homeRecentAskIn(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	k := float32(1)
	if a.animOn() && !u.In.Now.IsZero() {
		if a.askAt.IsZero() {
			a.askAt = u.In.Now
		}
		const delay, rise = 220 * time.Millisecond, 520 * time.Millisecond
		k = easeOutCubic(clamp01(float32(u.In.Now.Sub(a.askAt)-delay) / float32(rise)))
		if k < 1 {
			u.Wake(16 * time.Millisecond)
		}
	}
	if k >= 1 {
		a.homeRecentAsk(x, y, w, h)
		return
	}
	c.PushClip(image.Rect(round(x), round(y), round(x+w), round(y+h)))
	a.homeRecentAsk(x, y+(1-k)*u.dp(18), w, h)
	c.FillRectF(x, y, w, h, th.Bg.WithAlpha(uint8(255*(1-k))))
	c.PopClip()
}

// recentAskPanel is the suggestion as a quiet panel at the top of the card: a title, two short lines and two buttons.
// It returns false when the card is too short for it (the caller then uses a smaller form).
func (a *App) recentAskPanel(x, y, w, h, by float32) bool {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	title := "Keep track of your models"
	text := recentAskText
	if a.S.RecentMode == "off" {
		title = "Recent models is off"
		text = "Turn it on and Forge will show your imported and exported files here as small cards. Stored only on this computer."
	}
	side, top, in := u.dp(hIn), u.dp(hIn), u.dp(hIn)
	pw := minf(w-2*side, u.dp(440))
	tf, hf, bf := u.F(6, 15), u.F(4, 12.5), u.F(5, 13.5)
	bh := u.dp(32)
	para := u.ParaHeight(hf, text, pw-2*in, 1.3)
	ph := in + tf.Ascent + tf.Descent + u.dp(8) + para + u.dp(14) + bh + in
	if by+top+ph > y+h-u.dp(8) {
		return false
	}
	px, py := x+side, by+top
	c.FillRoundRect(px, py, pw, ph, u.dp(6), th.Bg)
	ty := py + in
	c.Text(tf, tf.Fit(title, pw-2*in), px+in, ty+tf.Ascent, th.Text)
	ty += tf.Ascent + tf.Descent + u.dp(8)
	u.Para(hf, text, px+in, ty, pw-2*in, th.Muted, 1.3)
	ty += para + u.dp(14)
	bw := pw - 2*in
	on := func() {
		a.SetRecentMode(true)
		a.showToast("Recent models is on. Models you import or export will appear here.", "", nil)
	}
	_ = bf
	if a.S.RecentMode == "" {
		gap := u.dp(8)
		noW := (bw - gap) / 2 // the two buttons are one width
		if u.Button("st-rec-off", px+in, ty, noW, bh, "No thanks", BtnTonal, nil, true) {
			a.SetRecentMode(false)
		}
		if u.Button("st-rec-on", px+in+noW+gap, ty, bw-noW-gap, bh, "Turn on", BtnFilled, nil, true) {
			on()
		}
		return true
	}
	if u.Button("st-rec-on", px+in, ty, bw, bh, "Turn on", BtnFilled, nil, true) {
		on()
	}
	return true
}

// homeRecentAsk is the Recent Models card while the list is not on: the question (first time) or an invitation.
func (a *App) homeRecentAsk(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	by := a.hCard(x, y, w, h, "Recent Models", IconHistory)
	if a.recentAskPanel(x, y, w, h, by) {
		return
	}
	pad := u.dp(14)
	bodyH := y + h - by - 2*pad
	title, long, short := "Show your recent models here?", recentAsk, "Preview cards of the files you import or export, kept on this computer only."
	mid := "Forge can remember the files you import or export and show them here as small preview cards, kept only on this computer. Turn it off any time."
	if a.S.RecentMode == "off" {
		title = "Recent models is off"
		long = "Turn it on and Forge will show the files you import or export here as small preview cards, with their counts and a line drawing of the shape. Nothing is kept until you do."
		short = "Turn it on to see your imported and exported files here as preview cards."
		mid = "Turn it on and Forge will show the files you import or export here as small preview cards, kept only on this computer."
	}
	tf, hf := u.F(6, 14), u.F(4, 12.5)
	bh := u.dp(32)
	tile := u.dp(40)
	type form struct {
		text string
		tile bool
	}
	pick := form{"", false}
	var tx, tw float32
	var textH float32
	forms := []form{{long, true}, {mid, false}, {short, false}, {"", false}}
	if w < u.dp(400) { // a narrow card (beside the Current model) has no tile, so the words get the room
		forms = forms[1:]
	}
	for _, f := range forms {
		fx, fw := x+pad, w-2*pad
		if f.tile {
			fx, fw = x+pad+tile+u.dp(12), w-2*pad-tile-u.dp(12)
		}
		th2 := tf.Ascent + tf.Descent
		if f.text != "" {
			th2 += u.dp(3) + u.ParaHeight(hf, f.text, fw, 1.25)
		}
		if f.tile {
			th2 = maxf(th2, tile)
		}
		if th2+u.dp(10)+bh <= bodyH || f.text == "" {
			pick, tx, tw, textH = f, fx, fw, th2
			break
		}
	}
	total := textH + u.dp(10) + bh
	ty := by + pad + maxf(0, (bodyH-total)/2)
	if pick.tile {
		u.Tile(x+pad, ty, tile, IconHistory, false)
	}
	c.Text(tf, tf.Fit(title, tw), tx, ty+tf.Ascent, th.Text)
	if pick.text != "" {
		u.Para(hf, pick.text, tx, ty+tf.Ascent+tf.Descent+u.dp(3), tw, th.Muted, 1.25)
	}
	ty += textH + u.dp(10)
	bf := u.F(5, 13.5)
	onW := maxf(bf.Width("Turn on"), bf.Width("No thanks")) + u.dp(36) // the two buttons are one width
	noW := onW
	bx := x + w - pad - onW
	if u.Button("st-rec-on", bx, ty, onW, bh, "Turn on", BtnFilled, nil, true) {
		a.SetRecentMode(true)
		a.showToast("Recent models is on. Models you import or export will appear here.", "", nil)
	}
	if a.S.RecentMode == "" && u.Button("st-rec-off", bx-u.dp(8)-noW, ty, noW, bh, "No thanks", BtnTonal, nil, true) {
		a.SetRecentMode(false)
	}
}

// ---------------------------------------------------------------- the page

func (a *App) drawHome(cx, cy, cw, ch float32) {
	a.runLoader()
	defer a.drawLoadOverlay(cx, cy, cw, ch)
	u := a.UI
	a.homeHeroBottom = 0
	pad, gap := u.dp(14), u.dp(10)
	if cw < u.dp(640) || ch < u.dp(420) {
		pad, gap = u.dp(10), u.dp(8)
	}
	W, H := cw-2*pad, ch-2*pad
	x0, y0 := cx+pad, cy+pad
	if W > u.dp(1320) {
		x0 += (W - u.dp(1320)) / 2
		W = u.dp(1320)
	}
	if H > u.dp(860) {
		H = u.dp(860)
	}

	// the left column: which cards, and in which form. Before a model exists it holds Start, Look & Feel, Help &
	// Community; once there is one, Start is gone and Look & Feel takes its room. Look & Feel and Help & Community show
	// their contents on the page for as long as the window has the room, and only then shrink to buttons.
	type plan struct {
		look, help int
		row        float32 // height of a Start row
	}
	plans := []plan{
		{lkAll, hpCard, hRowW}, {lkAll, hpTight, 44}, {lkAll, hpTight, 40}, {lkAll, hpBtn, 40},
		{lkCore, hpCard, hRowW}, {lkCore, hpTight, 44},
		{lkBtn, hpCard, hRowW}, {lkBtn, hpTight, 44}, {lkSlim, hpTight, 40},
	}
	started := a.S.Started
	rowH := u.dp(hRowW)
	leftW0 := clampf(W*0.30, maxf(u.dp(232), u.lookMinW()), u.dp(340))
	pick := -1
	zone := !started && W-leftW0-gap >= u.dp(600) // the drop zone in the middle takes over New Model and Import Model
	need := func(p plan) float32 {
		n := a.lookH(p.look) + a.helpH(p.help, leftW0) + gap
		if !started {
			if sh := a.startH(u.dp(p.row), zone); sh > 0 {
				n += sh + gap
			}
		}
		return n
	}
	// Look & Feel keeps all of its options for as long as it can: before it gives up a single row, Help & Community
	// slims down, and then becomes a button.
	for i, p := range plans {
		if need(p) <= H {
			pick = i
			break
		}
	}
	if pick < 0 || W < u.dp(500) {
		a.drawHomeStack(cx, cy, cw, ch)
		return
	}
	p := plans[pick]
	rowH = u.dp(p.row)
	top := y0
	a.homeHeroBottom = top - cy - u.dp(2)

	leftW := leftW0
	rx, rw := x0+leftW+gap, W-leftW-gap
	ly := top
	if !started {
		if sh := a.startH(rowH, zone); sh > 0 {
			a.homeStart(x0, ly, leftW, rowH, zone)
			ly += sh + gap
		}
	}
	a.homeLook(x0, ly, leftW, p.look)
	ly += a.lookH(p.look) + gap
	a.homeHelp(x0, ly, leftW, p.help)

	// the right column
	RH := y0 + H - top
	if rw < u.dp(600) {
		a.homeRightNarrow(rx, top, rw, RH, gap)
		return
	}
	a.homeRight(rx, top, rw, RH, gap)
}

// homeRightNarrow is the right column of a narrow window: Edit Mode, the open model as one thin row, Recent Models.
func (a *App) homeRightNarrow(rx, top, rw, RH, gap float32) {
	u := a.UI
	wantRow := a.editWant(rw, false) + gap + u.dp(44)
	minRow := a.editWant(rw, true) + gap + u.dp(44)
	want := a.recentWant(rw)
	row1 := clampf(RH-want-gap, minRow, wantRow)
	recentH := maxf(minf(want, RH-row1-gap), u.dp(44))
	modelH := u.dp(44)
	editH := row1 - gap - modelH
	a.homeEdit(rx, top, rw, editH)
	a.homeModelStrip(rx, top+editH+gap, rw, modelH)
	a.homeRecent(rx, top+row1+gap, rw, recentH)
}

// homeRight is the right column: Edit Mode across the top, then the Current model (or the drop zone) beside Recent Models.
func (a *App) homeRight(rx, top, rw, RH, gap float32) {
	u := a.UI
	started := a.S.Started
	wantRow := maxf(a.editWant(rw, false), u.dp(124))
	minRow := maxf(a.editWant(rw, true), u.dp(124))
	row1 := clampf(RH-gap-u.dp(345), minRow, wantRow) // what is under it (the Current model and Recent Models) keeps room for four recent cards
	a.homeEdit(rx, top, rw, row1)
	y2 := top + row1 + gap
	avail := top + RH - y2
	if rw >= u.dp(700) {
		mw := rw*0.6 - gap/2
		a.homeCurrent(rx, y2, mw, avail)
		a.homeRecent(rx+mw+gap, y2, rw-mw-gap, avail)
		return
	}
	recentH := clampf(a.recentWant(rw), u.dp(110), avail*0.42)
	mainH := avail - recentH - gap
	if mainH < a.homeMainMin(started) {
		mainH = minf(a.homeMainMin(started), avail-u.dp(44)-gap)
		recentH = avail - mainH - gap
	}
	a.homeCurrent(rx, y2, rw, mainH)
	a.homeRecent(rx, y2+mainH+gap, rw, recentH)
}

// drawHomeStack is Home in a window far smaller than Forge allows: one column that scrolls.
func (a *App) drawHomeStack(cx, cy, cw, ch float32) {
	u := a.UI
	pad, gap := u.dp(10), u.dp(8)
	w := cw - 2*pad
	off := u.BeginScroll("home", cx, cy, cw, ch)
	y := cy + pad - off
	begin := y
	if !a.S.Started { // Start first, while there is no model; it goes away once there is one
		a.homeStart(cx+pad, y, w, u.dp(46), false)
		y += a.startH(u.dp(46), false) + gap
	}
	eh := a.editWant(w, false)
	a.homeEdit(cx+pad, y, w, eh)
	y += eh + gap
	a.homeModelStrip(cx+pad, y, w, u.dp(44))
	y += u.dp(44) + gap
	rh := u.dp(hHead+1+20) + float32(minInt(len(a.S.Recent), 4))*u.dp(52)
	if a.S.RecentMode != "on" || len(a.S.Recent) == 0 {
		rh = u.dp(170)
	}
	a.homeRecent(cx+pad, y, w, rh)
	y += rh + gap
	a.homeLook(cx+pad, y, w, lkAll)
	y += a.lookH(lkAll) + gap
	a.homeHelp(cx+pad, y, w, hpCard)
	y += a.helpH(hpCard, w) + gap
	u.EndScroll("home", cx, cy, cw, ch, y-begin+2*pad)
}

// ---------------------------------------------------------------- the windows

// drawHomePop draws the open Home window: Look & Feel with every option, Help, the ways to contact the author, or
// the whole Recent Models list.
func (a *App) drawHomePop(W, H float32) {
	if a.hpop == "" {
		return
	}
	if a.scr != ScrHome || a.start.loading {
		a.hpop = ""
		return
	}
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	ask := a.dlg != nil // a question on top of the window (open an external site?): the window waits underneath
	u.inModal = !ask
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("hpop"))

	var title, sub string
	var ic *gfx.Icon
	var dw, bodyH float32
	pad := u.dp(22)
	switch a.hpop {
	case "look":
		title, sub, ic, dw = "Look & Feel", "Theme, accent color and the other ways to make Forge yours.", IconSliders, u.dp(420)
		bodyH = a.lookBodyH(lkAll)
	case "help":
		title, sub, ic, dw = "Help & Community", "The manual, what changed and how to reach us.", IconHelp, u.dp(380)
		bodyH = 5*u.dp(44) + u.dp(4)
	case "contact":
		title, sub, ic, dw = "Report a problem", "Bugs, glitches or ideas: reach the author through either of these. Crashes are listed under Help > Crash Reports.", IconReport, u.dp(460)
		bodyH = 2 * u.dp(64)
	default:
		title, sub, ic, dw = "Recent Models", "Click a model to open it again.", IconHistory, u.dp(500)
		bodyH = float32(len(a.S.Recent))*u.dp(54) + u.dp(46)
	}
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	iw := dw - 2*pad
	tf, mf := u.F(6, 18), u.F(4, 13.5)
	subW := iw - u.dp(44+14) - u.dp(30)
	subH := u.ParaHeight(mf, sub, subW, 1.3)
	headH := maxf(u.dp(44), tf.Ascent+tf.Descent+u.dp(3)+subH)
	dh := pad + headH + u.dp(14) + bodyH + pad - u.dp(6)
	if dh > H-u.dp(24) {
		dh = H - u.dp(24)
	}
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("hpop", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(44), ic, false)
	tx := dx + pad + u.dp(44) + u.dp(14)
	c.Text(tf, tf.Fit(title, subW), tx, y+tf.Ascent, th.Text)
	u.Para(mf, sub, tx, y+tf.Ascent+tf.Descent+u.dp(3), subW, th.Muted, 1.3)
	closed := a.hIconButton("hpop-close", dx+dw-pad-u.dp(26)+u.dp(4), y-u.dp(8), u.dp(26), IconClose, "Close", false, true)
	y += headH + u.dp(14)

	// the body, scrolling if the window is shorter than it
	viewH := dy + dh - pad + u.dp(6) - y
	off := u.BeginScroll("hpop", dx+pad, y, iw, viewH)
	by := y - off
	switch a.hpop {
	case "look":
		a.lookBody(dx+pad, by, iw, lkAll, "lp-")
	case "help":
		ry := by
		for _, r := range []hrow{
			{id: "hq-manual", title: "Manual Book", icon: IconBook, trail: IconChevron},
			{id: "hq-changes", title: "What's new", icon: IconHistory, trail: IconChevron},
			{id: "hq-report", title: "Report a problem", icon: IconReport, trail: IconChevron},
			a.discordRow("hq-discord"),
			a.githubRow("hq-github"),
		} {
			h := u.dp(40)
			c.FillRoundRect(dx+pad, ry+u.dp(2), iw, h, u.dp(5), th.Card)
			if a.hRow(r, dx+pad, ry+u.dp(2), iw, h) {
				a.helpDo("hp-" + strings.TrimPrefix(r.id, "hq-"))
			}
			ry += h + u.dp(4)
		}
	case "contact":
		a.drawContactRows("pc-", dx+pad, by, iw, u.dp(64), false)
	default:
		for i, e := range a.S.Recent {
			if a.recentItem(i, e, dx+pad, by+float32(i)*u.dp(54), iw, u.dp(48), false, "pr-") {
				break
			}
		}
		if len(a.S.Recent) > 0 {
			bf := u.F(5, 13)
			cw := bf.Width("Clear list") + u.dp(28)
			if u.Button("pr-clear", dx+pad+iw-cw, by+float32(len(a.S.Recent))*u.dp(54)+u.dp(4), cw, u.dp(30), "Clear list", BtnTonal, nil, true) {
				a.clearRecent()
				closed = true
			}
		}
	}
	u.EndScroll("hpop", dx+pad, y, iw, viewH, bodyH)
	c.PopClip()
	a.popEnd(fx)

	if ask {
		return
	}
	for _, k := range in.Keys {
		if k.Key == KeyEscape {
			closed = true
		}
	}
	inside := in.MX >= dx && in.MX < dx+dw && in.MY >= dy && in.MY < dy+dh
	if in.Pressed[0] && !inside {
		closed = true
	}
	if closed && a.hpop != "" {
		a.hpop = ""
	}
}
