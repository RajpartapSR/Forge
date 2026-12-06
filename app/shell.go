package app

import (
	"image"
	"strings"
	"time"

	"forge/gfx"
)

// Layout metrics of the shell (in dp).
const (
	topBarH   = 32
	statusBar = 24
	headerH   = 26
	seamGap   = 2
)

// ---------------------------------------------------------------- menus

type menuItem struct {
	label  string
	icon   *gfx.Icon
	act    func()
	sep    bool
	danger bool

	// an item that opens a short list of choices below it when clicked (the UI menu)
	key    string
	value  func() string // what is in use now, shown at the right of the item
	sub    []menuItem
	check  func() bool // a choice: whether it is the one in use
	accent string      // a choice that shows the swatch of this accent
}

type menuDef struct {
	label string
	items []menuItem
}

func (a *App) menuDefs() []menuDef {
	all := a.allMenus()
	if !a.S.Accepted {
		return all
	}
	// The UI menu belongs to the viewport screens: Home has the same choices in its Look & Feel card. Before the first
	// model exists File, Edit and Mesh have nothing to act on either, so only Help is shown.
	var keep []menuDef
	for _, d := range all {
		if d.label == "UI" && !a.viewportScreen() {
			continue
		}
		if !a.ready() && d.label != "Help" && d.label != "UI" {
			continue
		}
		if !a.ready() && d.label == "UI" {
			continue
		}
		keep = append(keep, d)
	}
	return keep
}

// viewportScreen says whether the screen showing is one of the editors with a viewport (Vertices, Faces, UV, Paint,
// Export). Those carry the workspace tabs and the UI menu; Home does neither.
func (a *App) viewportScreen() bool {
	switch a.scr {
	case ScrNodes, ScrTris, ScrUV, ScrPaint, ScrExport:
		return true
	}
	return false
}

// tabsShown says whether the workspace tabs are in the title bar: only while one of the editors (the viewport screens)
// is open. Home, the help pages (Change Logs, Manual Book and the rest) and the setup have none.
func (a *App) tabsShown() bool { return a.ready() && a.isViewport() }

// isViewport says whether the current screen is one of the editors with a viewport.
func (a *App) isViewport() bool {
	switch a.scr {
	case ScrNodes, ScrTris, ScrUV, ScrPaint, ScrExport:
		return true
	}
	return false
}

func (a *App) allMenus() []menuDef {
	return []menuDef{
		{"File", append([]menuItem{
			{label: "Import Model...", icon: IconFolder, act: a.pickModel},
			{label: "Reference Image...", icon: IconEye, act: a.pickReference},
			{label: "Watermark", icon: IconDoc, act: a.OpenWatermark},
			{sep: true},
			{label: "Export", icon: IconExport, act: func() { a.go_(ScrExport) }},
			{label: "Save Forge Project...", icon: IconLayers, act: a.exportProject},
		}, a.recentMenu()...)},
		{"Edit", []menuItem{
			{label: "Undo   Ctrl+Z", icon: IconUndo, act: a.undo},
			{label: "Redo   Ctrl+Y", icon: IconRedo, act: a.redo},
			{sep: true},
			{label: "Select All   Ctrl+A", icon: IconBox, act: a.selectAll},
			{label: "Deselect   Esc", icon: IconClose, act: a.deselect},
			{label: "Invert Selection", icon: IconSwap, act: a.invertSelection},
			{label: "Select Linked" + a.keyHint("linked"), icon: IconNodes, act: a.selectLinked},
			{sep: true},
			{label: "Hide Selected" + a.keyHint("hide"), icon: IconEyeOff, act: func() { a.hideSelection(false) }},
			{label: "Hide Unselected" + a.keyHint("hide-others"), icon: IconEyeOff, act: func() { a.hideSelection(true) }},
			{label: "Reveal Hidden" + a.keyHint("reveal"), icon: IconEye, act: a.revealAll},
			{sep: true},
			{label: "Save Snapshot", icon: IconHistory, act: func() { a.saveSnapshot("") }},
			{label: "Command Palette" + a.keyHint("palette"), icon: IconSearch, act: a.OpenPalette},
			{label: "Keyboard Shortcuts", icon: IconSearch, act: a.OpenShortcuts},
			{sep: true},
			{label: "Grow Selection", icon: IconNodes, act: func() { a.growSelection(true) }},
			{label: "Shrink Selection", icon: IconNodes, act: func() { a.growSelection(false) }},
			{label: "Select Boundary", icon: IconNodes, act: a.selectBoundary},
		}},
		{"Mesh", []menuItem{
			{label: "Frame All", icon: IconFrame, act: a.frameAll},
			{label: "Frame Selected", icon: IconFrame, act: a.frameSelected},
			{label: "Mesh Health", icon: IconShield, act: a.OpenHealth},
			{label: "Symmetry", icon: IconSwap, key: "sym", value: func() string { return map[bool]string{true: "On", false: "Off"}[a.sym.On] },
				sub: []menuItem{
					{label: "On", key: "on", check: func() bool { return a.sym.On }, act: func() { a.SetSymmetry(true) }},
					{label: "Off", key: "off", check: func() bool { return !a.sym.On }, act: func() { a.SetSymmetry(false) }},
				}},
			{label: "Subdivide Faces", icon: IconTri, act: a.toolSubdivide},
			{label: "Split Edge", icon: IconTri, act: a.toolSplitEdge},
			{label: "Fill Holes", icon: IconTri, act: a.toolFillHoles},
			{label: "Clean View" + a.keyHint("clean"), icon: IconEye, act: a.toggleClean},
			{sep: true},
			{label: "Flip X / Y", icon: IconSwap, act: func() { a.flipAxes(0, 1, "X and Y") }},
			{label: "Flip X / Z", icon: IconSwap, act: func() { a.flipAxes(0, 2, "X and Z") }},
			{label: "Flatten Z", icon: IconZero, act: a.killZ},
			{sep: true},
			{label: "Delete All", icon: IconTrash, act: a.confirmClear, danger: true},
		}},
		{"UI", a.uiMenuItems()},
		{"Help", []menuItem{
			{label: "Manual Book", icon: IconHelp, act: func() { a.openInfo(ScrManual) }},
			{label: "File Formats", icon: IconLayers, act: func() { a.openInfo(ScrFormats) }},
			{label: "Change Logs", icon: IconHistory, act: func() { a.openInfo(ScrChanges) }},
			{label: "Crash Reports", icon: IconWarning, act: func() { a.openInfo(ScrCrash) }},
			{label: "About Us", icon: IconInfo, act: func() { a.openInfo(ScrAbout) }},
			{sep: true},
			{label: "Privacy Policy", icon: IconShield, act: func() { a.openInfo(ScrPrivacy) }},
			{label: "Terms of Use", icon: IconDoc, act: func() { a.openInfo(ScrTerms) }},
			{label: "License & Branding", icon: IconDoc, act: func() { a.openInfo(ScrLicense) }},
			{label: "Open-Source Notices", icon: IconDoc, act: func() { a.openInfo(ScrNotices) }},
		}},
	}
}

