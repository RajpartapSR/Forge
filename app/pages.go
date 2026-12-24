package app

import (
	"forge/gfx"
)

// ---------------------------------------------------------------- block documents

type blkKind int

const (
	bSection  blkKind = iota // heading label
	bIntro                   // text under a heading, outside any card
	bText                    // paragraph inside a card
	bBullet                  // bullet inside a card
	bStep                    // numbered step inside a card
	bFeature                 // own card: title, description, why it matters
	bVersion                 // own card start: version title and badge
	bCardHead                // card start: a heading, followed by text and bullets
	bSmall                   // small print inside a card (license texts)
)

type blk struct {
	kind blkKind
	a, b string
	c    string
}

func sec(s string) blk        { return blk{kind: bSection, a: s} }
func intro(s string) blk      { return blk{kind: bIntro, a: s} }
func txt(s string) blk        { return blk{kind: bText, a: s} }
func bul(s string) blk        { return blk{kind: bBullet, a: s} }
func step(n, s string) blk    { return blk{kind: bStep, a: n, b: s} }
func feat(t, d, w string) blk { return blk{kind: bFeature, a: t, b: d, c: w} }
func ver(v, badge string) blk { return blk{kind: bVersion, a: v, b: badge} }

// cardPad is the inner padding of a document card.
const cardPad = 18

// blockHeight returns the height of one block inside a card of inner width w.
func (a *App) blockHeight(b blk, w float32) float32 {
	u := a.UI
	switch b.kind {
	case bText:
		return u.ParaHeight(u.F(4, 14), b.a, w, 1.45) + u.dp(10)
	case bBullet:
		return u.ParaHeight(u.F(4, 14), b.a, w-u.dp(18), 1.45) + u.dp(8)
	case bStep:
		return u.ParaHeight(u.F(4, 14), b.b, w-u.dp(40), 1.45) + u.dp(12)
	case bFeature:
		tf := u.F(6, 15.5)
		h := tf.Ascent + tf.Descent + u.dp(6)
		h += u.ParaHeight(u.F(4, 14), b.b, w, 1.45)
		if b.c != "" {
			h += u.dp(10) + u.ParaHeight(u.F(4, 13.5), "Why it matters: "+b.c, w, 1.45)
		}
		return h
	case bVersion:
		tf := u.F(7, 17)
		return tf.Ascent + tf.Descent + u.dp(10)
	case bCardHead:
		tf := u.F(7, 17)
		return tf.Ascent + tf.Descent + u.dp(10)
	case bSmall:
		return u.ParaHeight(u.F(4, 12.5), b.a, w, 1.4) + u.dp(8)
	}
	return 0
}

