package app

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"forge/core"
)

// Mesh from Picture: a window that cuts a shape out of a picture, shows the mesh it would make over the picture, and
// adds it to the model. The meshing itself is in core/picmesh.go.

// picState is what the window keeps while it is open.
type picState struct {
	open bool
	path string
	data []byte // the picture file, kept so it can become the texture
	pic  *core.Picture
	o    core.PicOpts
	// the boxes
	size, thick, tol, simp, inner string
	tex                           bool
	// the result for the settings now shown
	res    *core.PicMesh
	err    string
	key    string
	img    *image.RGBA
	imgKey string
}

// PicWindowOpen says whether the window is showing. The preview tests use it.
func (a *App) PicWindowOpen() bool { return a.pic.open }

// PicMeshInfo says how many vertices and faces the window would add (0, 0 when there is no result).
func (a *App) PicMeshInfo() (verts, faces int) {
	if a.pic.res == nil || a.pic.err != "" {
		return 0, 0
	}
	return len(a.pic.res.Pts), len(a.pic.res.Tris)
}

// OpenPictureFile opens the window on a picture file (the preview tests use it; people choose the file in a dialog).
func (a *App) OpenPictureFile(path string) bool {
	data, err := readSmallFile(path, 96<<20)
	var pic *core.Picture
	if err == nil {
		pic, err = core.DecodePicture(data)
	}
	if err != nil || pic == nil {
		a.showToast("Could not use "+filepath.Base(path)+" as a picture.", "", nil)
		return false
	}
	p := &a.pic
	*p = picState{open: true, path: path, data: data, pic: pic, o: core.DefaultPicOpts(), tex: true}
	if !pic.HasAlpha {
		p.o.Mode = core.PicBackground
	}
	if s := strings.TrimSpace(a.tin.size); s != "" {
		p.size = s
	} else {
		p.size = "10"
	}
	p.thick, p.tol, p.simp, p.inner = "0", "20", "1.5", "8"
	a.popBegin("pic", 0, 0, 0, 0)
	return true
}

// pickPictureMesh asks for a picture and opens the window on it.
func (a *App) pickPictureMesh() {
	path, ok := a.Host.OpenFile("Choose the picture", filtImage, a.S.LastDir)
	if !ok {
		return
	}
	a.rememberDir(path)
	a.OpenPictureFile(path)
}

// picRebuild makes the mesh again when a setting changed.
func (a *App) picRebuild() {
	p := &a.pic
	key := strings.Join([]string{p.size, p.thick, p.tol, p.simp, p.inner, fmt.Sprint(p.o.Mode)}, "|")
	if key == p.key && p.res != nil || key == p.key && p.err != "" {
		return
	}
	p.key = key
	o := p.o
	o.Size = float64(numOr(p.size, 10, 0.001, 100000))
	o.Thickness = float64(numOr(p.thick, 0, 0, 100000))
	o.Tolerance = float64(numOr(p.tol, 20, 0, 100))
	o.Detail = float64(numOr(p.simp, 1.5, 0.5, 8))
	o.Inner = float64(numOr(p.inner, 0, 0, 30))
	if o.Inner > 0 && o.Inner < 2 {
		o.Inner = 2
	}
	res, err := core.BuildPicMesh(p.pic, o)
	p.res, p.err = res, ""
	if err != nil {
		p.err = capital(err.Error()) + "."
	}
	p.imgKey = ""
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// picImage is the picture with what was cut out shown in color and the rest dimmed.
func (a *App) picImage() *image.RGBA {
	p := &a.pic
	if p.img != nil && p.imgKey == p.key {
		return p.img
	}
	src := p.pic.RGBA()
	w, h := p.pic.W, p.pic.H
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	mask := []bool(nil)
	if p.res != nil {
		mask = p.res.Mask
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			ca := int(src.Pix[i+3])
			// a checkerboard shows through see-through pixels
			bg := 200
			if (x/8+y/8)%2 == 1 {
				bg = 150
			}
			r := (int(src.Pix[i])*ca + bg*(255-ca)) / 255
			g := (int(src.Pix[i+1])*ca + bg*(255-ca)) / 255
			b := (int(src.Pix[i+2])*ca + bg*(255-ca)) / 255
			if mask != nil && !mask[y*w+x] {
				r, g, b = r*2/5+90*3/5, g*2/5+90*3/5, b*2/5+90*3/5 // dimmed toward gray
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r), uint8(g), uint8(b), 255})
		}
	}
	p.img, p.imgKey = out, p.key
	return out
}