// uiMenuItems are the entries of the UI menu: Theme and Accent Color, each opening its own short list.
func (a *App) uiMenuItems() []menuItem {
	themes := []struct{ key, label string }{{"light", "Light"}, {"dark", "Dark"}, {"auto", "System Settings"}}
	var th, ac []menuItem
	for _, t := range themes {
		t := t
		th = append(th, menuItem{label: t.label, key: t.key,
			check: func() bool { return a.S.Theme == t.key }, act: func() { a.SetThemeMode(t.key) }})
	}
	for _, d := range accentDefs {
		d := d
		ac = append(ac, menuItem{label: d.Name, key: d.ID, accent: d.ID,
			check: func() bool { return a.S.Accent == d.ID }, act: func() { a.SetAccent(d.ID) }})
	}
	onOff := func(get func() bool, set func(bool)) []menuItem {
		return []menuItem{
			{label: "On", key: "on", check: get, act: func() { set(true) }},
			{label: "Off", key: "off", check: func() bool { return !get() }, act: func() { set(false) }},
		}
	}
	yn := func(v bool) string {
		if v {
			return "On"
		}
		return "Off"
	}
	return []menuItem{
		{label: "Theme", icon: IconContrast, key: "theme", value: a.themeLabel, sub: th},
		{label: "Accent Color", icon: IconBrush, key: "accent", value: func() string { return accentByID(a.S.Accent).Name }, sub: ac},
		{sep: true},
		{label: "Transition Animations", icon: IconMove, key: "anim", value: func() string { return yn(a.animOn()) },
			sub: onOff(a.animOn, a.SetAnimations)},
		{label: "Transition Line", icon: IconLine, key: "fxline", value: func() string { return yn(a.S.FxLine) },
			sub: onOff(func() bool { return a.S.FxLine }, a.SetTransitionLine)},
		{label: "Recent Models", icon: IconHistory, key: "recents", value: func() string { return yn(a.recentOn()) },
			sub: onOff(a.recentOn, a.SetRecentMode)},
	}
}

func (a *App) flipAxes(i, j int, name string) {
	a.M.SwapAxes(i, j)
	a.showToast(name+" swapped. Press Undo or run it again to restore it.", "", nil)
}

// frameAll refits the viewport of every editor to the mesh.
func (a *App) frameAll() {
	a.nodes.fit = true
	a.tris.fit = true
	a.uv.fit = true
	a.p3.fit = true
	a.exp.fitOnOpen = true
}

// frameSelected zooms the open editor's views to the selected vertices, or to the vertices of the selected faces.
func (a *App) frameSelected() {
	var ids []int
	switch {
	case a.scr == ScrNodes:
		ids = a.nodes.set.ids()
	case a.scr == ScrTris && !a.tris.build:
		a.M.Lock()
		seen := map[int]bool{}
		for k := range a.tris.set {
			if t := a.M.Triangles[k]; t != nil {
				for _, v := range t.IDs {
					if !seen[v] {
						seen[v] = true
						ids = append(ids, v)
					}
				}
			}
		}
		a.M.Unlock()
	default:
		a.showToast("Open Vertices or Faces and select something to frame.", "", nil)
		return
	}
	if len(ids) == 0 {
		a.showToast("Select a vertex or a face first. Frame All shows the whole mesh.", "", nil)
		return
	}
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	if !a.quad {
		cv.frameIDs = ids
		return
	}
	for _, p := range a.quadPanes {
		if p != nil {
			p.frameIDs = ids
		}
	}
}

// ---------------------------------------------------------------- editor headers

