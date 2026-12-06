package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"forge/core"
	"forge/gfx"
)

// Textures in the editors: faces that have texture coordinates and a material are drawn with their picture.
// Display modes: Solid (as before), Color (each face in the average color of its picture) and Textured.

const (
	texSolid = iota
	texColor
	texFull
)

var texModeNames = [3]string{"Solid", "Color", "Textured"}

const (
	texCacheMax   = 24        // prepared pictures kept in memory
	texCacheBytes = 192 << 20 // and no more than this much picture data, however many pictures there are
)

type texEntry struct {
	tex  *gfx.Texture
	last uint64
}

// texState is shared by the editors: the display mode and the prepared pictures.
type texState struct {
	mode  int
	cache map[*core.Material]*texEntry
	tick  uint64
	sel   int // the material chosen in the Material panel (1 is the first)
	has   bool
	hasAt uint64
	hasOK bool
}

func newTexState() *texState {
	return &texState{mode: texFull, cache: map[*core.Material]*texEntry{}}
}

// newFrame ages the cache and drops the pictures that have not been used for a while.
func (ts *texState) newFrame() {
	ts.tick++
	type kv struct {
		m *core.Material
		l uint64
		b int
	}
	var all []kv
	total := 0
	for m, e := range ts.cache {
		b := 0
		if e.tex != nil {
			for _, mip := range e.tex.Mips {
				b += len(mip.Pix)
			}
		}
		total += b
		all = append(all, kv{m, e.last, b})
	}
	if len(all) <= texCacheMax && total <= texCacheBytes {
		return
	}
	sort.Slice(all, func(i, j int) bool { return all[i].l < all[j].l })
	// drop the ones used longest ago, but never one that was drawn in the last frame or two
	for i := 0; i < len(all) && (len(all)-i > texCacheMax || total > texCacheBytes); i++ {
		if all[i].l+2 >= ts.tick {
			break
		}
		delete(ts.cache, all[i].m)
		total -= all[i].b
	}
}

// texture prepares a material's picture (once); nil when the picture can not be read.
func (ts *texState) texture(mt *core.Material) *gfx.Texture {
	if e := ts.cache[mt]; e != nil {
		e.last = ts.tick
		return e.tex
	}
	e := &texEntry{last: ts.tick}
	if im, err := png.Decode(bytes.NewReader(mt.PNG)); err == nil {
		e.tex = gfx.NewTexture(im, 2048)
	}
	ts.cache[mt] = e
	return e.tex
}

// hasTextures is Model.HasTextures, looked up again only when the model changed.
func (a *App) hasTextures() bool {
	ts := a.texs
	if rev := a.M.Rev(); !ts.hasOK || ts.hasAt != rev {
		ts.has, ts.hasAt, ts.hasOK = a.M.HasTextures(), rev, true
	}
	return ts.has
}

// texLook is the picture a face is drawn with, or nil when it keeps its plain fill. The model must be locked.
func (cv *canvasView) texLook(m *core.Model, t *core.Triangle) *gfx.Texture {
	ts := cv.tex
	if ts == nil || ts.mode == texSolid || !t.HasUV || t.Mat < 1 || t.Mat > len(m.Mats) {
		return nil
	}
	mt := m.Mats[t.Mat-1]
	if mt == nil {
		return nil
	}
	return ts.texture(mt)
}

// faceAverage is the color of a face's picture, from four samples across the face.
func faceAverage(tex *gfx.Texture, t *core.Triangle) gfx.Color {
	pts := [4][3]float32{{1.0 / 3, 1.0 / 3, 1.0 / 3}, {0.6, 0.2, 0.2}, {0.2, 0.6, 0.2}, {0.2, 0.2, 0.6}}
	var r, g, b int
	for _, p := range pts {
		u := p[0]*t.UV[0][0] + p[1]*t.UV[1][0] + p[2]*t.UV[2][0]
		v := p[0]*t.UV[0][1] + p[1]*t.UV[1][1] + p[2]*t.UV[2][1]
		c := tex.Sample(u, 1-v, 16)
		r, g, b = r+int(c.R), g+int(c.G), b+int(c.B)
	}
	return gfx.Color{R: uint8(r / 4), G: uint8(g / 4), B: uint8(b / 4), A: 255}
}

