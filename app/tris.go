package app

import (
	"strconv"
	"strings"

	"forge/core"
)

type trisEditor struct {
	*canvasView
	build     bool
	sel       int // the active face
	set       pickSet
	picked    [3]int
	nPicked   int
	fs        [3]string
	lastSel   int
	lastBuild bool
}

func newTrisEditor() *trisEditor {
	return &trisEditor{canvasView: newCanvasView(), sel: -1, lastSel: -2, set: pickSet{}}
}

func (e *trisEditor) reset() {
	e.clear()
	e.build, e.nPicked = false, 0
	e.fit = true
}

func (e *trisEditor) clear() { e.sel, e.set = -1, pickSet{} }

func (e *trisEditor) only(id int) { e.sel, e.set = id, pickSet{id: true} }

func (e *trisEditor) toggle(id int) {
	if e.set[id] {
		delete(e.set, id)
		if e.sel == id {
			e.sel = -1
			for k := range e.set {
				e.sel = k
			}
		}
		return
	}
	e.set[id] = true
	e.sel = id
}

func (e *trisEditor) all(m *core.Model) {
	e.clear()
	m.Lock()
	for _, id := range m.OrderedTriIDs() {
		if e.hide.effT[id] {
			continue
		}
		e.set[id] = true
		e.sel = id
	}
	m.Unlock()
}

func (e *trisEditor) invert(m *core.Model) {
	next := pickSet{}
	e.sel = -1
	m.Lock()
	for _, id := range m.OrderedTriIDs() {
		if !e.set[id] && !e.hide.effT[id] {
			next[id] = true
			e.sel = id
		}
	}
	m.Unlock()
	e.set = next
}

// clean forgets selected faces that no longer exist (deleted, or gone after an undo).
func (e *trisEditor) clean(m *core.Model) {
	m.Lock()
	for id := range e.set {
		if m.Triangles[id] == nil || e.hide.effT[id] {
			delete(e.set, id)
		}
	}
	if !e.set[e.sel] {
		e.sel = -1
		for id := range e.set {
			if id > e.sel {
				e.sel = id
			}
		}
	}
	m.Unlock()
}

func (a *App) deleteSelectedTris() {
	if len(a.tris.set) == 0 {
		return
	}
	a.M.RemoveTriangles(a.tris.set.ids())
	a.tris.clear()
}

func contains(x0, y0, x1, y1, x2, y2, px, py float32) bool {
	d1 := (px-x1)*(y0-y1) - (x0-x1)*(py-y1)
	d2 := (px-x2)*(y1-y2) - (x1-x2)*(py-y2)
	d3 := (px-x0)*(y2-y0) - (x2-x0)*(py-y0)
	neg := d1 < 0 || d2 < 0 || d3 < 0
	pos := d1 > 0 || d2 > 0 || d3 > 0
	return !(neg && pos)
}

func triangleAt(m *core.Model, cv *canvasView, x, y float32) int {
	m.Lock()
	defer m.Unlock()
	best, ba, bd := -1, float32(3.4e38), float32(-3.4e38)
	for k, t := range m.Triangles {
		if cv.hide.effT[k] {
			continue
		}
		a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		if a == nil || b == nil || c == nil {
			continue
		}
		ah, av := cv.hv(a)
		bh, bv := cv.hv(b)
		ch, cvv := cv.hv(c)
		if contains(ah, av, bh, bv, ch, cvv, x, y) {
			ar := (bh-ah)*(cvv-av) - (ch-ah)*(bv-av)
			if ar < 0 {
				ar = -ar
			}
			ar *= 0.5
			// the face nearest the viewer wins, wherever the faces overlap; between faces at the same depth (a flat
			// sheet) the smaller one wins, so a small face on top of a big one can still be picked
			dep := (cv.depth(a) + cv.depth(b) + cv.depth(c)) / 3
			if cv.view == orbitView {
				ar = 0
			}
			switch {
			case best < 0:
			case dep > bd+1e-3:
			case dep >= bd-1e-3 && (ar < ba || (ar == ba && k < best)):
			default:
				continue
			}
			best, ba, bd = k, ar, dep
		}
	}
	return best
}

