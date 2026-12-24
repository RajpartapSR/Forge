package app

import (
	"strings"

	"forge/gfx"
)

// The look of the Properties panels, shared by every editor: a tab rail down the left edge, a header with a search
// box, section cards that say what is inside them when they are closed, joined X / Y / Z fields, and choices drawn as
// one joined row. Every editor still builds its sections with a.panel(key, ...); this file decides where they show.

const (
	propRailW  = 34 // dp: the tab rail
	propFootH  = 24 // dp: the hint bar under the sections
	propHintTx = "Ctrl + click a header to collapse others"
)

// propTab is one tab of the rail.
type propTab struct {
	id, name string
	icon     *gfx.Icon
	bottom   bool // pinned to the bottom of the rail
}

// panelSum is what a section's header says on its right: a few words, or an accent badge such as #30.
type panelSum struct {
	text  string
	badge bool
}

// panelTog is a switch in a section's header (Proportional Editing).
type panelTog struct {
	id  string
	on  *bool
	key string // the key that toggles it, shown as a small chip
}

// panelSumFor says what the header of the section shows on its right (call before the section is drawn).
func (a *App) panelSumFor(key, text string, badge bool) {
	if a.psum == nil {
		a.psum = map[string]panelSum{}
	}
	a.psum[key] = panelSum{text, badge}
}

// panelTogFor puts a switch in the header of the section.
func (a *App) panelTogFor(key, id string, on *bool, keyHint string) {
	if a.ptog == nil {
		a.ptog = map[string]panelTog{}
	}
	a.ptog[key] = panelTog{id, on, keyHint}
}

var (
	tabItem  = propTab{"item", "Item", IconSliders, false}
	tabTools = propTab{"tools", "Tools", IconWrench, false}
	tabParts = propTab{"parts", "Parts", IconLayers, false}
	tabMat   = propTab{"mat", "Material", IconRing, false}
	tabRef   = propTab{"ref", "Reference Image", IconImage, false}
	tabTips  = propTab{"tips", "Tips", IconInfo, true}
)

// propTabs lists the tabs of the editor that is open (none for Export, which has a single list).
func (a *App) propTabs() []propTab {
	switch a.scr {
	case ScrNodes, ScrTris:
		return []propTab{tabItem, tabTools, tabParts, tabMat, tabRef, tabTips}
	case ScrUV:
		return []propTab{{"map", "Map", IconGrid, false}, {"edit", "Edit", IconMove, false}, {"paint", "Paint", IconPencil, false},
			{"picture", "Picture", IconImage, false}, tabTips}
	case ScrPaint:
		return []propTab{{"brush", "Brush", IconPencil, false}, {"picture", "Picture", IconImage, false}, tabTips}
	}
	return nil
}

// propKeyTab says which tab a section lives on.
var propKeyTab = map[string]string{
	"nodes-active": "item", "tris-active": "item", "proportional": "item", "tool-xform": "item",
	"tool-mesh": "tools", "tool-edge": "tools", "tool-sel": "tools", "tool-measure": "tools", "tool-sym": "tools", "tool-links": "tools",
	"tool-guides": "tools",
	"tool-cloth":  "tools",
	"tool-snap":   "tools", "tool-add": "tools",
	"parts": "parts", "materials": "mat", "reference": "ref",
	"nodes-tips": "tips", "tris-tips": "tips", "uv-tips": "tips", "paint-tips": "tips",
	"uv-scope": "map", "materials-uv": "map", "uv-project": "map", "uv-unwrap": "map",
	"uv-transform": "edit", "uv-paint": "paint", "uv-picture": "picture",
	"paint-info": "brush", "p3-paint": "brush", "p3-picture": "picture",
}

// propTabNow is the tab that is open in the editor that is open.
func (a *App) propTabNow() string {
	tabs := a.propTabs()
	if len(tabs) == 0 {
		return ""
	}
	if id := a.propTabSel[a.scr]; id != "" {
		for _, t := range tabs {
			if t.id == id {
				return id
			}
		}
	}
	return tabs[0].id
}

