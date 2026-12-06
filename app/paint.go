package app

import (
	"image"
	"image/color"
	"math"
	"os"
	"strings"

	"forge/core"
	"forge/gfx"
)

// Painting on the picture in the UV editor, and changing the whole picture (colors, flips, turns, size).
// While a stroke is going on the brush paints into a working copy that is shown at once; when the mouse is
// let go the copy becomes the material's picture as one undo step.

const (
	paintBrush = iota
	paintEraser
	paintPick
	paintFill
)

var paintToolNames = [4]string{"Brush", "Eraser", "Pick", "Fill"}

// paintMaxSide is the largest picture that can be painted on (it is also the largest the editors hold at full size).
const paintMaxSide = 2048

var paintSwatches = []color.NRGBA{
	{0xe5, 0x39, 0x35, 255}, {0xfb, 0x8c, 0x00, 255}, {0xfd, 0xd8, 0x35, 255}, {0x7c, 0xb3, 0x42, 255},
	{0x00, 0x89, 0x7b, 255}, {0x03, 0xa9, 0xf4, 255}, {0x39, 0x49, 0xab, 255}, {0x8e, 0x24, 0xaa, 255},
	{0xff, 0xff, 0xff, 255}, {0xbd, 0xbd, 0xbd, 255}, {0x75, 0x75, 0x75, 255}, {0x21, 0x21, 0x21, 255},
	{0x8d, 0x6e, 0x63, 255}, {0xd7, 0xb0, 0x8a, 255}, {0xf4, 0xc2, 0xa1, 255}, {0x00, 0x00, 0x00, 255},
}

type paintState struct {
	on                       bool
	tool                     int
	size, hard, opacity, tol string
	col                      color.NRGBA
	hex                      string
	work                     *image.NRGBA
	workMat                  *core.Material
	num                      int
	stroking                 bool
	lastX, lastY             float32
	dirty                    image.Rectangle
	adj                      [4]string // brightness, contrast, saturation, hue
	rw, rh                   string
	newSize                  string
	sizeFor                  [3]int // material number, width, height that rw and rh were filled for
}

func newPaintState() *paintState {
	p := &paintState{size: "24", hard: "70", opacity: "100", tol: "20", newSize: "512"}
	p.adj = [4]string{"0", "0", "0", "0"}
	p.setColor(color.NRGBA{0xe5, 0x39, 0x35, 255})
	return p
}

func (p *paintState) setColor(c color.NRGBA) {
	p.col = c
	p.hex = "#" + hex2(c.R) + hex2(c.G) + hex2(c.B)
}

func hex2(v uint8) string {
	const d = "0123456789ABCDEF"
	return string([]byte{d[v>>4], d[v&15]})
}

func parseHex(s string) (color.NRGBA, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return color.NRGBA{}, false
	}
	var v [3]uint8
	for i := 0; i < 3; i++ {
		var b uint8
		for _, ch := range s[i*2 : i*2+2] {
			b <<= 4
			switch {
			case ch >= '0' && ch <= '9':
				b |= uint8(ch - '0')
			case ch >= 'a' && ch <= 'f':
				b |= uint8(ch-'a') + 10
			case ch >= 'A' && ch <= 'F':
				b |= uint8(ch-'A') + 10
			default:
				return color.NRGBA{}, false
			}
		}
		v[i] = b
	}
	return color.NRGBA{v[0], v[1], v[2], 255}, true
}

// numOr reads a number from a box, falls back to def, and keeps it between lo and hi.
func numOr(s string, def, lo, hi float32) float32 {
	v, ok := core.ParseFloat(strings.TrimSpace(s))
	if !ok {
		v = def
	}
	return float32(math.Max(float64(lo), math.Min(float64(hi), float64(v))))
}

// ---------------------------------------------------------------- the brush

// paintTarget makes ready the picture that is painted on: the one chosen in the Material panel.
func (a *App) paintTarget() (int, *core.Material, bool) {
	p := a.uv.paint
	num, _, _ := a.uvMaterial()
	if num == 0 {
		a.showToast("There is no picture to paint on yet. Add one, or make a blank one, in the Material and Picture panels.", "", nil)
		return 0, nil, false
	}
	mt := a.M.MaterialAt(num)
	switch {
	case mt == nil:
		return 0, nil, false
	case mt.Missing:
		a.showToast("This picture was not found. Choose Replace and pick it before painting.", "", nil)
		return 0, nil, false
	case mt.W > paintMaxSide || mt.H > paintMaxSide:
		a.showToast("This picture is larger than "+itoa(paintMaxSide)+" pixels on a side. Resize it in the Picture panel to paint on it.", "", nil)
		return 0, nil, false
	}
	if p.workMat != mt || p.work == nil {
		im, err := core.PictureImage(mt)
		if err != nil {
			a.showToast("This picture can not be painted on.", "", nil)
			return 0, nil, false
		}
		p.work, p.workMat = im, mt
	}
	p.num = num
	return num, mt, true
}

