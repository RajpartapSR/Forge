package app

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	xdraw "golang.org/x/image/draw"

	"forge/core"
	"forge/gfx"
)

// A reference image is a picture shown behind the mesh in the Top, Front or Side view, to trace or to
// compare against. Each of the three views has its own picture. The picture is copied into Forge's data
// folder, so it stays available if the original file moves.

var filtImage = []Filter{{Name: "Pictures", Exts: []string{"png", "jpg", "jpeg", "gif"}}}

const (
	refMaxSide   = 2048     // larger pictures are shrunk to this on loading
	refMaxPixels = 80000000 // pictures with more pixels than this are refused (they would not fit in memory)
	refViews     = 3        // Top, Front and Side
)

// refImage is the picture of one view and how it is placed.
type refImage struct {
	mips       []*image.RGBA
	w, h       int // size in pixels
	name       string
	show       bool
	opacity    string // percent
	width      string // how wide the picture is in the model, in units
	offH, offV string // where its middle is on the two axes of the view
}

// refSet holds the picture of each straight view; nil means none.
type refSet [refViews]*refImage

// refValues reads the typed placement; ok is false while a box holds something that is not a number.
func (r *refImage) values() (opacity uint8, width, offH, offV float32, ok bool) {
	if !core.IsNumber(r.opacity) || !core.IsNumber(r.width) || !core.IsNumber(r.offH) || !core.IsNumber(r.offV) {
		return 0, 0, 0, 0, false
	}
	p := core.Parse(r.opacity)
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	width = core.Parse(r.width)
	return uint8(p*255/100 + 0.5), width, core.Parse(r.offH), core.Parse(r.offV), width > 0
}

// drawReference paints the picture of the current view behind everything else.
func (cv *canvasView) drawReference(u *UI) {
	if cv.refs == nil || cv.view >= refViews {
		return
	}
	r := cv.refs[cv.view]
	if r == nil || !r.show {
		return
	}
	alpha, w, oh, ov, ok := r.values()
	if !ok || alpha == 0 {
		return
	}
	hh := w * float32(r.h) / float32(r.w)
	u.C.DrawMipImage(r.mips, cv.sx(oh-w/2), cv.sy(ov+hh/2), cv.sx(oh+w/2), cv.sy(ov-hh/2), alpha)
}

// refShown reports whether a reference picture is being drawn behind the mesh in this view.
func (cv *canvasView) refShown() bool {
	if cv.refs == nil || cv.view >= refViews {
		return false
	}
	r := cv.refs[cv.view]
	if r == nil || !r.show {
		return false
	}
	a, _, _, _, ok := r.values()
	return ok && a > 0
}

// decodeReference reads a picture file into a ready-to-draw refImage (no placement yet).
func decodeReference(path string) (*refImage, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width*cfg.Height > refMaxPixels {
		return nil, os.ErrInvalid
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	im, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	return buildReference(im, filepath.Base(path)), nil
}

// buildReference turns any decoded picture into the premultiplied RGBA the canvas draws, shrunk to refMaxSide.
func buildReference(im image.Image, name string) *refImage {
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if m := maxi(w, h); m > refMaxSide {
		dw, dh = maxi(1, w*refMaxSide/m), maxi(1, h*refMaxSide/m)
	}
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	if dw == w && dh == h {
		draw.Draw(out, out.Bounds(), im, b.Min, draw.Src)
	} else {
		xdraw.ApproxBiLinear.Scale(out, out.Bounds(), im, b, xdraw.Src, nil)
	}
	return &refImage{mips: gfx.BuildMips(out), w: dw, h: dh, name: name, show: true, opacity: "50"}
}

// refPNG is the picture in a form that can be kept on disk.
func (r *refImage) png() []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, r.mips[0]); err != nil {
		return nil
	}
	return buf.Bytes()
}

func (a *App) refDir() string { return a.dataDir }

func (a *App) refFile(view int) string {
	return filepath.Join(a.refDir(), "reference-"+strings.ToLower(views[view].name)+".png")
}

func (a *App) refsPath() string { return filepath.Join(a.refDir(), "references.txt") }