// SetPropsTab opens a tab of the Properties panel (the tests use it).
func (a *App) SetPropsTab(id string) { a.setPropTab(id) }

func (a *App) setPropTab(id string) {
	if a.propTabSel == nil {
		a.propTabSel = map[Screen]string{}
	}
	a.propTabSel[a.scr] = id
	a.propSearch = ""
}

// PropsTab is the open tab of the Properties panel ("" when the editor has none).
func (a *App) PropsTab() string { return a.propTabNow() }

// SetPropsAllTabs makes the Properties panel list the sections of every tab at once (the tests use it, so a control
// can be reached without switching tabs first).
func (a *App) SetPropsAllTabs(on bool) { a.propAllTabs = on }

// showPanel says whether the section is drawn now: it is on the open tab, or it matches what is typed in the search
// box. The layout of the tests shows them all.
func (a *App) showPanel(key, title string) bool {
	if a.propAllTabs {
		return true
	}
	if q := strings.ToLower(strings.TrimSpace(a.propSearch)); q != "" {
		return strings.Contains(strings.ToLower(title), q)
	}
	t := propKeyTab[key]
	if t == "" || len(a.propTabs()) < 2 {
		return true
	}
	return t == a.propTabNow()
}

// searching reports whether the search box has text in it.
func (a *App) searching() bool { return strings.TrimSpace(a.propSearch) != "" }

// panelVisible says whether the section is on screen right now (open, and on the open tab).
func (a *App) panelVisible(key string) bool {
	if !*a.panelState(key, false) {
		return false
	}
	return a.propAllTabs || a.searching() || propKeyTab[key] == "" || len(a.propTabs()) < 2 || propKeyTab[key] == a.propTabNow()
}

// ---------------------------------------------------------------- the region: header, rail, footer