// pixelAt turns a window position into a position in the picture (in pixels, y downwards).
func (a *App) pixelAt(mx, my float32, mt *core.Material) (float32, float32) {
	e := a.uv
	return e.wx(mx) * float32(mt.W), (1 - e.wy(my)) * float32(mt.H)
}

func (p *paintState) radius() float32 { return numOr(p.size, 24, 1, 400) / 2 }

// falloff is how strongly the brush covers a pixel at t (0 at the center, 1 at the rim) of its radius: the hardness
// keeps the middle solid and softens the rim, and the opacity scales it all. It is 0 outside the brush.
func (p *paintState) falloff(t float32) float32 {
	if t > 1 {
		return 0
	}
	hard := numOr(p.hard, 70, 0, 100) / 100
	op := numOr(p.opacity, 100, 1, 100) / 100
	k := float32(1)
	if t > hard {
		k = (1 - t) / (1 - hard + 1e-6)
		k = k * k * (3 - 2*k)
	}
	return k * op
}

// blend puts the paint color (or erases, for the eraser) on one pixel with the given strength (0 to 1).
func (p *paintState) blend(im *image.NRGBA, x, y int, al float64) {
	o := y*im.Stride + x*4
	da := float64(im.Pix[o+3]) / 255
	if p.tool == paintEraser {
		im.Pix[o+3] = uint8(math.Round(da * (1 - al) * 255))
		return
	}
	sa := al * float64(p.col.A) / 255
	oa := sa + da*(1-sa)
	if oa <= 0 {
		return
	}
	im.Pix[o] = uint8(math.Round((float64(p.col.R)*sa + float64(im.Pix[o])*da*(1-sa)) / oa))
	im.Pix[o+1] = uint8(math.Round((float64(p.col.G)*sa + float64(im.Pix[o+1])*da*(1-sa)) / oa))
	im.Pix[o+2] = uint8(math.Round((float64(p.col.B)*sa + float64(im.Pix[o+2])*da*(1-sa)) / oa))
	im.Pix[o+3] = uint8(math.Round(oa * 255))
}

// dab puts one round dab of the brush on the working picture.
func (p *paintState) dab(cx, cy float32) {
	im := p.work
	r := p.radius()
	box := image.Rect(int(math.Floor(float64(cx-r))), int(math.Floor(float64(cy-r))), int(math.Ceil(float64(cx+r))), int(math.Ceil(float64(cy+r)))).Intersect(im.Rect)
	if box.Empty() {
		return
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			dx, dy := float32(x)+0.5-cx, float32(y)+0.5-cy
			if k := p.falloff(float32(math.Sqrt(float64(dx*dx+dy*dy))) / r); k > 0 {
				p.blend(im, x, y, float64(k))
			}
		}
	}
	p.dirty = p.dirty.Union(box)
}

// stroke paints from the last place to a new one.
func (p *paintState) stroke(x, y float32) {
	dx, dy := x-p.lastX, y-p.lastY
	dist := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	step := float32(math.Max(1, float64(p.radius())*0.25))
	n := int(dist / step)
	for i := 1; i <= n; i++ {
		f := float32(i) * step / dist
		p.dab(p.lastX+dx*f, p.lastY+dy*f)
	}
	if n > 0 {
		f := float32(n) * step / dist
		p.lastX, p.lastY = p.lastX+dx*f, p.lastY+dy*f
	}
}

// flush shows the changed part of the working picture in the editors.
func (a *App) paintFlush() {
	p := a.uv.paint
	if p.dirty.Empty() || p.work == nil || p.workMat == nil {
		return
	}
	if tex := a.texs.texture(p.workMat); tex != nil {
		tex.UpdateRegion(p.work, p.dirty)
	}
	p.dirty = image.Rectangle{}
}

func (a *App) paintBegin(mx, my float32) bool {
	p := a.uv.paint
	_, mt, ok := a.paintTarget()
	if !ok {
		return false
	}
	x, y := a.pixelAt(mx, my, mt)
	p.stroking, p.lastX, p.lastY = true, x, y
	p.dirty = image.Rectangle{}
	p.dab(x, y)
	a.paintFlush()
	return true
}

