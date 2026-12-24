package app

import (
	"strings"

	"forge/core"
)

// The Preflight window (Mesh > Preflight, and a button on the Export screen): a last look at what the scene file will
// hold, as a list of checks with a Select button for the ones that point at parts of the mesh, a plain-text copy of the
// report, and a preview of the first lines of the file.

const previewLines = 60

// preflightState is what the window keeps while it is open.
type preflightState struct {
	open bool
	rep  *core.PreReport
	rev  uint64
	tab  int      // 0 the checks, 1 the file preview
	prev []string // the first lines of the file
}

// OpenPreflight shows the Preflight window with a fresh check.
func (a *App) OpenPreflight() {
	if n, _ := a.M.Counts(); n == 0 {
		a.showToast("Nothing to check yet. Add or import a mesh first.", "", nil)
		return
	}
	a.pf.open, a.pf.tab = true, 0
	a.pf.rev = ^uint64(0)
}

// PreflightOpen says whether the window is showing. The preview tests use it.
func (a *App) PreflightOpen() bool { return a.pf.open }

// PreflightReport is the last report the window made. The preview tests use it.
func (a *App) PreflightReport() *core.PreReport { return a.pf.rep }

func (a *App) preflightRefresh() {
	if rev := a.M.Rev(); rev == a.pf.rev && a.pf.rep != nil {
		return
	}
	o := a.xmlOptions()
	a.pf.rep = a.M.Preflight(&o)
	a.pf.rev = a.M.Rev()
	a.pf.prev = nil
	if n, _ := a.M.Counts(); n > 0 {
		text := core.RenderXML(a.M.Snapshot(), &o)
		lines := strings.SplitN(text, "\n", previewLines+1)
		if len(lines) > previewLines {
			lines = lines[:previewLines]
		}
		a.pf.prev = lines
	}
}

// preflightSelect shows what a check points at in the editor that fits it.
func (a *App) preflightSelect(c core.PreCheck) {
	a.pf.open = false
	switch {
	case len(c.Faces) > 0:
		if a.scr != ScrTris {
			a.go_(ScrTris)
		}
		a.tris.clear()
		for _, id := range c.Faces {
			a.tris.set[id] = true
		}
		a.tris.sel = c.Faces[0]
		a.selFrom = ScrTris
	default:
		ids := c.Nodes
		if len(c.Links) > 0 {
			want := map[int]bool{}
			for _, id := range c.Links {
				want[id] = true
			}
			for _, l := range a.M.LinkList() {
				if want[l.ID] {
					ids = append(ids, l.A, l.B)
				}
			}
		}
		if len(ids) == 0 {
			return
		}
		if a.scr != ScrNodes {
			a.go_(ScrNodes)
		}
		a.nodes.clear()
		for _, id := range ids {
			if id >= 0 {
				a.nodes.set[id] = true
			}
		}
		a.nodes.sel = ids[0]
		a.selFrom = ScrNodes
	}
	a.refreshHide()
	a.showToast("Selected what \""+c.Title+"\" points at.", "", nil)
}