// hbar lays out the buttons of an editor header from left to right. When the buttons do not fit
// in one row they continue on a second row, so no tool is ever cut off.
type hbar struct {
	u       *UI
	x, y, w float32
	cx      float32
	compact bool // narrow header: buttons show only their icon
	dry     bool // measuring only: nothing is drawn and no button reports a click
	row     int  // the row being laid out (0 is the first)
	pendSep bool // a separator waits until the next button shows whether it starts a new row
	sepX    float32
}

func (hb *hbar) rowStart() float32 { return hb.x + hb.u.dp(8) }

// beginHeader paints the header strip of an editor and returns its layout state.
func (u *UI) beginHeader(x, y, w float32) *hbar { return u.beginHeaderRows(x, y, w, 1) }

// beginHeaderRows paints a header strip that is rows buttons-rows tall.
func (u *UI) beginHeaderRows(x, y, w float32, rows int) *hbar {
	h := u.dp(headerH) * float32(rows)
	u.C.FillRectF(x, y, w, h, u.Th.Bg)
	u.C.FillRectF(x, y+h-1, w, 1, u.Th.Seam)
	for i := 1; i < rows; i++ {
		u.C.FillRectF(x+u.dp(6), y+u.dp(headerH)*float32(i), w-u.dp(12), 1, u.Th.Seam.WithAlpha(0x60))
	}
	return &hbar{u: u, x: x, y: y, w: w, cx: x + u.dp(8), compact: w < u.dp(470)}
}

// dryHeader measures a header without drawing it: run the same button code on it, then read rows().
func (u *UI) dryHeader(x, y, w float32) *hbar {
	return &hbar{u: u, x: x, y: y, w: w, cx: x + u.dp(8), compact: w < u.dp(470), dry: true}
}

// rows is how many rows of buttons the header needed.
func (hb *hbar) rows() int { return hb.row + 1 }

// title draws the editor icon and name.
func (hb *hbar) title(ic *gfx.Icon, s string) {
	u := hb.u
	h := u.dp(headerH)
	is := u.dp(16)
	f := u.F(6, 13)
	if ic != nil {
		if !hb.dry {
			u.C.DrawIcon(ic, hb.cx, hb.y+(h-is)/2, is, u.Th.PillText)
		}
		hb.cx += is + u.dp(6)
	}
	if !hb.dry {
		u.C.Text(f, s, hb.cx, hb.y+h/2+(f.Ascent-f.Descent)/2, u.Th.Text)
	}
	hb.cx += f.Width(s) + u.dp(10)
}

// crumb draws the icon and name of where you are as part of the window's own navigation: quiet and neutral, so the
// page's own heading below is what stands out.
func (hb *hbar) crumb(ic *gfx.Icon, s string) {
	u := hb.u
	h := u.dp(headerH)
	is := u.dp(16)
	f := u.F(5, 13)
	if ic != nil {
		if !hb.dry {
			u.C.DrawIcon(ic, hb.cx, hb.y+(h-is)/2, is, u.Th.Muted)
		}
		hb.cx += is + u.dp(6)
	}
	if !hb.dry {
		u.C.Text(f, s, hb.cx, hb.y+h/2+(f.Ascent-f.Descent)/2, u.Th.Body)
	}
	hb.cx += f.Width(s) + u.dp(10)
}

// heading draws the icon and name of the page itself, in the text colors (the installer, whose pages have no larger
// heading of their own).
func (hb *hbar) heading(ic *gfx.Icon, s string) {
	u := hb.u
	h := u.dp(headerH)
	f := u.F(6, 13.5)
	if ic != nil {
		is := u.dp(16)
		if !hb.dry {
			u.C.DrawIcon(ic, hb.cx, hb.y+(h-is)/2, is, u.Th.Muted)
		}
		hb.cx += is + u.dp(8)
	}
	if !hb.dry {
		u.C.Text(f, s, hb.cx, hb.y+h/2+(f.Ascent-f.Descent)/2, u.Th.Text)
	}
	hb.cx += f.Width(s) + u.dp(10)
}

func (hb *hbar) sep() {
	if hb.cx <= hb.rowStart()+1 {
		return // nothing to separate at the start of a row
	}
	hb.pendSep, hb.sepX = true, hb.cx
	hb.cx += hb.u.dp(9)
}

// fitLabels reports whether the buttons with these labels (all with an icon) fit in what is left of the header
// with their labels showing. When they do not, the caller switches the rest of the header to icons only.
func (hb *hbar) fitLabels(labels ...string) bool {
	u := hb.u
	f := u.F(5, 12.5)
	need := float32(0)
	for _, l := range labels {
		need += u.dp(14) + u.dp(15) + u.dp(6) + f.Width(l) + u.dp(5)
	}
	return hb.cx+need <= hb.x+hb.w-u.dp(6)
}

// button draws a header button; active buttons are shown pressed in (toggles).
// btnW is how wide a header button is.
func (hb *hbar) btnW(label string, ic *gfx.Icon) float32 {
	u := hb.u
	f := u.F(5, 12.5)
	w := u.dp(14)
	if ic != nil {
		w += u.dp(15)
	}
	if !hb.compact || ic == nil {
		w += f.Width(label)
		if ic != nil {
			w += u.dp(6)
		}
	}
	return w
}

// keep moves to the next row unless a group of buttons this wide fits in what is left of this one,
// so a group such as the four view buttons is never split.
func (hb *hbar) keep(w float32) {
	if hb.cx+w > hb.x+hb.w-hb.u.dp(4) && hb.cx > hb.rowStart()+1 {
		hb.row++
		hb.cx = hb.rowStart()
		hb.pendSep = false
	}
}

