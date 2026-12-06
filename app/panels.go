package app

import "forge/gfx"

const (
	propRowH   = 30 // one label + field row
	propFieldH = 24
	panelPad   = 10
)

// panelState returns the open/closed flag of a collapsible panel (panels start open unless def is false).
func (a *App) panelState(key string, def bool) *bool {
	if a.panels == nil {
		a.panels = map[string]*bool{}
	}
	p := a.panels[key]
	if p == nil {
		v := def
		p = &v
		a.panels[key] = p
	}
	return p
}

// panel draws a collapsible properties panel at y and returns the y below it.
// bodyH is the height of the content; build draws it given the content origin.
func (a *App) panel(key, title string, x, y, w, bodyH float32, def bool, build func(bx, by, bw float32)) float32 {
	return a.panelP(key, title, x, y, w, bodyH, a.UI.dp(panelPad), def, build)
}

// panelP is panel with an explicit inner padding (0 for lists that run edge to edge).
func (a *App) panelP(key, title string, x, y, w, bodyH, pad float32, def bool, build func(bx, by, bw float32)) float32 {
	return a.panelX(key, title, x, y, w, bodyH, pad, def, false, build)
}

// panelFixed is a panel that is always open: its header has no arrow and cannot be clicked (Home uses these, so its
// layout stays as designed).
func (a *App) panelFixed(key, title string, x, y, w, bodyH, pad float32, build func(bx, by, bw float32)) float32 {
	return a.panelX(key, title, x, y, w, bodyH, pad, true, true, build)
}

func (a *App) panelX(key, title string, x, y, w, bodyH, pad float32, def, fixed bool, build func(bx, by, bw float32)) float32 {
	u, th := a.UI, a.UI.Th
	open := a.panelState(key, def)
	if !fixed && !a.showPanel(key, title) {
		return y // the section lives on another tab, or does not match the search
	}
	var hh float32
	if fixed {
		*open = true
		hh = u.PanelTitle(x, y, w, title)
	} else if a.searching() {
		forced := true // the matches of a search show open
		hh = a.cardHeader("ph-"+key, key, x, y, w, title, &forced)
		open = &forced
	} else {
		hh = a.cardHeader("ph-"+key, key, x, y, w, title, open)
	}
	y += hh
	// the sections of the Properties panel sit a little further apart than the cards on Home do
	gap := u.dp(6)
	if !fixed {
		gap = u.dp(8)
	}
	if !*open {
		return y + gap
	}
	h := bodyH + 2*pad
	u.note("panel:"+key, x, y-hh, w, hh+h)
	u.C.FillRoundRect(x, y-u.dp(4), w, h+u.dp(4), u.dp(4), th.Stroke)
	u.C.FillRoundRect(x+1, y-u.dp(4), w-2, h+u.dp(3), u.dp(3), th.Card)
	u.C.FillRectF(x+1, y-u.dp(4), w-2, u.dp(5), th.Card) // square the top edge under the header
	u.C.PushClip(roundRectOf(x+1, y, w-2, h-1))
	build(x+pad, y+pad, w-2*pad)
	u.C.PopClip()
	return y + h + gap
}

// propLabelW is the room a row's label gets: a third of the row, but in a narrow panel more, so that names such as
// "Location X" or "Hardness %" still fit and only the box gets smaller.
func propLabelW(u *UI, w float32) float32 {
	lw := w * 0.34
	if lw < u.dp(84) {
		lw = minf(u.dp(84), w*0.46)
	}
	return lw
}

// propField draws "label ... [field]" on one row.
func (a *App) propField(x, y, w float32, label, id string, val *string, o TextOpts) bool {
	u, th := a.UI, a.UI.Th
	lf := u.F(4, 13)
	lw := propLabelW(u, w)
	u.note("field:"+id, x, y, w, u.dp(propFieldH))
	u.Text(lf, lf.Fit(label, lw-u.dp(6)), x, y+u.dp(propFieldH)/2+(lf.Ascent-lf.Descent)/2, th.Body)
	o.Right = o.Right || numericFilter(o.Filter)
	return u.TextField(id, x+lw, y, w-lw, u.dp(propFieldH), val, o)
}

// propLabel draws a read-only "label ... value" row.
func (a *App) propLabel(x, y, w float32, label, value string, col gfx.Color) {
	u, th := a.UI, a.UI.Th
	lf := u.F(4, 13)
	lw := propLabelW(u, w)
	base := y + u.dp(propFieldH)/2 + (lf.Ascent-lf.Descent)/2
	u.Text(lf, label, x, base, th.Body)
	u.Text(u.F(5, 13), value, x+lw+u.dp(9), base, col)
}

// numericFilter says whether the filter is the one of a number box (digits, a decimal point), whose numbers sit
// against the right edge of the box.
func numericFilter(f func(rune) bool) bool {
	if f == nil || !f('7') || f('a') || f(',') && !f('.') {
		return false
	}
	return f('.') || !f(' ')
}

// sliderField is a number box that is also a slider: the fill shows where the value is between lo and hi, dragging
// across it changes the value and a click types in it.
func (a *App) sliderField(x, y, w float32, label, id string, val *string, lo, hi float32, dec int) bool {
	u := a.UI
	h := u.dp(propFieldH)
	v := numOr(*val, lo, lo, hi)
	u.note("field:"+id, x, y, w, h)
	u.C.FillRoundRect(x, y, w, h, u.dp(4), u.Th.Stroke)
	u.C.PushClip(roundRectOf(x+1, y+1, w-2, h-2))
	ch := u.TextField(id, x+1, y+1, w-2, h-2, val, TextOpts{Filter: NumberRune, Flat: true, Right: true, Label: label,
		Fill: (v - lo) / (hi - lo), Round: RoundTop | RoundBottom, Scrub: &ScrubSpec{Min: lo, Max: hi, Decimals: dec}})
	u.C.PopClip()
	return ch
}
