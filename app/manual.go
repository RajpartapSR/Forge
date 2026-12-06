package app

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/png"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"forge/assets"
	"forge/gfx"
)

// The Manual Book is a long illustrated page, laid out like the pages of a book: a cover with a table of
// contents, then chapters made of headings, paragraphs, tips, key tables and screenshots. A slider at the
// bottom jumps between chapters. The text lives in manualtext.go and the screenshots in assets/manual.

type mkind int

const (
	mkTocRow  mkind = iota // one line of the contents; n is the chapter index
	mkCover                // title block
	mkChapter              // chapter opening
	mkLead                 // larger opening paragraph
	mkPara
	mkH2
	mkBullet
	mkStep
	mkCallout // n: 0 tip, 1 note, 2 caution
	mkKeys
	mkFig
	mkRule
)

type mkey struct{ keys, what string }

type mitem struct {
	kind   mkind
	a, b   string // text, or title and tagline
	n      int
	keys   []mkey
	legend []string
	id     string // figure id
}

type manualChapter struct {
	title, tagline string
	items          []mitem
}

// laid is one item after layout.
type mlaid struct {
	it     *mitem
	y, h   float32
	lines  []string
	num    string // figure number, step number or chapter label
	ch     int    // chapter stop it belongs to (0 is the cover)
	kw     float32
	figW   float32
	figH   float32
	legCol int
}

// mfig is a screenshot: its size comes from the index, its pixels are decoded when it first comes into view.
type mfig struct {
	w, h      int
	scale     float32
	callouts  int
	mips      []*image.RGBA
	loaded    bool
	failed    bool
	loadedFor bool // the theme the pixels were loaded for (true = dark)
}

type mbook struct {
	// layout cache
	lw, lsc float32
	items   []mlaid
	chStart []float32
	total   float32
	pageTop float32
	viewH   float32
	// scrolling
	target    float32
	animating bool
	lastSet   float32
	drag      bool
	dragStop  int
	// figures
	index  map[string]*mfig
	loads  int
	figDrk bool
	// remembered for resize
	anchorCh   int
	anchorFrac float32
}

const manualID = "manual"

// Reading comfort: lines of text stop at mbMeasure so they stay easy to follow on a wide window, while figures,
// the contents list and the page itself use all the room there is.
const (
	mbMeasure = 780  // widest line of text, in dp
	mbBodySz  = 15.5 // body text size, in dp
	mbLeadSz  = 17.5 // opening paragraph of a chapter
	mbLine    = 1.6  // line spacing of body text
	mbSide    = 268  // width of the chapter list beside the page on a wide window
	mbPageMax = 1120 // widest page
)

// mbTextW is the width a line of text may take on a page whose inner width is iw.
func mbTextW(u *UI, iw float32) float32 { return minf(iw, u.dp(mbMeasure)) }

// stops is the number of places the slider can jump to: the cover plus every chapter.
func manualStops() int { return len(manualChapters) + 1 }

// parseIndex reads assets/manual/index.txt: "id width height scale callouts" per line.
func (mb *mbook) loadIndex() {
	if mb.index != nil {
		return
	}
	mb.index = map[string]*mfig{}
	b, err := assets.FS.ReadFile("manual/index.txt")
	if err != nil {
		return
	}
	for _, ln := range strings.Split(string(b), "\n") {
		f := strings.Fields(ln)
		if len(f) < 5 {
			continue
		}
		w, e1 := strconv.Atoi(f[1])
		h, e2 := strconv.Atoi(f[2])
		sc, e3 := strconv.ParseFloat(f[3], 32)
		n, e4 := strconv.Atoi(f[4])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || w < 1 || h < 1 || sc <= 0 {
			continue
		}
		mb.index[f[0]] = &mfig{w: w, h: h, scale: float32(sc), callouts: n}
	}
}

// load decodes the screenshot for the current theme (at most one or two per frame, so scrolling stays smooth).
func (mb *mbook) load(f *mfig, id string, dark bool) {
	if f.failed || (f.loaded && f.loadedFor == dark) {
		return
	}
	suffix := "-light.png"
	if dark {
		suffix = "-dark.png"
	}
	data, err := assets.FS.ReadFile("manual/" + id + suffix)
	if err != nil {
		f.failed = true
		return
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		f.failed = true
		return
	}
	rgba := image.NewRGBA(im.Bounds())
	draw.Draw(rgba, rgba.Bounds(), im, im.Bounds().Min, draw.Src)
	f.mips = gfx.BuildMips(rgba)
	f.loaded, f.loadedFor = true, dark
	mb.loads++
}

