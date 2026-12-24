package app

import (
	"image"
	"math"
	"strings"

	"forge/core"
	"forge/gfx"
)

type nodesEditor struct {
	*canvasView
	sel          int // the active vertex (the last one picked)
	set          pickSet
	grab         int // the vertex being dragged
	xs, ys, zs   string
	dragX, dragY float32
	lastSel      int
	snapMesh     bool       // drags snap to vertices and edges (Ctrl flips this while dragging)
	snap         snapHit    // where the dragged vertex is snapping to right now
	dragOrig     [3]float32 // the grabbed vertex where the drag began
	dragH0       float32    // and its place on the two axes on screen
	dragV0       float32
	prop         bool         // proportional editing: nearby vertices follow a dragged selection
	propRadius   string       // how far the influence reaches, as typed
	propFalloff  core.Falloff // how the influence fades
	propIDs      []int        // the vertices that follow the current drag
	propW        []float32    // and how much of the move each one takes
	propR        float32      // the radius the current drag uses
	place        bool         // the Place tool is on: a click on empty space puts a vertex right there
	ckPending    bool         // the drag in progress has not taken its undo step yet
	placedID     int          // the vertex the press in progress has just placed (-1 when it has not)
}

func newNodesEditor() *nodesEditor {
	return &nodesEditor{canvasView: newCanvasView(), sel: -1, lastSel: -2, set: pickSet{}, propRadius: "", placedID: -1}
}

func (e *nodesEditor) reset() {
	e.clear()
	e.fit = true
}

// ---- the selection

func (e *nodesEditor) clear() { e.sel, e.set = -1, pickSet{} }

func (e *nodesEditor) only(id int) { e.sel, e.set = id, pickSet{id: true} }