func lit(c gfx.Color, light int) gfx.Color {
	f := func(v uint8) uint8 { return uint8(min(255, int(v)*light>>8)) }
	return gfx.Color{R: f(c.R), G: f(c.G), B: f(c.B), A: c.A}
}

// drawTexFace paints one face with its picture. p are the corners in window pixels; light is 256 for full brightness.
func (cv *canvasView) drawTexFace(u *UI, tex *gfx.Texture, t *core.Triangle, p [3][2]float32, light int, selected bool) {
	c, th := u.C, u.Th
	hi, lo := max3(p[0][0], p[1][0], p[2][0]), min3(p[0][0], p[1][0], p[2][0])
	hy, ly := max3(p[0][1], p[1][1], p[2][1]), min3(p[0][1], p[1][1], p[2][1])
	big := hi-lo > 5*cv.sc || hy-ly > 5*cv.sc
	tint := gfx.Color{}
	if selected {
		tint = th.Orange.WithAlpha(0x60)
	}
	switch {
	case cv.tex.mode == texColor || !big:
		fill := lit(faceAverage(tex, t), light)
		if selected {
			fill = fill.Mix(th.Orange, 0.38)
		}
		c.FillTriangle(p[0][0], p[0][1], p[1][0], p[1][1], p[2][0], p[2][1], fill)
		if big {
			edge := th.FaceEdge
			if cv.cleanOn() {
				edge = fill
			}
			if selected {
				edge = th.Orange
			}
			c.LineFast(p[0][0], p[0][1], p[1][0], p[1][1], edge)
			c.LineFast(p[1][0], p[1][1], p[2][0], p[2][1], edge)
			c.LineFast(p[2][0], p[2][1], p[0][0], p[0][1], edge)
		}
	default:
		c.FillTriangleTex(p[0][0], p[0][1], t.UV[0][0], 1-t.UV[0][1], p[1][0], p[1][1], t.UV[1][0], 1-t.UV[1][1], p[2][0], p[2][1], t.UV[2][0], 1-t.UV[2][1], tex, light, tint)
		if selected {
			c.LineFast(p[0][0], p[0][1], p[1][0], p[1][1], th.Orange)
			c.LineFast(p[1][0], p[1][1], p[2][0], p[2][1], th.Orange)
			c.LineFast(p[2][0], p[2][1], p[0][0], p[0][1], th.Orange)
		}
	}
}

// displayButtons puts Solid / Color / Textured in an editor header (only when the model has textures).
func (a *App) displayButtons(hb *hbar, pre string) {
	if !a.hasTextures() {
		return
	}
	hb.sep()
	total := float32(0)
	for _, n := range texModeNames {
		total += hb.btnW(n, nil) + hb.u.dp(5)
	}
	hb.keep(total)
	for i, n := range texModeNames {
		if hb.button(pre+"-disp-"+n, n, nil, a.texs.mode == i, true) {
			a.texs.mode = i
		}
	}
}

// ---------------------------------------------------------------- the Material panel

func (a *App) texThumb(tex *gfx.Texture, x, y, size float32) {
	u := a.UI
	c := u.C
	s := int(size + 0.5)
	x0, y0 := int(x+0.5), int(y+0.5)
	cl := c.Clip()
	for j := 0; j < s; j++ {
		for i := 0; i < s; i++ {
			if !(image.Pt(x0+i, y0+j).In(cl)) {
				continue
			}
			col := tex.Sample((float32(i)+0.5)/float32(s), (float32(j)+0.5)/float32(s), s)
			c.Img.SetRGBA(x0+i, y0+j, rgbaOf(col))
		}
	}
	c.StrokeRoundRect(float32(x0)-0.5, float32(y0)-0.5, float32(s)+1, float32(s)+1, 2, 1, u.Th.Stroke)
}

