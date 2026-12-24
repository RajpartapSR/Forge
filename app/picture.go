package app

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"forge/core"
	"forge/gfx"
)

// Pictures and the turntable (Export > Export Model > Picture & Turntable). Both are drawn on a private canvas with a
// private camera, so they show the model and nothing else: no grid, axes, vertex squares, selection, labels or
// panels, whatever the editors happen to be showing. Nothing in the editors (their zoom, angle, look or selection) is
// touched, and the drawing can run off the window's thread.

const (
	picImage = 0
	picGIF   = 1

	bgTheme = 0
	bgWhite = 1
	bgAlpha = 2

	previewFaces = 40000 // a model with more faces than this gets no live preview in the options window
)

var (
	picShapes = []struct {
		name string
		w, h int
	}{{"Wide", 16, 9}, {"Square", 1, 1}, {"Tall", 3, 4}}
	picImgSizes = []int{720, 1080, 1920}
	picAngles   = []struct {
		name       string
		yaw, pitch float32
	}{
		{"Angled", camDefaultYaw, camDefaultPitch},
		{"Front", 0, 0},
		{"Back", math.Pi, 0},
		{"Left", -math.Pi / 2, 0},
		{"Right", math.Pi / 2, 0},
		{"Top", 0, math.Pi / 2},
	}
	picTilts = []float32{0, camDefaultPitch, 0.95}
	picBGs   = []string{"Theme color", "White", "Transparent"}
)

// ttState is the options window and the recording of the Export > Picture and Turntable choices.
type ttState struct {
	open  bool
	kind  int  // picImage or picGIF
	len   int  // index into ttLengths (turntable)
	size  int  // index into the sizes of the kind
	shape int  // index into picShapes
	angle int  // index into picAngles (picture)
	tilt  int  // index into picTilts (turntable)
	bg    int  // bgTheme, bgWhite or bgAlpha
	clean bool // kept for the tests: always true now (the model alone)

	prev    *image.RGBA // the live preview in the options window
	prevKey string

	// while recording
	rec   bool
	n     int
	prog  *atomic.Int32
	stop  *atomic.Bool
	total int

	done    string // the last GIF written (for the tests)
	imgDone string // the last picture written (for the tests)
}

// The preview tests use these.
func (a *App) TurntableOpen() bool      { return a.tt.open && a.tt.kind == picGIF }
func (a *App) PictureOpen() bool        { return a.tt.open && a.tt.kind == picImage }
func (a *App) TurntableRecording() bool { return a.tt.rec }
func (a *App) TurntableSaved() string   { return a.tt.done }
func (a *App) ImageSaved() string       { return a.tt.imgDone }
func (a *App) SetTurntableOptions(length, size int, clean bool) {
	a.tt.len, a.tt.size = length, size
}

// SetPictureOptions picks the angle, shape, size and background of the picture (the tests use it).
func (a *App) SetPictureOptions(angle, shape, size, bg int) {
	a.tt.angle, a.tt.shape, a.tt.size, a.tt.bg = angle, shape, size, bg
}

func (a *App) resetPicOptions() {
	a.tt = ttState{len: 1, size: 1, bg: bgTheme, tilt: 1, done: a.tt.done, imgDone: a.tt.imgDone}
}

// openPictureOptions shows the options window for a picture or the turntable.
func (a *App) openPictureOptions(kind int) {
	if a.emptyMesh() {
		return
	}
	if _, ok := a.ttBounds(); !ok {
		a.showToast("Some vertices are too far from the center to fit in a picture.", "", nil)
		return
	}
	t := &a.tt
	if t.size > 2 || t.size < 0 {
		t.size = 1
	}
	if kind == picGIF && t.bg == bgAlpha {
		t.bg = bgTheme // a GIF cannot be see-through
	}
	t.kind, t.open, t.prevKey = kind, true, ""
	a.expChoose = false
	a.UI.Wake(0)
}

// ttBounds finds the middle of the model and how far its farthest vertex is from it.
func (a *App) ttBounds() (v ttView, ok bool) {
	m := a.M
	m.Lock()
	defer m.Unlock()
	var lo, hi [3]float32
	first := true
	for _, n := range m.Nodes {
		p := [3]float32{n.X, n.Y, n.Z}
		for i, f := range p {
			if !finite(f) || f > 1e7 || f < -1e7 {
				return v, false
			}
			if first || f < lo[i] {
				lo[i] = f
			}
			if first || f > hi[i] {
				hi[i] = f
			}
		}
		first = false
	}
	if first {
		return v, false
	}
	v.cx, v.cy, v.cz = (lo[0]+hi[0])/2, (lo[1]+hi[1])/2, (lo[2]+hi[2])/2
	var r2 float64
	for _, n := range m.Nodes {
		dx, dy, dz := float64(n.X-v.cx), float64(n.Y-v.cy), float64(n.Z-v.cz)
		if d := dx*dx + dy*dy + dz*dz; d > r2 {
			r2 = d
		}
	}
	v.r = float32(math.Sqrt(r2))
	if v.r < 1e-3 {
		v.r = 1
	}
	return v, true
}