// propsRegion paints the Properties panel's background, header, tab rail and hint bar and returns the rect the
// sections scroll in.
func (a *App) propsRegion(x, y, w, h float32, title string) (bx, by, bw, bh float32) {
	u, th := a.UI, a.UI.Th
	if a.propsAnim { // gliding: the open layout, cut off at the width the panel has now
		a.UI.C.PushClip(imageRect(x, y, w, h))
		a.propsClip = true
		if a.propsFullW > w {
			w = a.propsFullW
		}
	}
	tabs := a.propTabs()
	u.C.FillRectF(x, y, w, h, th.Bg)
	hh := u.dp(headerH)
	u.C.FillRectF(x, y, w, hh, th.Header)
	u.C.FillRectF(x, y+hh-1, w, 1, th.Seam)
	if a.propsRailOn { // shrunk: the arrow that brings the panel back and the column of tab icons
		bs := minf(u.dp(26), w-u.dp(6))
		if u.IconButton("props-expand", x+(w-bs)/2, y+(hh-bs)/2, bs, IconChevronLeft, th.Text) {
			a.expandProps()
		}
		if u.Over(x, y, w, hh) {
			u.Tooltip("Show Properties")
		}
		a.propRail(x, y+hh, w, h-hh, a.railTabs(tabs))
		a.propsVeilR, a.propsVeilSet = [4]float32{x, y + hh, w, h - hh}, true
		return x + w, y + hh, 0, 0
	}
	rail := float32(0)
	if len(tabs) > 1 {
		rail = u.dp(propRailW)
	}
	foot := float32(0)
	if len(tabs) > 0 {
		foot = u.dp(propFootH)
	}

	a.propsVeilR, a.propsVeilSet = [4]float32{x, y + hh, w, h - hh - foot}, true

	// header: the name, what is open, and the search box
	f := u.F(6, 13)
	is := u.dp(16)
	u.C.DrawIcon(IconSliders, x+u.dp(8), y+(hh-is)/2, is, th.PillText)
	tx := x + u.dp(8) + is + u.dp(6)
	base := y + hh/2 + (f.Ascent-f.Descent)/2
	u.Text(f, title, tx, base, th.Text)
	tx += f.Width(title) + u.dp(6)
	if len(tabs) > 1 && !a.searching() {
		cf := u.F(4, 12.5)
		for _, t := range tabs {
			if t.id == a.propTabNow() {
				u.Text(cf, "· "+t.name, tx, y+hh/2+(cf.Ascent-cf.Descent)/2, th.Muted)
				tx += cf.Width("· "+t.name) + u.dp(6)
			}
		}
	}
	// the arrow at the right end shrinks the panel to its icons
	cb := hh - u.dp(6)
	cbx := x + w - cb - u.dp(4)
	// the only way to close the panel, so it is drawn as a button with its own edge, in the text color
	u.C.FillRoundRect(cbx, y+u.dp(3), cb, cb, u.dp(4), th.Stroke)
	u.C.FillRoundRect(cbx+1, y+u.dp(3)+1, cb-2, cb-2, u.dp(4)-1, th.Row.Mix(th.Header, 0.4))
	if u.IconButton("props-collapse", cbx, y+u.dp(3), cb, IconChevron, th.Text) {
		a.collapseProps()
	}
	if u.Over(cbx, y+u.dp(3), cb, cb) {
		u.Tooltip("Hide Properties (icons stay)")
	}
	if len(tabs) > 0 {
		sw := minf(u.dp(124), cbx-tx-u.dp(10))
		if sw > u.dp(70) {
			a.propSearchBox(cbx-sw-u.dp(4), y+u.dp(3), sw, hh-u.dp(6))
		}
	}

	if rail > 0 {
		a.propRail(x, y+hh, rail, h-hh, tabs)
	}
	if foot > 0 {
		fy := y + h - foot
		u.C.FillRectF(x+rail, fy, w-rail, foot, th.Header)
		u.C.FillRectF(x+rail, fy, w-rail, 1, th.Seam)
		cf := u.F(4, 12)
		u.C.DrawIcon(IconInfo, x+rail+u.dp(8), fy+(foot-u.dp(14))/2, u.dp(14), th.Muted)
		u.Text(cf, cf.Fit(propHintTx, w-rail-u.dp(34)), x+rail+u.dp(28), fy+foot/2+(cf.Ascent-cf.Descent)/2, th.Muted)
	}
	return x + rail, y + hh, w - rail, h - hh - foot
}

// propsEnd ends what propsRegion started while the panel glides; the editors call it when they are done with the panel.
func (a *App) propsEnd() {
	a.propsVeil()
	if a.propsClip {
		a.propsClip = false
		a.UI.C.PopClip()
	}
}

// propSearchBox is the search field in the header. Typing in it lists the sections whose names match, whichever tab
// they are on.
func (a *App) propSearchBox(x, y, w, h float32) {
	u, th := a.UI, a.UI.Th
	u.C.FillRoundRect(x, y, w, h, u.dp(4), th.Stroke)
	u.C.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(4)-1, th.Field)
	is := u.dp(14)
	u.C.DrawIcon(IconSearch, x+u.dp(5), y+(h-is)/2, is, th.Muted)
	cw := float32(0)
	if a.propSearch != "" {
		cw = h
		if u.IconButton("props-search-x", x+w-h, y, h, IconClose, th.Muted) {
			a.propSearch = ""
			u.focus = ""
		}
	}
	u.note("props-search", x, y, w, h)
	u.TextField("props-search", x+is+u.dp(6), y+1, w-is-u.dp(6)-cw-1, h-2, &a.propSearch, TextOpts{Hint: "Search", Bare: true, MaxLen: 40})
}

// railTabs are the icons the shrunk panel shows: the editor's tabs, or one Properties icon for an editor without tabs
// (Export).
func (a *App) railTabs(tabs []propTab) []propTab {
	if len(tabs) > 0 {
		return tabs
	}
	return []propTab{{"props", "Properties", IconSliders, false}}
}