func (a *App) paintMove() {
	p := a.uv.paint
	if !p.stroking || p.workMat == nil {
		return
	}
	x, y := a.pixelAt(a.UI.In.MX, a.UI.In.MY, p.workMat)
	p.stroke(x, y)
	a.paintFlush()
}

// paintEnd makes the painted picture the material's picture (one undo step).
func (a *App) paintEnd() {
	p := a.uv.paint
	if !p.stroking {
		return
	}
	p.stroking = false
	a.paintFlush()
	old := p.workMat
	nm := a.M.SetPicture(p.num, p.work)
	if nm == nil {
		delete(a.texs.cache, old) // show what the model really has
		p.workMat = nil
		a.showToast("The painting could not be kept.", "", nil)
		return
	}
	if e := a.texs.cache[old]; e != nil { // the picture on screen is already up to date: hand it to the new material
		delete(a.texs.cache, old)
		a.texs.cache[nm] = e
	}
	p.workMat = nm
}

// paintPickAt takes the color under the pointer.
func (a *App) paintPickAt(mx, my float32) {
	p := a.uv.paint
	_, mt, ok := a.paintTarget()
	if !ok {
		return
	}
	x, y := a.pixelAt(mx, my, mt)
	ix, iy := int(math.Floor(float64(x))), int(math.Floor(float64(y)))
	if !(image.Pt(ix, iy).In(p.work.Rect)) {
		return
	}
	c := p.work.NRGBAAt(ix, iy)
	c.A = 255
	p.setColor(c)
}

// paintFillAt floods the area of nearly the same color with the paint color.
func (a *App) paintFillAt(mx, my float32) {
	_, mt, ok := a.paintTarget()
	if !ok {
		return
	}
	x, y := a.pixelAt(mx, my, mt)
	a.fillPixels(int(math.Floor(float64(x))), int(math.Floor(float64(y))))
}

// fillPixels floods from one pixel of the working picture; the result is kept as one undo step.
func (a *App) fillPixels(sx, sy int) {
	p := a.uv.paint
	im := p.work
	if im == nil || !(image.Pt(sx, sy).In(im.Rect)) {
		return
	}
	thr := int(numOr(p.tol, 20, 0, 100) * 2.55)
	seed := im.NRGBAAt(sx, sy)
	near := func(c color.NRGBA) bool {
		d := func(a, b uint8) int {
			if a > b {
				return int(a - b)
			}
			return int(b - a)
		}
		return d(c.R, seed.R) <= thr && d(c.G, seed.G) <= thr && d(c.B, seed.B) <= thr && d(c.A, seed.A) <= thr
	}
	w, h := im.Rect.Dx(), im.Rect.Dy()
	seen := make([]bool, w*h)
	stack := []image.Point{{X: sx, Y: sy}}
	seen[sy*w+sx] = true
	box := image.Rect(sx, sy, sx+1, sy+1)
	fill := p.col
	op := numOr(p.opacity, 100, 1, 100) / 100
	for len(stack) > 0 {
		pt := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := im.NRGBAAt(pt.X, pt.Y)
		if op >= 1 {
			im.SetNRGBA(pt.X, pt.Y, fill)
		} else { // a partly see-through fill is mixed with what is there
			k := float64(op)
			im.SetNRGBA(pt.X, pt.Y, color.NRGBA{
				uint8(float64(fill.R)*k + float64(c.R)*(1-k)), uint8(float64(fill.G)*k + float64(c.G)*(1-k)),
				uint8(float64(fill.B)*k + float64(c.B)*(1-k)), uint8(math.Max(float64(c.A), 255*k))})
		}
		box = box.Union(image.Rect(pt.X, pt.Y, pt.X+1, pt.Y+1))
		for _, d := range [4]image.Point{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := pt.X+d.X, pt.Y+d.Y
			if nx < 0 || ny < 0 || nx >= w || ny >= h || seen[ny*w+nx] {
				continue
			}
			seen[ny*w+nx] = true
			if near(im.NRGBAAt(nx, ny)) {
				stack = append(stack, image.Point{X: nx, Y: ny})
			}
		}
	}
	p.dirty = box
	p.stroking = true // finished by paintEnd, which keeps it as one undo step
	a.paintEnd()
}

// ---------------------------------------------------------------- the panels

