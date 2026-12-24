package app

import (
	"strings"

	"forge/core"
	"forge/gfx"
)

// The command palette (Ctrl+K, or Edit > Command Palette): type a few letters of what you want to do, press Enter.
// Every menu command is in it, plus going to a workspace and the modelling tools. It is built from the menus, so a
// new menu item shows up here without any extra work, and what is not available (the start screen has no Mesh menu)
// is not listed.

type palCmd struct {
	label string // "Mirror copy"
	cat   string // where it lives: "Mesh", "Edit", "Go to"...
	hint  string // the shortcut, if it has one
	icon  *gfx.Icon
	act   func()
	low   string // lower-case label + category, for matching
}

type palette struct {
	cmds   []palCmd
	query  string
	found  []int // indexes into cmds, best first
	sel    int   // the highlighted row in found
	top    int   // the first row shown
	lastQ  string
	mx, my float32
	rows   int // how many rows fit (set by the last draw)
}

const palRows = 8

// OpenPalette shows the command palette.
func (a *App) OpenPalette() {
	if !a.S.Accepted {
		return
	}
	a.palOpen = true
	a.pal = palette{cmds: a.buildCommands(), lastQ: "\x00"}
	a.UI.focus = "pal-q"
}

// PaletteOpen says whether the palette is showing. The preview tests use it.
func (a *App) PaletteOpen() bool { return a.palOpen }

// PaletteQuery sets what is typed in the palette and returns the labels of the commands it lists, best first. The
// preview tests use it.
func (a *App) PaletteQuery(q string) []string {
	a.pal.query = q
	a.palFilter()
	var out []string
	for _, i := range a.pal.found {
		out = append(out, a.pal.cmds[i].label)
	}
	return out
}

func (a *App) paletteKeys(in *Input, modal bool) {
	for _, k := range in.Keys {
		if !a.keyIs(k, "palette") {
			continue
		}
		if a.palOpen {
			a.palOpen = false
		} else if !modal || a.menuOpen {
			a.menuOpen = false
			a.OpenPalette()
		}
	}
}

func splitHint(label string) (string, string) {
	if i := strings.Index(label, "   "); i >= 0 {
		return strings.TrimSpace(label[:i]), strings.TrimSpace(label[i:])
	}
	return label, ""
}

// paletteMenus are the menus whose items the palette offers: all of them once there is a model, otherwise the ones
// that work without one (the UI choices are always there, though the UI menu itself shows on the viewport screens).
func (a *App) paletteMenus() []menuDef {
	all := a.allMenus()
	if a.ready() {
		return all
	}
	var keep []menuDef
	for _, d := range all {
		if d.label == "UI" || d.label == "Help" {
			keep = append(keep, d)
		}
	}
	return keep
}

func (a *App) buildCommands() []palCmd {
	var out []palCmd
	add := func(label, cat, hint string, ic *gfx.Icon, act func()) {
		out = append(out, palCmd{label: label, cat: cat, hint: hint, icon: ic, act: act,
			low: strings.ToLower(label + " " + cat)})
	}
	for _, d := range a.paletteMenus() {
		for _, it := range d.items {
			if it.sep || it.key == "plugins" || it.label == "Command Palette   Ctrl+K" {
				continue
			}
			label, hint := splitHint(it.label)
			if len(it.sub) > 0 {
				for _, s := range it.sub {
					s := s
					add(label+": "+s.label, d.label, "", it.icon, s.act)
				}
				continue
			}
			if it.act != nil {
				add(label, d.label, hint, it.icon, it.act)
			}
		}
	}
	if a.ready() {
		for _, n := range navItems {
			n := n
			add(n.label, "Go to", "", n.icon, func() { a.go_(n.scr) })
		}
		a.toolInit()
		for _, k := range core.PrimitiveNames {
			k := k
			add("Add "+strings.ToUpper(k[:1])+k[1:], "Add", "", IconAdd, func() { a.toolAdd(k) })
		}
		for _, s := range a.pluginShapes() {
			s := s
			add("Add "+s.shape.Name, s.plugin, "", IconAdd, func() { a.toolAddShape(s.shape) })
		}
		for _, c := range a.pluginCommands() {
			add(c.label, c.plugin, "", IconLayers, c.run)
		}
		xyz := []string{"X", "Y", "Z"}
		for i, l := range xyz {
			i, l := i, l
			add("Mirror in place "+l, "Tools", "", IconSwap, func() { a.toolMirror(i) })
			add("Mirror copy "+l, "Tools", "", IconSwap, func() { a.toolMirrorCopy(i) })
		}
		add("Duplicate", "Tools", "", IconCopy, a.toolDuplicate)
		add("Extrude", "Tools", "", IconAdd, a.toolExtrude)
		add("Make Face", "Tools", "", IconTri, a.toolMakeFace)
		add("Flip Faces", "Tools", "", IconSwap, a.toolFlip)
		add("Merge by Distance", "Tools", "", IconNodes, a.toolMerge)
		add("Clean Up", "Tools", "", IconCheck, a.toolCleanUp)
		add("Center on Origin", "Tools", "", IconFrame, a.toolCenter)
		add("Make Symmetric: keep low side", "Tools", "", IconSwap, func() { a.toolMakeSymmetric(false) })
		add("Make Symmetric: keep high side", "Tools", "", IconSwap, func() { a.toolMakeSymmetric(true) })
	}
	return out
}