// propRail draws the column of tab icons.
func (a *App) propRail(x, y, w, h float32, tabs []propTab) {
	u, th := a.UI, a.UI.Th
	u.C.FillRectF(x, y, w, h, th.Bg.Mix(th.Seam, 0.35))
	u.C.FillRectF(x+w-1, y, 1, h, th.Seam)
	sz := u.dp(30)
	top, bot := y+u.dp(6), y+h-u.dp(6)-sz
	cur := a.propTabNow()
	for _, t := range tabs {
		ty := top
		if t.bottom {
			ty = bot
			u.C.FillRectF(x+u.dp(8), ty-u.dp(5), w-u.dp(16), 1, th.Seam)
		} else {
			top += sz + u.dp(2)
		}
		tx := x + (w-1-sz)/2
		hover, down, clicked := u.behave("ptab-"+t.id, tx, ty, sz, sz, true)
		on := t.id == cur && !a.searching()
		if on {
			u.C.FillRoundRect(tx, ty, sz, sz, u.dp(4), th.Row.Mix(th.Bg, 0.45))
		} else if hover || down {
			u.C.FillRoundRect(tx, ty, sz, sz, u.dp(4), th.Row.Mix(th.Bg, 0.7))
		}
		col := th.Muted
		if on {
			col = th.Accent
		} else if hover {
			col = th.Text
		}
		is := u.dp(18)
		u.C.DrawIcon(t.icon, tx+(sz-is)/2, ty+(sz-is)/2, is, col)
		if hover {
			u.Tooltip(t.name)
		}
		if clicked {
			if t.id != "props" {
				a.setPropTab(t.id)
			}
			a.expandProps()
		}
	}
}

// ---------------------------------------------------------------- section cards