func (a *App) picAdd() {
	p := &a.pic
	if p.res == nil || p.err != "" || len(p.res.Tris) == 0 {
		return
	}
	var mat *core.Material
	if p.tex {
		mt, err := core.DecodeTexture("", p.path, p.data)
		if err == nil {
			mat = mt
		}
	}
	cv := a.nodes.canvasView
	if a.selFrom == ScrTris {
		cv = a.tris.canvasView
	}
	vd := views[a.view]
	var c [3]float32
	if a.view == orbitView {
		vd = views[0]
	} else {
		c[vd.h] = cv.wx(cv.ox + cv.vp.Width*cv.sc/2)
		c[vd.v] = cv.wy(cv.oy + cv.vp.Height*cv.sc/2)
	}
	made := a.M.AddPicMesh(p.res, c, vd.h, vd.v, vd.d, mat)
	if len(made.Nodes) == 0 {
		a.showToast("Could not add that mesh.", "", nil)
		return
	}
	a.afterHistory()
	a.selectMade(made)
	p.open = false
	msg := "Added the mesh from " + filepath.Base(p.path) + " in the " + vd.name + " view. It is selected."
	if p.tex && mat == nil {
		msg += " The picture could not be used as a texture."
	}
	a.showToast(msg, "Undo", a.undo)
}