// palScore says how well a command matches the words typed (smaller is better, -1 for no match). Every word has to
// be found; one that starts the label or one of its words beats one found in the middle, and one found only in the
// category comes last.
func palScore(c *palCmd, words []string) int {
	label := strings.ToLower(c.label)
	total := 0
	for _, w := range words {
		i := strings.Index(label, w)
		switch {
		case i == 0:
		case i > 0 && label[i-1] == ' ':
			total += 1
		case i > 0:
			total += 3
		case strings.Contains(c.low, w):
			total += 6
		default:
			return -1
		}
	}
	return total
}

func (a *App) palFilter() {
	p := &a.pal
	p.found = p.found[:0]
	words := strings.Fields(strings.ToLower(p.query))
	if len(words) == 0 {
		for i := range p.cmds {
			p.found = append(p.found, i)
		}
	} else {
		best := map[int][]int{}
		maxS := 0
		for i := range p.cmds {
			if s := palScore(&p.cmds[i], words); s >= 0 {
				best[s] = append(best[s], i)
				if s > maxS {
					maxS = s
				}
			}
		}
		for s := 0; s <= maxS; s++ {
			p.found = append(p.found, best[s]...)
		}
	}
	p.lastQ = p.query
	p.sel, p.top = 0, 0
}

func (a *App) palRun(i int) {
	if i < 0 || i >= len(a.pal.found) {
		return
	}
	cmd := a.pal.cmds[a.pal.found[i]]
	a.palOpen = false
	a.UI.focus = ""
	if cmd.act != nil {
		cmd.act()
	}
}