func (a *App) paintOn() bool { return a.uv != nil && a.uv.paint.on }

func (a *App) setPaintMode(on bool) {
	p := a.uv.paint
	if on {
		if num, _, _ := a.uvMaterial(); num == 0 {
			a.showToast("Add a picture first (Material panel), or make a blank one (Picture panel).", "", nil)
			return
		}
		*a.panelState("uv-paint", true) = true
		a.setPropTab("paint")
	} else {
		a.paintEnd()
	}
	p.on = on
}

func (a *App) uvPaintPanel(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	p := a.uv.paint
	cf := u.F(4, 12.5)
	btn, gap := u.dp(toolBtnH), u.dp(6)
	row := u.dp(propRowH)
	sw := (w - 2*u.dp(panelPad) - 7*u.dp(4)) / 8
	body := btn + gap + 3*row + u.dp(propFieldH) + gap + 2*(sw+u.dp(4)) + u.dp(4)
	if p.tool == paintFill {
		body += row
	}
	hint := "Paint with the left mouse button. Pan with the right one. Each stroke is one undo step."
	if a.scr == ScrPaint {
		hint = "Paint with the left mouse button on the model. Size is in screen pixels, so zoom in to paint finer detail. Each stroke is one undo step."
	}
	hh := u.ParaHeight(cf, hint, w-2*u.dp(panelPad), 1.3)
	body += hh
	key, open := "uv-paint", false
	if a.scr == ScrPaint { // the Paint screen keeps its own open or closed state, and starts open
		key, open = "p3-paint", true
	}
	return a.panel(key, "Paint", x, y, w, body, open, func(px, py, pw float32) {
		if i := a.segRow(px, py, pw, "paint-tool", paintToolNames[:], p.tool, true); i >= 0 {
			p.tool = i
		}
		py += btn + gap
		a.sliderField(px, py, pw, "Size (px)", "paint-size", &p.size, 1, 400, 0)
		py += row
		a.sliderField(px, py, pw, "Hardness %", "paint-hard", &p.hard, 0, 100, 0)
		py += row
		a.sliderField(px, py, pw, "Opacity %", "paint-op", &p.opacity, 0, 100, 0)
		py += row
		if p.tool == paintFill {
			a.sliderField(px, py, pw, "Tolerance %", "paint-tol", &p.tol, 0, 100, 0)
			py += row
		}
		// the color: a preview and its hex code
		pv := u.dp(propFieldH)
		u.C.FillRoundRect(px, py, pv, pv, u.dp(4), th.Stroke)
		u.C.FillRoundRect(px+1, py+1, pv-2, pv-2, u.dp(3), gfx.Color{R: p.col.R, G: p.col.G, B: p.col.B, A: 255})
		_, ok := parseHex(p.hex)
		u.note("field:paint-hex", px+pv+u.dp(8), py, pw-pv-u.dp(8), pv)
		if u.TextField("paint-hex", px+pv+u.dp(8), py, pw-pv-u.dp(8), pv, &p.hex, TextOpts{Invalid: !ok, Hint: "#RRGGBB", MaxLen: 7}) {
			if c, ok := parseHex(p.hex); ok {
				p.col = c
			}
		}
		py += pv + gap
		for i, c := range paintSwatches {
			sx := px + float32(i%8)*(sw+u.dp(4))
			sy := py + float32(i/8)*(sw+u.dp(4))
			_, _, clicked := u.behave("paint-sw"+itoa(i), sx, sy, sw, sw, true)
			u.C.FillRoundRect(sx, sy, sw, sw, u.dp(3), th.Stroke)
			u.C.FillRoundRect(sx+1, sy+1, sw-2, sw-2, u.dp(2), gfx.Color{R: c.R, G: c.G, B: c.B, A: 255})
			if clicked {
				p.setColor(c)
			}
		}
		py += 2*(sw+u.dp(4)) + u.dp(4)
		u.Para(cf, hint, px, py, pw, th.Muted, 1.3)
	})
}

