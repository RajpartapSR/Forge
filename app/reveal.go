package app

import (
	"image"
	"math"
	"time"

	"forge/gfx"
)

// ---------------------------------------------------------------- circular reveal

// revealState hands the window from one look to another: the picture of the old look stays outside a circle that
// grows from the point that was clicked, and the new look shows inside it. Nothing is blended, so one color never
// passes through another on its way.
type revealState struct {
	last, snap []byte // the last finished picture of the window, and the picture being revealed from
	lastRect   image.Rectangle
	rect       image.Rectangle
	on         bool
	fade       bool // a plain cross-fade (the theme) instead of a circle (the accent)
	via        bool // the fade passes through one flat color (the hand-over to Home): the old look leaves, then the new one arrives
	viaCol     [3]uint8
	cx, cy     float32
	t0         time.Time
	dur        time.Duration
	maxR       float32
}

// revCapture keeps the picture of the window as it is now. It is called at the end of every frame on which a
// change of look can come.
func (a *App) revCapture() {
	c := a.UI.C
	if c.Skip || !a.animOn() {
		return
	}
	r := c.Img.Bounds()
	a.rev.last, a.rev.lastRect = grabInto(a.rev.last, c.Img, r), r
}

// revStart begins a reveal from the point (cx, cy), using the picture kept by revCapture as the old look.
func (a *App) revStart(cx, cy float32, dur time.Duration) {
	rv := &a.rev
	r := a.UI.C.Img.Bounds()
	if !a.animOn() || rv.lastRect != r || len(rv.last) != r.Dx()*r.Dy()*4 {
		return
	}
	rv.snap, rv.last = rv.last, rv.snap[:0]
	rv.rect, rv.on, rv.fade, rv.cx, rv.cy, rv.t0, rv.dur = r, true, false, cx, cy, a.UI.In.Now, dur
	W, H := float32(r.Dx()), float32(r.Dy())
	far := func(x, y float32) float32 { return float32(math.Hypot(float64(x-cx), float64(y-cy))) }
	rv.maxR = maxf(maxf(far(0, 0), far(W, 0)), maxf(far(0, H), far(W, H))) + 4
}

// revFade begins a quiet cross-fade from the picture kept by revCapture to the new look: the theme changes this way.
func (a *App) revFade(dur time.Duration) {
	rv := &a.rev
	r := a.UI.C.Img.Bounds()
	if !a.animOn() || rv.lastRect != r || len(rv.last) != r.Dx()*r.Dy()*4 {
		return
	}
	rv.snap, rv.last = rv.last, rv.snap[:0]
	rv.rect, rv.on, rv.fade, rv.via, rv.t0, rv.dur = r, true, true, false, a.UI.In.Now, dur
}

// revVia begins a hand-over that passes through the flat color col: the old look dissolves into it, then the new look
// arrives out of it, so two layouts are never on screen at once.
func (a *App) revVia(col gfx.Color, dur time.Duration) {
	a.revFade(dur)
	if a.rev.on {
		a.rev.via, a.rev.viaCol = true, [3]uint8{col.R, col.G, col.B}
	}
}

// Revealing says whether a reveal is running (the preview tests use it).
func (a *App) Revealing() bool { return a.rev.on }

// drawReveal paints the old look back outside the circle. It runs after the page of the frame is drawn.
func (a *App) drawReveal() {
	rv := &a.rev
	u, c := a.UI, a.UI.C
	if !rv.on {
		return
	}
	if c.Skip {
		return
	}
	img := c.Img
	if img.Bounds() != rv.rect || len(rv.snap) != rv.rect.Dx()*rv.rect.Dy()*4 {
		rv.on = false
		return
	}
	p := clamp01(float32(u.In.Now.Sub(rv.t0)) / float32(rv.dur))
	if p >= 1 {
		rv.on = false
		rv.snap = rv.snap[:0]
		return
	}
	u.Wake(16 * time.Millisecond)
	if rv.fade && rv.via {
		pix := img.Pix
		if len(pix) < len(rv.snap) {
			return
		}
		const split = 0.12 // the old look is gone by now (the setup page has already faded out before the hand-over starts)
		if p < split {
			k := int(easeInOut(p/split)*256 + 0.5) // how much of the flat color
			for i := 0; i+3 < len(rv.snap); i += 4 {
				for j := 0; j < 3; j++ {
					pix[i+j] = uint8((int(rv.viaCol[j])*k + int(rv.snap[i+j])*(256-k)) >> 8)
				}
			}
			return
		}
		k := int(easeInOut((p-split)/(1-split))*256 + 0.5) // how much of Home
		for i := 0; i+3 < len(rv.snap); i += 4 {
			for j := 0; j < 3; j++ {
				pix[i+j] = uint8((int(pix[i+j])*k + int(rv.viaCol[j])*(256-k)) >> 8)
			}
		}
		return
	}
	if rv.fade { // every pixel: the new look over the old one, the old one fading out
		k := int(easeInOut(p)*256 + 0.5)
		pix := img.Pix
		if len(pix) < len(rv.snap) {
			return
		}
		for i := 0; i+3 < len(rv.snap); i += 4 {
			pix[i] = uint8((int(pix[i])*k + int(rv.snap[i])*(256-k)) >> 8)
			pix[i+1] = uint8((int(pix[i+1])*k + int(rv.snap[i+1])*(256-k)) >> 8)
			pix[i+2] = uint8((int(pix[i+2])*k + int(rv.snap[i+2])*(256-k)) >> 8)
		}
		return
	}
	r := rv.maxR * easeInOut(easeOutCubic(p)*0.35+p*0.65)
	W, H := rv.rect.Dx(), rv.rect.Dy()
	feather := float32(2.5)
	for y := 0; y < H; y++ {
		dy := float32(y) + 0.5 - rv.cy
		row := img.Pix[y*img.Stride : y*img.Stride+W*4]
		src := rv.snap[y*W*4 : (y+1)*W*4]
		d2 := (r+feather)*(r+feather) - dy*dy
		if d2 <= 0 { // the whole row is outside the circle
			copy(row, src)
			continue
		}
		half := float32(math.Sqrt(float64(d2)))
		xa, xb := int(rv.cx-half), int(rv.cx+half)+1
		if xa < 0 {
			xa = 0
		}
		if xb > W {
			xb = W
		}
		if xa > 0 {
			copy(row[:xa*4], src[:xa*4])
		}
		if xb < W {
			copy(row[xb*4:], src[xb*4:])
		}
		// the thin band along the edge of the circle is blended so that it is smooth
		for x := xa; x < xb; x++ {
			dx := float32(x) + 0.5 - rv.cx
			d := float32(math.Sqrt(float64(dx*dx + dy*dy)))
			if d <= r-feather || d >= r+feather+0.001 {
				if d > r+feather {
					copy(row[x*4:x*4+4], src[x*4:x*4+4])
				}
				continue
			}
			k := (d - (r - feather)) / (2 * feather) // 0 inside, 1 outside
			o := x * 4
			for ch := 0; ch < 3; ch++ {
				row[o+ch] = uint8(float32(row[o+ch])*(1-k) + float32(src[o+ch])*k + 0.5)
			}
		}
	}
}

// ---------------------------------------------------------------- small helpers

// b2i is 1 for true and 0 for false.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
