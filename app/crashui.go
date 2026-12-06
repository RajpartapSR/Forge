package app

import (
	"os"
	"strconv"
	"time"

	"forge/gfx"
)

// The Crash Reports page (Help > Crash Reports): the recorded reports on the left, the chosen one explained on the
// right. A narrow window shows one of the two at a time.

const crashFireFor = 1400 * time.Millisecond // how long "Crash triggered manually." shows before the test crash

// crashTick runs every frame: it keeps the exit mark fresh and tells the person about a crash that was just recovered.
func (a *App) crashTick(now time.Time) {
	a.crashBeat(now)
	c := &a.crash
	c.mu.Lock()
	pending, dirty := c.pending, c.dirty
	c.pending, c.dirty = false, false
	c.mu.Unlock()
	if dirty {
		c.loaded = false
	}
	if pending && a.scr != ScrCrash { // on the Crash Reports page the new report shows in the list
		a.showToast("Forge hit a problem and recovered. The details are in Crash Reports.", "View", func() {
			if a.scr != ScrCrash {
				a.openInfo(ScrCrash)
			}
		})
	}
}

// CrashSelected is the id of the report that is open (used by the preview tests).
func (a *App) CrashSelected() string { return a.crash.sel }

// SelectCrash opens a report by id (used by the preview tests).
func (a *App) SelectCrash(id string) { a.crash.sel = id }

// CrashFiring says whether the test crash message is showing (used by the preview tests).
func (a *App) CrashFiring() bool { return !a.crash.fire.IsZero() }

// crashFire makes the test crash really happen: a panic that is caught at once and recorded like any other.
func (a *App) crashFire() {
	func() {
		defer func() {
			if r := recover(); r != nil {
				a.RecordCrash(r, "manual")
			}
		}()
		panic("Crash triggered manually.")
	}()
	a.crashTick(a.UI.In.Now)
	a.crash.loaded = false
}

// drawCrashFire shows "Crash triggered manually." over the window while the test crash is on its way.
func (a *App) drawCrashFire(W, H float32) {
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	cr := &a.crash
	open := !cr.fire.IsZero()
	a.popTick("cfire", open)
	if !open {
		return
	}
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("cfire"))
	f := u.F(7, 17)
	msg := "Crash triggered manually."
	pad := u.dp(22)
	ts := u.dp(40)
	dw := ts + u.dp(16) + f.Width(msg) + 2*pad
	dh := u.dp(86)
	dw = minf(dw, W-u.dp(24))
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("cfire", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	u.Tile(dx+pad, dy+(dh-ts)/2-u.dp(4), ts, IconWarning, true)
	c.Text(f, f.Fit(msg, dw-ts-u.dp(16)-2*pad), dx+pad+ts+u.dp(16), dy+(dh-ts)/2-u.dp(4)+ts/2+(f.Ascent-f.Descent)/2, th.Text)
	// a thin line runs out as the moment comes closer
	k := minf(1, float32(in.Now.Sub(cr.fire))/float32(crashFireFor))
	c.FillRoundRect(dx+pad, dy+dh-u.dp(14), dw-2*pad, u.dp(3), u.dp(1.5), th.Row)
	c.FillRoundRect(dx+pad, dy+dh-u.dp(14), (dw-2*pad)*k, u.dp(3), u.dp(1.5), th.Danger)
	a.popEnd(fx)
	u.Wake(16 * time.Millisecond)
	if in.Now.Sub(cr.fire) >= crashFireFor {
		cr.fire = time.Time{}
		a.crashFire()
	}
}

func (a *App) crashMatches(e CrashEntry, q string) bool {
	if q == "" {
		return true
	}
	hay := lowerASCII(explainCrash(e).Title + " " + crashWhen(e.At) + " " + areaName(e.Screen) + " " + e.Ref)
	return containsFold(hay, q)
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, ch := range b {
		if ch >= 'A' && ch <= 'Z' {
			b[i] = ch + 32
		}
	}
	return string(b)
}

func containsFold(hay, q string) bool {
	q = lowerASCII(q)
	for i := 0; i+len(q) <= len(hay); i++ {
		if hay[i:i+len(q)] == q {
			return true
		}
	}
	return false
}