// layout measures the whole book for a text width and display scale.
func (a *App) manualLayout(mb *mbook, iw float32) {
	u := a.UI
	mb.loadIndex()
	mb.items = mb.items[:0]
	mb.chStart = make([]float32, manualStops())
	y := float32(0)
	add := func(it *mitem, h float32, lines []string, num string, ch int) *mlaid {
		mb.items = append(mb.items, mlaid{it: it, y: y, h: h, lines: lines, num: num, ch: ch})
		l := &mb.items[len(mb.items)-1]
		y += h
		return l
	}
	body, lead := u.F(4, mbBodySz), u.F(4, mbLeadSz)
	tw := mbTextW(u, iw)
	bh := func(s string, w float32) ([]string, float32) {
		l := u.Lines(body, s, w)
		return l, float32(len(l)) * (body.Ascent + body.Descent) * mbLine
	}

	// every table of keys in the book puts its descriptions in the same column: the widest key list sets it
	kf := u.F(6, 12)
	gkw := float32(0)
	for ci := range manualChapters {
		for k := range manualChapters[ci].items {
			for _, ky := range manualChapters[ci].items[k].keys {
				gkw = maxf(gkw, manualKeysWidth(u, kf, ky.keys))
			}
		}
	}
	gkw = minf(gkw, tw*0.46)

	cover := &mitem{kind: mkCover}
	add(cover, u.dp(410), nil, "", 0)
	for i := range manualChapters {
		add(&mitem{kind: mkTocRow, n: i + 1}, u.dp(50), nil, "", 0)
	}
	y += u.dp(10)

	for ci := range manualChapters {
		c := &manualChapters[ci]
		stop := ci + 1
		// chapter opening
		tf := u.F(7, 31)
		tl := u.Lines(tf, c.title, iw)
		h := u.dp(64) + u.dp(20) + float32(len(tl))*(tf.Ascent+tf.Descent)*1.12 + u.dp(8)
		var tag []string
		if c.tagline != "" {
			sf := u.F(4, 15)
			tag = u.Lines(sf, c.tagline, iw)
			h += float32(len(tag)) * (sf.Ascent + sf.Descent) * 1.4
		}
		h += u.dp(34)
		mb.chStart[stop] = y
		op := &mitem{kind: mkChapter, a: c.title, b: c.tagline, n: stop}
		l := add(op, h, append(append([]string{}, tl...), tag...), "Chapter "+strconv.Itoa(stop), stop)
		l.legCol = len(tl) // how many of the lines are the title
		step, fig := 0, 0
		for k := range c.items {
			it := &c.items[k]
			if it.kind != mkStep {
				step = 0
			}
			switch it.kind {
			case mkLead:
				ls := u.Lines(lead, it.a, tw)
				add(it, float32(len(ls))*(lead.Ascent+lead.Descent)*1.5+u.dp(16), ls, "", stop)
			case mkPara:
				ls, hh := bh(it.a, tw)
				add(it, hh+u.dp(14), ls, "", stop)
			case mkH2:
				hf := u.F(7, 19)
				ls := u.Lines(hf, it.a, iw-u.dp(18))
				add(it, u.dp(26)+float32(len(ls))*(hf.Ascent+hf.Descent)*1.2+u.dp(8), ls, "", stop)
			case mkBullet:
				ls, hh := bh(it.a, tw-u.dp(24))
				add(it, hh+u.dp(8), ls, "", stop)
			case mkStep:
				step++
				ls, hh := bh(it.a, tw-u.dp(44))
				if hh < u.dp(28) {
					hh = u.dp(28)
				}
				add(it, hh+u.dp(8), ls, strconv.Itoa(step), stop)
			case mkCallout:
				ls, hh := bh(it.a, tw-u.dp(34))
				add(it, hh+u.dp(44), ls, "", stop)
			case mkKeys:
				kw := gkw
				hh := u.dp(6)
				for _, k := range it.keys {
					ls := u.Lines(body, k.what, tw-kw-u.dp(18))
					rh := maxf(float32(len(ls))*(body.Ascent+body.Descent)*1.45, u.dp(24)) + u.dp(10)
					hh += rh
				}
				l := add(it, hh+u.dp(26), nil, "", stop)
				l.kw = kw
			case mkFig:
				fig++
				num := strconv.Itoa(stop) + "." + strconv.Itoa(fig)
				f := mb.index[it.id]
				fw, fh := iw, iw*0.625
				if f != nil {
					fw = minf(iw, float32(f.w)/f.scale*u.Sc)
					fh = fw * float32(f.h) / float32(f.w)
				}
				cf := u.F(4, 13)
				cap := u.Lines(cf, "Figure "+num+"  -  "+it.a, iw)
				hh := fh + u.dp(12) + float32(len(cap))*(cf.Ascent+cf.Descent)*1.4 + u.dp(8)
				cols := 1
				if len(it.legend) >= 4 && iw >= u.dp(520) {
					cols = 2
				}
				if len(it.legend) > 0 {
					hh += u.dp(6)
					rows := (len(it.legend) + cols - 1) / cols
					lf := u.F(4, 13)
					cw := (iw - u.dp(14)*float32(cols-1)) / float32(cols)
					for r := 0; r < rows; r++ {
						rh := float32(0)
						for cc := 0; cc < cols; cc++ {
							if i := r + cc*rows; i < len(it.legend) {
								rh = maxf(rh, float32(len(u.Lines(lf, it.legend[i], cw-u.dp(30))))*(lf.Ascent+lf.Descent)*1.4+u.dp(6))
							}
						}
						hh += maxf(rh, u.dp(26))
					}
				}
				l := add(it, hh+u.dp(18), cap, num, stop)
				l.figW, l.figH, l.legCol = fw, fh, cols
			case mkRule:
				add(it, u.dp(44), nil, "", stop)
			}
		}
		y += u.dp(40) // space before the next chapter
	}
	mb.total = y
}

func manualKeysWidth(u *UI, kf *gfx.Face, keys string) float32 {
	w := float32(0)
	for ai, alt := range strings.Split(keys, " / ") {
		if ai > 0 {
			w += u.dp(14)
		}
		for ki, k := range strings.Split(alt, " + ") {
			if ki > 0 {
				w += u.dp(10)
			}
			w += kf.Width(k) + u.dp(14)
		}
	}
	return w
}

// manualStop is the chapter the reader is in: the last one that has started a little above the top edge.
func (mb *mbook) stopAt(off float32, u *UI) int {
	cur := 0
	ro := off + u.dp(40)
	for i, s := range mb.chStart {
		if i > 0 && s <= ro {
			cur = i
		}
	}
	return cur
}

