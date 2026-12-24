package app

import "strings"

// The agreement card. The first time Forge runs, Home opens as usual and a small card sits over it with the Forge
// mark, the name, one sentence with links to the Terms of Use and the Privacy Policy, and the button that accepts
// them. Nothing else is asked: Home behind the card is the real Home, dimmed, and it takes no clicks until the card
// is answered. The links open the two pages; going back from them returns to Home with the card still there.

// agreeWord is one word of the sentence. link is 0 for plain text, 1 for the Terms of Use and 2 for the Privacy
// Policy.
type agreeWord struct {
	s    string
	link int
	tail string // plain text stuck to the end of a link, such as the full stop
}

func agreeWords() []agreeWord {
	var out []agreeWord
	add := func(s string, link int) {
		for _, w := range strings.Fields(s) {
			out = append(out, agreeWord{w, link, ""})
		}
	}
	add("By clicking Agree and Continue, you confirm that you have read and accept the", 0)
	add("Terms of Use", 1)
	add("and the", 0)
	add("Privacy Policy", 2)
	out[len(out)-1].tail = "."
	return out
}

// agreeOpen says whether the agreement card is asking for an answer.
func (a *App) agreeOpen() bool { return !a.S.Accepted && a.scr == ScrHome }

// Accept records the agreement. The card closes and Home takes clicks again.
func (a *App) acceptTerms() {
	a.S.Accepted = true
	a.saveSettings()
}

// Accepted says whether the terms were accepted. The preview tests use it.
func (a *App) Accepted() bool { return a.S.Accepted }

// AgreementOpen says whether the card is showing. The preview tests use it.
func (a *App) AgreementOpen() bool { return a.agreeOpen() }

func (a *App) drawAgreement(W, H float32) {
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	open := a.agreeOpen()
	a.popTick("agree", open)
	if !open {
		return
	}
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("agree"))

	dw := minf(u.dp(400), W-u.dp(24))
	pad := u.dp(34)
	iw := dw - 2*pad
	logo := u.dp(64)
	nameF := u.F(7, 26)
	tf := u.F(4, 14)
	lineH := (tf.Ascent + tf.Descent) * 1.5
	btnH := u.dp(42)

	// the sentence, laid out word by word so the two links can sit inside it
	words := agreeWords()
	type placed struct {
		w    agreeWord
		x, y float32
		wd   float32
	}
	var pl []placed
	sp := tf.Width(" ")
	var line []int
	var lines [][]int
	lw := float32(0)
	for i, w := range words {
		ww := tf.Width(w.s + w.tail)
		if len(line) > 0 && lw+sp+ww > iw {
			lines = append(lines, line)
			line, lw = nil, 0
		}
		if len(line) > 0 {
			lw += sp
		}
		lw += ww
		line = append(line, i)
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	textH := lineH * float32(len(lines))

	dh := pad + logo + u.dp(14) + nameF.Ascent + nameF.Descent + u.dp(20) + textH + u.dp(26) + btnH + pad
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("agree", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(10), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(8), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(7), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	mid := dx + dw/2
	y := dy + pad
	u.DrawLogo(mid-logo/2, y, logo, 255)
	y += logo + u.dp(14)
	c.Text(nameF, "Forge", mid-nameF.Width("Forge")/2, y+nameF.Ascent, th.Text)
	y += nameF.Ascent + nameF.Descent + u.dp(20)

	clicked := 0
	hotNow := 0
	for _, ln := range lines {
		total := float32(0)
		for k, i := range ln {
			if k > 0 {
				total += sp
			}
			total += tf.Width(words[i].s + words[i].tail)
		}
		x := mid - total/2
		for k, i := range ln {
			if k > 0 {
				x += sp
			}
			w := words[i]
			ww := tf.Width(w.s + w.tail)
			pl = append(pl, placed{w, x, y, ww})
			if w.link != 0 {
				// the space between two words of the same link is part of the link, so it looks and acts as one
				hx, hw := x, tf.Width(w.s)
				if k+1 < len(ln) && words[ln[k+1]].link == w.link {
					hw += sp
				}
				hover, _, click := u.behave("agree-l"+itoa(i), hx, y, hw, lineH, true)
				if hover {
					hotNow = w.link
					u.Cursor = CursorHand
				}
				if click {
					clicked = w.link
				}
			}
			x += ww
		}
		y += lineH
	}
	for _, p := range pl {
		col := th.Muted
		if p.w.link != 0 {
			col = th.AccentText
			if hotNow == p.w.link {
				col = th.Text
			}
		}
		by := p.y + (lineH-(tf.Ascent+tf.Descent))/2 + tf.Ascent
		c.Text(tf, p.w.s, p.x, by, col)
		if p.w.tail != "" {
			c.Text(tf, p.w.tail, p.x+tf.Width(p.w.s), by, th.Muted)
		}
		if p.w.link != 0 {
			ux2 := p.x + tf.Width(p.w.s)
			// the underline carries across the space to the next word of the same link
			for _, q := range pl {
				if q.w.link == p.w.link && q.y == p.y && q.x > p.x && q.x-ux2 <= sp+0.5 {
					ux2 = q.x
				}
			}
			c.FillRectF(p.x, p.y+lineH/2+(tf.Ascent+tf.Descent)/2+u.dp(1), ux2-p.x, u.dp(1), col)
		}
	}
	y += u.dp(26)

	agree := u.Button("agree-go", dx+pad, y, iw, btnH, "Agree and Continue", BtnFilled, nil, true)
	for _, k := range in.Keys {
		if k.Key == KeyEnter {
			agree = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	switch {
	case agree:
		a.acceptTerms()
	case clicked == 1:
		a.openInfo(ScrTerms)
	case clicked == 2:
		a.openInfo(ScrPrivacy)
	}
}
