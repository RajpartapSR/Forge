package app

import "forge/core"

// The Mesh Health popup (Mesh > Mesh Health): a checklist of what is wrong with the model, with a Select button
// that shows the problem parts in the editor and a Fix button for each kind, or Fix All. Fixes are single undo steps.

type healthRow struct {
	kind  core.HealthKind
	title string
	desc  string
	faces bool // the problem parts are faces (otherwise vertices)
	bad   func(h core.Health) bool
	count func(h core.Health) int
	ids   func(h core.Health) []int
}

var healthRows = []healthRow{
	{core.HLoose, "Loose vertices", "Not used by any face", false,
		nil, func(h core.Health) int { return len(h.Loose) }, func(h core.Health) []int { return h.Loose }},
	{core.HFlat, "Flat faces", "No area, or one vertex used twice", true,
		nil, func(h core.Health) int { return len(h.Degenerate) }, func(h core.Health) []int { return h.Degenerate }},
	{core.HRepeated, "Repeated faces", "Two faces in the same place", true,
		nil, func(h core.Health) int { return len(h.Duplicate) }, func(h core.Health) []int { return h.Duplicate }},
	{core.HFlipped, "Flipped faces", "Against neighbors, or inside out", true,
		nil, func(h core.Health) int { return len(h.Flipped) }, func(h core.Health) []int { return h.Flipped }},
	{core.HOverlap, "Overlapping vertices", "Sitting on top of another vertex", false,
		nil, func(h core.Health) int { return h.Overlapping }, func(h core.Health) []int { return h.OverlapIDs }},
}

// OpenHealth shows the Mesh Health popup with a fresh check.
func (a *App) OpenHealth() {
	if n, _ := a.M.Counts(); n == 0 {
		a.showToast("Nothing to check yet. Add or import a mesh first.", "", nil)
		return
	}
	a.hlOpen = true
	a.hlRev = ^uint64(0)
}

// HealthOpen says whether the popup is showing. The preview tests use it.
func (a *App) HealthOpen() bool { return a.hlOpen }

// HealthProblems is the number of problems in the last check the popup made. The preview tests use it.
func (a *App) HealthProblems() int { return a.hl.Problems() }

func (a *App) healthRefresh() {
	if rev := a.M.Rev(); rev != a.hlRev {
		a.hl = a.M.Check()
		a.hlRev = a.M.Rev()
	}
}

func (a *App) healthFix(kinds core.HealthKind, what string) {
	v, t, f := a.M.Fix(kinds)
	a.nodes.clear()
	a.tris.clear()
	a.afterHistory()
	if v == 0 && t == 0 && f == 0 {
		a.showToast("Nothing to fix.", "", nil)
		return
	}
	var parts []string
	if f > 0 {
		parts = append(parts, "turned round "+plural(f, "face", "faces"))
	}
	if t > 0 {
		parts = append(parts, "removed "+plural(t, "face", "faces"))
	}
	if v > 0 {
		parts = append(parts, "removed "+plural(v, "vertex", "vertices"))
	}
	a.showToast(what+": "+joinWords(parts)+".", "Undo", a.undo)
}

func joinWords(p []string) string {
	switch len(p) {
	case 0:
		return ""
	case 1:
		return p[0]
	}
	s := ""
	for i, x := range p {
		switch {
		case i == 0:
			s = x
		case i == len(p)-1:
			s += " and " + x
		default:
			s += ", " + x
		}
	}
	return s
}

// healthSelect shows the problem parts of one kind in the editor that fits them.
func (a *App) healthSelect(r healthRow) {
	ids := r.ids(a.hl)
	if len(ids) == 0 {
		return
	}
	a.hlOpen = false
	if r.faces {
		if a.scr != ScrTris {
			a.go_(ScrTris)
		}
		a.tris.clear()
		for _, id := range ids {
			a.tris.set[id] = true
		}
		a.tris.sel = ids[0]
		a.selFrom = ScrTris
	} else {
		if a.scr != ScrNodes {
			a.go_(ScrNodes)
		}
		a.nodes.clear()
		for _, id := range ids {
			a.nodes.set[id] = true
		}
		a.nodes.sel = ids[0]
		a.selFrom = ScrNodes
	}
	a.refreshHide()
	a.showToast("Selected "+plural(len(ids), map[bool]string{true: "face", false: "vertex"}[r.faces], map[bool]string{true: "faces", false: "vertices"}[r.faces])+": "+r.title+".", "", nil)
}