// position is where the slider thumb sits (in stops, with a fraction between two of them).
func (mb *mbook) position(off float32, u *UI) float32 {
	n := manualStops()
	ro := off + u.dp(40)
	if ro < mb.chStart[1] {
		// on the cover: slide from stop 0 towards 1
		if mb.chStart[1] <= 0 {
			return 0
		}
		return clampf(ro/mb.chStart[1], 0, 1)
	}
	for i := 1; i < n; i++ {
		end := mb.total
		if i+1 < n {
			end = mb.chStart[i+1]
		}
		if ro < end || i == n-1 {
			span := end - mb.chStart[i]
			if span <= 0 {
				return float32(i)
			}
			if i == n-1 {
				return float32(i)
			}
			return float32(i) + clampf((ro-mb.chStart[i])/span, 0, 1)
		}
	}
	return float32(n - 1)
}

func clampf(v, lo, hi float32) float32 {
	return float32(math.Max(float64(lo), math.Min(float64(hi), float64(v))))
}

// jump scrolls to the start of a stop (the cover is 0), easing there.
func (mb *mbook) jump(stop int) {
	if stop < 0 {
		stop = 0
	}
	if stop >= len(mb.chStart) {
		stop = len(mb.chStart) - 1
	}
	mb.target = mb.chStart[stop]
	if stop > 0 {
		mb.target -= 8
	}
	mb.animating = true
}

// drawManual draws the Manual Book page inside the region.
func (a *App) drawManual(cx, cy, cw, ch float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	if a.mb == nil {
		a.mb = &mbook{}
	}
	mb := a.mb
	mb.loads = 0
	n := manualStops()

	barH := u.dp(48)
	vh := ch - barH
	if vh < u.dp(60) {
		vh = ch
		barH = 0
	}

	// page geometry: on a wide window the chapter list takes the left side and the page the rest
	sw := float32(0)
	if cw >= u.dp(1000) && vh >= u.dp(300) {
		sw = u.dp(mbSide)
	}
	rx, rw := cx+sw, cw-sw
	pw := rw - 2*u.dp(18)
	if pw > u.dp(mbPageMax) {
		pw = u.dp(mbPageMax)
	}
	if pw < u.dp(200) {
		pw = rw
	}
	pad := minf(u.dp(56), pw*0.07)
	iw := pw - 2*pad
	px := rx + (rw-pw)/2
	ix := px + pad

	// keep the reading place when the page is laid out again (a resize or a change of scale)
	offNow := float32(0)
	if st := u.scrolls[manualID]; st != nil {
		offNow = st.y
	}
	if mb.items == nil || math.Abs(float64(mb.lw-iw)) > 0.5 || mb.lsc != u.Sc {
		if mb.items != nil && len(mb.chStart) == n {
			s := mb.stopAt(offNow, u)
			end := mb.total
			if s+1 < n {
				end = mb.chStart[s+1]
			}
			mb.anchorCh = s
			mb.anchorFrac = 0
			if end > mb.chStart[s] {
				mb.anchorFrac = (offNow - mb.chStart[s]) / (end - mb.chStart[s])
			}
		} else {
			mb.anchorCh, mb.anchorFrac = -1, 0
		}
		a.manualLayout(mb, iw)
		mb.lw, mb.lsc = iw, u.Sc
		if mb.anchorCh >= 0 {
			end := mb.total
			if mb.anchorCh+1 < n {
				end = mb.chStart[mb.anchorCh+1]
			}
			u.ScrollTo(manualID, mb.chStart[mb.anchorCh]+mb.anchorFrac*(end-mb.chStart[mb.anchorCh]))
			mb.animating = false
		}
	}
	// the last chapter must be able to reach the top of the window, or its slider stop could never be reached
	content := mb.total
	if last := mb.chStart[n-1]; content-last < vh {
		content = last + vh
	}

	c.FillRectF(cx, cy, cw, ch, th.Bg)

	// keyboard: chapters with Left and Right, pages with PageUp and PageDown, lines with the arrows
	off0 := float32(0)
	if st := u.scrolls[manualID]; st != nil {
		off0 = st.y
	}
	cur := mb.stopAt(off0, u)
	if u.focus == "" && !u.blocked() {
		for _, k := range u.In.Keys {
			switch k.Key {
			case KeyRight:
				mb.jump(cur + 1)
			case KeyLeft:
				if cur > 0 && off0 > mb.chStart[cur]+u.dp(60) {
					mb.jump(cur)
				} else {
					mb.jump(cur - 1)
				}
			case KeyHome:
				mb.jump(0)
			case KeyEnd:
				mb.jump(n - 1)
			case KeyPageDown:
				mb.target, mb.animating = off0+vh*0.9, true
			case KeyPageUp:
				mb.target, mb.animating = off0-vh*0.9, true
			case KeyDown:
				mb.target, mb.animating = off0+u.dp(80), true
			case KeyUp:
				mb.target, mb.animating = off0-u.dp(80), true
			}
		}
	}

	// the page
	off := u.BeginScroll(manualID, rx, cy, rw, vh)
	if mb.animating {
		if math.Abs(float64(off-mb.lastSet)) > 1.5 { // the wheel or the scroll bar took over
			mb.animating = false
		}
	}
	maxOff := maxf(content-vh, 0)
	if mb.animating {
		tgt := clampf(mb.target, 0, maxOff)
		d := tgt - off
		if math.Abs(float64(d)) < 1 {
			off, mb.animating = tgt, false
		} else {
			step := d * 0.22
			if math.Abs(float64(step)) < 2 {
				step = float32(math.Copysign(2, float64(d)))
				if math.Abs(float64(d)) < 2 {
					step = d
				}
			}
			off += step
			u.Wake(8 * time.Millisecond)
		}
		u.ScrollTo(manualID, off)
	}
	mb.lastSet = off
	y0 := cy - off
	// the page itself
	top, bot := maxf(cy, y0), minf(cy+vh, y0+mb.total+u.dp(12))
	if bot > top {
		c.FillRectF(px, top, pw, bot-top, th.Card)
		c.FillRectF(px, top, 1, bot-top, th.Stroke)
		c.FillRectF(px+pw-1, top, 1, bot-top, th.Stroke)
		if y0 >= cy {
			c.FillRectF(px, y0, pw, 1, th.Stroke)
		}
	}
	for i := range mb.items {
		l := &mb.items[i]
		ty := y0 + l.y
		if ty+l.h < cy-u.dp(20) || ty > cy+vh+u.dp(20) {
			continue
		}
		a.manualDraw(mb, l, ix, ty, iw, pw, px)
	}
	u.EndScroll(manualID, rx, cy, rw, vh, content)
	mb.viewH = vh
	if sw > 0 {
		a.manualSide(mb, cx, cy, sw, vh, mb.stopAt(off, u))
	}
	if barH > 0 { // drawn last so its tooltip bubble sits above the page
		a.manualSlider(mb, cx, cy+vh, cw, barH, off, mb.stopAt(off, u))
		if mb.animating {
			u.Wake(8 * time.Millisecond)
		}
	}
	if mb.loads > 0 {
		u.Wake(1 * time.Millisecond) // more pictures may be waiting to load
	}
	_ = ch
}