// ---------------------------------------------------------------- drawing the model alone

// shotScene is a private camera and canvas. Every scene has its own picture cache and depth buffer, so scenes can be
// drawn while the window draws something else.
type shotScene struct {
	cv  *canvasView
	ui  *UI
	c   *gfx.Canvas
	sph ttView

	// zoom and the shift of the picture (fractions of its width and height); zero zoom is the same as 1. Only the
	// picture on Home uses them.
	zoom, fx, fy float32

	// a camera given outright (the picture on Home): the scale in pixels and the offsets in model units, as the
	// Orbit view has them
	manual               bool
	mScale, mOffX, mOffY float32

	// src is the model to draw when it is not the open one (a private copy posed by the cloth preview)
	src *core.Model
}

// model is what the scene draws.
func (sc *shotScene) model(a *App) *core.Model {
	if sc.src != nil {
		return sc.src
	}
	return a.M
}

func (a *App) newScene() *shotScene {
	cv := newCanvasView()
	cv.view = orbitView
	cv.tex = newTexState()
	cv.look = &viewLook{clean: true}
	cv.look.tt.on = true // a depth buffer, so faces never cover each other the wrong way round
	sc := &shotScene{cv: cv}
	sc.ui = &UI{Th: a.UI.Th, A: a.UI.A, Sc: 1, In: &Input{}, Host: a.Host}
	sc.sph, _ = a.ttBounds()
	return sc
}

// shotRender draws the model w x h pixels big (rendered ss times larger, then shrunk, for smooth edges). tight fits
// the model in the picture for this angle; otherwise the whole turn fits. The result is never see-through unless bg
// is bgAlpha.
func (a *App) shotRender(sc *shotScene, w, h, ss int, yaw, pitch float32, tight bool, bg int) *image.NRGBA {
	W, H := w*ss, h*ss
	if sc.c == nil || sc.c.Width() != W || sc.c.Height() != H {
		sc.c = gfx.NewCanvas(W, H)
	}
	sc.ui.C = sc.c
	c, u, cv, th := sc.c, sc.ui, sc.cv, a.UI.Th
	cv.cam.yaw, cv.cam.pitch = yaw, pitch
	pass := func(col gfx.Color) *image.RGBA {
		c.Clear(col)
		cv.setRect(u, 0, 0, float32(W), float32(H))
		cv.tex.newFrame()
		c.PushClip(image.Rect(0, 0, W, H))
		m := sc.model(a)
		m.Lock()
		a.shotFit(sc, tight)
		if len(m.Triangles) > 0 {
			cv.drawTrianglesOrbit(u, m, nil)
		} else { // no faces: the vertices themselves
			r := maxf(1.5, float32(W)/260)
			for _, n := range m.Nodes {
				c.FillCircle(cv.px(n), cv.py(n), r, th.Accent)
			}
		}
		m.Unlock()
		c.PopClip()
		return shrinkRGBA(c.Img, ss)
	}
	switch bg {
	case bgWhite:
		return opaqueNRGBA(pass(gfx.RGB(0xffffff)))
	case bgAlpha:
		onBlack := pass(gfx.RGB(0x000000))
		onWhite := pass(gfx.RGB(0xffffff))
		return matteNRGBA(onBlack, onWhite)
	}
	return opaqueNRGBA(pass(th.Canvas))
}