// button draws a header button; active buttons are shown pressed in (toggles).
func (hb *hbar) button(id, label string, ic *gfx.Icon, active, enabled bool) bool {
	u, th := hb.u, hb.u.Th
	h := u.dp(headerH) - u.dp(6)
	f := u.F(5, 12.5)
	is := u.dp(15)
	showLabel := !hb.compact || ic == nil
	w := hb.btnW(label, ic)
	if hb.cx+w > hb.x+hb.w-u.dp(4) && hb.cx > hb.rowStart()+1 { // no room left: continue on the next row
		hb.row++
		hb.cx = hb.rowStart()
		hb.pendSep = false
	}
	if hb.pendSep {
		if !hb.dry {
			hh := u.dp(headerH)
			u.C.FillRectF(hb.sepX, hb.y+float32(hb.row)*hh+u.dp(5), 1, hh-u.dp(10), u.Th.Seam)
		}
		hb.pendSep = false
	}
	if hb.dry {
		hb.cx += w + u.dp(5)
		return false
	}
	y := hb.y + float32(hb.row)*u.dp(headerH) + u.dp(3)
	hover, down, clicked := u.behave(id, hb.cx, y, w, h, enabled)
	bg, fg := th.Row.Mix(th.Header, 0.45), th.Text
	switch {
	case !enabled:
		bg, fg = th.Row.Mix(th.Header, 0.75), th.Muted.WithAlpha(0xa0)
	case active:
		bg, fg = th.Accent, th.OnAccent
		if hover {
			bg = th.Accent.Mix(gfx.RGB(0xffffff), 0.12)
		}
	case down:
		bg, fg = th.Accent, th.OnAccent
	case hover:
		bg = th.Row
	}
	u.C.FillRoundRect(hb.cx, y, w, h, u.dp(4), bg)
	tx := hb.cx + u.dp(7)
	if ic != nil {
		u.C.DrawIcon(ic, tx, y+(h-is)/2, is, fg)
		tx += is + u.dp(6)
	}
	if showLabel {
		u.C.Text(f, label, tx, y+h/2+(f.Ascent-f.Descent)/2, fg)
	}
	if hover && !showLabel {
		u.Tooltip(label)
	}
	hb.cx += w + u.dp(5)
	return clicked
}

// ---------------------------------------------------------------- shell

type navItem struct {
	scr   Screen
	label string
	icon  *gfx.Icon
}

var navItems = []navItem{
	{ScrHome, "Home", IconHome},
	{ScrNodes, "Vertices", IconNodes},
	{ScrTris, "Faces", IconTri},
	{ScrUV, "UV", IconGrid},
	{ScrPaint, "Paint", IconBrush},
	{ScrExport, "Export", IconExport},
}

func (a *App) isInfo() bool {
	switch a.scr {
	case ScrManual, ScrChanges, ScrAbout, ScrPrivacy, ScrTerms, ScrNotices, ScrCrash, ScrFormats, ScrLicense:
		return true
	}
	return false
}

var infoTitles = map[Screen]string{ScrManual: "Manual Book", ScrChanges: "Change Logs", ScrAbout: "About Us", ScrPrivacy: "Privacy Policy", ScrTerms: "Terms of Use", ScrNotices: "Open-Source Notices", ScrCrash: "Crash Reports", ScrFormats: "File Formats", ScrLicense: "License & Branding"}

func (a *App) drawShell(W, H float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	top := u.dp(topBarH)
	stat := u.dp(statusBar)
	if !a.S.Accepted || !a.ready() { // a page opened from the Welcome steps, or Home before the first model: nothing to count yet, so no status bar either
		stat = 0
	}
	gap := u.dp(seamGap)

	a.drawTopBar(W, top)

	// editors sit on a dark seam color so the gaps between them read as thin lines
	c.FillRectF(0, top, W, H-top-stat, th.Seam)
	if !a.S.FxLine { // no line under the title bar: the gap above the page takes the bar's color
		c.FillRectF(0, top, W, gap, th.Header)
	}
	cx, cy, cw, ch := gap, top+gap, W-2*gap, H-top-stat-2*gap
	if a.scr != ScrHome {
		a.askAt = time.Time{} // the suggestion on Home comes in afresh next time
	}

	c.PushClip(image.Rect(round(cx), round(cy), round(cx+cw), round(cy+ch)))
	switch {
	case a.isInfo():
		a.drawInfoPage(cx, cy, cw, ch)
	case a.scr == ScrHome:
		a.drawHomePage(cx, cy, cw, ch)
	case a.scr == ScrNodes:
		a.drawNodes(cx, cy, cw, ch)
	case a.scr == ScrTris:
		a.drawTris(cx, cy, cw, ch)
	case a.scr == ScrUV:
		a.drawUV(cx, cy, cw, ch)
	case a.scr == ScrPaint:
		a.drawPaint(cx, cy, cw, ch)
	case a.scr == ScrExport:
		a.drawExport(cx, cy, cw, ch)
	}
	c.PopClip()

	if stat > 0 {
		a.drawStatusBar(0, H-stat, W, stat)
	}
	a.drawScreenFx(cx, cy, cw, ch)
}

// drawTopBar paints the title bar of the window: the Forge mark and name, the menus, the workspace tabs and, at the
// right end, the window's own Minimize, Maximize and Close buttons (caption.go).
func (a *App) drawTopBar(W, top float32) {
	c, th := a.UI.C, a.UI.Th
	c.FillRectF(0, 0, W, top, th.Header)
	if a.S.FxLine { // the dividing line is part of the Transition line setting: off, the bar runs into the page
		c.FillRectF(0, top-1, W, 1, th.Seam)
	}
	a.drawTopBarContent(W, top, th.Text, false)
}

