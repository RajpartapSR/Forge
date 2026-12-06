package app

import (
	"image"
	"strconv"
	"strings"
	"time"

	"forge/gfx"
)

type textState struct {
	caret, anchor int
	scroll        float32
	drag          bool
	scrubX        float32 // where a slider drag began
	scrubOn       bool    // the drag is moving the value
	scrubWait     bool    // pressed on a slider: a click types, a drag slides
	lastEdit      time.Time
}

// TextOpts configures a text field.
type TextOpts struct {
	Filter   func(rune) bool // nil = accept everything
	Invalid  bool            // draw the text in the error color
	Hint     string
	Disabled bool
	MaxLen   int

	// the look of the numeric boxes of the Properties panels
	Bare  bool       // no box of its own (a container draws it)
	Flat  bool       // a plain flat box that joins its neighbors (X / Y / Z blocks, sliders)
	Right bool       // the text sits against the right edge
	Label string     // a name inside the box, on the left
	Bar   gfx.Color  // a colored edge on the left (an axis color)
	Fill  float32    // 0..1: how much of the box is filled, like a slider (0 = none)
	Round uint8      // Flat boxes: which edges of the block they are on have round corners (RoundTop, RoundBottom)
	Scrub *ScrubSpec // dragging across the box changes the value between Min and Max
}

// RoundTop and RoundBottom are the values of TextOpts.Round.
const (
	RoundTop    uint8 = 1
	RoundBottom uint8 = 2
)

// ScrubSpec makes a text field a slider: dragging changes the number, a click types in it.
type ScrubSpec struct {
	Min, Max float32
	Decimals int
}