func (a *App) uvPicturePanel(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	p := a.uv.paint
	cf := u.F(4, 12.5)
	btn, gap := u.dp(toolBtnH), u.dp(6)
	row := u.dp(propRowH)
	num, mw, mh := a.uvMaterial()
	if key := [3]int{num, mw, mh}; key != p.sizeFor {
		p.sizeFor = key
		p.rw, p.rh = itoa(mw), itoa(mh)
		if num == 0 {
			p.rw, p.rh = "", ""
		}
	}
	if num > 0 {
		a.panelSumFor("uv-picture", itoa(mw)+" x "+itoa(mh)+" px", false)
		a.panelSumFor("p3-picture", itoa(mw)+" x "+itoa(mh)+" px", false)
	}
	hint := "These change the picture itself. Faces keep their coordinates. Every change can be undone."
	hh := u.ParaHeight(cf, hint, w-2*u.dp(panelPad), 1.3)
	lab := cf.Ascent + cf.Descent + u.dp(5)
	body := lab + 4*row + (btn + gap) + lab + 2*(btn+gap) + lab + 2*row + (btn + gap) + (btn + gap) + lab + row + (btn + gap) + (btn + gap) + hh
	key := "uv-picture"
	if a.scr == ScrPaint {
		key = "p3-picture"
	}
	return a.panel(key, "Picture", x, y, w, body, false, func(px, py, pw float32) {
		half := (pw - gap) / 2
		on := num > 0
		u.Text(cf, "Colors", px, py+cf.Ascent, th.Muted)
		py += lab
		names := [4]string{"Brightness", "Contrast", "Saturation", "Hue (deg)"}
		for i := range names {
			a.propField(px, py, pw, names[i], "pic-adj"+itoa(i), &p.adj[i], TextOpts{Filter: NumberRune, Disabled: !on})
			py += row
		}
		if u.Button("pic-apply", px, py, pw, btn, "Apply Colors", BtnTonal, nil, on) {
			a.pictureAdjust()
		}
		py += btn + gap
		u.Text(cf, "Turn and flip", px, py+cf.Ascent, th.Muted)
		py += lab
		if u.Button("pic-fliph", px, py, half, btn, "Flip Left-Right", BtnTonal, nil, on) {
			a.pictureOp("Flipped the picture left to right.", func(n int) *core.Material { return a.M.FlipPicture(n, false) })
		}
		if u.Button("pic-flipv", px+half+gap, py, half, btn, "Flip Up-Down", BtnTonal, nil, on) {
			a.pictureOp("Flipped the picture upside down.", func(n int) *core.Material { return a.M.FlipPicture(n, true) })
		}
		py += btn + gap
		if u.Button("pic-turnl", px, py, half, btn, "Turn Left", BtnTonal, nil, on) {
			a.pictureOp("Turned the picture a quarter turn to the left.", func(n int) *core.Material { return a.M.RotatePicture(n, false) })
		}
		if u.Button("pic-turnr", px+half+gap, py, half, btn, "Turn Right", BtnTonal, nil, on) {
			a.pictureOp("Turned the picture a quarter turn to the right.", func(n int) *core.Material { return a.M.RotatePicture(n, true) })
		}
		py += btn + gap
		u.Text(cf, "Size", px, py+cf.Ascent, th.Muted)
		py += lab
		a.propField(px, py, pw, "Width", "pic-w", &p.rw, TextOpts{Filter: DigitRune, Disabled: !on, MaxLen: 4})
		py += row
		a.propField(px, py, pw, "Height", "pic-h", &p.rh, TextOpts{Filter: DigitRune, Disabled: !on, MaxLen: 4})
		py += row
		if u.Button("pic-resize", px, py, pw, btn, "Resize to "+p.rw+" x "+p.rh, BtnTonal, nil, on) {
			a.pictureResize()
		}
		py += btn + gap
		if u.Button("pic-tile", px, py, pw, btn, "Make Tileable", BtnTonal, nil, on) {
			a.pictureOp("Blended the edges so the picture tiles without a seam.", func(n int) *core.Material { return a.M.MakeTileable(n) })
		}
		py += btn + gap
		u.Text(cf, "Color fill and new pictures", px, py+cf.Ascent, th.Muted)
		py += lab
		a.propField(px, py, pw, "New (px)", "pic-new", &p.newSize, TextOpts{Filter: DigitRune, MaxLen: 4})
		py += row
		if u.Button("pic-newbtn", px, py, half, btn, "New Blank", BtnTonal, nil, true) {
			a.pictureNew()
		}
		if u.Button("pic-fillall", px+half+gap, py, half, btn, "Fill All", BtnTonal, nil, on) {
			c := p.col
			a.pictureOp("Filled the whole picture with the paint color.", func(n int) *core.Material { return a.M.FillPicture(n, c) })
		}
		py += btn + gap
		if u.Button("pic-save", px, py, pw, btn, "Save Picture as PNG...", BtnTonal, nil, on) {
			a.pictureSave()
		}
		py += btn + gap
		u.Para(cf, hint, px, py, pw, th.Muted, 1.3)
	})
}