// refsLine is the placement of one picture as a line of references.txt.
func refsLine(view int, r *refImage) string {
	sh := "0"
	if r.show {
		sh = "1"
	}
	return strings.Join([]string{strconv.Itoa(view), sh, r.opacity, r.width, r.offH, r.offV, r.name}, "\t")
}

// refsSave keeps the placements on disk; it only writes when something changed since the last save.
func (a *App) refsSave() {
	if a.dataDir == "" {
		return
	}
	var sb strings.Builder
	for i, r := range a.refs {
		if r != nil {
			sb.WriteString(refsLine(i, r) + "\n")
		}
	}
	if sb.String() == a.refsSaved {
		return
	}
	a.refsSaved = sb.String()
	if sb.Len() == 0 {
		os.Remove(a.refsPath())
		return
	}
	core.WriteFileSafe(a.refsPath(), []byte(sb.String()))
}

// refsLoad brings the pictures back at start-up.
func (a *App) refsLoad() {
	a.refs = refSet{}
	if a.dataDir == "" {
		return
	}
	data, err := os.ReadFile(a.refsPath())
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) < 7 {
			continue
		}
		view, err := strconv.Atoi(f[0])
		if err != nil || view < 0 || view >= refViews {
			continue
		}
		fh, err := os.Open(a.refFile(view))
		if err != nil {
			continue
		}
		im, _, err := image.Decode(fh)
		fh.Close()
		if err != nil {
			continue
		}
		r := buildReference(im, f[6])
		r.show, r.opacity, r.width, r.offH, r.offV = f[1] == "1", f[2], f[3], f[4], f[5]
		a.refs[view] = r
	}
	a.refsSaved = ""
	a.refsSave()
}

// pickReference asks for a picture for the current view.
func (a *App) pickReference() {
	if a.view >= refViews {
		a.showToast("Switch to Top, Front or Side first: a reference image belongs to one of those views.", "", nil)
		return
	}
	if p, ok := a.Host.OpenFile("Reference image", filtImage, a.S.LastDir); ok {
		a.loadReference(p, a.view)
	}
}

// loadReference reads the picture in the background and puts it in the view.
func (a *App) loadReference(path string, view int) {
	a.rememberDir(path)
	a.runJob("Reading "+filepath.Base(path)+"...", func() func() {
		r, err := decodeReference(path)
		if err != nil {
			return func() { a.showToast("Could not read "+filepath.Base(path)+" as a picture.", "", nil) }
		}
		data := r.png()
		return func() {
			if data != nil && a.dataDir != "" {
				core.WriteFileSafe(a.refFile(view), data)
			}
			a.placeReference(r, view)
			a.refs[view] = r
			a.refsSave()
			a.showToast("Reference image added to the "+views[view].name+" view.", "", nil)
		}
	})
}

// placeReference sizes a new picture to fill most of what the view shows now.
func (a *App) placeReference(r *refImage, view int) {
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	vw := cv.vp.Width / cv.vp.Scale
	vh := cv.vp.Height / cv.vp.Scale
	w := vw * 0.8
	if hh := w * float32(r.h) / float32(r.w); hh > vh*0.8 {
		w = vh * 0.8 * float32(r.w) / float32(r.h)
	}
	cx := cv.wx(cv.ox + cv.vp.Width*cv.sc/2)
	cy := cv.wy(cv.oy + cv.vp.Height*cv.sc/2)
	r.width, r.offH, r.offV = core.F2(w), core.F2(cx), core.F2(cy)
}

// fitReferenceToMesh sizes the picture to the width of the mesh in this view and centers it on the mesh.
func (a *App) fitReferenceToMesh(view int) {
	r := a.refs[view]
	if r == nil {
		return
	}
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	b, ok := cv.planeBounds(a.M)
	if !ok || b[1]-b[0] <= 0 {
		a.showToast("The mesh has no width in this view to fit to.", "", nil)
		return
	}
	r.width = core.F2(b[1] - b[0])
	r.offH = core.F2((b[0] + b[1]) / 2)
	r.offV = core.F2((b[2] + b[3]) / 2)
}