// matPanel is the Material section of the Properties panel: the pictures of the model, and the buttons that
// add one and put it on faces.
func (a *App) matPanel(x, y, w float32) float32 {
	key := "materials"
	if a.scr == ScrUV {
		key = "materials-uv" // the UV page keeps its own open or closed state, and starts open
	}
	u, th := a.UI, a.UI.Th
	ts := a.texs
	list := a.M.MaterialList()
	cf := u.F(4, 12.5)
	rowH := u.dp(44)
	btn := u.dp(toolBtnH) + u.dp(6)
	gap := u.dp(6)
	open := a.hasTextures() || a.scr == ScrUV
	if len(list) == 0 {
		a.panelSumFor(key, "None", false)
	} else {
		a.panelSumFor(key, plural(len(list), "picture", "pictures"), false)
	}
	ids, picked := a.uvScope()
	where := "all " + plural(len(ids), "face", "faces")
	if picked {
		where = plural(len(ids), "selected face", "selected faces")
	}
	if len(ids) == 0 {
		where = "no faces yet"
	}
	if len(list) == 0 {
		msg := "No pictures yet. Add one, then give it coordinates in the UV editor."
		h := u.ParaHeight(cf, msg, w-2*u.dp(panelPad), 1.3)
		return a.panel(key, "Material", x, y, w, h+btn, open, func(px, py, pw float32) {
			u.Para(cf, msg, px, py, pw, th.Muted, 1.3)
			if u.Button("mat-add", px, py+h+u.dp(4), pw, u.dp(toolBtnH), "Add Picture...", BtnFilled, nil, true) {
				a.pickNewPicture()
			}
		})
	}
	found := false
	for _, mi := range list {
		if mi.Num == ts.sel {
			found = true
		}
	}
	if !found {
		ts.sel = list[0].Num
	}
	h := float32(len(list))*rowH + 2*btn + u.dp(4) + cf.Ascent + cf.Descent
	return a.panel(key, "Material", x, y, w, h, true, func(px, py, pw float32) {
		for _, mi := range list {
			id := "mat-" + strconv.Itoa(mi.Num)
			_, _, clicked := u.behave(id, px, py, pw, rowH-u.dp(4), true)
			if clicked {
				ts.sel = mi.Num
			}
			if mi.Num == ts.sel {
				u.C.FillRoundRect(px-u.dp(4), py-u.dp(2), pw+u.dp(8), rowH-u.dp(2), u.dp(5), th.PillBg)
			}
			ts2 := u.dp(32)
			if tex := ts.texture(mi.Mat); tex != nil {
				a.texThumb(tex, px, py+u.dp(2), ts2)
			}
			f1 := u.F(6, 13)
			tx := px + ts2 + u.dp(10)
			maxw := pw - ts2 - u.dp(10)
			u.Text(f1, f1.Fit(mi.Mat.Name, maxw), tx, py+u.dp(2)+f1.Ascent, th.Text)
			sub := strconv.Itoa(mi.Mat.W) + " x " + strconv.Itoa(mi.Mat.H) + " px  |  " + plural(mi.Faces, "face", "faces")
			col := th.Muted
			if mi.Mat.Missing {
				sub, col = "Picture not found: "+mi.Mat.File, th.Danger
			}
			u.Text(cf, cf.Fit(sub, maxw), tx, py+u.dp(2)+f1.Ascent+f1.Descent+u.dp(2)+cf.Ascent, col)
			py += rowH
		}
		bw := (pw - gap) / 2
		if u.Button("mat-add", px, py, bw, u.dp(toolBtnH), "Add Picture...", BtnTonal, nil, true) {
			a.pickNewPicture()
		}
		if u.Button("mat-assign", px+bw+gap, py, bw, u.dp(toolBtnH), "Use on Faces", BtnFilled, nil, len(ids) > 0) {
			a.assignPicture()
		}
		py += btn
		if u.Button("mat-replace", px, py, bw, u.dp(toolBtnH), "Replace...", BtnTonal, nil, true) {
			a.pickMaterialPicture(ts.sel)
		}
		if u.Button("mat-remove", px+bw+gap, py, bw, u.dp(toolBtnH), "Remove", BtnTonal, nil, true) {
			a.removeMaterial(ts.sel)
		}
		py += btn + u.dp(2)
		u.Text(cf, cf.Fit("Use on Faces: "+where, pw), px, py+cf.Ascent, th.Muted)
	})
}