// manualDraw draws one laid-out item with its top at ty.
func (a *App) manualDraw(mb *mbook, l *mlaid, x, ty, w, pw, px float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	body := u.F(4, mbBodySz)
	bl := (body.Ascent + body.Descent) * mbLine
	tw := mbTextW(u, w)
	text := func(f *gfx.Face, lines []string, x, y, mul float32, col gfx.Color) {
		lh := (f.Ascent + f.Descent) * mul
		for i, ln := range lines {
			c.Text(f, ln, x, y+float32(i)*lh+f.Ascent+(lh-(f.Ascent+f.Descent))/2, col)
		}
	}
	switch l.it.kind {
	case mkCover:
		a.manualCover(mb, l, x, ty, w, pw, px)
	case mkTocRow:
		a.manualTocRow(mb, l, x+(w-tw)/2, ty, tw)
	case mkChapter:
		// a quiet rule, then the chapter label, big title and tagline
		cy := ty + u.dp(34)
		c.FillRectF(x, cy-u.dp(24), w, 1, th.Stroke)
		lf := u.F(7, 11.5)
		c.Text(lf, l.num, x, cy+u.dp(12)+lf.Ascent, th.AccentText)
		y := cy + u.dp(34)
		tf := u.F(7, 31)
		titleLines := l.legCol
		text(tf, l.lines[:titleLines], x, y, 1.12, th.Text)
		y += float32(titleLines) * (tf.Ascent + tf.Descent) * 1.12
		if len(l.lines) > titleLines {
			y += u.dp(8)
			sf := u.F(4, 15)
			text(sf, l.lines[titleLines:], x, y, 1.4, th.Muted)
			y += float32(len(l.lines)-titleLines) * (sf.Ascent + sf.Descent) * 1.4
		}
	case mkLead:
		lf := u.F(4, mbLeadSz)
		text(lf, l.lines, x, ty, 1.5, th.Text)
	case mkPara:
		text(body, l.lines, x, ty, mbLine, th.Body)
	case mkH2:
		hf := u.F(7, 19)
		c.FillRoundRect(x, ty+u.dp(30), u.dp(4), (hf.Ascent+hf.Descent)*0.95, u.dp(2), th.Accent)
		text(hf, l.lines, x+u.dp(14), ty+u.dp(26), 1.2, th.Text)
	case mkBullet:
		c.FillCircle(x+u.dp(7), ty+bl/2, u.dp(2.6), th.Accent)
		text(body, l.lines, x+u.dp(24), ty, mbLine, th.Body)
	case mkStep:
		d := u.dp(26)
		c.FillCircle(x+d/2, ty+d/2+u.dp(1), d/2, th.PillBg)
		nf := u.F(7, 13)
		c.Text(nf, l.num, x+(d-nf.Width(l.num))/2, ty+u.dp(1)+d/2+(nf.Ascent-nf.Descent)/2, th.PillText)
		text(body, l.lines, x+u.dp(44), ty+u.dp(2), mbLine, th.Body)
	case mkCallout:
		col, label := th.AccentText, "Tip"
		switch l.it.n {
		case 1:
			col, label = th.Helper, "Note"
		case 2:
			col, label = th.Danger, "Caution"
		}
		bh := l.h - u.dp(12)
		c.FillRoundRect(x, ty+u.dp(4), tw, bh, u.dp(4), th.Card.Mix(col, 0.11))
		lf := u.F(7, 11)
		c.Text(lf, label, x+u.dp(20), ty+u.dp(18)+lf.Ascent, col)
		text(body, l.lines, x+u.dp(20), ty+u.dp(18)+lf.Ascent+lf.Descent+u.dp(6), mbLine, th.Body)
	case mkKeys:
		a.manualKeys(l, x, ty, tw, body)
	case mkFig:
		a.manualFigure(mb, l, x, ty, w)
	case mkRule:
		for i := -1; i <= 1; i++ {
			c.FillCircle(x+w/2+float32(i)*u.dp(14), ty+u.dp(22), u.dp(2.4), th.Muted.WithAlpha(0x90))
		}
	}
}