// drawBareBar puts the mark, the name and the window buttons on a page that has no bar of its own (the Welcome
// steps): they sit straight on the page color.
func (a *App) drawBareBar(W float32) {
	a.drawTopBarContent(W, a.UI.dp(topBarH), a.UI.Th.Text, true)
}

// drawSplashBar does the same over the opening film, whose colors change: the ink follows what is behind it. The
// intro hides the app's input, so the bar is given the real one.
func (a *App) drawSplashBar(W float32, real *Input) {
	u, c := a.UI, a.UI.C
	saved := u.In
	u.In = real
	defer func() { u.In = saved }()
	ink := u.Th.Text
	if !c.Skip {
		var lum float64
		n := 0
		for _, x := range []int{int(u.dp(40)), c.Width() / 2, c.Width() - int(u.dp(60))} {
			if x < 0 || x >= c.Width() {
				continue
			}
			o := 2*c.Img.Stride + x*4
			lum += relLuminance(gfx.Color{R: c.Img.Pix[o], G: c.Img.Pix[o+1], B: c.Img.Pix[o+2]})
			n++
		}
		if n > 0 && lum/float64(n) < 0.35 {
			ink = white
		} else if n > 0 {
			ink = gfx.RGB(0x1b1b1f)
		}
	}
	a.drawTopBarContent(W, u.dp(topBarH), ink, true)
}

// drawTopBarContent draws what sits on the title bar, on whatever the bar is painted with. Before the Welcome
// steps are done there is nothing to navigate to, so it holds only the mark, the name and the window buttons.
func (a *App) drawTopBarContent(W, top float32, ink gfx.Color, bare bool) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	type tier struct {
		name     bool
		icons    bool
		mpad     float32 // space round a menu name
		tab      float32 // width of an icon tab
		narrowBt bool
	}
	tiers := []tier{{true, false, 20, 0, false}, {true, true, 20, 38, false}, {false, true, 16, 34, false}, {false, true, 12, 28, true}}
	mf, tf := u.F(5, 13), u.F(5, 13)
	defs := a.menuDefs()
	if bare || !a.S.Accepted {
		defs = nil
	}
	measure := func(t tier) (need, menus, tabs float32) {
		brand := u.dp(10 + 18 + 8)
		if t.name {
			brand += u.dp(8) + u.F(6, 13.5).Width("Forge")
		}
		for _, d := range defs {
			menus += mf.Width(d.label) + u.dp(t.mpad) + u.dp(2)
		}
		if len(defs) > 0 && a.tabsShown() {
			for _, it := range navItems {
				if t.icons {
					tabs += u.dp(t.tab) + u.dp(2)
				} else {
					tabs += tf.Width(it.label) + u.dp(46) + u.dp(2)
				}
			}
			need = brand + menus + u.dp(16) + tabs + u.dp(16)
		} else {
			need = brand
		}
		need += 3 * u.capBtnW(t.narrowBt)
		return
	}
	t := tiers[len(tiers)-1]
	for _, cand := range tiers {
		if need, _, _ := measure(cand); need <= W {
			t = cand
			break
		}
	}
	_, _, tabsW := measure(t)
	btnL := u.drawCaptionButtons(W, top, captionOpts{maxBtn: true, ink: ink, narrow: t.narrowBt})
	brandName := ""
	if t.name {
		brandName = "Forge"
	}
	x := u.drawBrand(0, top, brandName, ink)
	if len(defs) == 0 {
		return
	}

	// menus
	for i, d := range defs {
		w := mf.Width(d.label) + u.dp(t.mpad)
		bh := top - u.dp(8)
		by := (top - bh) / 2
		open := a.menuOpen && a.menu == i
		hover, down, clicked := u.behave("menu-"+d.label, x, by, w, bh, true)
		u.markNoDrag(x, 0, w, top)
		switch {
		case open:
			c.FillRoundRect(x, by, w, bh, u.dp(4), th.Accent)
		case down:
			c.FillRoundRect(x, by, w, bh, u.dp(4), th.Row)
		case hover:
			c.FillRoundRect(x, by, w, bh, u.dp(4), th.Row.Mix(th.Header, 0.4))
		}
		col := th.Text
		if open {
			col = th.OnAccent
		}
		c.Text(mf, d.label, x+u.dp(t.mpad)/2, top/2+(mf.Ascent-mf.Descent)/2, col)
		if i < len(a.menuX) {
			a.menuX[i], a.menuW[i] = x, w
		}
		if clicked {
			a.menuOpen, a.menu, a.menuSub = true, i, ""
		}
		x += w + u.dp(2)
	}
	menusEnd := x
	if !a.tabsShown() { // Home and the start screen: the choices are on the page itself
		return
	}

	// workspace tabs: centered in the window when there is room, otherwise between the menus and the window buttons
	tabW := func(it navItem) float32 {
		if t.icons {
			return u.dp(t.tab)
		}
		return tf.Width(it.label) + u.dp(46)
	}
	tx := (W - tabsW) / 2
	if lim := btnL - u.dp(16) - tabsW; tx > lim {
		tx = lim
	}
	if lim := menusEnd + u.dp(16); tx < lim {
		tx = lim
	}
	th2 := top - u.dp(5)
	ty := top - th2 // tabs hang from the bottom edge of the bar like workspace tabs
	for _, it := range navItems {
		w := tabW(it)
		sel := a.scr == it.scr
		hover, down, clicked := u.behave("tab"+it.label, tx, ty, w, th2, true)
		u.markNoDrag(tx, 0, w, top)
		if sel {
			c.FillRoundRect(tx, ty, w, th2+u.dp(6), u.dp(5), th.TabActive)
		} else if hover || down {
			c.FillRoundRect(tx, ty, w, th2+u.dp(6), u.dp(5), th.TabHover)
		}
		col := th.Muted
		if sel {
			col = th.Text
		} else if hover {
			col = th.Body
		}
		is := u.dp(16)
		if t.icons {
			c.DrawIcon(it.icon, tx+(w-is)/2, ty+(th2-is)/2-u.dp(1), is, col)
			if hover {
				u.Tooltip(it.label)
			}
		} else {
			c.DrawIcon(it.icon, tx+u.dp(12), ty+(th2-is)/2-u.dp(1), is, col)
			c.Text(tf, it.label, tx+u.dp(34), ty+th2/2+(tf.Ascent-tf.Descent)/2-u.dp(1), col)
		}
		if clicked {
			a.go_(it.scr)
		}
		tx += w + u.dp(2)
	}
}