func (a *App) drawPalette(W, H float32) {
	if !a.palOpen {
		return
	}
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	p := &a.pal
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("pal"))

	// keys first, so the list the user sees already follows them
	run := -1
	for _, k := range in.Keys {
		switch k.Key {
		case KeyEscape:
			a.palOpen = false
			u.focus = ""
		case KeyDown:
			if p.sel < len(p.found)-1 {
				p.sel++
			}
		case KeyUp:
			if p.sel > 0 {
				p.sel--
			}
		case KeyPageDown:
			p.sel = minInt(len(p.found)-1, p.sel+palRows)
		case KeyPageUp:
			p.sel = maxi(0, p.sel-palRows)
		case KeyEnter:
			run = p.sel
		}
	}
	if !a.palOpen {
		return
	}
	if p.query != p.lastQ {
		a.palFilter()
	}
	if p.found == nil {
		a.palFilter()
	}

	dw := u.dp(640)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(14)
	rowH := u.dp(42)
	searchH := u.dp(56)
	footH := u.dp(34)
	rows := minInt(palRows, maxi(1, len(p.found)))
	if len(p.found) == 0 {
		rows = 1
	}
	dh := searchH + 1 + rowH*float32(rows) + u.dp(8) + footH
	if dh > H-u.dp(24) {
		dh = H - u.dp(24)
	}
	dx := (W - dw) / 2
	dy := H * 0.13
	if dy+dh > H-u.dp(12) {
		dy = maxf(u.dp(12), H-u.dp(12)-dh)
	}
	fx := a.popBegin("pal", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(10), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(8), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(7), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	// search field
	u.focus = "pal-q"
	is := u.dp(20)
	c.DrawIcon(IconSearch, dx+pad+u.dp(2), dy+(searchH-is)/2, is, th.AccentText)
	fx0 := dx + pad + is + u.dp(10)
	u.note("field:pal-q", fx0, dy+u.dp(8), dw-(fx0-dx)-pad, searchH-u.dp(16))
	u.TextField("pal-q", fx0, dy+u.dp(8), dw-(fx0-dx)-pad, searchH-u.dp(16), &p.query, TextOpts{Hint: "Type a command, such as mirror, cube or theme", MaxLen: 60})
	u.focus = "pal-q"
	c.FillRectF(dx, dy+searchH, dw, 1, th.Stroke)

	// keep the highlighted row on screen
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
	lf, cf := u.F(5, 14), u.F(4, 12)
	ry := dy + searchH + 1 + u.dp(4)
	moved := in.MX != p.mx || in.MY != p.my
	p.mx, p.my = in.MX, in.MY
	if len(p.found) == 0 {
		c.Text(lf, "No command matches “"+p.query+"”.", dx+pad+u.dp(4), ry+rowH/2+(lf.Ascent-lf.Descent)/2, th.Muted)
	}
	for r := 0; r < rows && p.top+r < len(p.found); r++ {
		i := p.top + r
		cmd := p.cmds[p.found[i]]
		y := ry + float32(r)*rowH
		id := "pal-r" + itoa(r)
		hover, _, clicked := u.behave(id, dx+u.dp(6), y, dw-u.dp(12), rowH, true)
		if hover && moved {
			p.sel = i
		}
		if i == p.sel {
			c.FillRoundRect(dx+u.dp(6), y, dw-u.dp(12), rowH, u.dp(5), th.PillBg)
		}
		if cmd.icon != nil {
			col := th.Muted
			if i == p.sel {
				col = th.PillText
			}
			c.DrawIcon(cmd.icon, dx+pad+u.dp(6), y+(rowH-u.dp(18))/2, u.dp(18), col)
		}
		rw := cf.Width(cmd.cat) + u.dp(4)
		if cmd.hint != "" {
			rw += cf.Width(cmd.hint) + u.dp(26)
		}
		tx := dx + pad + u.dp(36)
		c.Text(lf, lf.Fit(cmd.label, dw-(tx-dx)-pad-rw-u.dp(12)), tx, y+rowH/2+(lf.Ascent-lf.Descent)/2, th.Text)
		rx := dx + dw - pad - u.dp(4)
		cw := cf.Width(cmd.cat)
		c.Text(cf, cmd.cat, rx-cw, y+rowH/2+(cf.Ascent-cf.Descent)/2, th.Muted)
		if cmd.hint != "" {
			hw := cf.Width(cmd.hint) + u.dp(14)
			hx := rx - cw - u.dp(10) - hw
			c.FillRoundRect(hx, y+(rowH-u.dp(22))/2, hw, u.dp(22), u.dp(4), th.KeyCap)
			c.Text(cf, cmd.hint, hx+u.dp(7), y+rowH/2+(cf.Ascent-cf.Descent)/2, th.Body)
		}
		if clicked {
			run = i
		}
	}
	if len(p.found) > rows {
		c.Text(cf, itoa(p.sel+1)+" of "+itoa(len(p.found)), dx+dw-pad-cf.Width(itoa(p.sel+1)+" of "+itoa(len(p.found))), dy+dh-footH/2+(cf.Ascent-cf.Descent)/2, th.Muted)
	}
	hint := "Up / Down to choose     Enter to run     Esc to close"
	c.Text(cf, hint, dx+pad+u.dp(4), dy+dh-footH/2+(cf.Ascent-cf.Descent)/2, th.Muted)
	c.PopClip()
	a.popEnd(fx)
	if run >= 0 {
		a.palRun(run)
	}
}