func (a *App) drawPreflight(W, H float32) {
	if !a.pf.open {
		return
	}
	a.preflightRefresh()
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("preflight"))
	rep := a.pf.rep

	dw := u.dp(620)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(26)
	iw := dw - 2*pad
	tf, mf, sf := u.F(6, 18.5), u.F(4, 14), u.F(4, 12.5)
	bf := u.F(5, 13.5)
	btnH := u.dp(38)
	sub := "A last look at the scene file before you export it."
	subH := u.ParaHeight(mf, sub, iw-u.dp(50+16), 1.3)
	headH := u.dp(50)
	if h := tf.Ascent + tf.Descent + u.dp(4) + subH; h > headH {
		headH = h
	}
	statH := u.dp(52)
	tabH := u.dp(32)
	bodyH := u.dp(300)
	dh := pad + headH + u.dp(16) + statH + u.dp(12) + tabH + u.dp(10) + bodyH + u.dp(18) + btnH + pad
	if dh > H-u.dp(24) {
		bodyH -= dh - (H - u.dp(24))
		if bodyH < u.dp(120) {
			bodyH = u.dp(120)
		}
		dh = pad + headH + u.dp(16) + statH + u.dp(12) + tabH + u.dp(10) + bodyH + u.dp(18) + btnH + pad
	}
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("preflight", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(50), IconDoc, false)
	tx := dx + pad + u.dp(50) + u.dp(16)
	c.Text(tf, "Preflight", tx, y+tf.Ascent, th.Text)
	u.Para(mf, sub, tx, y+tf.Ascent+tf.Descent+u.dp(4), iw-u.dp(50+16), th.Muted, 1.3)
	y += headH + u.dp(16)

	// verdict
	c.FillRoundRect(dx+pad, y, iw, statH, u.dp(6), th.Stroke)
	c.FillRoundRect(dx+pad+1, y+1, iw-2, statH-2, u.dp(6)-1, th.Row)
	dot := u.dp(14)
	dc := th.AxisY
	switch rep.Worst() {
	case core.PreNote:
		dc = th.Accent
	case core.PreProblem:
		dc = th.Danger
	}
	c.FillRoundRect(dx+pad+u.dp(16), y+(statH-dot)/2, dot, dot, dot/2, dc)
	vx := dx + pad + u.dp(16) + dot + u.dp(12)
	c.Text(bf, rep.Summary(), vx, y+u.dp(10)+bf.Ascent, th.Text)
	info := plural(rep.Vertices, "vertex", "vertices") + ", " + plural(rep.Faces, "face", "faces") + ", " + plural(rep.Links, "link", "links") + ", about " + core.SizeText(rep.Bytes)
	c.Text(sf, sf.Fit(info, iw-(vx-dx-pad)-u.dp(12)), vx, y+u.dp(10)+bf.Ascent+bf.Descent+u.dp(3)+sf.Ascent, th.Muted)
	y += statH + u.dp(12)

	if i := u.Segments("pf-tab", dx+pad, y, u.dp(280), tabH, []string{"Checks", "File Preview"}, a.pf.tab, true); i >= 0 {
		a.pf.tab = i
	}
	y += tabH + u.dp(10)

	// body
	off := u.BeginScroll("pf-body", dx+pad, y, iw, bodyH)
	cy := y - off
	start := cy
	var chosen *core.PreCheck
	if a.pf.tab == 0 {
		selW := bf.Width("Select") + u.dp(24)
		for i := range rep.Checks {
			ck := rep.Checks[i]
			canSel := len(ck.Nodes)+len(ck.Faces)+len(ck.Links) > 0
			tw := iw - u.dp(26) - u.dp(12)
			if canSel {
				tw -= selW + u.dp(8)
			}
			detH := float32(0)
			if ck.Detail != "" {
				detH = u.ParaHeight(sf, ck.Detail, tw, 1.25)
			}
			rowH := u.dp(14) + bf.Ascent + bf.Descent + detH
			if rowH < u.dp(46) {
				rowH = u.dp(46)
			}
			if i > 0 {
				c.FillRectF(dx+pad, cy, iw, 1, th.Stroke)
			}
			col := th.AxisY
			switch ck.Level {
			case core.PreNote:
				col = th.Accent
			case core.PreProblem:
				col = th.Danger
			}
			c.FillRoundRect(dx+pad+u.dp(6), cy+u.dp(13), dot*0.7, dot*0.7, dot*0.35, col)
			lx := dx + pad + u.dp(26)
			c.Text(bf, bf.Fit(ck.Title, tw), lx, cy+u.dp(7)+bf.Ascent, th.Text)
			if ck.Detail != "" {
				u.Para(sf, ck.Detail, lx, cy+u.dp(7)+bf.Ascent+bf.Descent+u.dp(2), tw, th.Muted, 1.25)
			}
			if canSel {
				bh := u.dp(30)
				if u.Button("pf-sel"+itoa(i), dx+pad+iw-selW-u.dp(2), cy+(rowH-bh)/2, selW, bh, "Select", BtnTonal, nil, true) {
					chosen = &rep.Checks[i]
				}
			}
			cy += rowH
		}
	} else {
		lh := sf.Ascent + sf.Descent + u.dp(3)
		for i, ln := range a.pf.prev {
			u.Text(sf, sf.Fit(ln, iw-u.dp(8)), dx+pad+u.dp(4), cy+float32(i)*lh+sf.Ascent, th.Body)
		}
		cy += lh * float32(len(a.pf.prev))
		if rep.Bytes > 0 {
			u.Text(sf, "Only the first lines are shown here.", dx+pad+u.dp(4), cy+u.dp(6)+sf.Ascent, th.Muted)
			cy += u.dp(8) + sf.Ascent + sf.Descent
		}
	}
	u.EndScroll("pf-body", dx+pad, y, iw, bodyH, cy-start)
	y += bodyH
	c.FillRectF(dx+pad, y+u.dp(8), iw, 1, th.Stroke)
	y += u.dp(18)

	// buttons
	doneW := bf.Width("Close") + u.dp(40)
	done := u.Button("pf-done", dx+dw-pad-doneW, y, doneW, btnH, "Close", BtnTonal, nil, true)
	copyLabel := "Copy as Text"
	if a.pf.tab == 1 {
		copyLabel = "Copy Preview"
	}
	copyW := bf.Width(copyLabel) + u.dp(40)
	if u.Button("pf-copy", dx+dw-pad-doneW-u.dp(8)-copyW, y, copyW, btnH, copyLabel, BtnFilled, IconCopy, true) {
		if a.pf.tab == 1 {
			a.Host.ClipboardSet(strings.Join(a.pf.prev, "\r\n"))
		} else {
			a.Host.ClipboardSet(rep.Text())
		}
		a.showToast("Copied to the clipboard.", "", nil)
	}
	rw := bf.Width("Check Again") + u.dp(32)
	if u.Button("pf-again", dx+pad, y, rw, btnH, "Check Again", BtnText, nil, true) {
		a.pf.rev = ^uint64(0)
	}
	for _, k := range in.Keys {
		if k.Key == KeyEscape || (k.Key == KeyEnter && u.focus == "") {
			done = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	if chosen != nil {
		a.preflightSelect(*chosen)
		return
	}
	if done {
		a.pf.open = false
	}
}
