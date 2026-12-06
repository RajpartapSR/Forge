package app

import (
	"math"
	"sort"
	"time"

	"forge/gfx"
)

// The loading screen of Create a Model, Import, Delete All and the launch: it fills the Home area with a blueprint
// grid and a small card. On the card a wire shape builds itself up inside a progress ring as the work goes on, next to
// the title, a checklist of the steps and a progress bar. At the end every step is ticked, the ring closes with a check
// mark, then the card fades while what comes next rises into place (the timing is in start.go).

// the shape: an icosahedron
type loadShape struct {
	v     [12][3]float64
	edges [][2]int // ordered from the bottom up, so the shape grows upwards
	faces [][3]int
}

var shapeOnce *loadShape

func theShape() *loadShape {
	if shapeOnce != nil {
		return shapeOnce
	}
	phi := (1 + math.Sqrt(5)) / 2
	raw := [12][3]float64{{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0}, {0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi}, {phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1}}
	s := &loadShape{}
	for i, p := range raw {
		l := math.Sqrt(p[0]*p[0] + p[1]*p[1] + p[2]*p[2])
		s.v[i] = [3]float64{p[0] / l, p[1] / l, p[2] / l}
	}
	dist := func(a, b int) float64 {
		d := 0.0
		for k := 0; k < 3; k++ {
			d += (s.v[a][k] - s.v[b][k]) * (s.v[a][k] - s.v[b][k])
		}
		return math.Sqrt(d)
	}
	adj := [12][12]bool{}
	for a := 0; a < 12; a++ {
		for b := a + 1; b < 12; b++ {
			if dist(a, b) < 1.1 { // the edge length of a unit icosahedron is about 1.05
				adj[a][b], adj[b][a] = true, true
				s.edges = append(s.edges, [2]int{a, b})
			}
		}
	}
	for a := 0; a < 12; a++ {
		for b := a + 1; b < 12; b++ {
			for c := b + 1; c < 12; c++ {
				if adj[a][b] && adj[b][c] && adj[a][c] {
					s.faces = append(s.faces, [3]int{a, b, c})
				}
			}
		}
	}
	sort.SliceStable(s.edges, func(i, j int) bool {
		yi := s.v[s.edges[i][0]][1] + s.v[s.edges[i][1]][1]
		yj := s.v[s.edges[j][0]][1] + s.v[s.edges[j][1]][1]
		return yi < yj
	})
	shapeOnce = s
	return s
}

var loadTips = []string{
	"Press %s to search every command.",
	"Save a snapshot before a big change, then compare or restore it later.",
	"Quad View shows the Top, Front, Side and Orbit views together.",
	"Mesh Health finds and fixes loose, flat, repeated and flipped faces.",
	"Symmetry lets you edit one half while the other follows.",
	"Export > Export Model > Picture saves a clean picture of your model alone.",
}

var loadKinds = []string{loadCreate: "New model", loadImport: "Import", loadClear: "Delete all", loadLaunch: "Forge", loadContinue: "Continue"}