// refsClearAll forgets every reference picture and deletes the copies Forge keeps of them (Delete All).
func (a *App) refsClearAll() {
	for v := range a.refs {
		a.refs[v] = nil
		if a.dataDir != "" {
			os.Remove(a.refFile(v))
		}
	}
	if a.dataDir != "" {
		os.Remove(a.refsPath())
	}
	a.refsSaved = ""
}

func (a *App) clearReference(view int) {
	if a.refs[view] == nil {
		return
	}
	a.refs[view] = nil
	if a.dataDir != "" {
		os.Remove(a.refFile(view))
	}
	a.refsSave()
	a.showToast("Reference image removed from the "+views[view].name+" view.", "", nil)
}

// refPanel is the Reference Image section of the Properties panel.
func (a *App) refPanel(x, y, w float32) float32 {
	u := a.UI
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	cf := u.F(4, 12.5)
	a.refsSave() // placement typed since the last frame
	view := a.view
	if view < refViews {
		sum := views[view].name + ": none"
		if a.refs[view] != nil {
			sum = views[view].name + ": " + a.refs[view].name
		}
		a.panelSumFor("reference", sum, false)
	}
	if view >= refViews {
		h := cf.Ascent + cf.Descent + u.dp(2)
		return a.panel("reference", "Reference Image", x, y, w, h, false, func(px, py, pw float32) {
			u.Text(cf, cf.Fit("Use Top, Front or Side to place a picture.", pw), px, py+cf.Ascent, u.Th.Muted)
		})
	}
	r := a.refs[view]
	if r == nil {
		h := btn - u.dp(6) + u.dp(8) + cf.Ascent + cf.Descent
		return a.panel("reference", "Reference Image", x, y, w, h, false, func(px, py, pw float32) {
			if u.Button("ref-load", px, py, pw, u.dp(toolBtnH), "Load Image for "+views[view].name+" View...", BtnTonal, nil, true) {
				a.pickReference()
			}
			py += btn + u.dp(2)
			u.Text(cf, cf.Fit("PNG, JPG or GIF. Shown behind the mesh.", pw), px, py+cf.Ascent, u.Th.Muted)
		})
	}
	h := 2*btn + 4*row + btn - u.dp(6)
	vd := views[view]
	return a.panel("reference", "Reference Image", x, y, w, h, false, func(px, py, pw float32) {
		gap := u.dp(6)
		bw := (pw - gap) / 2
		if u.Button("ref-load", px, py, bw, u.dp(toolBtnH), "Replace...", BtnTonal, nil, true) {
			a.pickReference()
		}
		if u.Button("ref-clear", px+bw+gap, py, bw, u.dp(toolBtnH), "Remove", BtnTonal, nil, true) {
			a.clearReference(view)
			return
		}
		py += btn
		kind, label := BtnTonal, "Hidden"
		if r.show {
			kind, label = BtnFilled, "Shown"
		}
		if u.Button("ref-show", px, py, pw, u.dp(toolBtnH), label+"  -  "+cf.Fit(r.name, pw*0.6), kind, nil, true) {
			r.show = !r.show
		}
		py += btn
		num := func(label, id string, val *string) {
			a.propField(px, py, pw, label, id, val, TextOpts{Filter: NumberRune, Invalid: !core.IsNumber(*val) || *val == ""})
			py += row
		}
		num("Opacity %", "ref-op", &r.opacity)
		num("Width", "ref-w", &r.width)
		num("Offset "+axisNames[vd.h], "ref-oh", &r.offH)
		num("Offset "+axisNames[vd.v], "ref-ov", &r.offV)
		if u.Button("ref-fit", px, py, pw, u.dp(toolBtnH), "Fit to Mesh", BtnTonal, nil, true) {
			a.fitReferenceToMesh(view)
		}
	})
}

// HasReference reports whether a view (0 Top, 1 Front, 2 Side) has a reference picture.
func (a *App) HasReference(view int) bool { return view >= 0 && view < refViews && a.refs[view] != nil }

func removeFile(p string) { os.Remove(p) }