// drawStatusBar shows key hints on the left and the mesh statistics on the right.
func (a *App) drawStatusBar(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	c.FillRectF(x, y, w, h, th.Header)
	c.FillRectF(x, y, w, 1, th.Seam)

	n, t := a.M.Counts()
	f := u.F(4, 12)
	right := "Forge " + a.Version
	rw := f.Width(right)
	by := y + h/2 + (f.Ascent-f.Descent)/2 + 0.5
	c.Text(f, right, x+w-rw-u.dp(10), by, th.Muted)
	stats := "Vertices " + itoa(n) + "   Faces " + itoa(t)
	sw := f.Width(stats)
	sx := x + w - rw - u.dp(10) - u.dp(16) - sw
	c.Text(f, stats, sx, by, th.Body)

	type hint struct{ key, label string }
	var hints []hint
	switch {
	case a.scr == ScrManual:
		hints = []hint{{"Wheel", "Scroll"}, {"Left / Right", "Chapter"}, {"PgUp / PgDn", "Page"}}
	case a.isInfo():
		hints = []hint{{"Wheel", "Scroll"}}
	case a.scr == ScrNodes:
		hints = []hint{{"LMB", "Select / Move"}, {"RMB", a.panWord()}, {"Wheel", "Zoom"}, {"Del", "Delete"}, {"Arrows", "Nudge"}}
	case a.scr == ScrTris:
		hints = []hint{{"LMB", "Select"}, {"RMB", a.panWord()}, {"Wheel", "Zoom"}, {"Del", "Delete"}}
	case a.scr == ScrPaint:
		hints = []hint{{"LMB", "Paint"}, {"RMB", a.panWord()}, {"Wheel", "Zoom"}}
	case a.scr == ScrUV && a.paintOn():
		hints = []hint{{"LMB", "Paint"}, {"RMB", a.panWord()}, {"Wheel", "Zoom"}}
	case a.scr == ScrUV:
		hints = []hint{{"LMB", "Select / Move"}, {"RMB", a.panWord()}, {"Wheel", "Zoom"}, {"Arrows", "Nudge"}, {"L", "Linked"}}
	case a.scr == ScrExport:
		hints = []hint{{"RMB", "Pan"}, {"Wheel", "Zoom"}}
	default:
		hints = []hint{{"Drop", "Import a file"}}
	}
	hx := x + u.dp(10)
	kf := u.F(6, 10.5)
	for _, hnt := range hints {
		kw := kf.Width(hnt.key) + u.dp(10)
		lw := f.Width(hnt.label)
		if hx+kw+lw+u.dp(20) > sx-u.dp(12) {
			break
		}
		kh := h - u.dp(8)
		c.FillRoundRect(hx, y+(h-kh)/2, kw, kh, u.dp(3), th.KeyCap)
		c.Text(kf, hnt.key, hx+u.dp(5), by-0.5, th.Body)
		c.Text(f, hnt.label, hx+kw+u.dp(6), by, th.Muted)
		hx += kw + u.dp(6) + lw + u.dp(16)
	}
}

// drawPageFrame paints a plain page (Home, documents): a region with its header; returns the body rectangle.
func (a *App) drawPageHeader(cx, cy, cw, ch float32, title string, ic *gfx.Icon, back bool) (bx, by, bw, bh float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	c.FillRectF(cx, cy, cw, ch, th.Bg)
	hb := u.beginHeader(cx, cy, cw)
	if back {
		if u.IconButton("back", hb.cx-u.dp(2), cy+u.dp(2), u.dp(headerH)-u.dp(4), IconBack, th.Text) {
			a.goBack()
		}
		hb.cx += u.dp(headerH)
	}
	hb.crumb(ic, title)
	hh := u.dp(headerH)
	return cx, cy + hh, cw, ch - hh
}

func (a *App) goBack() {
	target := ScrHome
	if n := len(a.back); n > 0 {
		target = a.back[n-1]
		a.back = a.back[:n-1]
	}
	a.fxRequest(a.scr, target)
	a.scr = target
	a.infoUntil = time.Time{}
	a.UI.ScrollTo("info", 0)
}