// shotFit puts the camera: the model's bounds for this angle, or the sphere of the whole turn. The model is locked.
func (a *App) shotFit(sc *shotScene, tight bool) {
	cv := sc.cv
	W, H := cv.vp.Width, cv.vp.Height
	if sc.manual && finite(sc.mScale) && sc.mScale > 0 {
		cv.vp.Scale, cv.vp.OffX, cv.vp.OffY = sc.mScale, sc.mOffX, sc.mOffY
		return
	}
	var hc, vc, s float32
	if tight {
		lo := [2]float32{float32(math.Inf(1)), float32(math.Inf(1))}
		hi := [2]float32{float32(math.Inf(-1)), float32(math.Inf(-1))}
		for _, n := range sc.model(a).Nodes {
			h, v, _ := cv.cam.project(n.X, n.Y, n.Z)
			lo[0], hi[0] = minf(lo[0], h), maxf(hi[0], h)
			lo[1], hi[1] = minf(lo[1], v), maxf(hi[1], v)
		}
		if math.IsInf(float64(lo[0]), 0) {
			return
		}
		hc, vc = (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
		bw, bh := maxf(hi[0]-lo[0], 1e-3), maxf(hi[1]-lo[1], 1e-3)
		s = minf(W/(bw*1.12), H/(bh*1.12))
	} else {
		hc, vc, _ = cv.cam.project(sc.sph.cx, sc.sph.cy, sc.sph.cz)
		s = 0.5 * minf(W, H) / (sc.sph.r * 1.12)
	}
	if !finite(s) || s <= 0 {
		s = 1
	}
	if z := sc.zoom; z > 0 && finite(z) {
		s *= z
	}
	cv.vp.Scale = s
	cv.vp.OffX = hc - W/(2*s) - sc.fx*W/s
	cv.vp.OffY = vc - H/(2*s) + sc.fy*H/s
}

// shrinkRGBA averages ss x ss blocks into one pixel (ss 1 copies).
func shrinkRGBA(src *image.RGBA, ss int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx()/ss, b.Dy()/ss
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if ss == 1 {
		copy(out.Pix, src.Pix)
		return out
	}
	n := uint32(ss * ss)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var r, g, bl uint32
			for yy := 0; yy < ss; yy++ {
				o := (y*ss+yy)*src.Stride + x*ss*4
				for xx := 0; xx < ss; xx++ {
					r += uint32(src.Pix[o])
					g += uint32(src.Pix[o+1])
					bl += uint32(src.Pix[o+2])
					o += 4
				}
			}
			d := y*out.Stride + x*4
			out.Pix[d], out.Pix[d+1], out.Pix[d+2], out.Pix[d+3] = uint8(r/n), uint8(g/n), uint8(bl/n), 255
		}
	}
	return out
}

func opaqueNRGBA(src *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	for i := 3; i < len(out.Pix); i += 4 {
		out.Pix[i] = 255
	}
	return out
}

// matteNRGBA turns the same picture drawn on black and on white into one with real see-through edges: how much the
// white shows through is how see-through the pixel is, and the color is what was drawn.
func matteNRGBA(onBlack, onWhite *image.RGBA) *image.NRGBA {
	out := image.NewNRGBA(onBlack.Bounds())
	for i := 0; i < len(out.Pix); i += 4 {
		d := (255 - (int(onWhite.Pix[i]) - int(onBlack.Pix[i]))) + (255 - (int(onWhite.Pix[i+1]) - int(onBlack.Pix[i+1]))) + (255 - (int(onWhite.Pix[i+2]) - int(onBlack.Pix[i+2])))
		al := d / 3
		if al < 0 {
			al = 0
		}
		if al > 255 {
			al = 255
		}
		out.Pix[i+3] = uint8(al)
		if al == 0 {
			continue
		}
		for k := 0; k < 3; k++ {
			v := int(onBlack.Pix[i+k]) * 255 / al
			if v > 255 {
				v = 255
			}
			out.Pix[i+k] = uint8(v)
		}
	}
	return out
}

// onChecker lays a see-through picture over a light and dark checker so the preview shows what is empty.
func onChecker(src *image.NRGBA) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(b)
	cell := maxInt(6, b.Dx()/32)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			bgv := 0xd8
			if ((x/cell)+(y/cell))%2 == 1 {
				bgv = 0xa8
			}
			o := y*src.Stride + x*4
			al := int(src.Pix[o+3])
			d := y*out.Stride + x*4
			for k := 0; k < 3; k++ {
				out.Pix[d+k] = uint8((int(src.Pix[o+k])*al + bgv*(255-al)) / 255)
			}
			out.Pix[d+3] = 255
		}
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// picSize is the size of the picture in pixels for the chosen shape and size (the longest side).
func picDims(long, shape int) (w, h int) {
	sh := picShapes[shape]
	if sh.w >= sh.h {
		return long, maxInt(2, int(math.Round(float64(long)*float64(sh.h)/float64(sh.w))))
	}
	return maxInt(2, int(math.Round(float64(long)*float64(sh.w)/float64(sh.h)))), long
}

// ---------------------------------------------------------------- saving a picture

