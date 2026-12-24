package app

import (
	"path/filepath"
	"sort"
	"strings"

	"forge/core"
	"forge/gfx"
)

// Reference guides: boxes you size a model against, and a reference mesh from one of your own files. The Guides panel
// in the Tools tab makes and edits them; the editors draw the boxes as colored frames and the reference mesh as thin
// cyan lines behind the model. Fit to Guide moves and scales the chosen vertices into the selected box.

// guideUI is what the Guides panel keeps between frames.
type guideUI struct {
	off   bool      // the frames are hidden (the guides themselves are kept)
	sel   int       // the guide the fields below belong to
	mode  int       // how Fit to Guide places the model: 0 Fit, 1 Stretch, 2 Center
	rev   uint64    // the guide revision the fields were read at
	selID int       // the guide they were read for (-1 = none yet)
	name  string    // its name
	vals  [6]string // center X Y Z, then size X Y Z
	focus string    // the field that had the keyboard last frame
	// the "sticks out" readout is worked out again only when something it depends on changed
	outKey  string
	outText string
}

// guideColors are the frame colors, handed out in turn.
var guideColors = []uint32{0x8B6CD9, 0xD9588A, 0xC8901A, 0x4FA33C}

const refColor = 0x2FA7B8

func guideColor(id int) gfx.Color {
	if id < 0 {
		id = -id
	}
	return gfx.RGB(guideColors[id%len(guideColors)])
}

var filtRefMesh = []Filter{{Name: "Model files", Exts: []string{"xml", "obj", "stl", "ply", "off", "glb", "gltf"}}}

var fitModes = []string{"Fit", "Stretch", "Center"}
var fitHelp = []string{"Scales evenly to fit inside, centered.", "Scales each axis until it fills the guide.", "Moves only: the middle goes to the middle."}

// ---------------------------------------------------------------- actions

func (a *App) guideSelect(id int) {
	a.gd.sel = id
	a.gd.rev = 0
	a.UI.focus = ""
}

// guideNew adds a 10 unit box around the origin.
func (a *App) guideNew() {
	id, ok := a.M.AddGuide("", [3]float32{-5, -5, -5}, [3]float32{5, 5, 5})
	if !ok {
		a.showToast("A project holds up to eight guides. Remove one first.", "", nil)
		return
	}
	a.guideSelect(id)
	a.gd.off = false
}

// guideFromSelection adds a box around the selected vertices, or around the whole mesh when none are selected.
func (a *App) guideFromSelection() {
	ids := a.selectedVerts()
	lo, hi, ok := a.M.NodesBox(ids)
	if !ok {
		a.showToast("Add some vertices first.", "", nil)
		return
	}
	name := "Model"
	if len(ids) > 0 {
		name = "Selection"
	}
	id, made := a.M.AddGuide(name, lo, hi)
	if !made {
		a.showToast("A project holds up to eight guides. Remove one first.", "", nil)
		return
	}
	a.guideSelect(id)
	a.gd.off = false
}

func (a *App) guideRemove(g core.Guide) {
	if a.M.RemoveGuide(g.ID) {
		a.showToast("Removed the guide “"+g.Name+"”.", "", nil)
	}
	a.gd.sel, a.gd.selID, a.gd.rev = 0, -1, 0
}

func (a *App) guideFit(g core.Guide) {
	ids := a.selectedVerts()
	if n, _ := a.M.Counts(); n == 0 {
		a.showToast("Add some vertices first.", "", nil)
		return
	}
	rep, ok := a.M.FitToGuide(ids, g.ID, core.FitMode(a.gd.mode))
	if !ok {
		a.showToast("Already in place: nothing to change.", "", nil)
		return
	}
	what := "the model"
	if len(ids) > 0 {
		what = plural(len(ids), "vertex", "vertices")
	}
	msg := "Moved " + what + " into “" + g.Name + "”."
	if a.gd.mode != 2 && rep.Scale[0] == rep.Scale[1] && rep.Scale[1] == rep.Scale[2] {
		msg = "Fitted " + what + " into “" + g.Name + "” (scaled to " + core.F2(rep.Scale[0]*100) + "%)."
	}
	a.showToast(msg, "Undo", a.undo)
}

// pickRefMesh asks for a model file and makes it the reference mesh.
func (a *App) pickRefMesh() {
	path, ok := a.Host.OpenFile("Choose the reference model", filtRefMesh, a.S.LastDir)
	if !ok {
		return
	}
	a.rememberDir(path)
	a.LoadRefMeshFile(path)
}