func (a *App) drawBlock(b blk, x, y, w float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	body := u.F(4, 14)
	switch b.kind {
	case bText:
		u.Para(body, b.a, x, y, w, th.Body, 1.45)
	case bBullet:
		c.FillCircle(x+u.dp(4), y+(body.Ascent+body.Descent)*1.45/2, u.dp(2.5), th.Accent)
		u.Para(body, b.a, x+u.dp(18), y, w-u.dp(18), th.Body, 1.45)
	case bStep:
		d := u.dp(24)
		c.FillCircle(x+d/2, y+d/2+u.dp(1), d/2, th.PillBg)
		nf := u.F(7, 13)
		c.Text(nf, b.a, x+(d-nf.Width(b.a))/2, y+u.dp(1)+d/2+(nf.Ascent-nf.Descent)/2, th.PillText)
		u.Para(body, b.b, x+u.dp(40), y, w-u.dp(40), th.Body, 1.45)
	case bFeature:
		tf := u.F(6, 15.5)
		u.Text(tf, b.a, x, y+tf.Ascent, th.Text)
		y += tf.Ascent + tf.Descent + u.dp(6)
		y += u.Para(body, b.b, x, y, w, th.Body, 1.45)
		if b.c != "" {
			y += u.dp(10)
			wf := u.F(4, 13.5)
			lines := u.Lines(wf, "Why it matters: "+b.c, w)
			lh := (wf.Ascent + wf.Descent) * 1.45
			for i, ln := range lines {
				bx := y + float32(i)*lh + wf.Ascent + (lh-(wf.Ascent+wf.Descent))/2
				if i == 0 {
					lead := "Why it matters:"
					c.Text(u.F(6, 13.5), lead, x, bx, th.PillText)
					c.Text(wf, ln[len(lead):], x+u.F(6, 13.5).Width(lead), bx, th.Muted)
				} else {
					c.Text(wf, ln, x, bx, th.Muted)
				}
			}
		}
	case bCardHead:
		tf := u.F(7, 17)
		c.Text(tf, b.a, x, y+tf.Ascent, th.Text)
	case bSmall:
		u.Para(u.F(4, 12.5), b.a, x, y, w, th.Muted, 1.4)
	case bVersion:
		tf := u.F(7, 17)
		c.Text(tf, b.a, x, y+tf.Ascent, th.Text)
		if b.b != "" {
			bf := u.F(7, 11)
			bw := bf.Width(b.b) + u.dp(16)
			bx := x + tf.Width(b.a) + u.dp(12)
			c.FillRoundRect(bx, y+u.dp(1), bw, tf.Ascent+tf.Descent-u.dp(2), (tf.Ascent+tf.Descent-u.dp(2))/2, th.Accent)
			c.Text(bf, b.b, bx+u.dp(8), y+u.dp(1)+(tf.Ascent+tf.Descent-u.dp(2))/2+(bf.Ascent-bf.Descent)/2, th.OnAccent)
		}
	}
}

// docHead is a heading of a document page and where it sits in the scrolled content.
type docHead struct {
	label string
	y     float32
}

// drawDoc lays out a titled page made of cards inside a scroll area. A wide page (the legal documents) uses most of
// the window: a contents column on the left in a wide window, and a wide reading column next to it.
func (a *App) drawDoc(cx, cy, cw, ch float32, title, subtitle string, blocks []blk, wide bool) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	margin, colMax, top := u.dp(28), u.dp(760), u.dp(28)
	railW := float32(0)
	if wide {
		margin, colMax, top = u.dp(24), u.dp(1120), u.dp(20)
		if cw >= u.dp(900) {
			railW = cw * 0.23
			if railW < u.dp(200) {
				railW = u.dp(200)
			}
			if railW > u.dp(300) {
				railW = u.dp(300)
			}
		}
	}
	rx, rw := cx+railW, cw-railW
	colW := rw - 2*margin
	if colW > colMax {
		colW = colMax
	}
	x := rx + (rw-colW)/2
	iw := colW - 2*u.dp(cardPad)
	off := u.BeginScroll("info", rx, cy, rw, ch)
	y := cy + top - off
	start := y
	var heads []docHead
	hf := u.F(7, 26)
	u.Text(hf, title, x, y+hf.Ascent, th.Text) // the page's own heading
	y += hf.Ascent + hf.Descent + u.dp(4)
	sf := u.F(4, 14.5)
	u.Text(sf, subtitle, x, y+sf.Ascent, th.Muted)
	y += sf.Ascent + sf.Descent + u.dp(14)

	i := 0
	for i < len(blocks) {
		b := blocks[i]
		switch b.kind {
		case bSection:
			y += u.dp(10)
			open := a.panelState("doc-"+title+"-"+b.a, true)
			y += u.PanelHeader("dh-"+title+"-"+b.a, x, y, colW, b.a, open) + u.dp(8)
			i++
			if !*open { // a collapsed section hides everything up to the next heading
				for i < len(blocks) && blocks[i].kind != bSection {
					i++
				}
			}
		case bIntro:
			y += u.Para(u.F(4, 14), b.a, x, y, colW, th.Muted, 1.45) + u.dp(10)
			i++
		default:
			// a card made of this block and the following ones of the same family
			j := i + 1
			if b.kind != bFeature && b.kind != bVersion {
				for j < len(blocks) && (blocks[j].kind == bText || blocks[j].kind == bBullet || blocks[j].kind == bStep || blocks[j].kind == bSmall) {
					j++
				}
			} else if b.kind == bVersion {
				for j < len(blocks) && blocks[j].kind == bBullet {
					j++
				}
			}
			h := u.dp(2 * cardPad)
			for k := i; k < j; k++ {
				h += a.blockHeight(blocks[k], iw)
			}
			if wide && b.kind != bFeature && b.kind != bVersion {
				h -= u.dp(8) // the last paragraph's own spacing would make the bottom gap larger than the top
			}
			if b.kind == bCardHead {
				heads = append(heads, docHead{b.a, y - start})
			}
			u.Card(x, y, colW, h)
			yy := y + u.dp(cardPad)
			for k := i; k < j; k++ {
				a.drawBlock(blocks[k], x+u.dp(cardPad), yy, iw)
				yy += a.blockHeight(blocks[k], iw)
			}
			y += h + u.dp(12)
			i = j
		}
	}
	if title == "Privacy Policy" || title == "Terms of Use" || title == "Open-Source Notices" || title == "License & Branding" {
		y += a.drawDevByFooter(x, y, colW)
	}
	total := y - start + top + u.dp(30)
	u.EndScroll("info", rx, cy, rw, ch, total)

	if railW > 0 && len(heads) > 1 {
		a.drawDocRail(cx, cy, railW, ch, heads, top, off, off >= total-ch-u.dp(4))
	} else if railW > 0 {
		c.FillRectF(cx+railW-1, cy, 1, ch, th.Seam)
	}
}