func (a *App) drawInfoPage(cx, cy, cw, ch float32) {
	title := infoTitles[a.scr]
	icon := map[Screen]*gfx.Icon{ScrManual: IconHelp, ScrChanges: IconHistory, ScrAbout: IconInfo, ScrPrivacy: IconShield, ScrTerms: IconDoc, ScrNotices: IconDoc, ScrCrash: IconWarning, ScrFormats: IconLayers, ScrLicense: IconDoc}[a.scr]
	head := "Help  >  " + title
	if !a.S.Accepted {
		head = title // opened from the Welcome steps: there is no Help menu behind it yet
	}
	bx, by, bw, bh := a.drawPageHeader(cx, cy, cw, ch, head, icon, true)
	c := a.UI.C
	c.PushClip(image.Rect(round(bx), round(by), round(bx+bw), round(by+bh)))
	defer c.PopClip()
	if a.UI.In.Now.Before(a.infoUntil) {
		a.loaderShown = true
		a.drawPageLoader(bx, by, bw, bh)
		return
	}
	switch a.scr {
	case ScrManual:
		a.drawManual(bx, by, bw, bh)
	case ScrChanges:
		a.drawChanges(bx, by, bw, bh)
	case ScrAbout:
		a.drawAbout(bx, by, bw, bh)
	case ScrPrivacy:
		a.drawPrivacy(bx, by, bw, bh)
	case ScrTerms:
		a.drawTerms(bx, by, bw, bh)
	case ScrNotices:
		a.drawNotices(bx, by, bw, bh)
	case ScrCrash:
		a.drawCrash(bx, by, bw, bh)
	case ScrFormats:
		a.drawFormats(bx, by, bw, bh)
	case ScrLicense:
		a.drawLicense(bx, by, bw, bh)
	}
}

func (a *App) drawHomePage(cx, cy, cw, ch float32) {
	// Home has no header strip of its own: the page starts right under the title bar
	a.UI.C.FillRectF(cx, cy, cw, ch, a.UI.Th.Bg)
	bx, by, bw, bh := cx, cy, cw, ch
	a.UI.C.PushClip(image.Rect(round(bx), round(by), round(bx+bw), round(by+bh)))
	a.drawHome(bx, by, bw, bh)
	if !a.animOn() {
		a.start.reveal = time.Time{}
	}
	if r := a.start.reveal; !r.IsZero() { // what comes after the loading screen fades in below the banner
		u, th := a.UI, a.UI.Th
		k := float32(u.In.Now.Sub(r)) / float32(loadRise)
		if k < 1 {
			top := by + a.homeHeroBottom
			a.UI.C.FillRectF(bx, top, bw, by+bh-top, th.Bg.WithAlpha(uint8(255*(1-easeOutCubic(k*1.3)))))
			u.Wake(16 * time.Millisecond)
		} else {
			a.start.reveal = time.Time{}
		}
	}
	a.UI.C.PopClip()
}

// ---------------------------------------------------------------- drop-down menus