func (a *App) drawCrash(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	cr := &a.crash
	if !cr.loaded {
		cr.list, cr.loaded = a.loadCrashes(), true
	}
	if cr.sel != "" {
		found := false
		for _, e := range cr.list {
			if e.ID == cr.sel {
				found = true
			}
		}
		if !found {
			cr.sel = ""
		}
	}
	pad, gap := u.dp(16), u.dp(12)
	if w < u.dp(520) {
		pad, gap = u.dp(10), u.dp(8)
	}
	iw := w - 2*pad

	// the note at the top: where the reports live, and that nothing leaves the computer
	note := "Crash reports are kept on this computer only. Forge never connects to the internet, so nothing is sent anywhere unless you choose to write to the author yourself."
	nf := u.F(4, 13)
	wide := iw >= u.dp(860)
	ny := y + pad
	nh := float32(0)
	if wide || cr.sel == "" { // a narrow window reading one report keeps all its room for it
		nh = maxf(u.dp(52), u.ParaHeight(nf, note, iw-u.dp(70), 1.35)+u.dp(20))
		u.Card(x+pad, ny, iw, nh)
		u.Tile(x+pad+u.dp(12), ny+(nh-u.dp(36))/2, u.dp(36), IconShield, false)
		u.Para(nf, note, x+pad+u.dp(60), ny+(nh-u.ParaHeight(nf, note, iw-u.dp(70), 1.35))/2, iw-u.dp(70), th.Body, 1.35)
		nh += gap
	}

	py := ny + nh
	ph := y + h - pad - py
	if ph < u.dp(120) {
		return
	}
	showList, showDetail := true, cr.sel != ""
	lx, lw := x+pad, iw
	dx, dw := x+pad, iw
	if wide {
		lw = clampf(iw*0.38, u.dp(280), u.dp(400))
		dx, dw = lx+lw+gap, iw-lw-gap
		showDetail = true
	} else if cr.sel != "" {
		showList = false
	}
	if showList {
		a.drawCrashList(lx, py, lw, ph)
	}
	if showDetail {
		a.drawCrashDetail(dx, py, dw, ph)
	}
	_ = c
}

func (a *App) drawCrashList(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	cr := &a.crash
	u.Card(x, y, w, h)
	pad := u.dp(12)

	// the search box
	fh := u.dp(36)
	is := u.dp(18)
	c.DrawIcon(IconSearch, x+pad+u.dp(2), y+pad+(fh-is)/2, is, th.Muted)
	fx := x + pad + is + u.dp(10)
	u.note("field:cr-q", fx, y+pad, w-2*pad-is-u.dp(10), fh)
	if u.TextField("cr-q", fx, y+pad, w-2*pad-is-u.dp(10), fh, &cr.q, TextOpts{Hint: "Search reports", MaxLen: 40}) && cr.q == crashToken {
		cr.q = ""
		cr.fire = u.In.Now
		u.focus = ""
	}

	var shown []CrashEntry
	for _, e := range cr.list {
		if a.crashMatches(e, cr.q) {
			shown = append(shown, e)
		}
	}
	// the line under it: how many, and Delete all
	ly := y + pad + fh + u.dp(10)
	cf := u.F(6, 12)
	label := plural(len(shown), "report", "reports")
	if len(shown) == 0 {
		label = "No reports"
		if cr.q != "" {
			label = "No reports match"
		}
	}
	c.Text(cf, label, x+pad+u.dp(2), ly+cf.Ascent, th.Muted)
	if len(cr.list) > 0 {
		bf := u.F(4, 12)
		bw := bf.Width("Delete all") + u.dp(16)
		if u.Button("cr-clear", x+w-pad-bw, ly-u.dp(4), bw, u.dp(24), "Delete all", BtnText, nil, true) {
			a.dlg = &Dialog{
				Icon: IconTrash, Title: "Delete all crash reports?", Danger: true,
				Message: "This removes every report from this computer. It cannot be undone.",
				Primary: "Delete all", Secondary: "Cancel",
				OnPrimary: func() { a.deleteAllCrashes() },
			}
		}
	}
	top := ly + cf.Ascent + cf.Descent + u.dp(10)
	vh := y + h - pad - top
	rowH := u.dp(60)
	if len(shown) == 0 {
		mid := top + vh/2
		ic := u.dp(40)
		c.DrawIcon(IconShield, x+(w-ic)/2, mid-ic-u.dp(4), ic, th.Muted.WithAlpha(0x80))
		tf, sf := u.F(6, 14), u.F(4, 12.5)
		t1, t2 := "No crashes recorded", "Crash reports appear here."
		if cr.q != "" {
			t1, t2 = "Nothing found", "Try different words."
		}
		c.Text(tf, tf.Fit(t1, w-2*pad), x+(w-minf(tf.Width(t1), w-2*pad))/2, mid+u.dp(10)+tf.Ascent, th.Text)
		ly := mid + u.dp(10) + tf.Ascent + tf.Descent + u.dp(4)
		for _, ln := range u.Lines(sf, t2, w-2*pad) {
			c.Text(sf, ln, x+(w-sf.Width(ln))/2, ly+sf.Ascent, th.Muted)
			ly += (sf.Ascent + sf.Descent) * 1.3
		}
		return
	}
	off := u.BeginScroll("cr-list", x+pad, top, w-2*pad, vh)
	ry := top - off
	for i, e := range shown {
		a.drawCrashRow(i, e, x+pad, ry, w-2*pad, rowH-u.dp(6))
		ry += rowH
	}
	u.EndScroll("cr-list", x+pad, top, w-2*pad, vh, float32(len(shown))*rowH)
}