// cardHeader draws the header of a section and handles its clicks. It returns the header height.
func (a *App) cardHeader(id, key string, x, y, w float32, title string, open *bool) float32 {
	u, th := a.UI, a.UI.Th
	sum := a.psum[key]
	tog, hasTog := a.ptog[key]
	// a header that carries a switch is a little taller, so the switch has air above and below it
	h := u.dp(26)
	if hasTog {
		h = u.dp(32)
	}
	cf := u.F(4, 12)
	bf := u.F(5, 12)
	// the switch is the same size as the others in the app, centered in the header with the same room on its right as
	// the text of a header has
	pad := u.dp(10)
	sh := u.dp(16)
	sw := u.dp(30)
	// what the right side holds, and how wide it is
	right := float32(0)
	var chip string
	switch {
	case hasTog:
		right = sw + pad + u.dp(8)
		if tog.key != "" {
			chip = tog.key
			right += bf.Width(chip) + u.dp(18)
		}
	case sum.text != "" && sum.badge:
		right = bf.Width(sum.text) + u.dp(14) + u.dp(14)
	case sum.text != "":
		right = minf(cf.Width(sum.text), w*0.4) + u.dp(18)
	}
	// the name of the section comes first: when it would not fit whole beside what is on the right, the right gives way
	// (the key letter beside a switch, then a summary) instead of the name being cut short
	nameW := u.F(6, 13).Width(title) + u.dp(4)
	if right > 0 && nameW > w-u.dp(34)-right {
		if hasTog {
			right = sw + pad + u.dp(8)
			chip = ""
		} else {
			right = 0
			sum = panelSum{}
		}
	}
	// a switch in the header gets the mouse before the bar does
	togHit := false
	if hasTog {
		_, _, togHit = u.behave(tog.id, x+w-pad-sw-u.dp(3), y+(h-sh)/2-u.dp(3), sw+u.dp(6), sh+u.dp(6), true)
	}
	hover, down, clicked := u.behave(id, x, y, w, h, true)
	bg := th.PanelHead
	if down {
		bg = bg.Mix(th.Row, 0.6)
	} else if hover {
		bg = bg.Mix(th.Row, 0.35)
	}
	u.C.FillRoundRect(x, y, w, h, u.dp(4), th.Stroke)
	u.C.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(4)-1, bg)
	ic := IconChevron
	if *open {
		ic = IconExpand
	}
	is := u.dp(16)
	u.C.DrawIcon(ic, x+u.dp(6), y+(h-is)/2, is, th.Muted)
	f := u.F(6, 13)
	u.C.Text(f, f.Fit(title, w-u.dp(34)-right), x+u.dp(26), y+h/2+(f.Ascent-f.Descent)/2, th.Text)
	switch {
	case hasTog:
		sx := x + w - pad - sw
		u.drawSwitch(sx, y+(h-sh)/2, sw, sh, *tog.on)
		if chip != "" {
			cw := bf.Width(chip) + u.dp(10)
			cx := sx - u.dp(8) - cw
			u.C.FillRoundRect(cx, y+(h-u.dp(18))/2, cw, u.dp(18), u.dp(4), th.Stroke)
			u.C.FillRoundRect(cx+1, y+(h-u.dp(18))/2+1, cw-2, u.dp(18)-2, u.dp(4)-1, th.KeyCap)
			u.Text(bf, chip, cx+u.dp(5), y+h/2+(bf.Ascent-bf.Descent)/2, th.Muted)
		}
	case sum.text != "" && sum.badge:
		bw := bf.Width(sum.text) + u.dp(14)
		bx := x + w - u.dp(8) - bw
		u.C.FillRoundRect(bx, y+(h-u.dp(17))/2, bw, u.dp(17), u.dp(8.5), th.PillBg)
		u.Text(bf, sum.text, bx+u.dp(7), y+h/2+(bf.Ascent-bf.Descent)/2, th.PillText)
	case sum.text != "":
		s := cf.Fit(sum.text, w*0.4)
		u.Text(cf, s, x+w-u.dp(10)-cf.Width(s), y+h/2+(cf.Ascent-cf.Descent)/2, th.Muted)
	}
	if togHit {
		*tog.on = !*tog.on
	}
	if clicked && !togHit {
		if u.In.Ctrl {
			for k, p := range a.panels {
				if k != key && !strings.HasPrefix(k, "doc-") {
					*p = false
				}
			}
			*open = true
		} else {
			*open = !*open
		}
	}
	return h
}

// drawSwitch paints an on / off switch.
func (u *UI) drawSwitch(x, y, w, h float32, on bool) {
	th := u.Th
	track := th.Field
	edge := th.Stroke
	knob := th.Muted
	if on {
		track, edge, knob = th.Accent, th.Accent, th.OnAccent
		if th.Dark {
			knob = gfx.RGB(0xffffff)
		}
	}
	u.C.FillRoundRect(x, y, w, h, h/2, edge)
	u.C.FillRoundRect(x+1, y+1, w-2, h-2, h/2-1, track)
	d := h - u.dp(6)
	kx := x + u.dp(3)
	if on {
		kx = x + w - u.dp(3) - d
	}
	u.C.FillCircle(kx+d/2, y+h/2, d/2, knob)
}

// Switch is an on / off switch with a label to its left; it returns true when it was flipped.
func (u *UI) Switch(id string, x, y, w, h float32, label string, on *bool) bool {
	f := u.F(5, 13)
	hover, _, clicked := u.behave(id, x, y, w, h, true)
	_ = hover
	if clicked {
		*on = !*on
	}
	u.Text(f, f.Fit(label, w-u.dp(44)), x, y+h/2+(f.Ascent-f.Descent)/2, u.Th.Body)
	sw, sh := u.dp(30), u.dp(16)
	u.drawSwitch(x+w-sw, y+(h-sh)/2, sw, sh, *on)
	return clicked
}

// ---------------------------------------------------------------- choices as one joined row

