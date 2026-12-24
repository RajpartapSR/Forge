package app

import (
	"os"
	"strings"

	"forge/core"
)

// The Plugins page (Help > Plugins): the plugins that are installed, a switch for each, and the buttons to add one
// or open the plugins folder.

const (
	plugMaxW     = 980
	plugCardPad  = 16
	plugChipH    = 22
	plugSwitchW  = 46
	plugSwitchH  = 26
	plugNarrowDp = 640
)

// plugChips are the small labels under a plugin's description. The first one says what kind of plugin it is; for a
// program that has not been approved, the second one says so (it is drawn in a warning color).
func (a *App) plugChips(p *core.Plugin) []string {
	if p.Kind == core.PluginProgram {
		out := []string{"Program"}
		if a.pluginNeedsApproval(p) {
			out = append(out, plugNeedsApprovalChip)
		}
		return append(out, p.Provides()...)
	}
	return append([]string{"No-code"}, p.Provides()...)
}

const plugNeedsApprovalChip = "Needs your approval"

// plugContents is the line that says what the plugin adds, by name.
func plugContents(p *core.Plugin) string {
	var parts []string
	list := func(label string, names []string) {
		if len(names) > 0 {
			parts = append(parts, label+": "+strings.Join(names, ", "))
		}
	}
	var sh, rc, th, pr, fm []string
	for _, s := range p.Shapes {
		sh = append(sh, s.Name)
	}
	for _, r := range p.Recipes {
		rc = append(rc, r.Name)
	}
	for _, c := range p.Commands {
		rc = append(rc, c.Name)
	}
	for _, f := range p.Formats {
		fm = append(fm, f.Name+" (."+f.Ext+")")
	}
	for _, t := range p.Themes {
		th = append(th, t.Name)
	}
	for _, x := range p.Accents {
		th = append(th, x.Name)
	}
	for _, e := range p.Presets {
		pr = append(pr, e.Name)
	}
	list("Shapes", sh)
	list("Commands", rc)
	list("Themes and accents", th)
	list("Export presets", pr)
	list("File types", fm)
	return strings.Join(parts, "   ·   ")
}

// chipRows says how many rows the chips take in a width.
func (a *App) chipRows(chips []string, w float32) int {
	u := a.UI
	f := u.F(5, 12)
	rows, x := 1, float32(0)
	for _, c := range chips {
		cw := f.Width(c) + u.dp(20)
		if x > 0 && x+cw > w {
			rows++
			x = 0
		}
		x += cw + u.dp(6)
	}
	return rows
}

func (a *App) drawChips(chips []string, x, y, w float32, plain bool) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	f := u.F(5, 12)
	ch := u.dp(plugChipH)
	cx, cy := float32(0), float32(0)
	for i, s := range chips {
		cw := f.Width(s) + u.dp(20)
		if cx > 0 && cx+cw > w {
			cx = 0
			cy += ch + u.dp(6)
		}
		bg, fg := th.Row, th.Body
		if i == 0 && !plain {
			bg, fg = th.PillBg, th.PillText
		}
		if s == plugNeedsApprovalChip {
			fg = th.Danger
		}
		c.FillRoundRect(x+cx, y+cy, cw, ch, ch/2, bg)
		u.Text(f, s, x+cx+u.dp(10), y+cy+ch/2+(f.Ascent-f.Descent)/2, fg)
		cx += cw + u.dp(6)
	}
	return cy + ch
}