func (a *App) drawCrashRow(i int, e CrashEntry, x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	sel := a.crash.sel == e.ID
	hover, down, clicked := u.behave("cr-row"+strconv.Itoa(i), x, y, w, h, true)
	edge, fill := th.Stroke, th.Card.Mix(th.Row, 0.3)
	switch {
	case sel:
		edge, fill = th.Accent, th.Row
	case down || hover:
		edge, fill = th.Accent, th.Card.Mix(th.Row, 0.7)
	}
	c.FillRoundRect(x, y, w, h, u.dp(5), edge)
	c.FillRoundRect(x+1.5, y+1.5, w-3, h-3, u.dp(5)-1, fill)
	ts := u.dp(34)
	u.Tile(x+u.dp(10), y+(h-ts)/2, ts, IconWarning, !e.Test)
	tx := x + u.dp(10) + ts + u.dp(11)
	tw := w - (tx - x) - u.dp(10)
	tf, sf := u.F(6, 13.5), u.F(4, 12)
	badge := ""
	if e.Repeats > 1 {
		badge = "x" + strconv.Itoa(e.Repeats)
	}
	if badge != "" {
		bw := sf.Width(badge) + u.dp(12)
		c.FillRoundRect(x+w-u.dp(8)-bw, y+u.dp(8), bw, sf.Ascent+sf.Descent+u.dp(2), u.dp(3), th.PillBg)
		c.Text(sf, badge, x+w-u.dp(8)-bw+u.dp(6), y+u.dp(9)+sf.Ascent, th.PillText)
		tw -= bw + u.dp(4)
	}
	tot := tf.Ascent + tf.Descent + u.dp(2) + sf.Ascent + sf.Descent
	ty := y + (h-tot)/2
	c.Text(tf, tf.Fit(explainCrash(e).Title, tw), tx, ty+tf.Ascent, th.Text)
	c.Text(sf, sf.Fit(crashWhen(e.At), w-(tx-x)-u.dp(10)), tx, ty+tf.Ascent+tf.Descent+u.dp(2)+sf.Ascent, th.Muted)
	if clicked {
		a.crash.sel = e.ID
		a.UI.ScrollTo("cr-detail", 0)
	}
}