// NumberRune accepts what a decimal number can contain.
func NumberRune(r rune) bool {
	return (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '+' || r == 'e' || r == 'E' || r == ','
}

// IDListRune accepts digits, commas and spaces.
func IDListRune(r rune) bool { return (r >= '0' && r <= '9') || r == ',' || r == ' ' }

// DigitRune accepts digits only.
func DigitRune(r rune) bool { return r >= '0' && r <= '9' }

func (u *UI) state(id string) *textState {
	st := u.texts[id]
	if st == nil {
		st = &textState{}
		u.texts[id] = st
	}
	return st
}

// Focused reports whether the given field owns the keyboard.
func (u *UI) Focused(id string) bool { return u.focus == id }

func (u *UI) selRange(st *textState) (int, int) {
	if st.caret < st.anchor {
		return st.caret, st.anchor
	}
	return st.anchor, st.caret
}

// TextField draws a single-line outlined field editing *val; returns true when it changed.
func (u *UI) TextField(id string, x, y, w, h float32, val *string, o TextOpts) bool {
	st := u.state(id)
	th := u.Th
	f := u.F(5, 14)
	changed := false
	enabled := !o.Disabled
	if !enabled && u.focus == id {
		u.focus = ""
	}
	runes := []rune(*val)
	clampIdx := func(i int) int {
		if i < 0 {
			return 0
		}
		if i > len(runes) {
			return len(runes)
		}
		return i
	}
	st.caret, st.anchor = clampIdx(st.caret), clampIdx(st.anchor)

	if u.tabPending && enabled {
		u.tabPending = false
		u.focus = id
		st.anchor, st.caret = 0, len(runes)
		st.lastEdit = u.In.Now
	}
	if u.focusTo == id && enabled {
		u.focus, u.focusTo = id, ""
		st.anchor, st.caret = 0, len(runes)
		st.lastEdit = u.In.Now
	}
	hover := enabled && u.Over(x, y, w, h) && (u.active == "" || u.active == id)
	if hover {
		u.Cursor = CursorIBeam
	}
	padX := u.dp(9)
	lead := float32(0) // room taken on the left by a colored edge and a name
	if o.Bar.A != 0 {
		lead += u.dp(3)
	}
	if o.Label != "" {
		lf := u.F(4, 13)
		lead += maxf(u.dp(24), lf.Width(o.Label)+u.dp(18))
	}
	innerX := x + padX + lead
	innerW := w - 2*padX - lead
	// numbers that sit against the right edge
	shiftOf := func(rs []rune, hint string) float32 {
		if !o.Right {
			return 0
		}
		tw := f.Width(string(rs))
		if len(rs) == 0 {
			tw = f.Width(hint)
		}
		if tw < innerW-2 {
			return innerW - 2 - tw
		}
		return 0
	}
	indexAt := func(mx float32) int {
		rel := mx - innerX + st.scroll - shiftOf(runes, "")
		var acc float32
		for i, r := range runes {
			a := f.Width(string(r))
			if rel < acc+a/2 {
				return i
			}
			acc += a
		}
		return len(runes)
	}
	if hover && u.In.Pressed[0] && o.Scrub != nil && u.focus != id {
		// a slider: a drag slides the value, a click types in it
		u.active = id
		st.scrubWait, st.scrubOn, st.scrubX = true, false, u.In.MX
	} else if hover && u.In.Pressed[0] {
		u.focus = id
		u.active = id
		st.drag = true
		st.caret = indexAt(u.In.MX)
		if u.In.DoubleClick {
			st.anchor, st.caret = 0, len(runes)
		} else if !u.In.Shift {
			st.anchor = st.caret
		}
		st.lastEdit = u.In.Now
	} else if u.In.Pressed[0] && u.focus == id && !hover {
		u.focus = ""
	}
	if st.drag {
		if u.In.Down[0] {
			st.caret = indexAt(u.In.MX)
		}
		if u.In.Released[0] || !u.In.Down[0] {
			st.drag = false
			if u.active == id {
				u.active = ""
			}
		}
	}
	if st.scrubWait {
		if u.In.Down[0] && !u.In.Released[0] {
			if !st.scrubOn && absf(u.In.MX-st.scrubX) > u.dp(3) {
				st.scrubOn = true
			}
			if st.scrubOn {
				t := (u.In.MX - x) / w
				if t < 0 {
					t = 0
				}
				if t > 1 {
					t = 1
				}
				v := o.Scrub.Min + t*(o.Scrub.Max-o.Scrub.Min)
				ns := strconv.FormatFloat(float64(v), 'f', o.Scrub.Decimals, 32)
				if ns != *val {
					*val = ns
					runes = []rune(ns)
					changed = true
				}
				u.Cursor = CursorSizeWE
			}
		} else {
			st.scrubWait = false
			if !st.scrubOn {
				u.focus = id
				st.anchor, st.caret = 0, len(runes)
				st.lastEdit = u.In.Now
			}
			st.scrubOn = false
			if u.active == id {
				u.active = ""
			}
		}
	}
	focused := u.focus == id
	if focused {
		insert := func(rs []rune) {
			lo, hi := u.selRange(st)
			var kept []rune
			for _, r := range rs {
				if r < 32 || r == 127 {
					continue
				}
				if o.Filter != nil && !o.Filter(r) {
					continue
				}
				kept = append(kept, r)
			}
			if o.MaxLen > 0 && len(runes)-(hi-lo)+len(kept) > o.MaxLen {
				return
			}
			if len(kept) == 0 && lo == hi {
				return
			}
			nr := append(append(append([]rune{}, runes[:lo]...), kept...), runes[hi:]...)
			runes = nr
			st.caret = lo + len(kept)
			st.anchor = st.caret
			changed = true
			st.lastEdit = u.In.Now
		}
		if len(u.In.Chars) > 0 {
			insert(u.In.Chars)
		}
		for _, k := range u.In.Keys {
			lo, hi := u.selRange(st)
			move := func(to int) {
				st.caret = clampIdx(to)
				if !k.Shift {
					st.anchor = st.caret
				}
				st.lastEdit = u.In.Now
			}
			switch k.Key {
			case KeyLeft:
				if lo != hi && !k.Shift {
					st.caret, st.anchor = lo, lo
				} else {
					move(st.caret - 1)
				}
			case KeyRight:
				if lo != hi && !k.Shift {
					st.caret, st.anchor = hi, hi
				} else {
					move(st.caret + 1)
				}
			case KeyHome:
				move(0)
			case KeyEnd:
				move(len(runes))
			case KeyBackspace:
				if lo == hi && lo > 0 {
					st.anchor = lo - 1
					st.caret = lo
				}
				insert(nil)
			case KeyDelete:
				if lo == hi && hi < len(runes) {
					st.anchor, st.caret = lo, lo+1
				}
				insert(nil)
			case KeyA:
				if k.Ctrl {
					st.anchor, st.caret = 0, len(runes)
				}
			case KeyC, KeyX:
				if k.Ctrl && lo != hi {
					u.Host.ClipboardSet(string(runes[lo:hi]))
					if k.Key == KeyX {
						insert(nil)
					}
				}
			case KeyV:
				if k.Ctrl {
					s := strings.NewReplacer("\r", "", "\n", " ").Replace(u.Host.ClipboardGet())
					insert([]rune(s))
				}
			case KeyEnter:
				u.Submit = id
				u.focus = ""
			case KeyEscape:
				u.focus = ""
			case KeyTab:
				if k.Shift {
					if u.prevField != "" {
						u.focusTo = u.prevField
					}
				} else {
					u.tabPending = true
				}
			}
		}
		if changed {
			*val = string(runes)
		}
	}
	u.prevField = id
	u.tabs = append(u.tabs, id)

	// draw
	bg := th.Field
	if !enabled {
		bg = th.Card
	}
	rad := u.dp(4)
	switch {
	case o.Bare:
		// the container draws the box
	case o.Flat:
		if hover && !focused {
			bg = bg.Mix(th.Row, 0.3)
		}
		// the corners of the box that are at the edge of a block are round, like the block's frame
		rr := maxf(rad-1, 0)
		var cr [4]float32 // top left, top right, bottom right, bottom left
		if o.Round&RoundTop != 0 {
			cr[0], cr[1] = rr, rr
		}
		if o.Round&RoundBottom != 0 {
			cr[2], cr[3] = rr, rr
		}
		u.C.FillRoundRectCorners(x, y, w, h, cr, bg)
		if o.Fill > 0 {
			fc := cr
			if o.Fill < 1 { // the end of the fill inside the box is straight
				fc[1], fc[2] = 0, 0
			}
			u.C.FillRoundRectCorners(x, y, w*minf(o.Fill, 1), h, fc, th.Accent.Mix(bg, 0.62))
		}
		if o.Bar.A != 0 {
			bw := u.dp(3)
			u.C.PushClip(roundRectOf(x, y, bw, h))
			u.C.FillRoundRectCorners(x, y, bw+2*rr, h, [4]float32{cr[0], 0, 0, cr[3]}, o.Bar)
			u.C.PopClip()
		}
		if focused {
			u.C.StrokeRoundRectCorners(x, y, w, h, cr, maxf(1, u.dp(1)), th.Accent)
		}
		if o.Label != "" {
			lf := u.F(4, 13)
			u.Text(lf, o.Label, x+u.dp(3)*b2f(o.Bar.A != 0)+u.dp(8), y+h/2+(lf.Ascent-lf.Descent)/2, th.Muted)
		}
	case focused:
		u.C.FillRoundRect(x, y, w, h, rad, th.Accent)
		u.C.FillRoundRect(x+1, y+1, w-2, h-2, rad-1, bg)
	default:
		bc := th.Stroke
		if hover {
			bc = th.Muted.WithAlpha(0xa0)
			bc = th.Stroke.Mix(th.Muted, 0.6)
		}
		u.C.FillRoundRect(x, y, w, h, rad, bc)
		u.C.FillRoundRect(x+1, y+1, w-2, h-2, rad-1, bg)
	}
	u.C.PushClip(image.Rect(round(innerX), round(y)+2, round(innerX+innerW), round(y+h)-2))
	text := string(runes)
	if focused {
		cx := f.Width(string(runes[:st.caret]))
		if cx-st.scroll > innerW-2 {
			st.scroll = cx - innerW + 2
		}
		if cx-st.scroll < 0 {
			st.scroll = cx
		}
		if st.scroll < 0 {
			st.scroll = 0
		}
	} else {
		st.scroll = 0
	}
	shift := shiftOf(runes, o.Hint)
	base := y + h/2 + (f.Ascent-f.Descent)/2
	tcol := th.Text
	if !enabled {
		tcol = th.Muted
	} else if o.Invalid {
		tcol = th.Danger
	}
	if focused {
		lo, hi := u.selRange(st)
		if lo != hi {
			x0 := innerX - st.scroll + shift + f.Width(string(runes[:lo]))
			x1 := innerX - st.scroll + shift + f.Width(string(runes[:hi]))
			u.C.FillRect(image.Rect(round(x0), round(y+h/2-(f.Ascent+f.Descent)/2), round(x1), round(y+h/2+(f.Ascent+f.Descent)/2)), th.Accent.WithAlpha(0x55))
		}
	}
	if text == "" && !focused {
		u.C.Text(f, o.Hint, innerX+shift, base, th.Muted)
	} else {
		u.C.Text(f, text, innerX-st.scroll+shift, base, tcol)
	}
	if focused {
		ph := int((u.In.Now.Sub(st.lastEdit)) / (530 * time.Millisecond))
		if ph%2 == 0 {
			cx := innerX - st.scroll + shift + f.Width(string(runes[:st.caret]))
			u.C.FillRect(image.Rect(round(cx), round(y+h/2-(f.Ascent+f.Descent)/2), round(cx)+maxi(1, int(u.Sc+0.5)), round(y+h/2+(f.Ascent+f.Descent)/2)), th.Accent)
		}
		u.Wake(530*time.Millisecond - (u.In.Now.Sub(st.lastEdit) % (530 * time.Millisecond)))
	}
	u.C.PopClip()
	return changed
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}