// ---------------------------------------------------------------- actions on the whole picture

// pictureOp runs a change of the chosen picture and reports it.
func (a *App) pictureOp(done string, f func(num int) *core.Material) {
	num, _, _ := a.uvMaterial()
	if num == 0 {
		return
	}
	a.paintEnd()
	if mt := a.M.MaterialAt(num); mt != nil && mt.Missing {
		a.showToast("This picture was not found. Choose Replace and pick it first.", "", nil)
		return
	}
	if f(num) == nil {
		a.showToast("The picture was not changed.", "", nil)
		return
	}
	a.showToast(done, "Undo", a.undo)
}

func (a *App) pictureAdjust() {
	p := a.uv.paint
	var v [4]float32
	for i := range v {
		f, ok := core.ParseFloat(strings.TrimSpace(p.adj[i]))
		if !ok {
			a.showToast("Type numbers in the color boxes first (0 means no change).", "", nil)
			return
		}
		v[i] = f
	}
	adj := core.Adjust{Brightness: v[0], Contrast: v[1], Saturation: v[2], Hue: v[3]}
	a.pictureOp("Changed the colors of the picture.", func(n int) *core.Material { return a.M.AdjustPicture(n, adj) })
	p.adj = [4]string{"0", "0", "0", "0"}
}

func (a *App) pictureResize() {
	p := a.uv.paint
	w, ok1 := core.ParseFloat(strings.TrimSpace(p.rw))
	h, ok2 := core.ParseFloat(strings.TrimSpace(p.rh))
	if !ok1 || !ok2 || w < 1 || h < 1 || w > core.MaxTextureSide || h > core.MaxTextureSide {
		a.showToast("Choose a width and height from 1 to "+itoa(core.MaxTextureSide)+" pixels.", "", nil)
		return
	}
	a.pictureOp("Resized the picture.", func(n int) *core.Material { return a.M.ResizePicture(n, int(w), int(h)) })
}

func (a *App) pictureNew() {
	p := a.uv.paint
	s, ok := core.ParseFloat(strings.TrimSpace(p.newSize))
	if !ok || s < 1 || s > core.MaxTextureSide {
		a.showToast("Choose a size from 1 to "+itoa(core.MaxTextureSide)+" pixels.", "", nil)
		return
	}
	a.paintEnd()
	bg := color.NRGBA{255, 255, 255, 255}
	if p.col.R == 255 && p.col.G == 255 && p.col.B == 255 {
		bg = color.NRGBA{200, 200, 200, 255}
	}
	n := a.M.NewBlankMaterial("Picture", int(s), int(s), bg)
	if n == 0 {
		a.showToast("The model already has as many pictures as it can hold.", "", nil)
		return
	}
	a.texs.sel = n
	a.showToast("Blank picture made. Use it on faces, give them coordinates, then paint.", "Undo", a.undo)
}

func (a *App) pictureSave() {
	num, _, _ := a.uvMaterial()
	mt := a.M.MaterialAt(num)
	if mt == nil || mt.Missing {
		return
	}
	a.paintEnd()
	mt = a.M.MaterialAt(num)
	name := strings.TrimSuffix(mt.Name, ".png") + ".png"
	path, ok := a.Host.SaveFile("Save picture", name, []Filter{{Name: "PNG picture", Exts: []string{"png"}}}, a.S.LastDir)
	if !ok {
		return
	}
	a.rememberDir(path)
	if !strings.HasSuffix(strings.ToLower(path), ".png") {
		path += ".png"
	}
	if err := os.WriteFile(path, mt.PNG, 0o644); err != nil {
		a.showToast("Could not save the picture.", "", nil)
		return
	}
	a.showToast("Picture saved.", "", nil)
}

// paintHooks are the mouse actions of the UV editor while painting: a press starts a stroke (Brush, Eraser), a
// click picks a color or fills.
func (a *App) paintHooks() *canvasHooks {
	p := a.uv.paint
	return &canvasHooks{
		startDrag: func(mx, my float32) bool {
			if p.tool == paintPick || p.tool == paintFill {
				return false
			}
			return a.paintBegin(mx, my)
		},
		dragBy:  func(dx, dy float32) {},
		endDrag: func() { a.paintEnd() },
		tap: func(mx, my float32) {
			switch p.tool {
			case paintPick:
				a.paintPickAt(mx, my)
			case paintFill:
				a.paintFillAt(mx, my)
			}
		},
	}
}
