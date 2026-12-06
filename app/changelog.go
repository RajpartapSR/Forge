package app

import "strconv"

// The Change Logs page: one roomy card per version, with a list of versions beside the cards on a wide window.

// clVersion is one release: its name, an optional badge and its changes.
type clVersion struct {
	name, badge string
	items       []string
}

// parseChanges turns the flat change blocks (a version title followed by its bullets) into versions.
func parseChanges(blocks []blk) []clVersion {
	var out []clVersion
	for _, b := range blocks {
		switch b.kind {
		case bVersion:
			out = append(out, clVersion{name: b.a, badge: b.b})
		case bBullet:
			if n := len(out); n > 0 {
				out[n-1].items = append(out[n-1].items, b.a)
			}
		}
	}
	return out
}

const (
	clMaxW    = 980 // widest column of cards, in dp
	clSide    = 232 // width of the version list on a wide window
	clPad     = 26  // inner padding of a card
	clBodySz  = 15.5
	clBodyMul = 1.6
	clGap     = 20 // between cards
)

func (a *App) drawChangeLog(cx, cy, cw, ch float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	vers := parseChanges(changeBlocks)

	sw := float32(0)
	if cw >= u.dp(900) {
		sw = u.dp(clSide)
	}
	rx, rw := cx+sw, cw-sw
	colW := rw - 2*u.dp(28)
	if colW > u.dp(clMaxW) {
		colW = u.dp(clMaxW)
	}
	if colW < u.dp(240) {
		colW = rw
	}
	x := rx + (rw-colW)/2
	stripe := float32(0)
	pad := u.dp(clPad)
	iw := colW - stripe - 2*pad
	body := u.F(4, clBodySz)
	bl := (body.Ascent + body.Descent) * clBodyMul
	tf := u.F(7, 21)
	headH := tf.Ascent + tf.Descent + u.dp(18)
	gapItem := u.dp(11)

	// measure every card once
	hs := make([]float32, len(vers))
	ys := make([]float32, len(vers))
	hf := u.F(7, 28)
	sf := u.F(4, 15)
	y := u.dp(34) + hf.Ascent + hf.Descent + u.dp(6) + sf.Ascent + sf.Descent + u.dp(26)
	for i, v := range vers {
		h := pad + headH + u.dp(14)
		for _, it := range v.items {
			h += u.ParaHeight(body, it, iw-u.dp(20), clBodyMul) + gapItem
		}
		h += pad - gapItem - u.dp(4)
		hs[i], ys[i] = h, y
		y += h + u.dp(clGap)
	}
	content := y + u.dp(30)

	// which version is being read
	cur := 0
	if st := u.scrolls["info"]; st != nil {
		for i := range vers {
			if ys[i] <= st.y+u.dp(60) {
				cur = i
			}
		}
	}

	off := u.BeginScroll("info", rx, cy, rw, ch)
	top := cy - off
	u.Text(hf, "Change Logs", x, top+u.dp(34)+hf.Ascent, th.Text)
	sub := "Release history of Forge"
	if n := len(vers); n > 0 {
		sub += "  ·  " + strconv.Itoa(n) + " versions"
	}
	u.Text(sf, sub, x, top+u.dp(34)+hf.Ascent+hf.Descent+u.dp(6)+sf.Ascent, th.Muted)

	for i, v := range vers {
		cardY := top + ys[i]
		if cardY > cy+ch+u.dp(20) || cardY+hs[i] < cy-u.dp(20) {
			continue
		}
		u.Card(x, cardY, colW, hs[i])

		ix := x + stripe + pad
		ty := cardY + pad
		u.Text(tf, v.name, ix, ty+tf.Ascent, th.Text)
		nameW := tf.Width(v.name)
		if v.badge != "" {
			bf := u.F(7, 11)
			bw := bf.Width(v.badge) + u.dp(18)
			bh := bf.Ascent + bf.Descent + u.dp(8)
			bx := ix + nameW + u.dp(14)
			by := ty + (tf.Ascent+tf.Descent-bh)/2
			c.FillRoundRect(bx, by, bw, bh, bh/2, th.Accent)
			c.Text(bf, v.badge, bx+u.dp(9), by+bh/2+(bf.Ascent-bf.Descent)/2, th.OnAccent)
		}
		cnt := plural(len(v.items), "change", "changes")
		cf := u.F(4, 13)
		c.Text(cf, cnt, x+colW-pad-cf.Width(cnt), ty+(tf.Ascent+tf.Descent)/2+(cf.Ascent-cf.Descent)/2, th.Muted)
		ly := ty + headH - u.dp(6)
		c.FillRectF(ix, ly, iw, 1, th.Stroke.WithAlpha(0xa0))

		yy := ly + u.dp(14)
		for _, it := range v.items {
			c.FillCircle(ix+u.dp(5), yy+bl/2, u.dp(3), th.Accent)
			yy += u.Para(body, it, ix+u.dp(20), yy, iw-u.dp(20), th.Body, clBodyMul) + gapItem
		}
	}
	u.EndScroll("info", rx, cy, rw, ch, content)

	if sw > 0 {
		c.FillRectF(cx+sw-1, cy, 1, ch, th.Stroke)
		lf := u.F(7, 11.5)
		c.Text(lf, "Versions", cx+u.dp(18), cy+u.dp(22)+lf.Ascent-lf.Descent/2-u.dp(4), th.Muted)
		rowH := u.dp(34)
		head := u.dp(44)
		bodyH := ch - head
		st := u.BeginScroll("cl-side", cx, cy+head, sw-1, bodyH)
		st = a.followSide("cl-side", cur, rowH, float32(len(vers))*rowH+u.dp(12), bodyH, st)
		for i, v := range vers {
			ry := cy + head - st + float32(i)*rowH
			if ry+rowH < cy+head || ry > cy+ch {
				continue
			}
			label := v.name
			if v.badge != "" {
				label += "  ·  " + v.badge
			}
			if a.sideRow("cl-side"+strconv.Itoa(i), cx+u.dp(10), ry+u.dp(2), sw-u.dp(21), rowH-u.dp(4), "", label, i == cur) {
				if i == 0 {
					u.ScrollTo("info", 0) // the first card: show the page heading too
				} else {
					u.ScrollTo("info", ys[i]-u.dp(14))
				}
			}
		}
		u.EndScroll("cl-side", cx, cy+head, sw-1, bodyH, float32(len(vers))*rowH+u.dp(12))
	}
}

// InfoScroll is how far the Change Logs (or any other document page) is scrolled, in pixels.
func (a *App) InfoScroll() float32 {
	if st := a.UI.scrolls["info"]; st != nil {
		return st.y
	}
	return 0
}