func (a *App) picSave() {
	t := &a.tt
	p, ok := a.Host.SaveFile("Export Picture", "Forge-Picture.png", []Filter{{Name: "PNG picture", Exts: []string{"png"}}}, a.S.LastDir)
	if !ok {
		return
	}
	a.rememberDir(p)
	if !strings.HasSuffix(strings.ToLower(p), ".png") {
		p += ".png"
	}
	if a.emptyMesh() {
		return
	}
	t.open, t.imgDone = false, ""
	w, h := picDims(picImgSizes[t.size], t.shape)
	ang, bg := picAngles[t.angle], t.bg
	a.runJob("Saving the picture...", func() func() {
		sc := a.newScene()
		ss := 2
		if w*h > 2500000 {
			ss = 1
		}
		img := a.shotRender(sc, w, h, ss, ang.yaw, ang.pitch, true, bg)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return func() { a.showToast("Could not save the picture.", "", nil) }
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return func() { a.showToast("Could not save the picture.", "", nil) }
		}
		if err := core.WriteFileSafe(p, buf.Bytes()); err != nil {
			return func() { a.showToast("Could not save the picture.", "", nil) }
		}
		return func() {
			a.tt.imgDone = p
			a.showToast("Saved the picture ("+itoa(w)+" x "+itoa(h)+") as "+filepath.Base(p)+".", "Show in folder", func() { a.Host.RevealFile(p) })
		}
	})
}

// ---------------------------------------------------------------- recording the turntable

func (a *App) ttStart() {
	t := &a.tt
	p, ok := a.Host.SaveFile("Export Turntable", "Forge-Turntable.gif", []Filter{{Name: "Animated GIF", Exts: []string{"gif"}}}, a.S.LastDir)
	if !ok {
		return
	}
	a.rememberDir(p)
	if !strings.HasSuffix(strings.ToLower(p), ".gif") {
		p += ".gif"
	}
	if a.emptyMesh() {
		return
	}
	if _, ok := a.ttBounds(); !ok {
		a.showToast("Some vertices are too far from the center to fit in a picture.", "", nil)
		return
	}
	ow, oh := picDims(ttSizes[t.size], t.shape)
	n := ttLengths[t.len] * ttFps
	if cap := ttMaxPixels / (ow * oh); n > cap {
		n = cap
		if n < ttMinFrames {
			n = ttMinFrames
		}
	}
	secs := ttLengths[t.len]
	delay := int(math.Round(float64(secs) * 100 / float64(n)))
	if delay < 2 {
		delay = 2
	}
	pitch, bg := picTilts[t.tilt], t.bg
	if bg == bgAlpha {
		bg = bgTheme
	}
	t.open, t.rec, t.n, t.done = false, true, n, ""
	t.prog, t.stop = new(atomic.Int32), new(atomic.Bool)
	prog, stop := t.prog, t.stop
	a.UI.Wake(0)
	a.runWork(func() func() {
		sc := a.newScene()
		hist := new(colorHist)
		frames := make([][]uint16, 0, n)
		for i := 0; i < n; i++ {
			if stop.Load() {
				return func() { a.showToast("Turntable canceled.", "", nil) }
			}
			yaw := camDefaultYaw + 2*math.Pi*float32(i)/float32(n)
			img := a.shotRender(sc, ow, oh, 1, yaw, pitch, false, bg)
			frames = append(frames, indexFrame(img, hist))
			prog.Store(int32(i + 1))
		}
		size, err := writeTurntable(p, frames, hist, ow, oh, delay)
		return func() {
			if err != nil {
				a.showToast("Could not save the turntable.", "", nil)
				return
			}
			a.tt.done = p
			a.showToast("Saved "+filepath.Base(p)+" ("+itoa(ow)+" x "+itoa(oh)+", "+itoa(len(frames))+" frames, "+mbText(size)+").", "Show in folder", func() { a.Host.RevealFile(p) })
		}
	}, func(done func()) {
		a.tt.rec = false
		if done != nil {
			done()
		}
		a.UI.Wake(0)
	})
}

// indexFrame notes the colors of a frame in the histogram and returns its pixels as histogram slots.
func indexFrame(img *image.NRGBA, hist *colorHist) []uint16 {
	b := img.Bounds()
	out := make([]uint16, b.Dx()*b.Dy())
	for i := range out {
		o := i * 4
		out[i] = hist.add(img.Pix[o], img.Pix[o+1], img.Pix[o+2])
	}
	return out
}

// ttBefore stops the recording when Esc is pressed.
func (a *App) ttBefore(in *Input) {
	if !a.tt.rec {
		return
	}
	for _, k := range in.Keys {
		if k.Key == KeyEscape && a.tt.stop != nil {
			a.tt.stop.Store(true)
		}
	}
	a.UI.Wake(0)
}