// LoadRefMeshFile makes a model file the reference mesh (the preview tests use it; people choose the file in a dialog).
func (a *App) LoadRefMeshFile(path string) {
	name := filepath.Base(path)
	a.runJob("Reading "+name+"...", func() func() {
		b, err := readSmallFile(path, maxImportSize)
		var r *core.RefMesh
		if err == nil {
			r, err = core.LoadRefMesh(name, b, objLoader(filepath.Dir(path)))
		}
		return func() {
			if err != nil {
				msg := "Could not use " + name + " as a reference."
				if strings.Contains(err.Error(), "no vertices") || strings.Contains(err.Error(), "cannot use") {
					msg = name + ": " + err.Error() + "."
					msg = strings.ToUpper(msg[:1]) + msg[1:]
				}
				a.showToast(msg, "", nil)
				return
			}
			a.M.SetRefMesh(r)
			a.showToast("Showing "+name+" behind the model as a reference.", "", nil)
		}
	})
}

func (a *App) guideFromRef() {
	r := a.M.RefMeshInfo()
	if r == nil {
		return
	}
	name := strings.TrimSuffix(r.Name, filepath.Ext(r.Name))
	id, ok := a.M.AddGuide(name, r.Min, r.Max)
	if !ok {
		a.showToast("A project holds up to eight guides. Remove one first.", "", nil)
		return
	}
	a.guideSelect(id)
	a.gd.off = false
}

// ---------------------------------------------------------------- the fields

// guideRead loads the fields for a guide; it does nothing while one of them is being typed in.
func (a *App) guideRead(g core.Guide, grev uint64) {
	k := &a.gd
	if k.selID == g.ID && k.rev == grev {
		return
	}
	if k.selID == g.ID && k.focus != "" && a.UI.focus == k.focus {
		return
	}
	k.selID, k.rev, k.name = g.ID, grev, g.Name
	c, s := g.Center(), g.Size()
	for i := 0; i < 3; i++ {
		k.vals[i], k.vals[3+i] = core.F2(c[i]), core.F2(s[i])
	}
}

// guideBoxFrom reads the six boxes; ok is false while one of them is not a number or a size is not above zero.
func (a *App) guideBoxFrom() (lo, hi [3]float32, ok bool) {
	var v [6]float32
	for i := range v {
		f, good := core.ParseFloat(strings.TrimSpace(a.gd.vals[i]))
		if !good {
			return lo, hi, false
		}
		v[i] = f
	}
	for i := 0; i < 3; i++ {
		if v[3+i] <= 0 {
			return lo, hi, false
		}
		lo[i], hi[i] = v[i]-v[3+i]/2, v[i]+v[3+i]/2
	}
	return lo, hi, true
}

// guideCommit writes a field back when it lost the keyboard (or Enter was pressed in it).
func (a *App) guideCommit(g core.Guide) {
	u, k := a.UI, &a.gd
	mine := func(s string) bool { return len(s) > 3 && s[:3] == "gd-" }
	now := ""
	if u.focus != k.focus && k.focus != "" || a.enterIn(k.focus) {
		now = k.focus
	}
	if now != "" && mine(now) {
		name := k.name
		if now != "gd-name" {
			name = g.Name
		}
		if lo, hi, ok := a.guideBoxFrom(); ok {
			if now == "gd-name" {
				lo, hi = g.Min, g.Max
			}
			a.M.SetGuide(g.ID, name, lo, hi)
		} else if now == "gd-name" {
			a.M.SetGuide(g.ID, name, g.Min, g.Max)
		}
		k.rev = 0 // read the guide again
	}
	k.focus = u.focus
	if !mine(k.focus) {
		k.focus = ""
	}
}

// ---------------------------------------------------------------- the panel

// guidesPanelHeight is the height of the panel body.
func (a *App) guidesPanelHeight(list []core.Guide, hasSel bool, ref *core.RefMesh) float32 {
	u := a.UI
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	cf := u.F(4, 12)
	cap := cf.Ascent + cf.Descent
	h := u.dp(8)
	if len(list) == 0 {
		h += cap
	} else {
		h += float32(len(list)) * u.dp(snapRowDP)
	}
	h += btn + cap
	if hasSel {
		h += u.dp(8) + 7*row + btn + cap + btn + cap
	}
	h += u.dp(10) + row
	if ref == nil {
		h += btn + cap
	} else {
		h += u.dp(28) + u.dp(6) + 2*btn + cap
		if ref.Thinned {
			h += cap
		}
	}
	return h
}

