package app

import (
	"errors"
	"path/filepath"
	"strings"

	"forge/core"
)

type exportScreen struct {
	*canvasView
	offx, offy, offz, scales string
	auto                     [4]string // what the four fields were last filled with automatically
	lastRev                  uint64    // the mesh revision they were filled for
	parent, ids              string
	nodeName, triName        string
	doubled                  bool
	fitOnOpen                bool
	lastName                 string
}

func newExportScreen() *exportScreen {
	cv := newCanvasView()
	cv.vp.MinScale, cv.vp.MaxScale = 0.2, 400
	return &exportScreen{canvasView: cv, offx: "0", offy: "0", offz: "0", scales: "1", auto: [4]string{"0", "0", "0", "1"},
		parent: defaultParent, ids: defaultIDs, nodeName: defaultNode, triName: defaultTri,
		fitOnOpen: true, lastName: "export"}
}

// defaultParent and defaultIDs are what a new piece of work starts with.
const (
	defaultParent = "Armature-Bone%_1"
	defaultIDs    = "4,3,2,1"
	defaultNode   = "Forge-Vertex"
	defaultTri    = "Forge-Face"
)

// useParent sets the reference-node fields; empty values restore the defaults for new work.
func (e *exportScreen) useParent(parent, ids string) {
	if parent == "" || !strings.Contains(parent, "%") || !idsValid(ids) {
		parent, ids = defaultParent, defaultIDs
	}
	e.parent, e.ids = parent, ids
}

// useNames sets the vertex and face prefixes; empty or invalid values restore the defaults.
func (e *exportScreen) useNames(node, tri string) {
	if !core.ValidNamePrefix(node) {
		node = defaultNode
	}
	if !core.ValidNamePrefix(tri) {
		tri = defaultTri
	}
	e.nodeName, e.triName = node, tri
}

// refreshOffsets fills the offsets so the model's center sits on the origin.
func (e *exportScreen) refreshOffsets(m *core.Model) {
	e.offx, e.offy, e.offz = m.CenterOffset(0), m.CenterOffset(1), m.CenterOffset(2)
	e.scales = "1"
	e.auto = [4]string{e.offx, e.offy, e.offz, e.scales}
	e.lastRev = m.Rev()
}

// follow keeps Location centered on the mesh while the mesh changes (undo, flips, imports, edits made
// elsewhere), unless the user has typed their own Location or Scale.
func (e *exportScreen) follow(m *core.Model) {
	rev := m.Rev()
	if rev == e.lastRev {
		return
	}
	if e.offx == e.auto[0] && e.offy == e.auto[1] && e.offz == e.auto[2] && e.scales == e.auto[3] {
		e.refreshOffsets(m)
		return
	}
	e.lastRev = rev
}

// badNumber names the first number field that does not hold a number ("" when all of them do).
func (e *exportScreen) badNumber() string {
	for _, f := range []struct{ label, v string }{{"Location X", e.offx}, {"Location Y", e.offy}, {"Location Z", e.offz}, {"Scale", e.scales}} {
		if !core.IsNumber(f.v) {
			return f.label
		}
	}
	return ""
}

// emptyMesh tells the user there is nothing to export; it reports whether that was the case.
func (a *App) emptyMesh() bool {
	if n, _ := a.M.Counts(); n == 0 {
		a.showToast("The mesh is empty. Add or import vertices before exporting.", "", nil)
		return true
	}
	return false
}

