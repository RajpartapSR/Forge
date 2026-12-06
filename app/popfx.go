package app

import (
	"image"
	"math"
	"time"

	"forge/gfx"
)

// Popup transitions. Every popup (the dialogs, the Watermark window, the Export Model chooser) opens and closes with
// the same motion: the dim layer behind it fades in, and the window itself fades in while it grows from a little
// below full size up to it, with a soft settle at the end. Closing runs the same motion backwards.
//
// Opening is drawn as usual and then blended over what was behind it. Closing cannot be drawn by the popup's own code
// (its state is already gone, and a window that is closing must not take clicks), so every frame of an open popup
// keeps a picture of itself and the closing frames play that picture back.

const (
	popOpenDur  = 240 * time.Millisecond
	popCloseDur = 170 * time.Millisecond
	popScrimA   = 0x8c
)

type popState struct {
	open bool
	s    float32 // how far the motion has gone, 0 (closed) to 1 (open)
	k    float32 // s after easing: what the drawing uses
	last time.Time

	snap []byte // the popup at rest (rect.Dx()*rect.Dy()*4 bytes)
	rect image.Rectangle
}

// popTick moves a popup's motion forward to this frame and returns its eased amount (0 closed, 1 fully open).
func (a *App) popTick(id string, open bool) float32 {
	if a.pops == nil {
		a.pops = map[string]*popState{}
	}
	st := a.pops[id]
	if st == nil {
		st = &popState{}
		a.pops[id] = st
	}
	now := a.UI.In.Now
	dt := time.Duration(0)
	if !st.last.IsZero() && now.After(st.last) {
		dt = now.Sub(st.last)
	}
	st.last = now
	st.open = open
	if !a.animOn() { // no motion: the popup is there or it is not
		st.s, st.k = 0, 0
		if open {
			st.s, st.k = 1, 1
		} else {
			st.snap = nil
		}
		return st.k
	}
	openDur, closeDur := popOpenDur, popCloseDur
	if id == "menu" { // drop-down menus are used all the time: a shorter motion
		openDur, closeDur = 130*time.Millisecond, 100*time.Millisecond
	}
	if open {
		st.s += float32(dt) / float32(openDur)
		if st.s > 1 {
			st.s = 1
		}
		st.k = easeOutCubic(st.s)
	} else {
		st.s -= float32(dt) / float32(closeDur)
		if st.s < 0 {
			st.s = 0
			st.snap = nil
		}
		st.k = st.s * st.s * (3 - 2*st.s)
	}
	if st.s > 0 && st.s < 1 {
		a.UI.Wake(16 * time.Millisecond)
	}
	return st.k
}

// popK is the eased amount of a popup as of this frame.
func (a *App) popK(id string) float32 {
	if st := a.pops[id]; st != nil {
		return st.k
	}
	return 1
}

// popScrim dims the window behind a popup by the amount of its motion.
func (a *App) popScrim(W, H, k float32) {
	a.UI.C.FillRectF(0, 0, W, H, gfx.RGBA(0x000000, uint8(float32(popScrimA)*k)))
}

// popFx is a popup that is being drawn: the picture of what was behind it.
type popFx struct {
	id   string
	k    float32
	rect image.Rectangle
	base []byte
}

func (a *App) popRect(x, y, w, h float32) image.Rectangle {
	m := a.UI.dp(14)
	c := a.UI.C
	r := image.Rect(int(math.Floor(float64(x-m))), int(math.Floor(float64(y-m))), int(math.Ceil(float64(x+w+m))), int(math.Ceil(float64(y+h+m))))
	return r.Intersect(c.Img.Bounds())
}

// popBegin is called after the dim layer is drawn and before the popup's first stroke. x, y, w, h is the window.
func (a *App) popBegin(id string, x, y, w, h float32) *popFx {
	c := a.UI.C
	if c.Skip {
		return nil
	}
	k := a.popK(id)
	fx := &popFx{id: id, k: k, rect: a.popRect(x, y, w, h)}
	if k < 1 {
		fx.base = grab(c.Img, fx.rect)
	}
	return fx
}

