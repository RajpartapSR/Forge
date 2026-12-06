package app

import (
	"image"
	"math"
	"time"

	"forge/gfx"
)

// Screen transitions. Going from Home into a viewport section (Vertices, Faces, UV, Paint, Export) zooms into it,
// going from a section back to Home zooms out, and moving between two sections slides the new one in from the side
// the tab is on. The old screen fades out as the new one fades in, and a thin line of the accent color runs along the
// top edge while it happens.
//
// The old screen is the picture from the last frame, taken just before the first frame of the new screen is drawn;
// the new screen is drawn normally and the two are blended over the content area. Nothing about the controls
// changes, they work at once at their final places.

const (
	zoomDur  = 420 * time.Millisecond
	slideDur = 320 * time.Millisecond
	fadeDur  = 340 * time.Millisecond
)

type fxKind int

const (
	fxZoomIn fxKind = iota
	fxZoomOut
	fxSlide
	fxFade // the page loader giving way to its page
)

type screenFx struct {
	pending bool
	active  bool
	kind    fxKind
	dir     float32 // for slides: +1 when the new screen is to the right of the old one
	t0      time.Time
	dur     time.Duration
	snap    []byte
	rect    image.Rectangle

	loader     []byte // the last picture of a page loader that is showing
	loaderOK   bool   // loader holds a picture
	loaderRect image.Rectangle
	loaderScr  Screen
	loaderFull bool // the loader covers the whole window
	loaderAny  bool // it may give way to a different screen than the one it was drawn on (the end of the setup pages)
	loaderDur  time.Duration
	full       bool // the running fade covers the whole window
}

func isViewport(s Screen) bool {
	return s == ScrNodes || s == ScrTris || s == ScrUV || s == ScrPaint || s == ScrExport
}

func isInfoScreen(s Screen) bool {
	return s == ScrManual || s == ScrChanges || s == ScrAbout || s == ScrPrivacy || s == ScrTerms || s == ScrNotices || s == ScrCrash || s == ScrFormats || s == ScrLicense
}

// animOn says whether transition animations are on (the choice in the UI menu). Loading screens do not depend on it.
func (a *App) animOn() bool { return !a.S.NoAnim }

// SetAnimations switches the transition animations (popups and screen changes) on or off and remembers the choice.
func (a *App) SetAnimations(on bool) {
	if a.S.NoAnim == !on {
		return
	}
	a.S.NoAnim = !on
	if !on { // whatever is half way stops where it is
		a.fx = screenFx{}
		a.start.reveal = time.Time{}
	}
	a.saveSettings()
}

// SetTransitionLine switches the thin line along the top edge during screen changes on or off.
func (a *App) SetTransitionLine(on bool) {
	if a.S.FxLine == on {
		return
	}
	a.S.FxLine = on
	a.saveSettings()
}

// TransitionLine says whether the line along the top edge is switched on. The preview tests use it.
func (a *App) TransitionLine() bool { return a.S.FxLine }

// AnimationsOn says whether transition animations are on. The preview tests use it.
func (a *App) AnimationsOn() bool { return a.animOn() }

// fxRequest is called when the screen is about to change. Going out of Home zooms in, going back to Home zooms out
// and moving between two sections or two pages slides.
func (a *App) fxRequest(from, to Screen) {
	if !a.S.Accepted || a.measuring || from == to || !a.animOn() {
		return
	}
	cat := func(s Screen) int {
		switch {
		case s == ScrHome:
			return 0
		case isViewport(s):
			return 1
		case isInfoScreen(s):
			return 2
		}
		return -1
	}
	fc, tc := cat(from), cat(to)
	f := &a.fx
	switch {
	case fc < 0 || tc < 0:
		return
	case fc == 0 || (fc == 1 && tc == 2):
		f.kind, f.dur = fxZoomIn, zoomDur
	case tc == 0 || (fc == 2 && tc == 1):
		f.kind, f.dur = fxZoomOut, zoomDur
	default: // two sections, or two pages
		f.kind, f.dur = fxSlide, slideDur
		f.dir = 1
		if to < from {
			f.dir = -1
		}
	}
	f.pending = true
}