// drawDevByFooter closes a legal page with who made Forge: the studio's line and one sentence saying it is the work of
// one developer. It returns its height.
func (a *App) drawDevByFooter(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	y0 := y
	y += u.dp(14)
	u.C.FillRectF(x, y, w, 1, th.Stroke)
	y += u.dp(16)
	tile := u.dp(22)
	u.DrawDevBy(x+u.dp(6), y+tile/2, tile, false, 255)
	y += tile + u.dp(8)
	f := u.F(4, 12.5)
	y += u.Para(f, soloLine, x+u.dp(6), y, w-u.dp(12), th.Muted, 1.45)
	return y - y0 + u.dp(6)
}

// drawDocRail is the contents column of a wide document page: every heading, the one being read marked, and a click
// takes you to it.
func (a *App) drawDocRail(cx, cy, w, ch float32, heads []docHead, top, off float32, atEnd bool) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	c.FillRectF(cx, cy, w, ch, th.Bg)
	c.FillRectF(cx+w-1, cy, 1, ch, th.Seam)
	pad := u.dp(14)
	u.SectionLabel("Contents", cx+pad+u.dp(4), cy+u.dp(18))
	ty := cy + u.dp(44)
	cur := 0
	for i, h := range heads {
		if h.y+top-u.dp(60) <= off {
			cur = i
		}
	}
	if atEnd { // the last sections are too short to reach the top of the window: the end of the page is the last heading
		cur = len(heads) - 1
	}
	roff := u.BeginScroll("info-toc", cx, ty, w-1, cy+ch-ty)
	y := ty - roff
	f := u.F(5, 13)
	fb := u.F(6, 13)
	tw := w - u.dp(44)
	for i, h := range heads {
		face := f
		if i == cur {
			face = fb
		}
		rowH := u.dp(30)
		if face.Width(h.label) > tw { // a long heading takes a second line
			rowH = u.dp(14) + u.ParaHeight(face, h.label, tw, 1.25)
		}
		hover, down, clicked := u.behave("toc-"+itoa(i), cx+u.dp(8), y, w-u.dp(16)-1, rowH, true)
		col := th.Muted
		if i == cur {
			col = th.Text
			c.FillRoundRect(cx+u.dp(8), y, w-u.dp(16)-1, rowH, u.dp(4), th.Row)
		} else if hover || down {
			c.FillRoundRect(cx+u.dp(8), y, w-u.dp(16)-1, rowH, u.dp(4), th.Row.WithAlpha(0xa0))
			col = th.Text
		}
		if rowH > u.dp(30) {
			u.Para(face, h.label, cx+u.dp(20), y+(rowH-u.ParaHeight(face, h.label, tw, 1.25))/2, tw, col, 1.25)
		} else {
			c.Text(face, h.label, cx+u.dp(20), y+rowH/2+(face.Ascent-face.Descent)/2, col)
		}
		if clicked {
			u.ScrollTo("info", h.y+top-u.dp(12))
		}
		y += rowH
	}
	u.EndScroll("info-toc", cx, ty, w-1, cy+ch-ty, y+roff-ty+u.dp(10))
}