func (a *App) manualCover(mb *mbook, l *mlaid, x, ty, w, pw, px float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	ls := u.dp(76)
	cx := x + w/2
	u.DrawLogo(cx-ls/2, ty+u.dp(40), ls, 255)
	tf := u.F(7, 44)
	t := "Forge"
	c.Text(tf, t, cx-tf.Width(t)/2, ty+u.dp(40)+ls+u.dp(18)+tf.Ascent, th.Text)
	y := ty + u.dp(40) + ls + u.dp(18) + tf.Ascent + tf.Descent + u.dp(2)
	sf := u.F(7, 15)
	st := "Manual"
	sw := sf.Width(st)
	c.Text(sf, st, cx-sw/2, y+sf.Ascent, th.AccentText)
	y += sf.Ascent + sf.Descent + u.dp(14)
	vf := u.F(5, 12.5)
	vs := "Version " + a.Version
	c.Text(vf, vs, cx-vf.Width(vs)/2, y+vf.Ascent, th.Muted)
	y += vf.Ascent + vf.Descent + u.dp(18)
	for i := -1; i <= 1; i++ {
		c.FillCircle(cx+float32(i)*u.dp(14), y+u.dp(4), u.dp(2.4), th.Muted.WithAlpha(0x90))
	}
	y += u.dp(26)
	bf := u.F(4, 14.5)
	intro := "Everything Forge does, one chapter at a time. Read it from the start, or use the slider below to jump straight to what you need."
	ls2 := u.Lines(bf, intro, minf(w, u.dp(460)))
	for i, ln := range ls2 {
		lw := bf.Width(ln)
		c.Text(bf, ln, cx-lw/2, y+float32(i)*(bf.Ascent+bf.Descent)*1.5+bf.Ascent, th.Muted)
	}
	y += float32(len(ls2))*(bf.Ascent+bf.Descent)*1.5 + u.dp(22)
	hf := u.F(7, 12)
	hs := "Contents"
	tw := mbTextW(u, w)
	lx := x + (w-tw)/2
	c.Text(hf, hs, lx, ty+l.h-u.dp(14)-hf.Descent, th.Muted)
	c.FillRectF(lx, ty+l.h-u.dp(8), tw, 1, th.Stroke)
}

func (a *App) manualTocRow(mb *mbook, l *mlaid, x, ty, w float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	ch := &manualChapters[l.it.n-1]
	id := "mb-toc" + strconv.Itoa(l.it.n)
	hover, down, clicked := u.behave(id, x-u.dp(8), ty, w+u.dp(16), l.h-u.dp(2), true)
	if hover || down {
		c.FillRoundRect(x-u.dp(8), ty, w+u.dp(16), l.h-u.dp(2), u.dp(5), th.Row.WithAlpha(0xb0))
	}
	d := u.dp(28)
	c.FillCircle(x+d/2, ty+l.h/2, d/2, th.PillBg)
	nf := u.F(7, 13)
	ns := strconv.Itoa(l.it.n)
	c.Text(nf, ns, x+(d-nf.Width(ns))/2, ty+l.h/2+(nf.Ascent-nf.Descent)/2, th.PillText)
	tx := x + d + u.dp(14)
	f1, f2 := u.F(6, 15), u.F(4, 12.5)
	tw := w - d - u.dp(14) - u.dp(24)
	tot := f1.Ascent + f1.Descent + f2.Ascent + f2.Descent + u.dp(1)
	by := ty + (l.h-u.dp(2)-tot)/2
	c.Text(f1, f1.Fit(ch.title, tw), tx, by+f1.Ascent, th.Text)
	c.Text(f2, f2.Fit(ch.tagline, tw), tx, by+f1.Ascent+f1.Descent+u.dp(1)+f2.Ascent, th.Muted)
	cxr := x + w - u.dp(8)
	c.Line(cxr-u.dp(4), ty+l.h/2-u.dp(5), cxr+u.dp(1), ty+l.h/2, u.dp(1.6), th.Muted)
	c.Line(cxr+u.dp(1), ty+l.h/2, cxr-u.dp(4), ty+l.h/2+u.dp(5), u.dp(1.6), th.Muted)
	if clicked {
		mb.jump(l.it.n)
	}
}

// manualKeys draws a two-column list of key combinations and what they do.
func (a *App) manualKeys(l *mlaid, x, ty, w float32, body *gfx.Face) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	kf := u.F(6, 12)
	ty += u.dp(10)
	y := ty + u.dp(6)
	c.FillRectF(x, ty+u.dp(2), w, 1, th.Stroke)
	for i, k := range l.it.keys {
		ls := u.Lines(body, k.what, w-l.kw-u.dp(18))
		rh := maxf(float32(len(ls))*(body.Ascent+body.Descent)*1.45, u.dp(24)) + u.dp(10)
		// chips
		cxk := x
		chipH := u.dp(22)
		cyk := y + u.dp(5)
		for ai, alt := range strings.Split(k.keys, " / ") {
			if ai > 0 {
				c.Text(u.F(4, 11.5), "or", cxk+u.dp(3), cyk+chipH/2+(kf.Ascent-kf.Descent)/2, th.Muted)
				cxk += u.dp(14)
			}
			for ki, key := range strings.Split(alt, " + ") {
				if ki > 0 {
					c.Text(kf, "+", cxk+u.dp(2), cyk+chipH/2+(kf.Ascent-kf.Descent)/2, th.Muted)
					cxk += u.dp(10)
				}
				kw := kf.Width(key) + u.dp(14)
				c.FillRoundRect(cxk, cyk+u.dp(1), kw, chipH, u.dp(4), th.Stroke)
				c.FillRoundRect(cxk, cyk, kw, chipH, u.dp(4), th.KeyCap)
				c.Text(kf, key, cxk+u.dp(7), cyk+chipH/2+(kf.Ascent-kf.Descent)/2, th.Text)
				cxk += kw
			}
		}
		lh := (body.Ascent + body.Descent) * 1.45
		for j, ln := range ls {
			c.Text(body, ln, x+l.kw+u.dp(18), y+u.dp(5)+float32(j)*lh+body.Ascent+(lh-(body.Ascent+body.Descent))/2-u.dp(1), th.Body)
		}
		y += rh
		if i < len(l.it.keys)-1 {
			c.FillRectF(x, y-u.dp(1), w, 1, th.Stroke.WithAlpha(0x70))
		}
	}
	c.FillRectF(x, y+u.dp(2), w, 1, th.Stroke)
}