func (a *App) drawCrashDetail(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	cr := &a.crash
	u.Card(x, y, w, h)
	var e CrashEntry
	found := false
	for _, it := range cr.list {
		if it.ID == cr.sel {
			e, found = it, true
		}
	}
	if !found {
		ic := u.dp(44)
		mid := y + h/2
		c.DrawIcon(IconDoc, x+(w-ic)/2, mid-ic-u.dp(2), ic, th.Muted.WithAlpha(0x70))
		tf := u.F(6, 14)
		t := "Choose a report to read it"
		if len(cr.list) == 0 {
			t = "Nothing to show"
		}
		c.Text(tf, t, x+(w-tf.Width(t))/2, mid+u.dp(12)+tf.Ascent, th.Muted)
		return
	}
	pad := u.dp(18)
	if w < u.dp(420) {
		pad = u.dp(12)
	}
	iw := w - 2*pad
	wd := explainCrash(e)

	// the buttons at the bottom
	type btn struct {
		id, label string
		kind      BtnKind
		icon      *gfx.Icon
		tip       string
	}
	btns := []btn{
		{"cr-save", "Save report", BtnTonal, IconDoc, "Save this report as a text file on this computer"},
		{"cr-mail", "Send to Dev through Email", BtnFilled, IconSend, "Opens an email draft to the developer in your email app (after asking you first). Nothing is sent until you press Send there."},
		{"cr-delete", "Delete", BtnTonal, IconTrash, "Remove this report from this computer"},
		{"cr-close", "Close", BtnTonal, IconClose, "Close this report"},
	}
	bf := u.F(5, 13.5)
	bh, bg := u.dp(36), u.dp(8)
	widths := make([]float32, len(btns))
	var total float32
	for i, b := range btns {
		widths[i] = minf(bf.Width(b.label)+u.dp(46), iw) // a long label never goes past the report's width
		total += widths[i]
	}
	total += float32(len(btns)-1) * bg
	rows := 1
	if total > iw {
		rows = 2
	}
	footH := float32(rows)*bh + float32(rows-1)*bg + 2*u.dp(12)
	c.FillRectF(x+1, y+h-footH, w-2, 1, th.Stroke)
	{
		perRow := (len(btns) + rows - 1) / rows
		for r := 0; r < rows; r++ {
			from, to := r*perRow, minInt(len(btns), (r+1)*perRow)
			var rw float32
			for i := from; i < to; i++ {
				rw += widths[i]
			}
			rw += float32(to-from-1) * bg
			bx := x + w - pad - rw
			by := y + h - footH + u.dp(12) + float32(r)*(bh+bg)
			for i := from; i < to; i++ {
				b := btns[i]
				if u.Button(b.id, bx, by, widths[i], bh, b.label, b.kind, b.icon, true) {
					a.crashAction(b.id, e)
					return
				}
				if u.Over(bx, by, widths[i], bh) {
					u.Tooltip(b.tip)
				}
				bx += widths[i] + bg
			}
		}
	}

	// the report
	vy, vh := y+u.dp(4), h-footH-u.dp(4)
	off := u.BeginScroll("cr-detail", x+pad, vy, iw+u.dp(6), vh)
	yy := vy + u.dp(14) - off
	begin := yy
	ts := u.dp(46)
	u.Tile(x+pad, yy, ts, IconWarning, !e.Test)
	tf, sf := u.F(7, 18), u.F(4, 13)
	tx := x + pad + ts + u.dp(14)
	tw := iw - ts - u.dp(14)
	tl := u.Lines(tf, wd.Title, tw)
	th2 := float32(len(tl)) * (tf.Ascent + tf.Descent)
	when := crashWhenLong(e.At)
	blockH := th2 + u.dp(3) + sf.Ascent + sf.Descent
	by := yy + maxf(0, (ts-blockH)/2)
	for _, ln := range tl {
		c.Text(tf, ln, tx, by+tf.Ascent, th.Text)
		by += tf.Ascent + tf.Descent
	}
	c.Text(sf, sf.Fit(when, tw), tx, by+u.dp(3)+sf.Ascent, th.Muted)
	yy += maxf(ts, blockH) + u.dp(16)

	body := u.F(4, 14)
	if e.Test {
		nh := u.ParaHeight(body, crashTestNote, iw-u.dp(54), 1.45) + u.dp(24)
		c.FillRoundRect(x+pad, yy, iw, nh, u.dp(6), th.Accent)
		c.FillRoundRect(x+pad+1.5, yy+1.5, iw-3, nh-3, u.dp(5), th.PillBg)
		is := u.dp(22)
		c.DrawIcon(IconInfo, x+pad+u.dp(14), yy+(nh-is)/2, is, th.PillText)
		u.Para(body, crashTestNote, x+pad+u.dp(46), yy+u.dp(12), iw-u.dp(54), th.Text, 1.45)
		yy += nh + u.dp(16)
	}
	for _, sec := range [][2]string{{"What happened", wd.Happened}, {"What it means for your work", wd.Work}, {"What you can do", wd.Next}} {
		yy += u.SectionLabel(sec[0], x+pad, yy)
		yy += u.Para(body, sec[1], x+pad, yy, iw, th.Body, 1.45) + u.dp(16)
	}
	rf := u.F(4, 12)
	c.Text(rf, "Reference: "+e.Ref, x+pad, yy+rf.Ascent, th.Muted)
	yy += rf.Ascent + rf.Descent + u.dp(6)
	u.EndScroll("cr-detail", x+pad, vy, iw+u.dp(6), vh, yy-begin+u.dp(14))
}

func (a *App) crashAction(id string, e CrashEntry) {
	switch id {
	case "cr-close":
		a.crash.sel = ""
	case "cr-delete":
		a.deleteCrash(e.ID)
		a.showToast("Report deleted.", "", nil)
	case "cr-mail":
		a.openExternalThen(crashMailURL(e), "mail.google.com", a.A.Gmail, func() {
			a.showToast("Opened an email draft in your email app. Nothing is sent until you press Send there.", "", nil)
		})
	case "cr-save":
		name := "Forge-Crash-Report-" + e.At.Local().Format("20060102-150405") + ".txt"
		p, ok := a.Host.SaveFile("Save crash report", name, []Filter{{Name: "Text file", Exts: []string{"txt"}}}, a.dataDir)
		if !ok {
			return
		}
		if err := os.WriteFile(p, []byte(crashReportText(e)), 0o644); err != nil {
			a.showToast("The report could not be saved there.", "", nil)
			return
		}
		a.showToast("Report saved.", "Show in folder", func() { a.Host.RevealFile(p) })
	}
}