func (a *App) drawPlugins(cx, cy, cw, ch float32) {
	u, th := a.UI, a.UI.Th
	pad := u.dp(28)
	off := u.BeginScroll("info", cx, cy, cw, ch)
	w := cw - 2*pad
	if w > u.dp(plugMaxW) {
		w = u.dp(plugMaxW)
	}
	x := cx + (cw-w)/2
	y := cy + pad - off
	start := y
	narrow := w < u.dp(plugNarrowDp)

	// the heading, its line of help and the two buttons
	tf, sf := u.F(7, 24), u.F(4, 14)
	sub := "Add tools, shapes, themes, export presets and file types. Plugins live in your Forge plugins folder."
	bw1, bw2, bh := u.dp(176), u.dp(140), u.dp(36)
	textW := w
	if !narrow {
		textW = w - bw1 - bw2 - u.dp(30)
	}
	u.Text(tf, "Plugins", x, y+tf.Ascent, th.Text)
	hy := y + tf.Ascent + tf.Descent + u.dp(6)
	hy += u.Para(sf, sub, x, hy, textW, th.Muted, 1.45)
	if narrow {
		y = hy + u.dp(14)
		if u.Button("pl-add", x, y, bw2, bh, "Add plugin...", BtnFilled, IconAdd, true) {
			a.pickPluginZip()
		}
		if u.Button("pl-dir", x+bw2+u.dp(10), y, bw1, bh, "Open plugins folder", BtnTonal, IconFolder, true) {
			a.openPluginsFolder()
		}
		y += bh
	} else {
		by := y + (hy-y-bh)/2
		if by < y {
			by = y
		}
		if u.Button("pl-dir", x+w-bw2-u.dp(10)-bw1, by, bw1, bh, "Open plugins folder", BtnTonal, IconFolder, true) {
			a.openPluginsFolder()
		}
		if u.Button("pl-add", x+w-bw2, by, bw2, bh, "Add plugin...", BtnFilled, IconAdd, true) {
			a.pickPluginZip()
		}
		y = hy
	}
	y += u.dp(18)

	// search
	if len(a.plug.list) > 3 {
		a.UI.TextField("pl-search", x, y, w, u.dp(36), &a.plug.search, TextOpts{Hint: "Search plugins", MaxLen: 60})
		y += u.dp(36) + u.dp(14)
	} else {
		a.plug.search = ""
	}
	q := strings.ToLower(strings.TrimSpace(a.plug.search))

	// the plugins
	inner := w - 2*u.dp(plugCardPad)
	nameF, descF, verF := u.F(6, 15), u.F(4, 13.5), u.F(4, 12)
	shown := 0
	for _, p := range a.plug.list {
		if q != "" && !strings.Contains(strings.ToLower(p.Name+" "+p.Author+" "+p.Description+" "+plugContents(p)), q) {
			continue
		}
		shown++
		ctlW := u.dp(plugSwitchW) + u.dp(54) // the switch and the remove button
		textW := inner - ctlW - u.dp(52)
		chips := a.plugChips(p)
		h := u.dp(plugCardPad) * 2
		h += nameF.Ascent + nameF.Descent + u.dp(4)
		if p.Description != "" {
			h += u.ParaHeight(descF, p.Description, textW, 1.4) + u.dp(4)
		}
		cont := plugContents(p)
		if cont != "" {
			h += verF.Ascent + verF.Descent + u.dp(6)
		}
		rows := a.chipRows(chips, textW)
		h += float32(rows)*u.dp(plugChipH) + float32(rows-1)*u.dp(6) + u.dp(4)
		on := a.pluginOn(p.ID)
		u.Card(x, y, w, h)
		ix := x + u.dp(plugCardPad)
		iy := y + u.dp(plugCardPad)

		// the monogram (the plugin's first letter, no tile behind it) and the texts
		mf := u.F(7, 24)
		letter := strings.ToUpper(string([]rune(p.Name)[:1]))
		lc := th.AccentText
		if !on {
			lc = th.Muted
		}
		u.Text(mf, letter, ix+(u.dp(36)-mf.Width(letter))/2, iy+mf.Ascent, lc)
		tx := ix + u.dp(52)
		ty := iy
		nc := th.Text
		if !on {
			nc = th.Muted
		}
		u.Text(nameF, p.Name, tx, ty+nameF.Ascent, nc)
		meta := "  " + p.Version
		if p.Author != "" {
			meta += "  ·  " + p.Author
		}
		u.Text(verF, verF.Fit(meta, textW-nameF.Width(p.Name)), tx+nameF.Width(p.Name), ty+nameF.Ascent, th.Muted)
		ty += nameF.Ascent + nameF.Descent + u.dp(4)
		if p.Description != "" {
			ty += u.Para(descF, p.Description, tx, ty, textW, th.Body, 1.4) + u.dp(4)
		}
		if cont != "" {
			u.Text(verF, verF.Fit(cont, textW), tx, ty+verF.Ascent, th.Muted)
			ty += verF.Ascent + verF.Descent + u.dp(6)
		}
		a.drawChips(chips, tx, ty, textW, false)

		// the switch and the remove button, in the middle of the card's height
		sw, sh := u.dp(plugSwitchW), u.dp(plugSwitchH)
		sx, sy := x+w-u.dp(plugCardPad)-sw, y+(h-sh)/2
		_, _, clicked := u.behave("pl-sw-"+p.ID, sx, sy, sw, sh, true)
		u.drawSwitch(sx, sy, sw, sh, on)
		if clicked {
			a.SetPluginOn(p.ID, !on)
		}
		bs := u.dp(30)
		if u.IconButton("pl-rm-"+p.ID, sx-u.dp(10)-bs, y+(h-bs)/2, bs, IconTrash, th.Muted) {
			a.confirmRemovePlugin(p)
		}
		if u.Over(sx-u.dp(10)-bs, y+(h-bs)/2, bs, bs) {
			u.Tooltip("Remove")
		}
		y += h + u.dp(10)
	}

	// plugins that could not be loaded
	for _, b := range a.plug.bad {
		eh := u.F(4, 13)
		msg := "Could not load: " + b.Reason + "."
		h := u.dp(plugCardPad)*2 + nameF.Ascent + nameF.Descent + u.dp(4) + u.ParaHeight(eh, msg, inner, 1.4)
		u.Card(x, y, w, h)
		u.Text(nameF, b.Folder, x+u.dp(plugCardPad), y+u.dp(plugCardPad)+nameF.Ascent, th.Text)
		u.Para(eh, msg, x+u.dp(plugCardPad), y+u.dp(plugCardPad)+nameF.Ascent+nameF.Descent+u.dp(4), inner, th.Danger, 1.4)
		y += h + u.dp(10)
	}

	if len(a.plug.list) == 0 && len(a.plug.bad) == 0 {
		msg := "No plugins yet. A plugin is a .zip file with a plugin.json inside. Choose Add plugin to pick one; Forge checks it before it is installed."
		h := u.dp(plugCardPad)*2 + u.ParaHeight(sf, msg, inner, 1.5)
		u.Card(x, y, w, h)
		u.Para(sf, msg, x+u.dp(plugCardPad), y+u.dp(plugCardPad), inner, th.Body, 1.5)
		y += h + u.dp(10)
	} else if shown == 0 && q != "" {
		u.Text(sf, "No plugin matches your search.", x, y+sf.Ascent, th.Muted)
		y += sf.Ascent + sf.Descent + u.dp(10)
	}

	y += u.dp(8)
	note := "A plugin made of data files cannot run code, open files or use the network. A program plugin is a separate program: it runs only after you approve it, and Forge cannot limit what it does on your computer. Plugins are made by other people: report a problem inside a plugin to its author."
	y += u.Para(u.F(4, 12.5), note, x, y, w, th.Muted, 1.5)
	u.EndScroll("info", cx, cy, cw, ch, y-start+2*pad)
}

func (a *App) openPluginsFolder() {
	os.MkdirAll(a.pluginsDir(), 0o755)
	a.Host.OpenURL(a.pluginsDir())
}