// manualFigure draws a screenshot with its caption and the numbered legend that goes with its callouts.
func (a *App) manualFigure(mb *mbook, l *mlaid, x, ty, w float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	it := l.it
	fx := x + (w-l.figW)/2
	fy := ty + u.dp(6)
	c.FillRoundRect(fx-1, fy-1, l.figW+2, l.figH+2, u.dp(5), th.Stroke)
	c.FillRoundRect(fx, fy, l.figW, l.figH, u.dp(4), th.Row)
	f := mb.index[it.id]
	switch {
	case f == nil || f.failed:
		pf := u.F(4, 13)
		msg := "Picture unavailable"
		c.Text(pf, msg, fx+(l.figW-pf.Width(msg))/2, fy+l.figH/2+(pf.Ascent-pf.Descent)/2, th.Muted)
	default:
		// decode only what is about to be seen, and only a couple of pictures per frame
		cl := c.Clip()
		vis := fy+l.figH > float32(cl.Min.Y)-u.dp(300) && fy < float32(cl.Max.Y)+u.dp(300)
		if vis && mb.loads < 2 {
			mb.load(f, it.id, th.Dark)
		}
		if f.loaded && f.loadedFor == th.Dark {
			c.PushClip(roundRectOf(fx, fy, l.figW, l.figH).Intersect(c.Clip()))
			c.DrawMipImage(f.mips, fx, fy, fx+l.figW, fy+l.figH, 255)
			c.PopClip()
		} else {
			pf := u.F(4, 13)
			msg := "Loading picture..."
			c.Text(pf, msg, fx+(l.figW-pf.Width(msg))/2, fy+l.figH/2+(pf.Ascent-pf.Descent)/2, th.Muted)
		}
	}
	y := fy + l.figH + u.dp(12)
	cf := u.F(4, 13)
	lh := (cf.Ascent + cf.Descent) * 1.4
	for i, ln := range l.lines {
		if i == 0 && strings.HasPrefix(ln, "Figure "+l.num) {
			lead := "Figure " + l.num
			bf := u.F(7, 13)
			c.Text(bf, lead, x, y+bf.Ascent+(lh-(bf.Ascent+bf.Descent))/2, th.PillText)
			c.Text(cf, ln[len(lead):], x+bf.Width(lead), y+cf.Ascent+(lh-(cf.Ascent+cf.Descent))/2, th.Muted)
		} else {
			c.Text(cf, ln, x, y+float32(i)*lh+cf.Ascent+(lh-(cf.Ascent+cf.Descent))/2, th.Muted)
		}
	}
	y += float32(len(l.lines))*lh + u.dp(14)
	// legend: the numbers match the circles in the picture
	cols := l.legCol
	if cols < 1 {
		cols = 1
	}
	rows := (len(it.legend) + cols - 1) / cols
	cw := (w - u.dp(14)*float32(cols-1)) / float32(cols)
	nf := u.F(7, 11.5)
	lf := u.F(4, 13)
	ry := y
	for r := 0; r < rows; r++ {
		rh := float32(0)
		for cc := 0; cc < cols; cc++ {
			i := r + cc*rows
			if i >= len(it.legend) {
				continue
			}
			lx := x + float32(cc)*(cw+u.dp(14))
			d := u.dp(20)
			c.FillCircle(lx+d/2, ry+d/2+u.dp(1), d/2, th.Accent)
			ns := strconv.Itoa(i + 1)
			c.Text(nf, ns, lx+(d-nf.Width(ns))/2, ry+u.dp(1)+d/2+(nf.Ascent-nf.Descent)/2, th.OnAccent)
			ls := u.Lines(lf, it.legend[i], cw-u.dp(30))
			for j, ln := range ls {
				c.Text(lf, ln, lx+u.dp(30), ry+float32(j)*(lf.Ascent+lf.Descent)*1.4+lf.Ascent+u.dp(1), th.Body)
			}
			rh = maxf(rh, float32(len(ls))*(lf.Ascent+lf.Descent)*1.4+u.dp(6))
		}
		ry += maxf(rh, u.dp(26))
	}
}