// ---------------------------------------------------------------- Change Logs

func (a *App) drawChanges(cx, cy, cw, ch float32) {
	a.drawChangeLog(cx, cy, cw, ch)
}

var changeBlocks = []blk{
	ver("Version 1.0", "Latest"),
	bul("Forge is now publicly available, with native support for Windows."),
}

// ---------------------------------------------------------------- About Us

const redditURL = "https://www.reddit.com/u/RajpartapWorks/s/np2OIsWffZ"

func (a *App) drawAbout(cx, cy, cw, ch float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	wide := cw >= u.dp(900)
	pad := u.dp(28)
	off := u.BeginScroll("info", cx, cy, cw, ch)
	start := cy + pad - off

	// hero
	hero := func(x, y, w float32, center bool) float32 {
		logo := u.dp(112)
		lx := x
		if center {
			lx = x + (w-logo)/2
		}
		u.DrawLogo(lx, y, logo, 255)
		y += logo + u.dp(22)
		hf := u.F(7, 40)
		tx := x
		if center {
			tx = x + (w-hf.Width("Forge"))/2
		}
		u.Text(hf, "Forge", tx, y+hf.Ascent, th.Text)
		y += hf.Ascent + hf.Descent + u.dp(10)
		y += u.dp(8)
		vf := u.F(5, 15)
		vs := "Version " + a.Version
		vx := x
		if center {
			vx = x + (w-vf.Width(vs))/2
		}
		u.Text(vf, vs, vx, y+vf.Ascent, th.Muted)
		return y + vf.Ascent + vf.Descent
	}

	cards := func(x, y, w float32) float32 {
		iw := w - 2*u.dp(cardPad)
		heading := func(s string, y float32) float32 {
			return u.SectionLabel(s, x+u.dp(cardPad), y) + u.dp(10)
		}
		sub := u.F(6, 16)
		body := u.F(4, 14)
		para := func(s string) float32 { return u.ParaHeight(body, s, iw, 1.5) }
		lab := u.F(6, 12).Ascent + u.F(6, 12).Descent + u.dp(10)

		// card 1: about
		t1 := "Forge is a lightweight 3D model editor for Windows. Place vertices, join them into faces, give the mesh a picture in the UV and Paint editors, and export it as .xml or .obj. It works fully offline and runs on ordinary hardware."
		h := u.dp(2*cardPad) + lab + para(t1)
		u.Card(x, y, w, h)
		yy := y + u.dp(cardPad)
		yy += heading("About Forge", yy)
		u.Para(body, t1, x+u.dp(cardPad), yy, iw, th.Body, 1.5)
		y += h + u.dp(14)

		// card 2: motivation and influences
		m1 := "Working with models should not need a high-end PC or specialized hardware. We built Forge so that anyone in the community can make and change models."
		m2 := "That is why performance and a small footprint were a priority throughout development: more people can take part when the tool stays light."
		sh := sub.Ascent + sub.Descent + u.dp(8)
		h = u.dp(2*cardPad) + sh + para(m1) + u.dp(10) + para(m2)
		u.Card(x, y, w, h)
		yy = y + u.dp(cardPad)
		u.Text(sub, "Why we built Forge", x+u.dp(cardPad), yy+sub.Ascent, th.Text)
		yy += sh
		yy += u.Para(body, m1, x+u.dp(cardPad), yy, iw, th.Body, 1.5) + u.dp(10)
		u.Para(body, m2, x+u.dp(cardPad), yy, iw, th.Body, 1.5)
		y += h + u.dp(14)

		// card 3: contact
		c1 := "If you run into a bug, a crash or any other problem, contact us through one of these channels:"
		rowH := u.dp(64)
		h = u.dp(2*cardPad) + lab + para(c1) + u.dp(8) + float32(len(a.contactRows("c-", true)))*rowH
		u.Card(x, y, w, h)
		yy = y + u.dp(cardPad)
		yy += heading("Contact", yy)
		yy += u.Para(body, c1, x+u.dp(cardPad), yy, iw, th.Body, 1.5) + u.dp(8)
		a.drawContactRows("c-", x+u.dp(cardPad), yy, iw, rowH, true)
		y += h + u.dp(14)

		// developed by
		{
			tile := u.dp(48)
			f1, f2 := u.F(4, 13), u.F(7, 20)
			soloH := u.ParaHeight(body, soloLine, iw, 1.5)
			h = u.dp(2*cardPad) + tile + u.dp(12) + soloH
			u.Card(x, y, w, h)
			yy = y + u.dp(cardPad)
			u.DrawBrandTile(x+u.dp(cardPad), yy, tile, 255)
			tx := x + u.dp(cardPad) + tile + u.dp(14)
			u.Text(f1, "Developed By", tx, yy+tile/2-u.dp(2)-f1.Descent, th.Muted)
			u.Text(f2, studioName, tx, yy+tile/2+u.dp(1)+f2.Ascent*0.82, th.Text)
			yy += tile + u.dp(12)
			u.Para(body, soloLine, x+u.dp(cardPad), yy, iw, th.Body, 1.5)
			y += h + u.dp(14)
		}

		// legal
		lh2 := u.dp(72)
		u.Card(x, y, w, lab+u.dp(cardPad)+4*lh2+u.dp(4))
		u.SectionLabel("Legal", x+u.dp(cardPad), y+u.dp(cardPad))
		ly := y + u.dp(cardPad) + lab
		for i, it := range []struct {
			id, title, sub string
			icon           *gfx.Icon
			scr            Screen
		}{
			{"l-priv", "Privacy Policy", "How Forge handles your files and information", IconShield, ScrPrivacy},
			{"l-terms", "Terms of Use", "The agreement for using Forge", IconDoc, ScrTerms},
			{"l-license", "License & Branding", "How you may use Forge, and its name and logo", IconDoc, ScrLicense},
			{"l-oss", "Open-Source Notices", "Software and fonts Forge is built with", IconXml, ScrNotices},
		} {
			if u.Row(it.id, x+1, ly+float32(i)*lh2, w-2, it.title, it.sub, it.icon, false) {
				a.openInfo(it.scr)
			}
		}
		y += lab + u.dp(cardPad) + 4*lh2 + u.dp(4) + u.dp(14)

		// disclaimer
		df := u.F(4, 12.5)
		dh := u.ParaHeight(df, standaloneText, w-u.dp(12), 1.5)
		u.Para(df, standaloneText, x+u.dp(6), y+u.dp(4), w-u.dp(12), th.Muted, 1.5)
		return y + dh + u.dp(8)
	}

	// Left column (or top, in a narrow window): the logo, a short summary and quick links.
	lab := u.F(6, 12).Ascent + u.F(6, 12).Descent + u.dp(10)
	linkRows := 4
	linksH := lab + u.dp(cardPad) + float32(linkRows)*u.dp(72) + u.dp(4)
	sideTop := func(x, y, w float32) float32 {
		y = hero(x, y, w, true) + u.dp(16)
		tf := u.F(4, 13.5)
		for _, ln := range u.Lines(tf, "A lightweight 3D model editor", w-u.dp(24)) {
			u.Text(tf, ln, x+(w-tf.Width(ln))/2, y+tf.Ascent, th.Muted)
			y += (tf.Ascent + tf.Descent) * 1.4
		}
		y += u.dp(22)

		// at a glance
		facts := [][2]string{
			{"Version", a.Version},
			{"Platform", "Windows 10/11, 64-bit"},
			{"Network", "Works fully offline"},
			{"Auto-save", "Always on"},
			{"File types", ".xml  .obj  .forge"},
		}
		rowH := u.dp(42)
		h := u.dp(cardPad) + lab + float32(len(facts))*rowH + u.dp(cardPad)/2
		u.Card(x, y, w, h)
		u.SectionLabel("At a glance", x+u.dp(cardPad), y+u.dp(cardPad))
		ry := y + u.dp(cardPad) + lab
		lf, vf := u.F(5, 13), u.F(6, 13)
		for i, f := range facts {
			if i > 0 {
				c.FillRectF(x+u.dp(cardPad), ry+float32(i)*rowH, w-2*u.dp(cardPad), 1, th.Stroke)
			}
			base := ry + float32(i)*rowH + rowH/2 + (lf.Ascent-lf.Descent)/2
			u.Text(lf, f[0], x+u.dp(cardPad), base, th.Muted)
			v := vf.Fit(f[1], w-2*u.dp(cardPad)-lf.Width(f[0])-u.dp(12))
			u.Text(vf, v, x+w-u.dp(cardPad)-vf.Width(v), base, th.Text)
		}
		return y + h
	}
	sideLinks := func(x, y, w float32) float32 {
		u.Card(x, y, w, linksH)
		u.SectionLabel("Quick links", x+u.dp(cardPad), y+u.dp(cardPad))
		ly := y + u.dp(cardPad) + lab
		for i, it := range []struct {
			id, title, sub string
			icon           *gfx.Icon
			do             func()
		}{
			{"q-how", "Manual Book", "An illustrated guide to Forge", IconHelp, func() { a.openInfo(ScrManual) }},
			{"q-log", "Change Logs", "What is new in each version", IconHistory, func() { a.openInfo(ScrChanges) }},
			{"q-data", "Open data folder", "Where your work is saved", IconFolder, func() { a.Host.OpenURL(a.Host.DataDir()) }},
			{"q-copy", "Copy app info", "Handy when reporting a bug", IconCopy, func() {
				a.Host.ClipboardSet("Forge " + a.Version + " (Windows, 64-bit)")
				a.showToast("App info copied.", "", nil)
			}},
		} {
			if u.Row(it.id, x+1, ly+float32(i)*u.dp(72), w-2, it.title, it.sub, it.icon, false) {
				it.do()
			}
		}
		return y + linksH
	}
	measure := func(w float32) float32 { // height of the static part, without drawing
		prev := c.Skip
		c.Skip = true
		h := sideTop(0, 0, w)
		c.Skip = prev
		return h
	}

	var end float32
	if wide {
		leftW := u.dp(300)
		rightW := cw - leftW - 3*pad
		if rightW > u.dp(760) {
			rightW = u.dp(760)
		}
		total := leftW + pad + rightW
		x0 := cx + (cw-total)/2
		leftH := measure(leftW) + u.dp(14) + linksH
		// the left column scrolls with the page, then stays in view instead of leaving a gap
		top := start + u.dp(40)
		if lim := minf(cy+pad, cy+ch-pad-leftH); top < lim {
			top = lim
		}
		y := sideTop(x0, top, leftW) + u.dp(14)
		sideLinks(x0, y, leftW)
		end = cards(x0+leftW+pad, start, rightW)
		if nat := start + u.dp(40) + leftH; nat > end {
			end = nat
		}
	} else {
		colW := cw - 2*pad
		if colW > u.dp(640) {
			colW = u.dp(640)
		}
		x0 := cx + (cw-colW)/2
		y := sideTop(x0, start, colW) + u.dp(14)
		y = sideLinks(x0, y, colW) + u.dp(28)
		end = cards(x0, y, colW)
	}
	u.EndScroll("info", cx, cy, cw, ch, end-start+2*pad)
}

func head(t string) blk  { return blk{kind: bCardHead, a: t} }
func small(s string) blk { return blk{kind: bSmall, a: s} }
