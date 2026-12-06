package app

import (
	"forge/gfx"
)

// The title bar. Forge draws its own: the Forge mark and name, the menus and the workspace tabs sit on the same strip
// as the window's Minimize, Maximize and Close buttons, in the colors of the page around them. The window host
// (cmd/forge, cmd/setup) keeps the window's frame, shadow, resizing and snapping, and asks TitleDrag which parts of
// the strip move the window when they are dragged.

// captionBtnDP is the width of one window button in dp (46 is what Windows itself uses).
const captionBtnDP = 46

type captionOpts struct {
	maxBtn bool      // show the Maximize / Restore button
	ink    gfx.Color // color of the glyphs and of the name
	narrow bool      // a small window: slimmer buttons
	_      struct{}
}

// capBtnW is the width of one window button.
func (u *UI) capBtnW(narrow bool) float32 {
	if narrow {
		return u.dp(36)
	}
	return u.dp(captionBtnDP)
}

// markNoDrag says that the pointer is over something that can be clicked: not a place to grab the window by.
func (u *UI) markNoDrag(x, y, w, h float32) {
	u.noDrag = append(u.noDrag, [4]float32{x, y, w, h})
}

// TitleDrag reports whether a press at (mx, my), in window pixels, grabs the window: the title bar where nothing
// else is. The window host answers WM_NCHITTEST with it.
func (u *UI) TitleDrag(mx, my float32) bool {
	if u.capH <= 0 || my < 0 || my >= u.capH || mx < 0 {
		return false
	}
	for _, r := range u.noDrag {
		if mx >= r[0] && mx < r[0]+r[2] && my >= r[1] && my < r[1]+r[3] {
			return false
		}
	}
	return true
}

// drawCaptionButtons draws Minimize, Maximize (or Restore) and Close at the right end of a bar of height barH and
// returns the x where the buttons begin. They keep working while a menu or a dialog is open.
func (u *UI) drawCaptionButtons(W, barH float32, o captionOpts) float32 {
	c := u.C
	bw := u.capBtnW(o.narrow)
	n := 2
	if o.maxBtn {
		n = 3
	}
	x0 := W - float32(n)*bw
	u.capH = barH
	u.markNoDrag(x0, 0, W-x0, barH)
	prev := u.inModal
	u.inModal = true
	defer func() { u.inModal = prev }()

	line := float32(round(u.dp(1)))
	if line < 1 {
		line = 1
	}
	hot := o.ink.WithAlpha(0x22)
	press := o.ink.WithAlpha(0x38)
	red, redDown := gfx.RGB(0xc42b1c), gfx.RGB(0x9a2015)

	type btn struct {
		id    string
		act   func()
		glyph func(cx, cy float32, ink gfx.Color)
		close bool
	}
	g := u.dp(10) // size of a glyph
	snap := func(v float32) float32 { return float32(round(v)) }
	var btns []btn
	btns = append(btns, btn{id: "cap-min", act: func() { u.Host.Minimize() }, glyph: func(cx, cy float32, ink gfx.Color) {
		c.FillRectF(snap(cx-g/2), snap(cy), snap(g), line, ink)
	}})
	if o.maxBtn {
		max := u.Host.Maximized()
		btns = append(btns, btn{id: "cap-max", act: func() { u.Host.ToggleMaximize() }, glyph: func(cx, cy float32, ink gfx.Color) {
			if !max {
				c.StrokeRoundRect(snap(cx-g/2), snap(cy-g/2), snap(g), snap(g), 0, line, ink)
				return
			}
			d := snap(u.dp(2))
			s := snap(g) - d
			x0, y0 := snap(cx-g/2), snap(cy-g/2)
			c.StrokeRoundRect(x0, y0+d, s, s, 0, line, ink) // the front window
			c.FillRectF(x0+d, y0, s, line, ink)             // the one behind it: only the corner that shows
			c.FillRectF(x0+d, y0, line, d, ink)
			c.FillRectF(x0+d+s-line, y0, line, s, ink)
			c.FillRectF(x0+s, y0+s-line, d, line, ink)
		}})
	}
	btns = append(btns, btn{id: "cap-close", close: true, act: func() { u.Host.Quit() }, glyph: func(cx, cy float32, ink gfx.Color) {
		// the same box as the square of Maximize: the strokes run corner to corner of it, through the middle of its lines
		x0, y0, s := snap(cx-g/2), snap(cy-g/2), snap(g)
		in := line / 2
		c.Line(x0+in, y0+in, x0+s-in, y0+s-in, line, ink)
		c.Line(x0+in, y0+s-in, x0+s-in, y0+in, line, ink)
	}})

	x := x0
	for _, b := range btns {
		hover, down, clicked := u.behave(b.id, x, 0, bw, barH, true)
		ink := o.ink
		switch {
		case b.close && down:
			c.FillRectF(x, 0, bw, barH, redDown)
			ink = white
		case b.close && hover:
			c.FillRectF(x, 0, bw, barH, red)
			ink = white
		case down:
			c.FillRectF(x, 0, bw, barH, press)
		case hover:
			c.FillRectF(x, 0, bw, barH, hot)
		}
		b.glyph(x+bw/2, barH/2, ink)
		if hover {
			u.Cursor = CursorArrow
		}
		if clicked {
			b.act()
		}
		x += bw
	}
	return x0
}

// drawBrand draws the Forge mark and, when name is not empty, the name, starting at x. It returns where the next
// thing can start. The mark and the name are part of the strip you grab to move the window.
func (u *UI) drawBrand(x, barH float32, name string, ink gfx.Color) float32 {
	size := u.dp(18)
	u.DrawLogo(x+u.dp(10), (barH-size)/2, size, 255)
	x += u.dp(10) + size
	if name != "" {
		f := u.F(6, 13.5)
		x += u.dp(8)
		u.Text(f, name, x, barH/2+(f.Ascent-f.Descent)/2, ink)
		x += f.Width(name)
	}
	return x + u.dp(8)
}