func (a *App) drawHealth(W, H float32) {
	if !a.hlOpen {
		return
	}
	a.healthRefresh()
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("health"))

	dw := u.dp(560)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(26)
	iw := dw - 2*pad
	tf, mf, sf := u.F(6, 18.5), u.F(4, 14), u.F(4, 12.5)
	bf := u.F(5, 13.5)
	rowH := u.dp(56)
	btnH := u.dp(38)
	sub := "Looks for things that can trip up an export, and repairs them."
	subH := u.ParaHeight(mf, sub, iw-u.dp(50+16), 1.3)
	headH := u.dp(50)
	if h := tf.Ascent + tf.Descent + u.dp(4) + subH; h > headH {
		headH = h
	}
	statH := u.dp(52)
	h := a.hl
	dh := pad + headH + u.dp(16) + statH + u.dp(12) + rowH*float32(len(healthRows)) + u.dp(18) + btnH + pad
	if dh > H-u.dp(24) {
		dh = H - u.dp(24)
	}
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("health", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(50), IconShield, false)
	tx := dx + pad + u.dp(50) + u.dp(16)
	c.Text(tf, "Mesh Health", tx, y+tf.Ascent, th.Text)
	u.Para(mf, sub, tx, y+tf.Ascent+tf.Descent+u.dp(4), iw-u.dp(50+16), th.Muted, 1.3)
	y += headH + u.dp(16)

	// status line
	nodes, tris := a.M.Counts()
	total := h.Problems()
	c.FillRoundRect(dx+pad, y, iw, statH, u.dp(6), th.Stroke)
	c.FillRoundRect(dx+pad+1, y+1, iw-2, statH-2, u.dp(6)-1, th.Row)
	dot := u.dp(14)
	dc := th.AxisY
	head := "No problems found"
	if total > 0 {
		dc = th.Danger
		head = plural(total, "problem", "problems") + " found"
	}
	c.FillRoundRect(dx+pad+u.dp(16), y+(statH-dot)/2, dot, dot, dot/2, dc)
	c.Text(bf, head, dx+pad+u.dp(16)+dot+u.dp(12), y+u.dp(10)+bf.Ascent, th.Text)
	c.Text(sf, plural(nodes, "vertex", "vertices")+", "+plural(tris, "face", "faces")+" checked", dx+pad+u.dp(16)+dot+u.dp(12), y+u.dp(10)+bf.Ascent+bf.Descent+u.dp(3)+sf.Ascent, th.Muted)
	y += statH + u.dp(12)

	// one row per kind of problem
	var fixAll core.HealthKind
	for i, r := range healthRows {
		n := r.count(h)
		ry := y + float32(i)*rowH
		if i > 0 {
			c.FillRectF(dx+pad, ry, iw, 1, th.Stroke)
		}
		col := th.AxisY
		if n > 0 {
			col = th.Danger
			fixAll |= r.kind
		}
		c.FillRoundRect(dx+pad+u.dp(6), ry+(rowH-dot*0.7)/2, dot*0.7, dot*0.7, dot*0.35, col)
		lx := dx + pad + u.dp(26)
		c.Text(bf, r.title, lx, ry+rowH/2-u.dp(2), th.Text)
		c.Text(sf, sf.Fit(r.desc, iw-u.dp(26+200)), lx, ry+rowH/2+u.dp(3)+sf.Ascent, th.Muted)
		// right side: count, Select, Fix
		fw := bf.Width("Fix") + u.dp(30)
		sw := bf.Width("Select") + u.dp(24)
		bx := dx + pad + iw - fw
		bh := u.dp(30)
		if n > 0 {
			if u.Button("hl-fix"+itoa(i), bx, ry+(rowH-bh)/2, fw, bh, "Fix", BtnFilled, nil, true) {
				a.healthFix(r.kind, r.title)
			}
			if u.Button("hl-sel"+itoa(i), bx-u.dp(6)-sw, ry+(rowH-bh)/2, sw, bh, "Select", BtnTonal, nil, true) {
				a.healthSelect(r)
			}
			cs := itoa(n)
			cw := bf.Width(cs) + u.dp(18)
			cx := bx - u.dp(6) - sw - u.dp(10) - cw
			c.FillRoundRect(cx, ry+(rowH-u.dp(24))/2, cw, u.dp(24), u.dp(12), th.Field)
			c.Text(bf, cs, cx+u.dp(9), ry+rowH/2+(bf.Ascent-bf.Descent)/2, th.Text)
		} else {
			c.DrawIcon(IconCheck, bx+fw-u.dp(22), ry+(rowH-u.dp(20))/2, u.dp(20), th.AxisY)
		}
	}
	y += rowH * float32(len(healthRows))
	c.FillRectF(dx+pad, y, iw, 1, th.Stroke)
	y += u.dp(18)

	// buttons
	doneW := bf.Width("Close") + u.dp(40)
	done := u.Button("hl-done", dx+dw-pad-doneW, y, doneW, btnH, "Close", BtnTonal, nil, true)
	allLabel := "Fix All"
	if total > 0 {
		allLabel = "Fix All (" + itoa(total) + ")"
	}
	allW := bf.Width(allLabel) + u.dp(40)
	if u.Button("hl-all", dx+dw-pad-doneW-u.dp(8)-allW, y, allW, btnH, allLabel, BtnFilled, nil, total > 0) {
		a.healthFix(fixAll, "Fixed everything")
	}
	rw := bf.Width("Check Again") + u.dp(32)
	if u.Button("hl-again", dx+pad, y, rw, btnH, "Check Again", BtnText, nil, true) {
		a.hlRev = ^uint64(0)
	}
	for _, k := range in.Keys {
		if k.Key == KeyEscape || k.Key == KeyEnter {
			done = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	if done {
		a.hlOpen = false
	}
}

// SelectionCounts is how many vertices and faces are selected. The preview tests use it.
func (a *App) SelectionCounts() (nodes, tris int) { return len(a.nodes.set), len(a.tris.set) }