// guidesPanel draws the Guides section and returns the y below it.
func (a *App) guidesPanel(x, y, w float32, hasMesh bool, caption func(px, py, pw float32, s string)) float32 {
	u, th, c := a.UI, a.UI.Th, a.UI.C
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	cf := u.F(4, 12)
	cap := cf.Ascent + cf.Descent
	k := &a.gd
	list := a.M.Guides()
	grev := a.M.GuideRev()
	ref := a.M.RefMeshInfo()
	var cur core.Guide
	hasSel := false
	for _, g := range list {
		if g.ID == k.sel {
			cur, hasSel = g, true
		}
	}
	if !hasSel && len(list) > 0 {
		cur, hasSel = list[0], true
		k.sel = cur.ID
	}
	if hasSel {
		a.guideRead(cur, grev)
	} else {
		k.selID, k.focus = -1, ""
	}
	showOn := !k.off
	sum := plural(len(list), "guide", "guides")
	if ref != nil {
		sum += " · reference"
	}
	a.panelSumFor("tool-guides", sum, false)
	a.panelTogFor("tool-guides", "gd-show", &showOn, "")
	y = a.panel("tool-guides", "Guides", x, y, w, a.guidesPanelHeight(list, hasSel, ref), false, func(px, py, pw float32) {
		py += u.dp(8)
		if len(list) == 0 {
			caption(px, py, pw, "No guides yet.")
			py += cap
		}
		rh := u.dp(snapRowDP)
		f := u.F(4, 13)
		eye := rh - u.dp(4)
		for i, g := range list {
			ry := py + float32(i)*rh
			hover, _, clicked := u.behave("gd-r"+itoa(g.ID), px, ry, pw-eye-u.dp(4), rh, true)
			if clicked {
				a.guideSelect(g.ID)
			}
			if g.ID == k.sel {
				c.FillRoundRect(px, ry+u.dp(1), pw, rh-u.dp(2), u.dp(4), th.PillBg)
			} else if hover {
				c.FillRoundRect(px, ry+u.dp(1), pw, rh-u.dp(2), u.dp(4), th.Row)
			}
			col := guideColor(g.ID)
			if g.Hidden {
				col = col.WithAlpha(0x60)
			}
			c.FillCircle(px+u.dp(14), ry+rh/2, u.dp(5), col)
			tc := th.Text
			if g.Hidden {
				tc = th.Muted
			}
			c.Text(f, f.Fit(g.Name, pw-eye-u.dp(40)), px+u.dp(28), ry+rh/2+(f.Ascent-f.Descent)/2, tc)
			ic, ec := IconEye, th.Muted
			if g.Hidden {
				ic = IconEyeOff
			}
			if u.IconButton("gd-eye"+itoa(g.ID), px+pw-eye-u.dp(2), ry+u.dp(2), eye, ic, ec) {
				a.M.SetGuideHidden(g.ID, !g.Hidden)
			}
		}
		if len(list) > 0 {
			py += float32(len(list)) * rh
		}
		if i := a.btnRow("gd-a", px, py, pw, []string{"New Box", "From Selection"}, true); i == 0 {
			a.guideNew()
		} else if i == 1 {
			a.guideFromSelection()
		}
		py += btn
		caption(px, py, pw, "Selected vertices, or the whole model.")
		py += cap
		if hasSel {
			py += u.dp(8)
			a.guideCommit(cur)
			a.propField(px, py, pw, "Name", "gd-name", &k.name, TextOpts{Invalid: core.CleanGuideName(k.name) == "", MaxLen: 40})
			py += row
			for i := 0; i < 6; i++ {
				label := "Center " + axisNames[i%3]
				if i >= 3 {
					label = "Size " + axisNames[i%3]
				}
				bad := !core.IsNumber(k.vals[i]) || (i >= 3 && core.IsNumber(k.vals[i]) && numOr(k.vals[i], 1, -1e9, 1e9) <= 0)
				a.propField(px, py, pw, label, "gd-"+[]string{"cx", "cy", "cz", "sx", "sy", "sz"}[i], &k.vals[i],
					TextOpts{Filter: NumberRune, Invalid: bad, Hint: "-"})
				py += row
			}
			if i := u.Segments("gd-mode", px, py, pw, u.dp(toolBtnH), fitModes, k.mode, hasMesh); i >= 0 {
				k.mode = i
			}
			py += btn
			caption(px, py, pw, fitHelp[k.mode])
			py += cap
			if i := a.btnRow("gd-b", px, py, pw, []string{"Fit to Guide", "Remove"}, true); i == 0 && hasMesh {
				a.guideFit(cur)
			} else if i == 0 {
				a.showToast("Add some vertices first.", "", nil)
			} else if i == 1 {
				a.guideRemove(cur)
			}
			py += btn
			caption(px, py, pw, a.guideOutText(cur, grev))
			py += cap
		}
		py += u.dp(10)
		name := "none"
		if ref != nil {
			name = ref.Name
		}
		lf := u.F(4, 13)
		a.propLabel(px, py, pw, "Reference", lf.Fit(name, pw-propLabelW(u, pw)-u.dp(12)), th.Text)
		py += row
		if ref == nil {
			if a.btnRow("gd-r", px, py, pw, []string{"Load Reference"}, true) == 0 {
				a.pickRefMesh()
			}
			py += btn
			caption(px, py, pw, "Any model file, drawn as thin lines.")
			return
		}
		on := !ref.Hidden
		if u.Switch("gd-refshow", px, py, pw, u.dp(28), "Show the reference", &on) {
			a.M.SetRefHidden(!on)
		}
		py += u.dp(28) + u.dp(6)
		if i := a.btnRow("gd-r", px, py, pw, []string{"Replace", "Remove"}, true); i == 0 {
			a.pickRefMesh()
		} else if i == 1 {
			a.M.SetRefMesh(nil)
		}
		py += btn
		if a.btnRow("gd-rg", px, py, pw, []string{"Guide from Reference"}, true) == 0 {
			a.guideFromRef()
		}
		py += btn
		caption(px, py, pw, plural(ref.Verts, "vertex", "vertices")+", "+plural(ref.Faces, "face", "faces"))
		py += cap
		if ref.Thinned {
			caption(px, py, pw, "Only part of its edges are drawn.")
		}
	})
	if showOn == k.off {
		k.off = !showOn
	}
	a.look.noGuides = k.off
	a.look.guideSel = k.sel
	return y
}