// labelAxisColor is the color of the axis a label names ("X", "Rotate Y", "Z"), or no color.
func (u *UI) labelAxisColor(label string) (gfx.Color, bool) {
	if label == "" {
		return gfx.Color{}, false
	}
	if label != "X" && label != "Y" && label != "Z" && !strings.HasPrefix(label, "Rotate ") {
		return gfx.Color{}, false
	}
	switch label[len(label)-1] {
	case 'X':
		return u.Th.AxisX, true
	case 'Y':
		return u.Th.AxisY, true
	case 'Z':
		return u.Th.AxisZ, true
	}
	return gfx.Color{}, false
}

// Segments draws labels as one joined row of buttons and returns the one clicked (-1 for none). cur is the one
// that shows as chosen (-1 when they are plain actions). The widgets are named id0, id1, ...
func (u *UI) Segments(id string, x, y, w, h float32, labels []string, cur int, enabled bool) int {
	th := u.Th
	n := len(labels)
	if n == 0 {
		return -1
	}
	r := u.dp(6)
	u.C.FillRoundRect(x, y, w, h, r, th.Stroke)
	sw := (w - 2) / float32(n)
	got := -1
	f := u.F(5, 13)
	short := false // a row of "Rotate X / Y / Z" that does not fit shows the axes alone, all of them
	for _, l := range labels {
		if strings.HasPrefix(l, "Rotate ") && f.Width(l) > sw-u.dp(8)-u.dp(12) {
			short = true
		}
	}
	// the segments are one width; when a name would be tight in that width the segments follow their names instead, each
	// with the same room round it
	edge := make([]float32, n+1)
	for i := range edge {
		edge[i] = x + 1 + float32(i)*sw
	}
	need := make([]float32, n)
	var sum float32
	tight := false
	for i, l := range labels {
		need[i] = f.Width(l) + u.dp(20)
		sum += need[i]
		if need[i] > sw && !strings.HasPrefix(l, "Rotate ") && len(l) > 1 {
			tight = true
		}
	}
	if tight && sum <= w-2 {
		extra := (w - 2 - sum) / float32(n)
		for i := range labels {
			edge[i+1] = edge[i] + need[i] + extra
		}
	}
	for i, l := range labels {
		sx, ex := edge[i], edge[i+1]
		hover, down, clicked := u.behave(id+itoa(i), sx, y, ex-sx, h, enabled)
		bg, fg := th.Row, th.Text
		switch {
		case !enabled:
			bg, fg = th.Row.Mix(th.Card, 0.55), th.Muted.WithAlpha(0xa0)
		case i == cur:
			bg, fg = th.Accent, th.OnAccent
			if down {
				bg = th.AccentPressed
			}
		case down:
			bg = th.Accent
			fg = th.OnAccent
		case hover:
			bg = th.RowPressed
		}
		// each segment is a plain rectangle, except that the ends are rounded like the frame around them
		gap := float32(1)
		if i == n-1 {
			gap = 0
		}
		rin := maxf(r-1, 0)
		u.C.PushClip(roundRectOf(sx, y+1, ex-sx-gap, h-2))
		switch {
		case n == 1:
			u.C.FillRoundRect(sx, y+1, ex-sx, h-2, rin, bg)
		case i == 0:
			u.C.FillRoundRect(sx, y+1, ex-sx+2*rin, h-2, rin, bg)
		case i == n-1:
			u.C.FillRoundRect(sx-2*rin, y+1, ex-sx+2*rin, h-2, rin, bg)
		default:
			u.C.FillRectF(sx, y+1, ex-sx-gap, h-2, bg)
		}
		u.C.PopClip()
		dot, hasDot := u.labelAxisColor(l)
		label := l
		if hasDot {
			label = l[len(l)-1:]
			if strings.HasPrefix(l, "Rotate ") {
				label = l // keep the full name: "Rotate X"
			}
		}
		ds := float32(0)
		if hasDot {
			ds = u.dp(12)
		}
		if short && strings.HasPrefix(l, "Rotate ") {
			label = l[len(l)-1:] // too narrow for "Rotate X": the axis alone in every segment of the row
		}
		tw := f.Width(label)
		lab := f.Fit(label, ex-sx-u.dp(8)-ds)
		tw = f.Width(lab)
		tx := sx + (ex-sx-tw-ds)/2
		if hasDot {
			c := dot
			if i == cur {
				c = th.OnAccent
			}
			u.C.FillCircle(tx+u.dp(3), y+h/2, u.dp(3), c)
		}
		u.C.Text(f, lab, tx+ds, y+h/2+(f.Ascent-f.Descent)/2, fg)
		if clicked {
			got = i
		}
	}
	return got
}