// contentRect is the area under the tab bar that the screens fill, in pixels.
func (a *App) contentRect(W, H float32) image.Rectangle {
	u := a.UI
	top := u.dp(topBarH)
	stat := u.dp(statusBar)
	if !a.S.Accepted || !a.ready() {
		stat = 0
	}
	gap := u.dp(seamGap)
	return image.Rect(round(gap), round(top+gap), round(W-gap), round(H-stat-gap))
}

// fxCapture takes the picture of the old screen. It runs at the start of a frame, before the canvas is cleared, so the
// canvas still holds the last frame that was shown.
func (a *App) fxCapture(c *gfx.Canvas, now time.Time) {
	f := &a.fx
	f.pending = false
	r := a.contentRect(float32(c.Width()), float32(c.Height())).Intersect(c.Img.Bounds())
	if r.Dx() < 8 || r.Dy() < 8 {
		return
	}
	if a.cleanOK && a.cleanRect == r && len(a.clean) == r.Dx()*r.Dy()*4 {
		// an open menu, a toast or a tooltip was over the screen: use the picture taken before they were drawn
		f.snap = append([]byte(nil), a.clean...)
	} else {
		f.snap = grab(c.Img, r)
	}
	f.rect, f.t0, f.active = r, now, true
}

// drawScreenFx blends the old screen into the new one for the frames of a transition. It also keeps the last picture
// of a page loader, so that when the loader ends it fades into its page instead of being cut.
func (a *App) drawScreenFx(cx, cy, cw, ch float32) {
	f := &a.fx
	u, c := a.UI, a.UI.C
	shown, full := a.loaderShown, a.loaderFull
	a.loaderShown, a.loaderFull = false, false
	W, H := float32(c.Width()), float32(c.Height())
	content := a.contentRect(W, H).Intersect(c.Img.Bounds())
	all := c.Img.Bounds()
	now := u.In.Now
	if !shown && f.loaderOK {
		want := content
		if f.loaderFull {
			want = all
		}
		if a.animOn() && !f.active && (f.loaderScr == a.scr || f.loaderAny) && f.loaderRect == want && len(f.loader) == want.Dx()*want.Dy()*4 {
			dur := fadeDur
			if f.loaderDur > 0 {
				dur = f.loaderDur
			}
			f.snap, f.rect, f.t0, f.dur, f.kind, f.active = append([]byte(nil), f.loader...), want, now, dur, fxFade, true
			f.full = f.loaderFull
		}
		f.loaderOK, f.loaderAny, f.loaderDur = false, false, 0
	}
	if f.active {
		want := content
		if f.full {
			want = all
		}
		a.runFx(cx, cy, cw, want)
	}
	if !c.Skip && a.animOn() && content.Dx() > 8 && content.Dy() > 8 {
		// while something is drawn over the screen (a menu, a toast, a tooltip) keep a clean picture of it
		if a.menuOpen || a.toast != nil || u.tip != "" {
			a.clean, a.cleanRect, a.cleanOK = grabInto(a.clean, c.Img, content), content, true
		} else {
			a.cleanOK = false
		}
	}
	if shown && a.animOn() && !c.Skip && content.Dx() > 8 && content.Dy() > 8 {
		r := content
		if full {
			r = all
		}
		f.loader, f.loaderRect, f.loaderScr, f.loaderOK, f.loaderFull = grabInto(f.loader, c.Img, r), r, a.scr, true, full
	}
}