// guideOutText says whether what Fit to Guide would move sticks out of the guide.
func (a *App) guideOutText(g core.Guide, grev uint64) string {
	ids := a.selectedVerts()
	sum := 0
	for _, id := range ids {
		sum += id
	}
	key := strings.Join([]string{itoa(g.ID), itoa(int(grev)), itoa(int(a.M.Rev())), itoa(len(ids)), itoa(sum)}, "|")
	if key == a.gd.outKey {
		return a.gd.outText
	}
	a.gd.outKey = key
	out, ok := a.M.Overhang(ids, g.ID)
	switch {
	case !ok:
		a.gd.outText = "Nothing to measure yet."
	default:
		var parts []string
		for i := 0; i < 3; i++ {
			if out[i] > 0.0005 {
				parts = append(parts, axisNames[i]+" "+core.F2(out[i]))
			}
		}
		sort.Strings(parts)
		if len(parts) == 0 {
			a.gd.outText = "Everything is inside this guide."
		} else {
			a.gd.outText = "Sticks out by " + strings.Join(parts, ", ") + "."
		}
	}
	return a.gd.outText
}

// ---------------------------------------------------------------- drawing in the editors

// drawGuides draws the guide frames and the reference mesh behind the model.
func (cv *canvasView) drawGuides(u *UI, m *core.Model) {
	if cv.cleanOn() || cv.look == nil {
		return
	}
	if r := m.RefMeshInfo(); r != nil && !r.Hidden {
		cv.drawRefMesh(u, r)
	}
	if cv.look.noGuides {
		return
	}
	for _, g := range m.Guides() {
		if !g.Hidden {
			cv.drawGuide(u, g, g.ID == cv.look.guideSel)
		}
	}
}