// ---------------------------------------------------------------- joined fields

// axisBlock draws the box that holds n joined rows (X / Y / Z) and returns the height of one row. Draw the rows
// with axisField, one under the other, starting at y.
func (a *App) axisBlock(x, y, w float32, n int) float32 {
	u, th := a.UI, a.UI.Th
	rh := u.dp(propFieldH)
	u.C.FillRoundRect(x, y, w, rh*float32(n), u.dp(4), th.Stroke)
	return rh
}

// axisField is one row of an axisBlock: the axis color on the left edge, its name inside the box and the number
// against the right edge. It reports a change like TextField does.
func (a *App) axisField(x, y, w float32, i, n int, label, id string, val *string, o TextOpts, bar gfx.Color) bool {
	u, th := a.UI, a.UI.Th
	rh := u.dp(propFieldH)
	fy := y + float32(i)*rh
	u.note("field:"+id, x, fy, w, rh)
	o.Flat, o.Right, o.Label, o.Bar = true, true, label, bar
	if i == 0 {
		o.Round |= RoundTop
	}
	if i == n-1 {
		o.Round |= RoundBottom
	}
	u.C.PushClip(roundRectOf(x+1, y+1, w-2, rh*float32(n)-2))
	ch := u.TextField(id, x+1, fy+b2fl(i == 0), w-2, rh-b2fl(i == 0)-1, val, o)
	if i < n-1 {
		u.C.FillRectF(x+1, fy+rh-1, w-2, 1, th.Stroke)
	}
	u.C.PopClip()
	return ch
}

func b2fl(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// framePanelBtn is the small "Frame" button of the Active Vertex and Active Face sections: it zooms in on the
// selection like Mesh > Frame Selected.
func (a *App) framePanelBtn(id string, x, y, w, h float32) {
	u := a.UI
	if u.Button(id, x, y, w, h, "Frame", BtnTonal, IconFrame, true) {
		a.frameSelected()
	}
}

// nudgeHint draws the line under the position boxes: how to nudge with the keys, and the Frame button.
func (a *App) nudgeHint(x, y, w float32, enabled bool) float32 {
	u, th := a.UI, a.UI.Th
	h := u.dp(26)
	cf := u.F(4, 12)
	kf := u.F(5, 11)
	bw := u.F(5, 13).Width("Frame") + u.dp(16+7+24) // the label, its icon and clear room round them
	tx := x
	cy := y + h/2
	chip := func(s string) {
		cw := kf.Width(s) + u.dp(10)
		u.C.FillRoundRect(tx, cy-u.dp(8), cw, u.dp(16), u.dp(4), th.KeyCap)
		u.Text(kf, s, tx+u.dp(5), cy+(kf.Ascent-kf.Descent)/2, th.Muted)
		tx += cw + u.dp(5)
	}
	word := func(s string) {
		u.Text(cf, s, tx, cy+(cf.Ascent-cf.Descent)/2, th.Muted)
		tx += cf.Width(s) + u.dp(6)
	}
	if w > u.dp(250) {
		chip("Arrows")
		word("nudge")
		chip("Shift")
		word("10x")
	} else {
		chip("Arrows")
		word("nudge")
	}
	if enabled {
		a.framePanelBtn("act-frame", x+w-bw, y+u.dp(1), bw, h-u.dp(2))
	}
	return h
}