// pickNewPicture adds a picture file as a new material and makes it the one in use.
func (a *App) pickNewPicture() {
	p, ok := a.Host.OpenFile("Choose the picture", filtImage, a.S.LastDir)
	if !ok {
		return
	}
	a.rememberDir(p)
	a.runJob("Reading "+filepath.Base(p)+"...", func() func() {
		data, err := readSmallFile(p, 96<<20)
		var mt *core.Material
		if err == nil {
			mt, err = core.DecodeTexture("", p, data)
		}
		return func() {
			if err != nil || mt == nil {
				a.showToast("Could not use "+filepath.Base(p)+" as a picture.", "", nil)
				return
			}
			num := a.M.AddMaterial(mt)
			if num == 0 {
				a.showToast("The model already has as many pictures as it can hold.", "", nil)
				return
			}
			a.afterHistory()
			a.texs.sel = num
			a.showToast("Picture added. Use it on faces, then Project or Unwrap them in the UV editor.", "", nil)
		}
	})
}

// assignPicture puts the chosen picture on the faces selected in Faces (all faces when none is selected).
func (a *App) assignPicture() {
	num, _, _ := a.uvMaterial()
	ids, _ := a.uvScope()
	if num == 0 || len(ids) == 0 {
		return
	}
	n := a.M.AssignMaterial(ids, num)
	missing := 0
	a.M.Lock()
	for _, k := range ids {
		if t := a.M.Triangles[k]; t != nil && !t.HasUV {
			missing++
		}
	}
	a.M.Unlock()
	msg := "Picture used on " + plural(len(ids), "face", "faces") + "."
	if n == 0 {
		msg = "Those faces already use this picture."
	}
	if missing > 0 {
		msg += " " + plural(missing, "face has", "faces have") + " no coordinates yet: open UV and Project or Unwrap."
	}
	a.showToast(msg, "Undo", a.undo)
}

func (a *App) pickMaterialPicture(num int) {
	if p, ok := a.Host.OpenFile("Choose the picture", filtImage, a.S.LastDir); ok {
		a.rememberDir(p)
		a.runJob("Reading "+filepath.Base(p)+"...", func() func() {
			data, err := readSmallFile(p, 96<<20)
			var mt *core.Material
			if err == nil {
				mt, err = core.DecodeTexture("", p, data)
			}
			return func() {
				if err != nil || mt == nil || !a.M.ReplaceMaterial(num, mt) {
					a.showToast("Could not use "+filepath.Base(p)+" as a picture.", "", nil)
					return
				}
				a.afterHistory()
				a.showToast("Picture replaced.", "", nil)
			}
		})
	}
}

func (a *App) removeMaterial(num int) {
	if a.M.RemoveMaterial(num) {
		a.afterHistory()
		a.showToast("Material removed. The faces keep their coordinates; Undo brings it back.", "", nil)
	}
}

// ---------------------------------------------------------------- files next to an OBJ

func rgbaOf(c gfx.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

func readSmallFile(path string, limit int64) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, os.ErrInvalid
	}
	return os.ReadFile(path)
}

// objLoader finds the .mtl and picture files an OBJ names, in the OBJ's own folder (or below it). Absolute
// paths written by another computer are tried by file name only; paths that climb out of the folder are refused.
func objLoader(dir string) core.FileLoader {
	return func(name string) ([]byte, bool) {
		name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
		if name == "" || len(name) > 400 || strings.ContainsRune(name, 0) {
			return nil, false
		}
		try := []string{filepath.FromSlash(name), filepath.Base(filepath.FromSlash(name))}
		for _, n := range try {
			n = filepath.Clean(n)
			if filepath.IsAbs(n) || filepath.VolumeName(n) != "" || n == ".." || strings.HasPrefix(n, ".."+string(filepath.Separator)) {
				continue
			}
			if b, err := readSmallFile(filepath.Join(dir, n), 96<<20); err == nil {
				return b, true
			}
		}
		return nil, false
	}
}