func (a *App) drawPicWindow(W, H float32) {
	p := &a.pic
	if !p.open {
		return
	}
	a.picRebuild()
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("pic"))

	dw := u.dp(800)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(26)
	iw := dw - 2*pad
	tf, mf, sf, bf := u.F(6, 18.5), u.F(4, 14), u.F(4, 12.5), u.F(5, 13.5)
	btnH := u.dp(38)
	sub := "Cut a shape out of a picture and turn it into a mesh."
	headH := u.dp(50)
	bodyH := u.dp(400)
	dh := pad + headH + u.dp(18) + bodyH + u.dp(18) + btnH + pad
	if dh > H-u.dp(20) {
		bodyH -= dh - (H - u.dp(20))
		dh = H - u.dp(20)
	}
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("pic", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(50), IconImage, false)
	tx := dx + pad + u.dp(50) + u.dp(16)
	c.Text(tf, "Mesh from Picture", tx, y+tf.Ascent, th.Text)
	u.Para(mf, sub, tx, y+tf.Ascent+tf.Descent+u.dp(4), iw-u.dp(66), th.Muted, 1.3)
	y += headH + u.dp(18)

	// the picture with the mesh over it
	side := bodyH
	if side > iw-u.dp(300) {
		side = iw - u.dp(300)
	}
	c.FillRoundRect(dx+pad, y, side, bodyH, u.dp(6), th.Stroke)
	c.FillRoundRect(dx+pad+1, y+1, side-2, bodyH-2, u.dp(5), th.Row)
	boxX, boxY, boxW, boxH := dx+pad+u.dp(10), y+u.dp(10), side-u.dp(20), bodyH-u.dp(20)-u.dp(44)
	img := a.picImage()
	pw, ph := float32(p.pic.W), float32(p.pic.H)
	sc := minf(boxW/pw, boxH/ph)
	rw, rh := pw*sc, ph*sc
	rx, ry := boxX+(boxW-rw)/2, boxY+(boxH-rh)/2
	c.DrawImage(img, imageRect(rx, ry, rw, rh))
	if p.res != nil && p.err == "" {
		wire := th.Accent.WithAlpha(0xd0)
		for i := 0; i < p.res.FrontTris; i++ {
			t := p.res.Tris[i]
			for k := 0; k < 3; k++ {
				a0, b0 := p.res.Flat[t[k]], p.res.Flat[t[(k+1)%3]]
				c.Line(rx+a0[0]*rw, ry+a0[1]*rh, rx+b0[0]*rw, ry+b0[1]*rh, u.dp(1), wire)
			}
		}
	}
	// what was made, or what is wrong
	infoY := y + bodyH - u.dp(44)
	if p.err != "" {
		u.Para(sf, p.err, dx+pad+u.dp(12), infoY+u.dp(4), side-u.dp(24), th.Danger, 1.25)
	} else if p.res != nil {
		line := fmt.Sprintf("%s, %s", plural(len(p.res.Pts), "vertex", "vertices"), plural(len(p.res.Tris), "face", "faces"))
		line2 := plural(p.res.Pieces, "piece", "pieces")
		if p.res.Holes > 0 {
			line2 += ", " + plural(p.res.Holes, "hole", "holes")
		}
		c.Text(bf, line, dx+pad+u.dp(12), infoY+u.dp(6)+bf.Ascent, th.Text)
		c.Text(sf, line2, dx+pad+u.dp(12), infoY+u.dp(6)+bf.Ascent+bf.Descent+u.dp(3)+sf.Ascent, th.Muted)
	}

	// the settings
	cx := dx + pad + side + u.dp(24)
	cw := dx + dw - pad - cx
	row := u.dp(propFieldH) + u.dp(8)
	cy := y
	c.Text(sf, "Cut out by", cx, cy+sf.Ascent, th.Muted)
	cy += sf.Ascent + sf.Descent + u.dp(5)
	if i := u.Segments("pic-mode", cx, cy, cw, u.dp(32), []string{"Transparency", "Background"}, p.o.Mode, true); i >= 0 {
		p.o.Mode = i
	}
	cy += u.dp(32) + u.dp(10)
	if p.o.Mode == core.PicBackground {
		a.sliderField(cx, cy, cw, "Tolerance %", "pic-tol", &p.tol, 0, 100, 0)
		cy += row
	} else if !p.pic.HasAlpha {
		u.Para(sf, "This picture has no see-through parts. Try Background.", cx, cy, cw, th.Muted, 1.25)
		cy += u.ParaHeight(sf, "This picture has no see-through parts. Try Background.", cw, 1.25) + u.dp(8)
	}
	a.sliderField(cx, cy, cw, "Simplify (px)", "pic-simp", &p.simp, 0.5, 8, 1)
	cy += row
	a.sliderField(cx, cy, cw, "Inner points %", "pic-inner", &p.inner, 0, 30, 0)
	cy += row
	c.Text(sf, sf.Fit("Spacing as a % of the long side. 0 has none.", cw), cx, cy-u.dp(2)+sf.Ascent, th.Muted)
	cy += sf.Ascent + sf.Descent + u.dp(12)
	a.propField(cx, cy, cw, "Size", "pic-size", &p.size, TextOpts{Filter: NumberRune})
	cy += row
	a.propField(cx, cy, cw, "Thickness", "pic-thick", &p.thick, TextOpts{Filter: NumberRune})
	cy += row
	c.Text(sf, sf.Fit("Thickness 0 makes one flat layer.", cw), cx, cy-u.dp(2)+sf.Ascent, th.Muted)
	cy += sf.Ascent + sf.Descent + u.dp(12)
	u.Switch("pic-tex", cx, cy, cw, u.dp(28), "Use the picture as texture", &p.tex)

	y += bodyH + u.dp(18)
	c.FillRectF(dx+pad, y-u.dp(9), iw, 1, th.Stroke)
	cancelW := bf.Width("Cancel") + u.dp(40)
	addLabel := "Add Mesh"
	addW := bf.Width(addLabel) + u.dp(48)
	cancel := u.Button("pic-cancel", dx+dw-pad-addW-u.dp(8)-cancelW, y, cancelW, btnH, "Cancel", BtnTonal, nil, true)
	add := u.Button("pic-add", dx+dw-pad-addW, y, addW, btnH, addLabel, BtnFilled, nil, p.err == "" && p.res != nil && len(p.res.Tris) > 0)
	otherW := bf.Width("Choose Another") + u.dp(32)
	other := u.Button("pic-other", dx+pad, y, otherW, btnH, "Choose Another", BtnText, nil, true)
	for _, k := range in.Keys {
		if k.Key == KeyEscape && u.focus == "" {
			cancel = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	switch {
	case add:
		a.picAdd()
	case other:
		p.open = false
		a.pickPictureMesh()
	case cancel:
		p.open = false
	}
}