func (a *App) drawLoadingScreen(cx, cy, cw, ch float32, now time.Time) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	st := &a.start

	frac := clamp01(float32(now.Sub(st.t0)) / float32(st.mainDur()))
	dk := float32(0)
	ka := float32(1)
	if !st.doneAt.IsZero() {
		frac = 1
		el := now.Sub(st.doneAt)
		dk = clamp01(float32(el) / float32(st.doneDur()))
		ka = 1 - clamp01(float32(el-(st.doneDur()-loadFade))/float32(loadFade))
	} else if frac >= 1 && st.kind == loadImport && !st.jobDone {
		frac = 0.97 // the file is still being read
	}
	al := func(col gfx.Color, k float32) gfx.Color {
		return col.WithAlpha(uint8(float32(col.A) * clamp01(k) * ka))
	}
	t := float64(now.UnixMilli()%1000000) / 1000

	c.PushClip(imageRect(cx, cy, cw, ch))
	defer c.PopClip()
	c.FillRectF(cx, cy, cw, ch, th.Canvas)

	// the card
	pad := u.dp(18)
	w := cw - 2*pad
	if w > u.dp(800) {
		w = u.dp(800)
	}
	h := ch - 2*pad - u.dp(30)
	if h > u.dp(380) {
		h = u.dp(380)
	}
	if h < u.dp(220) {
		h = minf(ch-u.dp(16), u.dp(220))
	}
	wide := w >= u.dp(620)
	x := cx + (cw-w)/2
	y := cy + (ch-h)/2 - u.dp(14)
	if y < cy+u.dp(8) {
		y = cy + u.dp(8)
	}

	// blueprint grid, strongest round the card
	step := u.dp(36)
	mx, my := cx+cw/2, y+h/2
	maxd := float32(math.Hypot(float64(cw/2), float64(ch/2)))
	for gx := cx + float32(math.Mod(float64(cw/2), float64(step))); gx < cx+cw; gx += step {
		for seg := cy; seg < cy+ch; seg += step {
			k := 1 - float32(math.Hypot(float64(gx-mx), float64(seg+step/2-my)))/maxd
			if k > 0 {
				c.FillRectF(float32(round(gx)), seg, 1, step, al(th.GridMinor, k*k*0.55))
			}
		}
	}
	for gy := cy + float32(math.Mod(float64(ch/2), float64(step))); gy < cy+ch; gy += step {
		for seg := cx; seg < cx+cw; seg += step {
			k := 1 - float32(math.Hypot(float64(seg+step/2-mx), float64(gy-my)))/maxd
			if k > 0 {
				c.FillRectF(seg, float32(round(gy)), step, 1, al(th.GridMinor, k*k*0.55))
			}
		}
	}
	// card body with a soft shadow
	c.FillRoundRect(x-2, y+3, w+4, h+4, u.dp(10), al(th.Shadow, 0.8))
	c.FillRoundRect(x, y, w, h, u.dp(8), al(th.Stroke, 1))
	c.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(8)-1, al(th.Card, 1))

	// regions: the stage (shape and ring) and the words
	var sx, sy, sw, sh, tx, ty, tw, th2 float32
	if wide {
		sw = w * 0.42
		sx, sy, sh = x, y, h
		tx, ty, tw, th2 = x+sw, y, w-sw, h
	} else {
		sh = h * 0.42
		sx, sy, sw = x, y, w
		tx, ty, tw, th2 = x, y+sh, w, h-sh
	}
	// ---- the stage
	scx, scy := sx+sw/2, sy+sh/2
	R := minf(sw, sh) * 0.30
	if R < u.dp(24) {
		R = u.dp(24)
	}
	ringR := R * 1.5
	thick := u.dp(3)
	u.arc(scx, scy, ringR, thick, 0, 360, al(th.Row, 1))
	if frac > 0.004 {
		u.arc(scx, scy, ringR, thick, -90, -90+360*float64(frac), al(th.Accent, 1))
	}
	shape := theShape()
	rot := t*0.55 + 0.4
	tilt := 0.42
	proj := func(p [3]float64) (px, py float32, z float64) {
		x1 := p[0]*math.Cos(rot) + p[2]*math.Sin(rot)
		z1 := -p[0]*math.Sin(rot) + p[2]*math.Cos(rot)
		y2 := p[1]*math.Cos(tilt) - z1*math.Sin(tilt)
		z2 := p[1]*math.Sin(tilt) + z1*math.Cos(tilt)
		k := 1 / (1 + 0.18*z2)
		return scx + float32(x1*k)*R, scy - float32(y2*k)*R, z2
	}
	type pv struct {
		x, y float32
		z    float64
	}
	var pts [12]pv
	for i, v := range shape.v {
		px, py, z := proj(v)
		pts[i] = pv{px, py, z}
	}
	ne := float32(len(shape.edges))
	prog := frac * ne * 1.02
	edgeK := func(i int) float32 { return clamp01(prog - float32(i)) }
	// faces first (only the ones facing us, once all three of their edges are drawn)
	fillK := clamp01(frac*1.2)*0.10 + dk*0.10
	for _, f := range shape.faces {
		a, b, d := pts[f[0]], pts[f[1]], pts[f[2]]
		cross := (b.x-a.x)*(d.y-a.y) - (b.y-a.y)*(d.x-a.x)
		if cross > 0 { // wound the other way: facing away
			continue
		}
		done := true
		for ei, e := range shape.edges {
			in := func(v int) bool { return v == f[0] || v == f[1] || v == f[2] }
			if in(e[0]) && in(e[1]) && edgeK(ei) < 1 {
				done = false
			}
		}
		if done {
			c.FillTriangle(a.x, a.y, b.x, b.y, d.x, d.y, al(th.Accent, fillK))
		}
	}
	vis := [12]float32{}
	for i, e := range shape.edges {
		k := edgeK(i)
		if k <= 0 {
			continue
		}
		a, b := pts[e[0]], pts[e[1]]
		bx, by := a.x+(b.x-a.x)*k, a.y+(b.y-a.y)*k
		front := (a.z+b.z)/2 < 0.05
		col := th.Text.WithAlpha(0x70)
		lw := u.dp(1.3)
		if front {
			col = th.Text.WithAlpha(0xd8)
			lw = u.dp(1.7)
		}
		if k < 1 { // the edge being drawn glows in the accent color
			col, lw = th.Accent, u.dp(2.2)
		}
		c.Line(a.x, a.y, bx, by, lw, al(col, 1))
		vis[e[0]], vis[e[1]] = 1, 1
	}
	for i, p := range pts {
		if vis[i] > 0 {
			r := u.dp(2.6)
			col := th.AccentText
			if p.z > 0.05 {
				r, col = u.dp(1.8), th.Accent.WithAlpha(0x90)
			}
			c.FillCircle(p.x, p.y, r, al(col, 1))
		}
	}
	// the check mark badge at the top of the ring
	if dk > 0 {
		br := u.dp(17) * easeOutBack(clamp01(dk/0.4))
		bx, by := scx, scy-ringR
		c.FillCircle(bx, by, br+u.dp(3), al(th.Card, 1))
		c.FillCircle(bx, by, br, al(th.Accent, 1))
		if is := br * 1.15; is > 2 {
			c.DrawIcon(IconCheck, bx-is/2, by-is/2, is, al(th.OnAccent, 1))
		}
	}

	// ---- the words
	px := tx + u.dp(28)
	pw := tw - u.dp(56)
	if wide {
		px = tx + u.dp(8)
		pw = tw - u.dp(36)
	}
	kf, tf, sf, lf := u.F(6, 11.5), u.F(7, 24), u.F(4, 13.5), u.F(4, 13.5)
	steps := loadSteps[st.kind]
	cur := int(frac * float32(len(steps)))
	if cur >= len(steps) {
		cur = len(steps) - 1
	}
	titles := loadTitles[st.kind]
	out, in := 1-clamp01(dk*4), clamp01((dk-0.2)*3)
	line := steps[cur] + "..."
	if st.kind == loadImport && cur == 0 && st.label != "" {
		line = "Reading " + st.label + "..."
	}
	blockH := kf.Ascent + kf.Descent + u.dp(8) + tf.Ascent + tf.Descent + u.dp(4) + sf.Ascent + sf.Descent + u.dp(18) +
		float32(len(steps))*u.dp(26) + u.dp(12) + u.dp(8) + u.dp(10) + lf.Ascent
	yy := ty + (th2-blockH)/2
	if yy < ty+u.dp(10) {
		yy = ty + u.dp(10)
	}
	c.Text(kf, loadKinds[st.kind], px, yy+kf.Ascent, al(th.AccentText, 1))
	yy += kf.Ascent + kf.Descent + u.dp(8)
	say := func(f *gfx.Face, s string, by float32, col gfx.Color, k float32) {
		if k > 0.01 {
			c.Text(f, f.Fit(s, pw), px, by, al(col, k))
		}
	}
	say(tf, titles.doing, yy+tf.Ascent, th.Text, out)
	say(tf, titles.done, yy+tf.Ascent, th.Text, in)
	yy += tf.Ascent + tf.Descent + u.dp(4)
	say(sf, line, yy+sf.Ascent, th.Muted, out)
	say(sf, titles.after+"...", yy+sf.Ascent, th.Muted, in)
	yy += sf.Ascent + sf.Descent + u.dp(18)
	// the checklist
	for i, s := range steps {
		ry := yy + float32(i)*u.dp(26)
		dot := u.dp(9)
		dx, dyc := px+dot, ry+u.dp(13)
		switch {
		case i < cur || dk > 0:
			c.FillCircle(dx, dyc, dot, al(th.Accent, 1))
			is := dot * 1.25
			c.DrawIcon(IconCheck, dx-is/2, dyc-is/2, is, al(th.OnAccent, 1))
		case i == cur:
			c.FillCircle(dx, dyc, dot, al(th.Accent, 0.28))
			c.FillCircle(dx, dyc, dot*0.45, al(th.Accent, 1))
		default:
			c.FillCircle(dx, dyc, dot, al(th.Row, 1))
			c.FillCircle(dx, dyc, dot-u.dp(1.5), al(th.Card, 1))
		}
		col := th.Muted
		if i == cur && dk == 0 {
			col = th.Text
		} else if i < cur || dk > 0 {
			col = th.Body
		}
		c.Text(lf, lf.Fit(s, pw-dot*2-u.dp(12)), px+dot*2+u.dp(12), dyc+(lf.Ascent-lf.Descent)/2, al(col, 1))
	}
	yy += float32(len(steps))*u.dp(26) + u.dp(12)
	// progress bar and percent
	pct := itoa(int(frac*100+0.5)) + "%"
	pf := u.F(5, 12.5)
	pwid := pf.Width("100%") + u.dp(8)
	bw, bh := pw-pwid-u.dp(10), u.dp(6)
	bk := 1 - clamp01(dk*0.0)
	c.FillRoundRect(px, yy, bw, bh, bh/2, al(th.Row, bk))
	if fw := bw * frac; fw > bh {
		c.FillRoundRect(px, yy, fw, bh, bh/2, al(th.Accent, bk))
		// a moving highlight while the work goes on
		if st.doneAt.IsZero() {
			hx := px + fw*float32(math.Mod(t*0.9, 1))
			c.FillRoundRect(hx-u.dp(10), yy, u.dp(20), bh, bh/2, al(gfx.RGBA(0xffffff, 0x50), 1))
		}
	}
	c.Text(pf, pct, px+bw+u.dp(10)+(pwid-pf.Width(pct))/2, yy+bh/2+(pf.Ascent-pf.Descent)/2, al(th.Muted, 1))

	// a tip under the card
	tipI := int(st.t0.Unix()%int64(len(loadTips)) + int64(len(loadTips)))
	tip := loadTips[tipI%len(loadTips)]
	if tipI%len(loadTips) == 0 {
		tip = "Press " + KeyText(a.shortcut("palette")) + " to search every command."
	}
	if yy2 := y + h + u.dp(18); yy2+sf.Ascent < cy+ch {
		tf2 := u.F(4, 12.5)
		s := "Tip: " + tip
		tw := cw - u.dp(40)
		if tw > u.dp(520) {
			tw = u.dp(520)
		}
		if tf2.Width(s) <= tw {
			c.Text(tf2, s, cx+(cw-tf2.Width(s))/2, yy2+tf2.Ascent, al(th.Muted, 0.9))
		} else if yy2+u.ParaHeight(tf2, s, tw, 1.3) < cy+ch {
			u.Para(tf2, s, cx+(cw-tw)/2, yy2, tw, al(th.Muted, 0.9), 1.3)
		}
	}
	u.Wake(16 * time.Millisecond)
}