func idsValid(s string) bool {
	parts := strings.Split(s, ",")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return false
		}
		for _, r := range p {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

func (a *App) drawExport(cx, cy, cw, ch float32) {
	u, th, m, e := a.UI, a.UI.Th, a.M, a.exp
	e.follow(m)
	gap := u.dp(seamGap)
	panelW := a.propsPanelW(cx, cy, cw, ch, u.dp(330), true)
	hh := u.dp(headerH)
	rx, rw := cx, cw-panelW-gap
	vx, vy, vw, vh := rx, cy+hh, rw, ch-hh
	scale := core.Parse(e.scales)
	mx, my := core.Parse(e.offx), core.Parse(e.offy)

	if rw > 0 {
		hb := u.beginHeader(rx, cy, rw)
		hb.title(IconExport, "Export Preview")
		hb.sep()
		hb.segIcons(1)
		if hb.button("e-frame", "Frame All", IconFrame, false, true) {
			e.fitOnOpen = true
		}
		hb.segEnd()
		// preview: pan with the mouse, scroll to zoom
		e.interact(u, "cv-export", vx, vy, vw, vh, &canvasHooks{})
		if e.fitOnOpen {
			e.fitOnOpen = false
			e.fit = false
			e.setRect(u, vx, vy, vw, vh)
			m.Lock()
			first := true
			var x0, x1, y0, y1 float32
			for _, n := range m.Nodes {
				x, y := n.X*scale+mx, n.Y*scale+my
				if first {
					x0, x1, y0, y1, first = x, x, y, y, false
					continue
				}
				x0, x1 = minf(x0, x), maxf(x1, x)
				y0, y1 = minf(y0, y), maxf(y1, y)
			}
			m.Unlock()
			if first || (x0 == x1 && y0 == y1) {
				e.vp.CenterOrigin()
			} else {
				e.vp.Fit(x0, x1, y0, y1)
			}
		}
		e.begin(u, m, vx, vy, vw, vh)
		e.drawGrid(u)
		m.Lock()
		half := e.nodeHalf(u)
		for _, id := range m.OrderedNodeIDs() {
			n := m.Nodes[id]
			sx, sy := e.sx(n.X*scale+mx), e.sy(n.Y*scale+my)
			if sx > vx && sy > vy && sx < vx+vw && sy < vy+vh {
				e.vertex(u, sx, sy, half, false)
			}
		}
		m.Unlock()
		e.end(u, "Top Orthographic", "Export preview  |  Scale "+core.F2(e.vp.Scale))
	}

	// properties
	px := cx + cw - panelW
	footerH := u.dp(46)
	bx, by, bw, bh := a.propsRegion(px, cy, panelW, ch-footerH, "Properties")
	defer a.propsEnd()
	if a.propsRailOn { // shrunk to its icons: the footer keeps an Export button
		fy := cy + ch - footerH
		u.C.FillRectF(px, fy, panelW, footerH, th.Header)
		u.C.FillRectF(px, fy, panelW, 1, th.Seam)
		bs := minf(u.dp(28), panelW-u.dp(4))
		if u.IconButton("e-export", px+(panelW-bs)/2, fy+(footerH-bs)/2, bs, IconExport, th.Accent) {
			a.openExportChooser()
		}
		if u.Over(px, fy, panelW, footerH) {
			u.Tooltip("Export Model")
		}
		return
	}
	pad := u.dp(8)
	x, w := bx+pad, bw-2*pad

	numOpts := func(v string) TextOpts { return TextOpts{Filter: NumberRune, Invalid: !core.IsNumber(v)} }
	hf := u.F(4, 12)
	hintH := hf.Ascent + hf.Descent + u.dp(6)
	rowH := u.dp(propRowH)

	off := u.BeginScroll("export", bx, by, bw, bh)
	y := by + pad - off
	start := y

	cf := u.F(4, 12)
	// a reminder under the Transform fields: a wrong offset is easy to type and moves the whole model in the file
	const offsetTip = "Check the X, Y and Z offsets before you export. A typing mistake moves the whole model."
	tipW := w - 2*u.dp(panelPad) - u.dp(38)
	tipH := u.ParaHeight(hf, offsetTip, tipW, 1.25) + u.dp(14)
	transformH := 3*u.dp(propFieldH) + u.dp(8) + rowH + u.dp(34) + u.dp(20) + u.dp(26) + u.dp(10) + tipH
	y = a.panel("exp-transform", "Transform", x, y, w, transformH, true, func(px, py, pw float32) {
		a.axisBlock(px, py, pw, 3)
		a.axisField(px, py, pw, 0, 3, "X", "ex", &e.offx, numOpts(e.offx), th.AxisX)
		a.axisField(px, py, pw, 1, 3, "Y", "ey", &e.offy, numOpts(e.offy), th.AxisY)
		a.axisField(px, py, pw, 2, 3, "Z", "ez", &e.offz, numOpts(e.offz), th.AxisZ)
		py += 3*u.dp(propFieldH) + u.dp(8)
		o := numOpts(e.scales)
		o.Right = true
		a.propField(px, py, pw, "Scale", "es", &e.scales, o)
		py += rowH
		u.Switch("e-dbl", px, py, pw, u.dp(28), "Doubled mesh", &e.doubled)
		py += u.dp(34)
		u.Text(cf, "Flip axes", px, py+cf.Ascent, th.Muted)
		py += u.dp(20)
		if i := u.Segments("e-fx", px, py, pw, u.dp(26), []string{"X / Y", "X / Z"}, -1, true); i == 0 {
			a.flipAxes(0, 1, "X and Y")
		} else if i == 1 {
			a.flipAxes(0, 2, "X and Z")
		}
		py += u.dp(26) + u.dp(10)
		u.C.FillRoundRect(px, py, pw, tipH, u.dp(5), th.Row.Mix(th.Card, 0.5))
		u.C.DrawIcon(IconInfo, px+u.dp(10), py+u.dp(7), u.dp(14), th.AccentText)
		u.Para(hf, offsetTip, px+u.dp(30), py+u.dp(7), tipW, th.Muted, 1.25)
	})

	namesH := 3*rowH + 2*hintH + u.dp(propFieldH)
	y = a.panel("exp-names", "Names & Reference Nodes", x, y, w, namesH, true, func(px, py, pw float32) {
		a.propField(px, py, pw, "Parent name", "e-parent", &e.parent, TextOpts{Hint: "Armature-Bone%_1"})
		py += u.dp(propFieldH) + u.dp(3)
		u.Text(hf, hf.Fit("Each % becomes one of the numbers below", pw), px, py+hf.Ascent, th.Muted)
		py += hintH + u.dp(3)
		a.propField(px, py, pw, "Parent nodes", "e-ids", &e.ids, TextOpts{Filter: IDListRune, Invalid: !idsValid(e.ids), Hint: "4,3,2,1"})
		py += u.dp(propFieldH) + u.dp(3)
		hc := th.Muted
		if !idsValid(e.ids) {
			hc = th.Danger
		}
		u.Text(hf, hf.Fit("Four numbers, like 4,3,2,1", pw), px, py+hf.Ascent, hc)
		py += hintH + u.dp(3)
		a.propField(px, py, pw, "Vertex prefix", "e-nn", &e.nodeName, TextOpts{Hint: "Vertex name", Invalid: !core.ValidNamePrefix(e.nodeName)})
		py += rowH
		a.propField(px, py, pw, "Face prefix", "e-tn", &e.triName, TextOpts{Hint: "Face name", Invalid: !core.ValidNamePrefix(e.triName)})
	})
	if a.hasTextures() {
		texH := u.ParaHeight(hf, "Export OBJ also writes a .mtl file and the pictures next to the OBJ, so the texture comes with it. Scene XML files hold only vertices, faces and links and leave textures out.", w-2*u.dp(panelPad), 1.25)
		y = a.panel("exp-tex", "Textures", x, y, w, texH, true, func(px, py, pw float32) {
			u.Para(hf, "Export OBJ also writes a .mtl file and the pictures next to the OBJ, so the texture comes with it. Scene XML files hold only vertices, faces and links and leave textures out.", px, py, pw, th.Muted, 1.25)
		})
	}
	u.EndScroll("export", bx, by, bw, bh, y-start+2*pad)

	// footer: one button; it asks which file type to write
	fy := cy + ch - footerH
	u.C.FillRectF(px, fy, panelW, footerH, th.Header)
	u.C.FillRectF(px, fy, panelW, 1, th.Seam)
	pfW := u.F(5, 13).Width("Preflight") + u.dp(52)
	pgap := u.dp(8)
	if u.Button("e-preflight", px+pad, fy+u.dp(8), pfW, u.dp(30), "Preflight", BtnTonal, nil, true) {
		a.OpenPreflight()
	}
	if u.Button("e-export", px+pad+pfW+pgap, fy+u.dp(8), panelW-2*pad-pfW-pgap, u.dp(30), "Export Model", BtnFilled, IconExport, true) {
		a.openExportChooser()
	}
}

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func (a *App) exportDone(path string, err error) {
	name := filepath.Base(path)
	if err != nil {
		a.Host.Notify("Export failed", "Could not save "+name, "")
		if errors.Is(err, core.ErrOutOfRange) {
			a.showToast("Not saved: the Scale or an offset is too large, so some vertices would pass the numbers a model file can hold. Lower it and export again.", "", nil)
			return
		}
		a.showToast("Could not save "+name+".", "", nil)
		return
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".xml" || ext == ".obj" || core.IsMeshExt(ext) {
		n, t := a.M.Counts()
		a.rememberRecent(path, n, t, true)
	}
	a.Host.Notify("File saved", "Saved as "+name+"\n"+path, path)
	text := "File saved: " + name
	if a.exportNote != "" {
		text += ". " + a.exportNote
		a.exportNote = ""
	}
	a.showToast(text, "Show in folder", func() { a.Host.RevealFile(path) })
}

func (a *App) askExportPath(kind, ext string) (string, bool) {
	e := a.exp
	filter := []Filter{{Name: kind, Exts: []string{ext}}}
	p, ok := a.Host.SaveFile("Export "+strings.ToUpper(ext), e.lastName+"."+ext, filter, a.S.LastDir)
	if !ok {
		return "", false
	}
	if !strings.EqualFold(filepath.Ext(p), "."+ext) {
		p += "." + ext
	}
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	e.lastName = core.CleanName(base)
	a.rememberDir(p)
	return p, true
}

func (a *App) exportXML() {
	e := a.exp
	if a.emptyMesh() {
		return
	}
	if f := e.badNumber(); f != "" {
		a.showToast("Enter a number for "+f+". File not written.", "", nil)
		return
	}
	if !idsValid(e.ids) {
		a.showToast("Parent node numbers must be four numbers separated by commas, like 4,3,2,1. File not written.", "", nil)
		return
	}
	if !core.ValidNamePrefix(e.nodeName) || !core.ValidNamePrefix(e.triName) {
		a.showToast("Vertex and face prefixes must start with a letter and use only letters, numbers, - _ and . (no spaces). File not written.", "", nil)
		return
	}
	var warn bool
	if !strings.Contains(e.parent, "%") {
		warn = true
	}
	opts := a.xmlOptions()
	path, ok := a.askExportPath("XML scene", "xml")
	if !ok {
		return
	}
	a.runJob("Creating your model file...", func() func() {
		err := core.ExportXMLFile(path, a.M, &opts)
		return func() {
			a.exportDone(path, err)
			if warn && err == nil {
				a.showToast("File saved, but the parent node name has no \"%\" sign, so the numbers were not substituted.", "", nil)
			}
		}
	})
}

func (a *App) exportOBJ() {
	e := a.exp
	if a.emptyMesh() {
		return
	}
	if f := e.badNumber(); f != "" {
		a.showToast("Enter a number for "+f+". File not written.", "", nil)
		return
	}
	scale := core.Parse(e.scales)
	mx, my, mz := core.Parse(e.offx), core.Parse(e.offy), core.Parse(e.offz)
	path, ok := a.askExportPath("OBJ mesh", "obj")
	if !ok {
		return
	}
	hasTex := a.M.HasTextures()
	mark, markEnd := a.markText(), a.S.Mark.EndText()
	a.runJob("Creating your model file...", func() func() {
		err := core.ExportOBJFileMark(path, a.M, scale, mx, my, mz, mark, markEnd)
		return func() {
			if hasTex {
				a.exportNote = "The .mtl file and the pictures are in the same folder."
			}
			a.exportDone(path, err)
		}
	})
}

// exportMesh saves the model as an STL, PLY, OFF, glTF or GLB file (ext with its dot).
func (a *App) exportMesh(ext string) {
	e := a.exp
	if a.emptyMesh() {
		return
	}
	if f := e.badNumber(); f != "" {
		a.showToast("Enter a number for "+f+". File not written.", "", nil)
		return
	}
	scale := core.Parse(e.scales)
	mx, my, mz := core.Parse(e.offx), core.Parse(e.offy), core.Parse(e.offz)
	kind := strings.ToUpper(strings.TrimPrefix(ext, "."))
	if ext == core.ExtGLTF {
		kind = "glTF"
	}
	path, ok := a.askExportPath(kind+" mesh", strings.TrimPrefix(ext, "."))
	if !ok {
		return
	}
	mark, markEnd := a.markText(), a.S.Mark.EndText()
	a.runJob("Creating your model file...", func() func() {
		err := core.ExportMeshFile(path, a.M, scale, mx, my, mz, mark, markEnd)
		return func() { a.exportDone(path, err) }
	})
}

// xmlOptions gathers the scene-file settings from the export screen and the watermark.
func (a *App) xmlOptions() core.Options {
	e := a.exp
	opts := core.DefaultOptions()
	opts.Scale = core.Parse(e.scales)
	opts.MoveX, opts.MoveY, opts.MoveZ = core.Parse(e.offx), core.Parse(e.offy), core.Parse(e.offz)
	opts.Parent, opts.NodeName, opts.TriName, opts.Doubled = e.parent, e.nodeName, e.triName, e.doubled
	opts.Watermark, opts.WatermarkEnd = a.markText(), a.S.Mark.EndText()
	for i, p := range strings.Split(e.ids, ",") {
		if i < len(opts.Nums) {
			opts.Nums[i] = strings.TrimSpace(p)
		}
	}
	return opts
}