func (a *App) runFx(cx, cy, cw float32, rect image.Rectangle) {
	f := &a.fx
	u, c := a.UI, a.UI.C
	p := clamp01(float32(u.In.Now.Sub(f.t0)) / float32(f.dur))
	if p >= 1 {
		f.active, f.snap, f.full = false, nil, false
		return
	}
	u.Wake(16 * time.Millisecond)
	if c.Skip {
		return
	}
	if f.rect != rect || rect.Dx()*rect.Dy()*4 != len(f.snap) {
		f.active, f.snap, f.full = false, nil, false // the window changed size meanwhile
		return
	}
	k := easeOutCubic(p)
	lo, ln := fxLayer{1, 0}, fxLayer{1, 0}
	switch f.kind {
	case fxZoomIn:
		lo.scale, ln.scale = 1+0.07*k, 0.93+0.07*k
	case fxZoomOut:
		lo.scale, ln.scale = 1-0.07*k, 1.07-0.07*k
	case fxSlide:
		sh := u.dp(46)
		lo.off, ln.off = -f.dir*sh*k, f.dir*sh*(1-k)
	case fxFade:
		k = p * p * (3 - 2*p)
		if !f.full {
			ln.scale = 0.985 + 0.015*k
		}
	}
	bg := u.Th.Seam
	blendScreens(c.Img, rect, f.snap, grab(c.Img, rect), k, lo, ln, [3]uint8{bg.R, bg.G, bg.B})

	if a.S.FxLine && f.kind != fxFade { // the line along the top edge, when it is switched on
		line := clamp01(p * 1.25)
		fade := 1 - clamp01((p-0.7)/0.3)
		c.FillRectF(cx, float32(rect.Min.Y), cw*easeOutCubic(line), u.dp(2.5), u.Th.Accent.WithAlpha(uint8(255*fade)))
	}
}

// grabInto is grab that reuses a buffer.
func grabInto(buf []byte, img *image.RGBA, r image.Rectangle) []byte {
	w := r.Dx()
	n := w * r.Dy() * 4
	if cap(buf) < n {
		buf = make([]byte, n)
	}
	buf = buf[:n]
	for y := 0; y < r.Dy(); y++ {
		o := img.PixOffset(r.Min.X, r.Min.Y+y)
		copy(buf[y*w*4:(y+1)*w*4], img.Pix[o:o+w*4])
	}
	return buf
}

type fxLayer struct{ scale, off float32 }

// blendScreens writes old*(1-k) + new*k into r, each picture scaled about the middle and shifted sideways as its layer
// says. What a layer does not cover shows the background color.
func blendScreens(img *image.RGBA, r image.Rectangle, old, nw []byte, k float32, lo, ln fxLayer, bg [3]uint8) {
	w, h := r.Dx(), r.Dy()
	cx, cy := float32(w)/2, float32(h)/2
	maps := func(l fxLayer, n int, c0 float32, off float32) []int32 {
		m := make([]int32, n)
		for i := range m {
			v := int(math.Floor(float64((float32(i)+0.5-c0-off)/l.scale + c0)))
			if v < 0 || v >= n {
				v = -1
			}
			m[i] = int32(v)
		}
		return m
	}
	oxm, nxm := maps(lo, w, cx, lo.off), maps(ln, w, cx, ln.off)
	oym, nym := maps(fxLayer{lo.scale, 0}, h, cy, 0), maps(fxLayer{ln.scale, 0}, h, cy, 0)
	wn := int32(k * 256)
	wo := 256 - wn
	for y := 0; y < h; y++ {
		o := img.PixOffset(r.Min.X, r.Min.Y+y)
		oy, ny := oym[y], nym[y]
		for x := 0; x < w; x++ {
			var or_, og, ob, nr, ng, nb int32
			inO, inN := false, false
			if ox := oxm[x]; ox >= 0 && oy >= 0 {
				i := (int(oy)*w + int(ox)) * 4
				or_, og, ob, inO = int32(old[i]), int32(old[i+1]), int32(old[i+2]), true
			}
			if nx := nxm[x]; nx >= 0 && ny >= 0 {
				i := (int(ny)*w + int(nx)) * 4
				nr, ng, nb, inN = int32(nw[i]), int32(nw[i+1]), int32(nw[i+2]), true
			}
			// where one picture does not reach (it is scaled down or slid aside) the other one shows as it is, so no
			// dark frame appears around the moving screen
			switch {
			case inO && !inN:
				nr, ng, nb = or_, og, ob
			case inN && !inO:
				or_, og, ob = nr, ng, nb
			case !inO && !inN:
				or_, og, ob = int32(bg[0]), int32(bg[1]), int32(bg[2])
				nr, ng, nb = or_, og, ob
			}
			p := o + x*4
			img.Pix[p] = uint8((or_*wo + nr*wn) >> 8)
			img.Pix[p+1] = uint8((og*wo + ng*wn) >> 8)
			img.Pix[p+2] = uint8((ob*wo + nb*wn) >> 8)
			img.Pix[p+3] = 255
		}
	}
}