// popEnd is called when the popup is drawn. At rest it keeps a picture for the closing motion; while moving it
// blends the finished popup over what was behind it.
func (a *App) popEnd(fx *popFx) {
	if fx == nil {
		return
	}
	c := a.UI.C
	top := grab(c.Img, fx.rect)
	if fx.k < 1 {
		blendPop(c.Img, fx.rect, fx.base, top, fx.k, int(a.UI.dp(14)))
	}
	if st := a.pops[fx.id]; st != nil {
		st.snap, st.rect = top, fx.rect
	}
}

// drawPopClosing plays a closing popup: the dim layer fades out and the last picture of the window shrinks away.
func (a *App) drawPopClosing(id string, W, H float32) { a.drawPopClosingDim(id, W, H, true) }

// drawPopClosingDim is drawPopClosing with the dim layer optional: a drop-down menu does not dim the window.
func (a *App) drawPopClosingDim(id string, W, H float32, dim bool) {
	st := a.pops[id]
	if st == nil || st.open || st.s <= 0 || st.snap == nil {
		return
	}
	a.UI.Wake(16 * time.Millisecond)
	c := a.UI.C
	if c.Skip {
		return
	}
	if dim {
		a.popScrim(W, H, st.k)
	}
	rect := st.rect.Intersect(c.Img.Bounds())
	if rect.Dx()*rect.Dy()*4 != len(st.snap) {
		return // the window changed size meanwhile
	}
	blendPop(c.Img, rect, grab(c.Img, rect), st.snap, st.k, int(a.UI.dp(14)))
}

// grab copies a part of the picture into a packed buffer.
func grab(img *image.RGBA, r image.Rectangle) []byte {
	w := r.Dx()
	out := make([]byte, w*r.Dy()*4)
	for y := 0; y < r.Dy(); y++ {
		o := img.PixOffset(r.Min.X, r.Min.Y+y)
		copy(out[y*w*4:(y+1)*w*4], img.Pix[o:o+w*4])
	}
	return out
}

// blendPop draws top (the popup, full size) over base (what was behind it) inside r: it is scaled about the middle
// from 0.93 to 1 and faded in by k. The edge of the rectangle fades out over feather pixels so the dim layer around a
// closing popup does not show a frame.
func blendPop(img *image.RGBA, r image.Rectangle, base, top []byte, k float32, feather int) {
	w, h := r.Dx(), r.Dy()
	if w < 2 || h < 2 || len(base) != w*h*4 || len(top) != w*h*4 {
		return
	}
	s := 0.93 + 0.07*k
	cx, cy := float32(w)/2, float32(h)/2
	fe := float32(feather)
	if fe < 1 {
		fe = 1
	}
	for y := 0; y < h; y++ {
		v := (float32(y)+0.5-cy)/s + cy - 0.5
		if v < 0 {
			v = 0
		} else if v > float32(h-1) {
			v = float32(h - 1)
		}
		y0 := int(v)
		y1 := y0 + 1
		if y1 > h-1 {
			y1 = h - 1
		}
		fy := v - float32(y0)
		dy := float32(minInt(y, h-1-y)) / fe
		o := img.PixOffset(r.Min.X, r.Min.Y+y)
		for x := 0; x < w; x++ {
			u := (float32(x)+0.5-cx)/s + cx - 0.5
			if u < 0 {
				u = 0
			} else if u > float32(w-1) {
				u = float32(w - 1)
			}
			x0 := int(u)
			x1 := x0 + 1
			if x1 > w-1 {
				x1 = w - 1
			}
			fx := u - float32(x0)
			a := k
			if e := float32(minInt(x, w-1-x)) / fe; e < 1 || dy < 1 {
				if dy < e {
					e = dy
				}
				a *= e
			}
			b := (y*w + x) * 4
			i00, i01 := (y0*w+x0)*4, (y0*w+x1)*4
			i10, i11 := (y1*w+x0)*4, (y1*w+x1)*4
			for ch := 0; ch < 3; ch++ {
				t0 := float32(top[i00+ch])*(1-fx) + float32(top[i01+ch])*fx
				t1 := float32(top[i10+ch])*(1-fx) + float32(top[i11+ch])*fx
				t := t0*(1-fy) + t1*fy
				img.Pix[o+x*4+ch] = uint8(float32(base[b+ch])*(1-a) + t*a + 0.5)
			}
			img.Pix[o+x*4+3] = 255
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