// manualSlider draws the chapter slider and handles it: drag the thumb or click a stop to jump, or use the arrows.
func (a *App) manualSlider(mb *mbook, x, y, w, h, off float32, cur int) {
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	n := manualStops()
	c.FillRectF(x, y, w, h, th.Header)
	c.FillRectF(x, y, w, 1, th.Seam)

	// previous / next buttons
	bs := u.dp(30)
	by := y + (h-bs)/2
	chev := func(id string, bx float32, dir float32, enabled bool) bool {
		hover, down, clicked := u.behave(id, bx, by, bs, bs, enabled)
		if hover || down {
			c.FillRoundRect(bx, by, bs, bs, u.dp(5), th.Row)
		}
		col := th.Text
		if !enabled {
			col = th.Muted.WithAlpha(0x70)
		}
		mx, my := bx+bs/2, by+bs/2
		c.Line(mx+dir*u.dp(-3), my-u.dp(6), mx+dir*u.dp(3), my, u.dp(1.8), col)
		c.Line(mx+dir*u.dp(3), my, mx+dir*u.dp(-3), my+u.dp(6), u.dp(1.8), col)
		if hover {
			if dir < 0 {
				u.Tooltip("Previous chapter")
			} else {
				u.Tooltip("Next chapter")
			}
		}
		return clicked
	}
	pad := u.dp(10)
	if chev("mb-prev", x+pad, -1, cur > 0 || off > 4) {
		if cur > 0 && off > mb.chStart[cur]+u.dp(60) {
			mb.jump(cur)
		} else {
			mb.jump(cur - 1)
		}
	}
	if chev("mb-next", x+w-pad-bs, 1, cur < n-1) {
		mb.jump(cur + 1)
	}

	// label
	lf, nf := u.F(6, 13), u.F(7, 12)
	label := "Cover and contents"
	short := "Contents"
	if cur > 0 {
		label = manualChapters[cur-1].title
		short = strconv.Itoa(cur) + " / " + strconv.Itoa(n-1)
	}
	tx := x + pad + bs + u.dp(10)
	trackR := x + w - pad - bs - u.dp(14)
	showLabel := w >= u.dp(640)
	labW := float32(0)
	if showLabel {
		labW = minf(u.dp(230), w*0.3)
		chap := ""
		if cur > 0 {
			chap = strconv.Itoa(cur) + " / " + strconv.Itoa(n-1)
		}
		if chap != "" {
			c.Text(nf, chap, tx, y+h/2+(nf.Ascent-nf.Descent)/2, th.PillText)
		}
		lx := tx + nf.Width("00 / 00") + u.dp(4)
		c.Text(lf, lf.Fit(label, labW-(lx-tx)), lx, y+h/2+(lf.Ascent-lf.Descent)/2, th.Text)
		tx += labW + u.dp(10)
	} else {
		sf := u.F(7, 12)
		c.Text(sf, short, tx, y+h/2+(sf.Ascent-sf.Descent)/2, th.PillText)
		tx += sf.Width("00 / 00") + u.dp(10)
	}
	tl, tr := tx+u.dp(8), trackR
	if tr-tl < u.dp(60) {
		return
	}
	span := tr - tl
	stopX := func(i int) float32 { return tl + span*float32(i)/float32(n-1) }
	ty := y + h/2

	// interaction on the track
	zoneY := ty - u.dp(14)
	hover, down, _ := u.behave("mb-slider", tl-u.dp(10), zoneY, span+u.dp(20), u.dp(28), true)
	idxAt := func(mx float32) int {
		i := int(math.Round(float64((mx - tl) / span * float32(n-1))))
		if i < 0 {
			i = 0
		}
		if i > n-1 {
			i = n - 1
		}
		return i
	}
	if down {
		i := idxAt(in.MX)
		if !mb.drag || i != mb.dragStop {
			mb.jump(i)
		}
		mb.drag, mb.dragStop = true, i
	} else {
		mb.drag = false
	}
	pos := mb.position(off, u)
	if mb.drag {
		pos = float32(mb.dragStop)
	}

	// track, filled part, stops
	c.FillRoundRect(tl, ty-u.dp(1.5), span, u.dp(3), u.dp(1.5), th.Stroke)
	fx := tl + span*pos/float32(n-1)
	c.FillRoundRect(tl, ty-u.dp(1.5), fx-tl, u.dp(3), u.dp(1.5), th.Accent)
	hoverStop := -1
	if hover {
		hoverStop = idxAt(in.MX)
	}
	for i := 0; i < n; i++ {
		sx := stopX(i)
		col := th.Stroke.Mix(th.Muted, 0.5)
		r := u.dp(3.2)
		if float32(i) <= pos+0.001 {
			col = th.Accent
		}
		if i == hoverStop {
			r = u.dp(5)
			col = th.Accent.Mix(th.Text, 0.25)
		}
		c.FillCircle(sx, ty, r, col)
	}
	// thumb
	r := u.dp(8)
	if mb.drag {
		r = u.dp(9.5)
	}
	c.FillCircle(fx, ty+u.dp(1), r+u.dp(1.5), th.Seam)
	c.FillCircle(fx, ty, r, th.Accent)
	c.FillCircle(fx, ty, r*0.38, th.OnAccent)

	// a bubble with the chapter name while pointing at or dragging along the track
	if hoverStop >= 0 || mb.drag {
		i := hoverStop
		if mb.drag {
			i = mb.dragStop
		}
		name := "Cover and contents"
		if i > 0 {
			name = strconv.Itoa(i) + ".  " + manualChapters[i-1].title
		}
		bf := u.F(6, 12.5)
		bw := bf.Width(name) + u.dp(20)
		bx := clampf(stopX(i)-bw/2, x+u.dp(6), x+w-bw-u.dp(6))
		bh := bf.Ascent + bf.Descent + u.dp(12)
		byb := y - bh - u.dp(6)
		c.FillRoundRect(bx-1, byb-1, bw+2, bh+2, u.dp(6), th.Seam)
		c.FillRoundRect(bx, byb, bw, bh, u.dp(5), th.Dialog)
		c.Text(bf, name, bx+u.dp(10), byb+u.dp(6)+bf.Ascent, th.Text)
	}
}