func (cv *canvasView) drawRefMesh(u *UI, r *core.RefMesh) {
	col := gfx.RGB(refColor).WithAlpha(0xa8)
	vd := cv.vdef()
	right, bottom := cv.ox+cv.vp.Width*cv.sc, cv.oy+cv.vp.Height*cv.sc
	for _, s := range r.Segs {
		var x0, y0, x1, y1 float32
		if cv.view == orbitView {
			h0, v0, _ := cv.cam.project(s[0], s[1], s[2])
			h1, v1, _ := cv.cam.project(s[3], s[4], s[5])
			x0, y0, x1, y1 = cv.sx(h0), cv.sy(v0), cv.sx(h1), cv.sy(v1)
		} else {
			x0, y0 = cv.sx(s[vd.h]), cv.sy(s[vd.v])
			x1, y1 = cv.sx(s[3+vd.h]), cv.sy(s[3+vd.v])
		}
		if (x0 < cv.ox && x1 < cv.ox) || (y0 < cv.oy && y1 < cv.oy) || (x0 > right && x1 > right) || (y0 > bottom && y1 > bottom) {
			continue
		}
		u.C.LineFast(x0, y0, x1, y1, col)
	}
}

// drawGuide draws one box: a frame with a faint tint in the straight views, and its twelve edges in the Orbit view.
func (cv *canvasView) drawGuide(u *UI, g core.Guide, active bool) {
	c := u.C
	col := guideColor(g.ID)
	w := maxf(1, u.Sc)
	alpha := uint8(0xb0)
	if active {
		w *= 2
		alpha = 0xf0
	}
	lf := u.F(5, 11.5)
	if cv.view == orbitView {
		var p [8][2]float32
		for i := 0; i < 8; i++ {
			x, y, z := g.Min[0], g.Min[1], g.Min[2]
			if i&1 != 0 {
				x = g.Max[0]
			}
			if i&2 != 0 {
				y = g.Max[1]
			}
			if i&4 != 0 {
				z = g.Max[2]
			}
			h, v, _ := cv.cam.project(x, y, z)
			p[i] = [2]float32{cv.sx(h), cv.sy(v)}
		}
		for i := 0; i < 8; i++ {
			for _, b := range []int{1, 2, 4} {
				if i&b == 0 {
					j := i | b
					c.Line(p[i][0], p[i][1], p[j][0], p[j][1], w, col.WithAlpha(alpha))
				}
			}
		}
		// the name sits at the top corner nearest the camera's left
		top := 0
		for i := 1; i < 8; i++ {
			if p[i][1] < p[top][1] || p[i][1] == p[top][1] && p[i][0] < p[top][0] {
				top = i
			}
		}
		cv.guideLabel(u, lf, g.Name, p[top][0], p[top][1]-u.dp(4), col)
		return
	}
	vd := cv.vdef()
	x0, x1 := cv.sx(g.Min[vd.h]), cv.sx(g.Max[vd.h])
	// screen y grows downward, so the higher value is the smaller y
	y0, y1 := cv.sy(g.Max[vd.v]), cv.sy(g.Min[vd.v])
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	// the tint is kept inside the pane
	px0, py0 := maxf(x0, cv.ox), maxf(y0, cv.oy)
	px1, py1 := minf(x1, cv.ox+cv.vp.Width*cv.sc), minf(y1, cv.oy+cv.vp.Height*cv.sc)
	if px1 > px0 && py1 > py0 {
		c.FillRectF(px0, py0, px1-px0, py1-py0, col.WithAlpha(0x14))
	}
	c.Line(x0, y0, x1, y0, w, col.WithAlpha(alpha))
	c.Line(x1, y0, x1, y1, w, col.WithAlpha(alpha))
	c.Line(x1, y1, x0, y1, w, col.WithAlpha(alpha))
	c.Line(x0, y1, x0, y0, w, col.WithAlpha(alpha))
	cv.guideLabel(u, lf, g.Name, maxf(x0, cv.ox)+u.dp(2), maxf(y0, cv.oy+u.dp(14))-u.dp(4), col)
}

// guideLabel writes a guide's name just above a corner, when that is inside the pane.
func (cv *canvasView) guideLabel(u *UI, f *gfx.Face, s string, x, y float32, col gfx.Color) {
	if x < cv.ox || y < cv.oy+f.Ascent || x > cv.ox+cv.vp.Width*cv.sc-u.dp(20) || y > cv.oy+cv.vp.Height*cv.sc {
		return
	}
	u.C.Text(f, f.Fit(s, cv.ox+cv.vp.Width*cv.sc-x-u.dp(6)), x, y, col)
}