func (e *trisEditor) isPicked(id int) bool {
	if !e.build {
		return false
	}
	for i := 0; i < e.nPicked && i < 3; i++ {
		if e.picked[i] == id {
			return true
		}
	}
	return false
}

func (a *App) drawTris(cx, cy, cw, ch float32) {
	u, th, m, e := a.UI, a.UI.Th, a.M, a.tris
	a.selFrom = ScrTris
	if u.focus == "" && !u.blocked() && !e.build {
		a.viewKeys(u.In)
	}
	single := e.canvasView
	defer func() { e.canvasView = single }()
	e.setView(a.view)
	clean := a.look.clean
	quad := a.quad && !clean
	if quad {
		a.quadAct = a.view // the view keys (1, 3, 7, 0) choose the active pane
	}
	a.refreshHide()
	if u.focus == "" && !u.blocked() && !e.build && !clean {
		a.hideKeys(u.In)
	}
	gap := u.dp(seamGap)
	panelW := a.propsPanelW(cx, cy, cw, ch, u.dp(290+propRailW), !clean)
	rx, rw := cx, cw-panelW-gap
	if clean {
		rw = cw // no side panel in Clean View
	}
	var vx, vy, vw, vh float32
	var tri *core.Triangle

	// viewport header (measured first: on a narrow window the buttons continue on a second row)
	header := func(hb *hbar) {
		hb.title(IconTri, "Faces")
		hb.sep()
		tri = nil
		if clean { // view-only: just the ways of looking at the model
			a.viewButtons(hb, "t")
			a.displayButtons(hb, "t")
			hb.sep()
			if hb.button("t-frame", "Frame All", IconFrame, false, true) {
				e.fit = true
			}
			a.cleanButton(hb, "t")
			return
		}
		if !e.build && len(e.set) > 0 {
			tri = m.Triangles[e.sel]
		}
		if hb.button("t-add", "New Face", IconAdd, e.build, !e.build) {
			e.build, e.nPicked = true, 0
			e.clear()
			tri = nil
		}
		label, icon := "Delete", IconTrash
		if e.build {
			label, icon = "Cancel", IconClose
		}
		if hb.button("t-rem", label, icon, false, e.build || tri != nil) {
			if e.build {
				e.build, e.nPicked = false, 0
			} else {
				a.deleteSelectedTris()
			}
			tri = nil
		}
		hb.sep()
		if hb.button("t-undo", "Undo", IconUndo, false, m.CanUndo()) {
			a.undo()
			tri = nil
		}
		if hb.button("t-redo", "Redo", IconRedo, false, m.CanRedo()) {
			a.redo()
			tri = nil
		}
		hb.sep()
		if !quad {
			a.viewButtons(hb, "t")
		}
		a.displayButtons(hb, "t")
		hb.sep()
		if !hb.fitLabels("Box Select", "Grid", "Quad View", "Frame All", "Clean") {
			hb.compact = true // too many tools for the width: they show their icons, with the names as tooltips
		}
		if hb.button("t-box", "Box Select", IconBox, e.boxMode, !e.build) {
			e.boxMode = !e.boxMode
		}
		if hb.button("t-grid", "Grid", IconGrid, e.grid, true) {
			e.grid = !e.grid
		}
		if hb.button("t-frame", "Frame All", IconFrame, false, true) {
			e.fit = true
			for _, p := range a.quadPanes {
				if p != nil {
					p.fit = true
				}
			}
		}
		if hb.button("t-quad", "Quad View", IconQuad, a.quad, true) {
			a.SetQuadView(!a.quad)
		}
		a.cleanButton(hb, "t")
	}
	dry := u.dryHeader(rx, cy, rw)
	header(dry)
	hrows := dry.rows()
	hh := u.dp(headerH) * float32(hrows)
	vx, vy, vw, vh = rx, cy+hh, rw, ch-hh
	e.clean(m)
	header(u.beginHeaderRows(rx, cy, rw, hrows))

	hk := &canvasHooks{box: func(x0, y0, x1, y1 float32, add bool) {
		if e.build {
			return
		}
		if !add {
			e.clear()
		}
		for _, id := range e.trisIn(m, x0, y0, x1, y1) {
			e.set[id] = true
			e.sel = id
		}
	}, tap: func(mx, my float32) {
		if e.build {
			id := e.nearestNode(u, m, mx, my)
			if id > -1 && !e.isPicked(id) && e.nPicked < 3 {
				e.picked[e.nPicked] = id
				e.nPicked++
			}
			if e.nPicked >= 3 {
				m.AddTriangle(e.picked[0], e.picked[1], e.picked[2])
				e.nPicked = 0
			}
		} else {
			id := triangleAt(m, e.canvasView, e.wx(mx), e.wy(my))
			switch {
			case id >= 0 && u.In.Shift:
				e.toggle(id)
			case id >= 0:
				e.only(id)
			case !u.In.Shift:
				e.clear()
			}
		}
	}}
	if e.build {
		hk.box = nil // picking vertices, not boxing faces
	}
	if clean {
		hk = nil // view-only: a click or drag only moves the view
	}
	var rects [4][4]float32
	if quad {
		if single.fit {
			single.fit = false
			for _, p := range a.quadPanes {
				if p != nil {
					p.fit = true
				}
			}
		}
		rects = a.quadRects(vx, vy, vw, vh)
		for i := 0; i < 4; i++ {
			if rects[i][2] <= 0 {
				continue
			}
			e.canvasView = a.quadPane(i, single)
			e.interact(u, "cv-tris-q"+itoa(i), rects[i][0], rects[i][1], rects[i][2], rects[i][3], hk)
			if e.pressing && a.quadAct != i {
				a.quadAct, a.view = i, i
			}
		}
		e.canvasView = a.quadPane(a.quadAct, single)
	} else {
		e.interact(u, "cv-tris", vx, vy, vw, vh, hk)
	}

	if u.focus == "" && !u.blocked() && !clean {
		for _, k := range u.In.Keys {
			if quad && a.keyIs(k, "maximize") {
				a.quadMax = !a.quadMax
				continue
			}
			switch k.Key {
			case KeyDelete, KeyBackspace:
				if !e.build {
					a.deleteSelectedTris()
				}
			case KeyEscape:
				e.build, e.nPicked = false, 0
				e.clear()
			case KeyA:
				if k.Ctrl && !e.build {
					e.all(m)
				}
			}
		}
	}
	e.clean(m)
	count := len(e.set)
	tri = nil
	if !e.build && count == 1 {
		tri = m.Triangles[e.sel]
	}

	drawPane := func(vx, vy, vw, vh float32) {
		e.begin(u, m, vx, vy, vw, vh)
		e.drawGrid(u)
		e.drawGhost(u)
		m.Lock()
		e.drawTriangles(u, m, e.set)
		half := e.nodeHalf(u)
		vertexIDs := m.OrderedNodeIDs()
		if clean {
			vertexIDs = nil // no vertex marks in Clean View
		}
		for _, id := range vertexIDs {
			if e.hide.effN[id] {
				continue
			}
			n := m.Nodes[id]
			sx, sy := e.px(n), e.py(n)
			if e.isPicked(id) {
				e.vertex(u, sx, sy, half, true)
			} else if sx > vx && sy > vy && sx < vx+vw && sy < vy+vh {
				e.vertex(u, sx, sy, half, false)
			}
		}
		m.Unlock()
		readout := "Mesh  |  Scale " + core.F2(e.vp.Scale)
		if e.build {
			readout = "New Face  |  pick vertex " + itoa(e.nPicked+1) + " of 3"
		} else if count > 1 {
			readout = itoa(count) + " faces selected"
		} else if count == 1 {
			readout = "Face " + itoa(e.sel)
		}
		mode := e.modeName() + e.hiddenText(true)
		if e.boxMode && !e.build {
			mode += "  |  Box Select"
		}
		e.end(u, mode, readout)
	}
	if quad {
		for i := 0; i < 4; i++ {
			if rects[i][2] <= 0 {
				continue
			}
			e.canvasView = a.quadPane(i, single)
			drawPane(rects[i][0], rects[i][1], rects[i][2], rects[i][3])
		}
		a.drawQuadFrame(rects[a.quadAct])
		e.canvasView = a.quadPane(a.quadAct, single)
	} else {
		drawPane(vx, vy, vw, vh)
	}
	if clean {
		return
	}

	// properties
	px := cx + cw - panelW
	bx, by, bw, bh := a.propsRegion(px, cy, panelW, ch, "Properties")
	defer a.propsEnd()
	if a.propsRailOn {
		return
	}
	if e.sel != e.lastSel || e.build != e.lastBuild {
		e.lastSel, e.lastBuild = e.sel, e.build
		u.focus = ""
	}
	off := u.BeginScroll("props-tris", bx, by, bw, bh)
	pad := u.dp(8)
	x, w := bx+pad, bw-2*pad
	y := by + pad - off
	start := y

	title := "Active Face"
	if e.build {
		title = "New Face"
	} else if count > 1 {
		title = "Selection"
	}
	switch {
	case e.build:
		a.panelSumFor("tris-active", "click 3 vertices", false)
	case count > 1:
		a.panelSumFor("tris-active", itoa(count)+" faces", false)
	case tri != nil:
		a.panelSumFor("tris-active", "#"+itoa(e.sel), true)
	default:
		a.panelSumFor("tris-active", "None selected", false)
	}
	capTx := "Corners run A, B, C counter-clockwise, so the face points toward you."
	capF := u.F(4, 12)
	capH := u.ParaHeight(capF, capTx, w-2*u.dp(panelPad), 1.3)
	bodyH := 3*u.dp(propFieldH) + u.dp(8) + capH
	if count > 0 {
		bodyH += u.dp(8) + u.dp(26)
	}
	y = a.panel("tris-active", title, x, y, w, bodyH, true, func(px, py, pw float32) {
		labels := [3]string{"A", "B", "C"}
		a.axisBlock(px, py, pw, 3)
		for i := 0; i < 3; i++ {
			id := "t" + itoa(i)
			switch {
			case e.build:
				if e.nPicked > i {
					e.fs[i] = itoa(e.picked[i])
				} else {
					e.fs[i] = ""
				}
			case count > 1:
				e.fs[i] = ""
			case tri != nil:
				if !u.Focused(id) {
					e.fs[i] = itoa(tri.IDs[i])
				}
			default:
				e.fs[i] = ""
			}
			valid := true
			if tri != nil {
				v, err := strconv.Atoi(strings.TrimSpace(e.fs[i]))
				valid = err == nil && m.Nodes[v] != nil
			}
			hint := "-"
			if e.build && e.nPicked == i {
				hint = "click a vertex"
			}
			if a.axisField(px, py, pw, i, 3, labels[i], id, &e.fs[i], TextOpts{Filter: DigitRune, Invalid: !valid, Hint: hint, Disabled: tri == nil}, th.Accent) && tri != nil {
				if v, err := strconv.Atoi(strings.TrimSpace(e.fs[i])); err == nil {
					m.CheckpointKey("field-"+id, u.In.Now)
					m.Lock()
					if t := m.Triangles[e.sel]; t != nil && m.Nodes[v] != nil {
						t.IDs[i] = v
						m.Touch()
					}
					m.Unlock()
				}
			}
		}
		py += 3*u.dp(propFieldH) + u.dp(8)
		u.Para(capF, capTx, px, py, pw, th.Muted, 1.3)
		py += capH + u.dp(8)
		if count > 0 {
			a.framePanelBtn("act-frame", px, py, pw, u.dp(26))
		}
	})
	y = a.partsPanel(x, y, w)
	y = a.refPanel(x, y, w)
	y = a.matPanel(x, y, w)
	y = a.toolPanels(x, y, w)
	tips := "Click a face to select it, then change its corner vertex numbers above.\n\nShift+click adds or removes a face. Shift+drag, or the Box Select button, selects every face inside a box. Ctrl+A selects all.\n\nNew Face: click three vertices, one after another, to create a face. Esc cancels.\n\nDelete removes the selected faces. Scroll to zoom, drag empty space to pan."
	tf := u.F(4, 12.5)
	th2 := u.ParaHeight(tf, tips, w-2*u.dp(panelPad), 1.4)
	y = a.panel("tris-tips", "Tips", x, y, w, th2, false, func(px, py, pw float32) {
		u.Para(tf, tips, px, py, pw, th.Muted, 1.4)
	})
	u.EndScroll("props-tris", bx, by, bw, bh, y-start+2*pad)
}