// WidgetRect is where a widget (a button id, "panel:<key>" or "field:<id>") was last drawn, in window pixels.
// The screenshot generator uses it to point at things without hard-coded positions.
func (a *App) WidgetRect(id string) (x, y, w, h float32, ok bool) {
	r, ok := a.UI.rects[id]
	return r[0], r[1], r[2], r[3], ok
}

// ScrollOf is how far a scrolling region (a page or a side list) is scrolled. Tests use it.
func (a *App) ScrollOf(id string) float32 {
	if st := a.UI.scrolls[id]; st != nil {
		return st.y
	}
	return 0
}

// ForgetWidgets drops the remembered widget rectangles, so the next frame records only what it draws. Tests use it to
// tell a widget that is gone from one that was drawn earlier.
func (a *App) ForgetWidgets() { a.UI.rects = nil }

// WidgetIDs lists the widgets drawn since the last ForgetWidgets, in a fixed order. The preview tests use it.
func (a *App) WidgetIDs() []string {
	ids := make([]string, 0, len(a.UI.rects))
	for id := range a.UI.rects {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// StuckReleases counts the times a widget was still holding the mouse after every button was up: it was not drawn on
// the frame of the release, so it never heard it. The window carries on (the hold is dropped), but each one is a
// click that was lost. The preview tests expect none.
func (a *App) StuckReleases() int { return a.UI.stuck }

// ManualChapters is the number of chapters in the Manual Book (the slider has one more stop, for the cover).
func ManualChapters() int { return len(manualChapters) }

// ManualStop is the slider stop the reader is at now (0 is the cover). It is used by the tests.
func (a *App) ManualStop() int {
	if a.mb == nil || len(a.mb.chStart) == 0 {
		return 0
	}
	off := float32(0)
	if st := a.UI.scrolls[manualID]; st != nil {
		off = st.y
	}
	return a.mb.stopAt(off, a.UI)
}

// release lets go of the decoded screenshots (they are decoded again when the book is next opened).
func (mb *mbook) release() {
	for _, f := range mb.index {
		if f.loaded {
			f.mips, f.loaded = nil, false
		}
	}
}

// sideRow is one entry of a list that sits beside a page (chapters of the Manual Book, versions of the Change
// Logs). num may be empty. It reports a click.
func (a *App) sideRow(id string, x, y, w, h float32, num, label string, active bool) bool {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	hover, down, clicked := u.behave(id, x, y, w, h, true)
	switch {
	case active:
		c.FillRoundRect(x, y, w, h, u.dp(6), th.PillBg)
	case hover || down:
		c.FillRoundRect(x, y, w, h, u.dp(6), th.Row.WithAlpha(0x80))
	}
	tx := x + u.dp(12)
	col := th.Body
	if active {
		col = th.Text
	}
	if num != "" {
		nf := u.F(7, 12)
		nc := th.Muted
		if active {
			nc = th.PillText
		}
		c.Text(nf, num, tx, y+h/2+(nf.Ascent-nf.Descent)/2, nc)
		tx += u.dp(26)
	}
	wt := 4
	if active {
		wt = 6
	}
	f := u.F(wt, 13)
	c.Text(f, f.Fit(label, x+w-u.dp(10)-tx), tx, y+h/2+(f.Ascent-f.Descent)/2, col)
	return clicked
}

// followSide brings the entry being read into view in a side list, but only at the moment that entry changes (the
// reader turned a page, or jumped). Between those moments the list belongs to the reader: scrolling it away from the
// current entry must not make it snap back. It returns the offset to draw with.
func (a *App) followSide(id string, cur int, rowH, content, bodyH, st float32) float32 {
	if a.sideCur == nil {
		a.sideCur = map[string]int{}
	}
	if last, ok := a.sideCur[id]; ok && last == cur {
		return st
	}
	a.sideCur[id] = cur
	cy := float32(cur) * rowH
	if cy < st || cy+rowH > st+bodyH {
		a.UI.ScrollTo(id, clampf(cy-bodyH/2+rowH/2, 0, maxf(content-bodyH, 0)))
		st = a.UI.scrolls[id].y
	}
	return st
}

// manualSide draws the list of chapters beside the page, with the chapter being read highlighted.
func (a *App) manualSide(mb *mbook, x, y, w, h float32, cur int) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	c.FillRectF(x+w-1, y, 1, h, th.Stroke)
	hf := u.F(7, 11.5)
	head := u.dp(44)
	c.Text(hf, "Chapters", x+u.dp(18), y+u.dp(22)+hf.Ascent-hf.Descent/2-u.dp(4), th.Muted)
	rowH := u.dp(34)
	n := manualStops()
	body := y + head
	bodyH := h - head
	st := u.BeginScroll("mb-side", x, body, w-1, bodyH)
	st = a.followSide("mb-side", cur, rowH, float32(n)*rowH+u.dp(12), bodyH, st)
	for i := 0; i < n; i++ {
		ry := body - st + float32(i)*rowH
		if ry+rowH < body || ry > body+bodyH {
			continue
		}
		label, num := "Cover and contents", ""
		if i > 0 {
			label, num = manualChapters[i-1].title, strconv.Itoa(i)
		}
		if a.sideRow("mb-side"+strconv.Itoa(i), x+u.dp(10), ry+u.dp(2), w-u.dp(21), rowH-u.dp(4), num, label, i == cur) {
			mb.jump(i)
		}
	}
	u.EndScroll("mb-side", x, body, w-1, bodyH, float32(n)*rowH+u.dp(12))
}