func (a *App) drawMenuDropdown(W, H float32) {
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	defs := a.menuDefs()
	if !a.menuOpen || a.menu < 0 || a.menu >= len(defs) {
		a.menuOpen = false
		return
	}
	u.inModal = true
	defer func() { u.inModal = false }()
	top := u.dp(topBarH)

	// hovering another menu title while one is open switches to it; clicking the open one closes it
	overHeader := false
	for i := range defs {
		if u.Over(a.menuX[i], u.dp(4), a.menuW[i], top-u.dp(8)) {
			overHeader = true
			if in.Pressed[0] && a.menu == i {
				a.menuOpen = false
				return
			}
			if a.menu != i {
				a.menuSub = ""
			}
			a.menu = i
		}
	}
	d := defs[a.menu]
	f := u.F(5, 13)
	ih, sh, subH := u.dp(26), u.dp(9), u.dp(25)

	// the rows: the items, and under an item that was clicked open, its choices
	type row struct {
		it  menuItem
		sub bool
		id  string
	}
	var rows []row
	for i, it := range d.items {
		rows = append(rows, row{it, false, "mi-" + d.label + itoa(i)})
		if len(it.sub) > 0 && a.menuSub == it.key {
			for _, s := range it.sub {
				rows = append(rows, row{s, true, "ui-" + it.key + "-" + s.key})
			}
		}
	}
	mw := u.dp(200)
	mh := u.dp(8)
	for _, r := range rows {
		it := r.it
		switch {
		case it.sep:
			mh += sh
			continue
		case r.sub:
			mh += subH
			if w := f.Width(it.label) + u.dp(38+22+34); w > mw {
				mw = w
			}
		default:
			mh += ih
			w := f.Width(it.label) + u.dp(64)
			if it.value != nil {
				w = f.Width(it.label) + f.Width(it.value()) + u.dp(38+28+36)
			}
			if w > mw {
				mw = w
			}
		}
	}
	mx, my := a.menuX[a.menu], top-u.dp(1)
	if mx+mw > W-u.dp(4) {
		mx = W - u.dp(4) - mw
	}
	defer a.popEnd(a.popBegin("menu", mx, my, mw+4, mh+5)) // the list fades in and settles into place
	c.FillRoundRect(mx-1, my, mw+4, mh+5, u.dp(6), th.Shadow)
	c.FillRoundRect(mx, my, mw, mh, u.dp(5), th.Seam)
	c.FillRoundRect(mx+1, my+1, mw-2, mh-2, u.dp(4), th.Dialog)

	// a quiet tint behind the open list so it reads as belonging to its item
	{
		y := my + u.dp(4)
		start, end := float32(-1), float32(0)
		for _, r := range rows {
			h := ih
			if r.it.sep {
				h = sh
			} else if r.sub {
				h = subH
				if start < 0 {
					start = y
				}
				end = y + h
			}
			y += h
		}
		if start >= 0 {
			c.FillRoundRect(mx+u.dp(4), start, mw-u.dp(8), end-start, u.dp(4), th.Row.Mix(th.Dialog, 0.55))
		}
	}

	y := my + u.dp(4)
	for _, r := range rows {
		it := r.it
		if it.sep {
			c.FillRectF(mx+u.dp(6), y+sh/2, mw-u.dp(12), 1, th.Stroke)
			y += sh
			continue
		}
		h := ih
		if r.sub {
			h = subH
		}
		hover, _, clicked := u.behave(r.id, mx+u.dp(4), y, mw-u.dp(8), h, true)
		col := th.Text
		if it.danger {
			col = th.Danger
		}
		if hover {
			c.FillRoundRect(mx+u.dp(4), y, mw-u.dp(8), h, u.dp(3), th.Accent)
			col = th.OnAccent
		}
		cy := y + h/2
		if r.sub {
			lx := mx + u.dp(38)
			if it.accent != "" {
				ad := accentByID(it.accent)
				sw := ad.Light
				if th.Dark {
					sw = ad.Dark
				}
				c.FillCircle(lx+u.dp(6), cy, u.dp(6.5), col.WithAlpha(0xd0)) // a ring that shows on the highlight too
				c.FillCircle(lx+u.dp(6), cy, u.dp(5), sw)
				lx += u.dp(22)
			}
			c.Text(f, it.label, lx, cy+(f.Ascent-f.Descent)/2, col)
			if it.check != nil && it.check() {
				is := u.dp(15)
				c.DrawIcon(IconCheck, mx+mw-u.dp(12)-is, cy-is/2, is, col)
			}
		} else {
			if it.icon != nil {
				c.DrawIcon(it.icon, mx+u.dp(12), y+(h-u.dp(16))/2, u.dp(16), col)
			}
			c.Text(f, it.label, mx+u.dp(38), cy+(f.Ascent-f.Descent)/2, col)
			if len(it.sub) > 0 {
				is := u.dp(16)
				ic := IconChevron
				if a.menuSub == it.key {
					ic = IconChevronDown
				}
				c.DrawIcon(ic, mx+mw-u.dp(10)-is, cy-is/2, is, col)
				vcol := th.Muted
				if hover {
					vcol = th.OnAccent
				} else if a.menuSub == it.key {
					vcol = th.AccentText
				}
				v := it.value()
				c.Text(f, v, mx+mw-u.dp(10)-is-u.dp(8)-f.Width(v), cy+(f.Ascent-f.Descent)/2, vcol)
			}
		}
		if clicked {
			switch {
			case len(it.sub) > 0: // open or close its list; the menu stays
				if a.menuSub == it.key {
					a.menuSub = ""
				} else {
					a.menuSub = it.key
				}
				u.Wake(16 * time.Millisecond)
			case r.sub: // a choice: apply it and keep the menu open so the choices can be compared
				it.act()
			default:
				a.menuOpen = false
				it.act()
				return
			}
		}
		y += h
	}
	if in.Pressed[0] && !overHeader && !u.Over(mx, my, mw, mh) {
		a.menuOpen = false
	}
	for _, k := range in.Keys {
		if k.Key == KeyEscape {
			a.menuOpen = false
		}
	}
}

var _ = strings.ToUpper

// ScreenName names the current screen (used by the preview tests).
func (a *App) ScreenName() string {
	switch a.scr {
	case ScrWelcome:
		return "welcome"
	case ScrHome:
		return "home"
	case ScrNodes:
		return "nodes"
	case ScrTris:
		return "tris"
	case ScrUV:
		return "uv"
	case ScrPaint:
		return "paint"
	case ScrExport:
		return "export"
	case ScrManual:
		return "manual"
	case ScrChanges:
		return "changes"
	case ScrAbout:
		return "about"
	case ScrPrivacy:
		return "privacy"
	case ScrTerms:
		return "terms"
	case ScrCrash:
		return "crashes"
	case ScrFormats:
		return "formats"
	case ScrLicense:
		return "license"
	}
	return "notices"
}

// OpenScreen switches to one of the main workspaces by name (used by the preview tests).
func (a *App) OpenScreen(name string) {
	info := map[string]Screen{"manual": ScrManual, "changes": ScrChanges, "about": ScrAbout, "privacy": ScrPrivacy, "terms": ScrTerms, "notices": ScrNotices, "crashes": ScrCrash, "formats": ScrFormats, "license": ScrLicense}
	if scr, ok := info[strings.ToLower(name)]; ok {
		a.openInfo(scr)
		return
	}
	for _, it := range navItems {
		if strings.EqualFold(it.label, name) {
			a.go_(it.scr)
		}
	}
}

// MenuLabels lists the items of a top menu by name (used by the preview tests).
func (a *App) MenuLabels(menu string) []string {
	var out []string
	for _, m := range a.allMenus() {
		if m.label != menu {
			continue
		}
		for _, it := range m.items {
			if !it.sep {
				out = append(out, it.label)
			}
		}
	}
	return out
}