func (e *nodesEditor) toggle(id int) {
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

func (e *nodesEditor) all(m *core.Model) {
	e.clear()
	for _, id := range m.SortedNodeIDs() {
		if e.hide.effN[id] {
			continue
		}
		e.set[id] = true
		e.sel = id
	}
}

func (e *nodesEditor) invert(m *core.Model) {
	next := pickSet{}
	e.sel = -1
	for _, id := range m.SortedNodeIDs() {
		if !e.set[id] && !e.hide.effN[id] {
			next[id] = true
			e.sel = id
		}
	}
	e.set = next
}

// clean forgets selected vertices that no longer exist (deleted, or gone after an undo).
func (e *nodesEditor) clean(m *core.Model) {
	m.Lock()
	for id := range e.set {
		if m.Nodes[id] == nil || e.hide.effN[id] {
			delete(e.set, id)
		}
	}
	if !e.set[e.sel] {
		e.sel = -1
		for id := range e.set {
			if id > e.sel {
				e.sel = id // the same one every time
			}
		}
	}
	m.Unlock()
}

// setAxis sets the X (0), Y (1) or Z (2) value of the selection: of the one vertex, or of the middle of several.
func (e *nodesEditor) setAxis(m *core.Model, axis int, v float32) {
	ids := e.set.ids()
	if len(ids) == 1 {
		m.Lock()
		if n := m.Nodes[ids[0]]; n != nil {
			v = core.ClampCoord(v)
			switch axis {
			case 0:
				n.X = v
			case 1:
				n.Y = v
			default:
				n.Z = v
			}
			m.Touch()
		}
		m.Unlock()
		return
	}
	x, y, z, ok := m.Median(ids)
	if !ok {
		return
	}
	d := [3]float32{}
	d[axis] = v - [3]float32{x, y, z}[axis]
	m.MoveNodes(ids, d[0], d[1], d[2])
}

func (a *App) deleteSelectedNodes() {
	if len(a.nodes.set) == 0 {
		return
	}
	ids := a.nodes.set.ids()
	if a.sym.On {
		ids = a.M.SymTwins(&a.sym, ids) // the other side goes too
	}
	a.M.RemoveNodes(ids)
	a.nodes.clear()
}

func (a *App) drawNodes(cx, cy, cw, ch float32) {
	u, th, m, e := a.UI, a.UI.Th, a.M, a.nodes
	a.selFrom = ScrNodes
	if u.focus == "" && !u.blocked() {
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
	vertsOff := a.vertsHidden() && !clean
	if vertsOff {
		e.clear() // the dots are gone, so nothing stays selected
	}
	a.refreshHide()
	if u.focus == "" && !u.blocked() && !clean {
		a.hideKeys(u.In)
	}
	gap := u.dp(seamGap)
	panelW := a.propsPanelW(cx, cy, cw, ch, u.dp(290+propRailW), !clean)
	rx, rw := cx, cw-panelW-gap // viewport region
	if clean {
		rw = cw // no side panel in Clean View
	}
	var vx, vy, vw, vh float32

	// viewport header (measured first: on a narrow window the buttons continue on a second row)
	header := func(hb *hbar) {
		a.modeSwitch(hb)
		hb.sep()
		if clean { // view-only: just the ways of looking at the model
			a.viewButtons(hb, "n")
			a.displayButtons(hb, "n")
			hb.sep()
			hb.segIcons(2)
			if hb.button("n-frame", "Frame All", IconFrame, false, true) {
				e.fit = true
			}
			a.cleanButton(hb, "n")
			hb.segEnd()
			return
		}
		hb.segBeginIcon("Add", "Place", "Delete")
		if hb.button("n-add", "Add", IconAdd, false, !vertsOff) {
			cv := e.canvasView
			if quad { // in the pane you are working in
				cv = a.quadPane(a.quadAct, single)
			}
			px, py, pz := cv.place(cv.wx(cv.ox+cv.vp.Width*cv.sc/2), cv.wy(cv.oy+cv.vp.Height*cv.sc/2))
			e.only(m.AddNode(px, py, pz, "def"))
		}
		if hb.button("n-place", "Place", IconPlace, e.place, !vertsOff) {
			e.place = !e.place
		}
		if hb.button("n-rem", "Delete", IconTrash, false, len(e.set) > 0) {
			a.deleteSelectedNodes()
		}
		hb.segEnd()
		hb.sep()
		if !quad {
			a.viewButtons(hb, "n")
		}
		a.displayButtons(hb, "n")
		hb.sep()
		hb.segIcons(4)
		if hb.button("n-box", "Box Select", IconBox, e.boxMode, true) {
			e.boxMode = !e.boxMode
		}
		if hb.button("n-grid", "Grid Snap", IconGrid, e.grid && e.view != orbitView, e.view != orbitView) {
			e.grid = !e.grid
		}
		if hb.button("n-snap", "Mesh Snap", IconMagnet, e.snapMesh, true) {
			e.snapMesh = !e.snapMesh
		}
		if hb.button("n-prop", "Proportional", IconProp, e.prop, true) {
			e.prop = !e.prop
		}
		hb.segEnd()
		hb.segIcons(4)
		if hb.button("n-frame", "Frame All", IconFrame, false, true) {
			e.fit = true
			for _, p := range a.quadPanes {
				if p != nil {
					p.fit = true
				}
			}
		}
		if hb.button("n-quad", "Quad View", IconQuad, a.quad, true) {
			a.SetQuadView(!a.quad)
		}
		a.vertsButton(hb, "n")
		a.cleanButton(hb, "n")
		hb.segEnd()
	}
	dry := u.dryHeader(rx, cy, rw)
	header(dry)
	hrows := dry.rows()
	hh := u.dp(headerH) * float32(hrows)
	vx, vy, vw, vh = rx, cy+hh, rw, ch-hh
	e.clean(m)
	header(u.beginHeaderRows(rx, cy, rw, hrows))

	// canvas input
	hk := &canvasHooks{
		startDrag: func(mx, my float32) bool {
			e.placedID, e.ckPending = -1, false
			if e.place {
				// Place tool: a press on a vertex takes it, a press anywhere else puts a new vertex there and takes that
				if id := e.nearestNodeWithin(u, m, mx, my, u.dp(7)); id >= 0 {
					if !e.set[id] {
						e.only(id)
					}
				} else {
					e.placedID = e.placeAt(u, m, mx, my)
					e.only(e.placedID)
				}
			}
			r := u.dp(18)
			best, bd := -1, r*r
			m.Lock()
			for id := range e.set {
				if n := m.Nodes[id]; n != nil {
					dx, dy := e.px(n)-mx, e.py(n)-my
					if d := dx*dx + dy*dy; d < bd {
						best, bd = id, d
					}
				}
			}
			if n := m.Nodes[best]; n != nil {
				e.dragX, e.dragY = e.hv(n)
				e.dragH0, e.dragV0 = e.dragX, e.dragY
				e.dragOrig = [3]float32{n.X, n.Y, n.Z}
			}
			e.snap = snapHit{}
			m.Unlock()
			if best < 0 {
				return false
			}
			e.grab = best
			e.propIDs, e.propW, e.propR = nil, nil, 0
			if r, ok := e.propRadiusValue(m); ok && e.prop {
				e.propIDs, e.propW = m.Influence(e.set.ids(), r, e.propFalloff, e.hide.effN)
				e.propR = r
			}
			// the undo step is taken when the vertices really start to move (a plain click makes none); a vertex that
			// was just placed is one step with the move that follows it
			e.ckPending = e.placedID < 0
			return true
		},
		dragBy: func(dx, dy float32) {
			if e.ckPending {
				e.ckPending = false
				m.CheckpointNodes(append(e.set.ids(), e.propIDs...))
			}
			e.dragX += dx
			e.dragY += dy
			x, y := e.dragX, e.dragY
			if e.grid && e.view != orbitView {
				st := e.vp.GridStep()
				x, y = Snap(x, st), Snap(y, st)
			}
			// where the vertex would be if it simply followed the mouse, measured from where the drag began
			ddx, ddy, ddz := e.delta(x-e.dragH0, y-e.dragV0)
			want := [3]float32{e.dragOrig[0] + ddx, e.dragOrig[1] + ddy, e.dragOrig[2] + ddz}
			e.snap = snapHit{}
			if e.snapMesh != u.In.Ctrl {
				project := func(n *core.DataNode) (float32, float32) { return e.px(n), e.py(n) }
				skip := e.set
				if len(e.propIDs) > 0 { // vertices that follow the drag are not targets either
					skip = pickSet{}
					for id := range e.set {
						skip[id] = true
					}
					for _, id := range e.propIDs {
						skip[id] = true
					}
				}
				if hit := findSnap(m, project, skip, e.hide, u.In.MX, u.In.MY, u.dp(14)); hit.kind != snapNone {
					e.snap, want = hit, hit.pos
				}
			}
			m.Lock()
			g := m.Nodes[e.grab]
			var cur [3]float32
			if g != nil {
				cur = [3]float32{g.X, g.Y, g.Z}
			}
			m.Unlock()
			if g != nil && want != cur {
				m.MoveNodes(e.set.ids(), want[0]-cur[0], want[1]-cur[1], want[2]-cur[2])
				if len(e.propIDs) > 0 {
					m.MoveNodesWeighted(e.propIDs, e.propW, want[0]-cur[0], want[1]-cur[1], want[2]-cur[2])
				}
			}
		},
		endDrag: func() {
			e.snap, e.propIDs, e.propW = snapHit{}, nil, nil
			if e.dragMoved {
				e.placedID = -1
			}
		},
		tap: func(mx, my float32) {
			if e.placedID >= 0 { // the press that put the vertex there is not also a pick
				e.placedID = -1
				return
			}
			id := e.nearestNode(u, m, mx, my)
			switch {
			case id >= 0 && u.In.Shift:
				e.toggle(id)
			case id >= 0:
				e.only(id)
			case !u.In.Shift:
				e.clear()
			}
		},
		box: func(x0, y0, x1, y1 float32, add bool) {
			if !add {
				e.clear()
			}
			for _, id := range e.nodesIn(m, x0, y0, x1, y1) {
				e.set[id] = true
				e.sel = id
			}
		},
	}
	if clean || vertsOff {
		hk = nil // view-only: a click or drag only moves the view
	}
	var rects [4][4]float32
	if quad {
		if single.fit { // Frame All, or a new model, was asked for while the panes are showing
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
			e.interact(u, "cv-nodes-q"+itoa(i), rects[i][0], rects[i][1], rects[i][2], rects[i][3], hk)
			if e.pressing && a.quadAct != i {
				a.quadAct, a.view = i, i
			}
		}
		e.canvasView = a.quadPane(a.quadAct, single)
	} else {
		e.interact(u, "cv-nodes", vx, vy, vw, vh, hk)
	}

	// keyboard shortcuts
	if u.focus == "" && !u.blocked() && !clean {
		for _, k := range u.In.Keys {
			if a.keyIs(k, "prop") {
				e.prop = !e.prop
				continue
			}
			if a.keyIs(k, "place") && !vertsOff {
				e.place = !e.place
				continue
			}
			if quad && a.keyIs(k, "maximize") {
				a.quadMax = !a.quadMax
				continue
			}
			switch k.Key {
			case KeyDelete, KeyBackspace:
				a.deleteSelectedNodes()
			case KeyEscape:
				e.place = false
				e.clear()
			case KeyA:
				if k.Ctrl {
					e.all(m)
				}
			case KeyLeft, KeyRight, KeyUp, KeyDown:
				if len(e.set) > 0 {
					st := float32(1)
					if e.grid {
						st = e.vp.GridStep()
					}
					if k.Shift {
						st *= 10
					}
					var dx, dy float32
					switch k.Key {
					case KeyLeft:
						dx = -st
					case KeyRight:
						dx = st
					case KeyUp:
						dy = st
					case KeyDown:
						dy = -st
					}
					m.CheckpointKey("nudge", u.In.Now)
					ddx, ddy, ddz := e.delta(dx, dy)
					m.MoveNodes(e.set.ids(), ddx, ddy, ddz)
				}
			}
		}
	}
	e.clean(m)
	n := m.Nodes[e.sel]
	count := len(e.set)

	// draw the model
	drawPane := func(vx, vy, vw, vh float32) {
		e.begin(u, m, vx, vy, vw, vh)
		e.drawGrid(u)
		e.drawGhost(u)
		e.drawGuides(u, m)
		m.Lock()
		e.drawTriangles(u, m, nil)
		half := e.nodeHalf(u)
		order := m.OrderedNodeIDs() // a fixed order, so vertices that overlap look the same in every frame
		if clean || vertsOff {
			order = nil // no vertex marks in Clean View, or while they are hidden
		}
		for _, id := range order {
			if e.set[id] || e.hide.effN[id] {
				continue
			}
			nd := m.Nodes[id]
			sx, sy := e.px(nd), e.py(nd)
			if sx > vx && sy > vy && sx < vx+vw && sy < vy+vh {
				e.vertex(u, sx, sy, half, false)
			}
		}
		if len(e.set) > 0 {
			for _, id := range order {
				if e.set[id] {
					e.vertex(u, e.px(m.Nodes[id]), e.py(m.Nodes[id]), half, true)
				}
			}
		}
		if !clean {
			e.drawPins(u, m, a.cl.d.pins)
		}
		if e.place && !clean && !vertsOff {
			e.drawPlaceMark(u, vx, vy, vw, vh)
		}
		if e.prop && e.nodeDrag && e.propR > 0 && !clean {
			if g := m.Nodes[e.grab]; g != nil { // a ring as wide as the influence, round the vertex you hold
				cx, cy := e.px(g), e.py(g)
				h, _ := e.hv(g)
				rr := e.sx(h+e.propR) - e.sx(h)
				if rr < 0 {
					rr = -rr
				}
				ringCol := th.Helper.WithAlpha(0xa0)
				const segs = 64
				for i := 0; i < segs; i++ {
					a0, a1 := float64(i)*2*math.Pi/segs, float64(i+1)*2*math.Pi/segs
					u.C.LineFast(cx+rr*float32(math.Cos(a0)), cy+rr*float32(math.Sin(a0)), cx+rr*float32(math.Cos(a1)), cy+rr*float32(math.Sin(a1)), ringCol)
				}
			}
		}
		if !clean && a.MeasureOpen() {
			e.drawMeasure(u, m, e.set)
		}
		if h := e.snap; h.kind != snapNone && e.nodeDrag && !clean {
			c := u.C
			c.FillCircle(h.sx, h.sy, u.dp(9), th.Helper.WithAlpha(0x55))
			if h.kind == snapVertex {
				c.FillCircle(h.sx, h.sy, u.dp(5), th.Helper)
			} else {
				c.FillRect(image.Rect(round(h.sx-u.dp(4)), round(h.sy-u.dp(4)), round(h.sx+u.dp(4)), round(h.sy+u.dp(4))), th.Helper)
			}
		}
		readout := "Mesh  |  Scale " + core.F2(e.vp.Scale)
		switch {
		case count > 1:
			readout = itoa(count) + " vertices selected"
		case n != nil:
			hh, vv := e.hv(n)
			readout = "Vertex " + itoa(e.sel) + "  |  " + axisNames[e.vdef().h] + " " + core.F2(hh) + "   " + axisNames[e.vdef().v] + " " + core.F2(vv)
		}
		m.Unlock()
		mode := e.modeName() + e.hiddenText(false)
		if e.boxMode {
			mode += "  |  Box Select"
		}
		if e.prop {
			mode += "  |  Proportional"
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
	if e.sel != e.lastSel {
		e.lastSel = e.sel
		u.focus = ""
	}
	off := u.BeginScroll("props-nodes", bx, by, bw, bh)
	pad := u.dp(8)
	x, w := bx+pad, bw-2*pad
	y := by + pad - off
	start := y

	field := func(px, py, pw float32, i int, id, label string, val *string, get float32, axis int, bar gfx.Color) {
		if count > 0 && !u.Focused(id) {
			*val = core.FormatFloat(get)
		}
		if count == 0 {
			*val = ""
		}
		inv := count > 0 && !core.IsNumber(*val)
		if a.axisField(px, py, pw, i, 3, label, id, val, TextOpts{Filter: NumberRune, Invalid: inv, Hint: "-", Disabled: count == 0}, bar) && count > 0 {
			if v, ok := core.ParseFloat(*val); ok {
				m.CheckpointKey("field-"+id, u.In.Now)
				e.setAxis(m, axis, v)
			}
		}
	}
	var gx, gy, gz float32
	switch {
	case count > 1:
		gx, gy, gz, _ = m.Median(e.set.ids())
	case n != nil:
		gx, gy, gz = n.X, n.Y, n.Z
	}
	title, pre := "Active Vertex", ""
	_ = pre
	if count > 1 {
		title, pre = "Selection (median)", "Median "
	}
	switch {
	case count > 1:
		a.panelSumFor("nodes-active", itoa(count)+" vertices", false)
	case n != nil:
		a.panelSumFor("nodes-active", "#"+itoa(e.sel), true)
	default:
		a.panelSumFor("nodes-active", "None selected", false)
	}
	y = a.panel("nodes-active", title, x, y, w, 3*u.dp(propFieldH)+u.dp(8)+u.dp(26), true, func(px, py, pw float32) {
		rh := a.axisBlock(px, py, pw, 3)
		_ = rh
		field(px, py, pw, 0, "nx", "X", &e.xs, gx, 0, th.AxisX)
		field(px, py, pw, 1, "ny", "Y", &e.ys, gy, 1, th.AxisY)
		zl := "Z"
		field(px, py, pw, 2, "nz", zl, &e.zs, gz, 2, th.AxisZ)
		py += 3*u.dp(propFieldH) + u.dp(8)
		a.nudgeHint(px, py, pw, count > 0)
	})
	y = a.partsPanel(x, y, w)
	y = a.proportionalPanel(x, y, w)
	y = a.refPanel(x, y, w)
	y = a.matPanel(x, y, w)
	y = a.toolPanels(x, y, w)
	tips := "Click a vertex to select it, then drag it, nudge it with the arrow keys (Shift = 10x) or type exact values above.\n\nShift+click adds or removes a vertex. Shift+drag, or the Box Select button, draws a selection box. Ctrl+A selects everything. Several selected vertices move together.\n\nDrag empty space or hold the right mouse button to pan. Scroll to zoom.\n\nGrid Snap makes dragged and nudged vertices land on the grid. Mesh Snap (the magnet) makes a dragged vertex jump onto nearby vertices and edges. Ctrl flips it while you drag.\n\nProportional (key O) makes vertices near a dragged one follow it with a falloff.\n\nPlace (key P): click anywhere to put a vertex right there. Hide Vertices (key V) hides the dots."
	tf := u.F(4, 12.5)
	th2 := u.ParaHeight(tf, tips, w-2*u.dp(panelPad), 1.4)
	y = a.panel("nodes-tips", "Tips", x, y, w, th2, false, func(px, py, pw float32) {
		u.Para(tf, tips, px, py, pw, th.Muted, 1.4)
	})
	u.EndScroll("props-nodes", bx, by, bw, bh, y-start+2*pad)
}

// propRadiusValue is the influence radius: what was typed, or (when the box is empty) a fifth of the mesh's
// longest side, so that it reaches the neighbors whatever size the model is.
func (e *nodesEditor) propRadiusValue(m *core.Model) (float32, bool) {
	if strings.TrimSpace(e.propRadius) == "" {
		m.Lock()
		ids := m.SortedNodeIDs()
		m.Unlock()
		w, h, d, ok := m.Dimensions(ids)
		if !ok {
			return 10, true
		}
		long := maxf(w, maxf(h, d))
		if long <= 0 {
			return 10, true
		}
		return long / 5, true
	}
	if !core.IsNumber(e.propRadius) {
		return 0, false
	}
	r := core.Parse(e.propRadius)
	return r, r > 0
}

// placeAt puts a new vertex where the pointer is, as the Place tool does: on the grid when Grid Snap is on, on a nearby
// vertex or edge when Mesh Snap is on (Ctrl flips it), and at depth zero (in the Orbit view: on the plane through the
// center that faces the camera). It costs the same on a model of any size, and is a single undo step.
func (e *nodesEditor) placeAt(u *UI, m *core.Model, mx, my float32) int {
	h, v := e.wx(mx), e.wy(my)
	if e.grid && e.view != orbitView {
		st := e.vp.GridStep()
		h, v = Snap(h, st), Snap(v, st)
	}
	x, y, z := e.place2(h, v)
	if e.snapMesh != u.In.Ctrl {
		project := func(n *core.DataNode) (float32, float32) { return e.px(n), e.py(n) }
		if hit := findSnap(m, project, pickSet{}, e.hide, mx, my, u.dp(14)); hit.kind != snapNone {
			x, y, z = hit.pos[0], hit.pos[1], hit.pos[2]
		}
	}
	return m.AddNode(x, y, z, "def")
}

// place2 turns a point on screen into a point in the model (see canvasView.place; the field called place is the tool).
func (e *nodesEditor) place2(h, v float32) (x, y, z float32) { return e.canvasView.place(h, v) }

// drawPlaceMark draws a small cross where the Place tool would put a vertex, while the pointer is over this pane.
func (e *nodesEditor) drawPlaceMark(u *UI, vx, vy, vw, vh float32) {
	in := u.In
	if in.MX < vx || in.MY < vy || in.MX > vx+vw || in.MY > vy+vh || !u.Over(vx, vy, vw, vh) || (u.active != "" && !e.pressing) {
		return
	}
	sx, sy := in.MX, in.MY
	if e.grid && e.view != orbitView {
		st := e.vp.GridStep()
		sx, sy = e.sx(Snap(e.wx(in.MX), st)), e.sy(Snap(e.wy(in.MY), st))
	}
	c, col := u.C, u.Th.Helper
	arm, t := u.dp(5), float32(maxi(1, int(u.Sc+0.5)))
	c.FillRectF(sx-arm, sy-t/2, 2*arm, t, col)
	c.FillRectF(sx-t/2, sy-arm, t, 2*arm, col)
}
