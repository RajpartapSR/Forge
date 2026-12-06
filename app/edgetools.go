package app

import (
	"math"
	"sort"

	"forge/core"
)

// Edge tools (Mesh > Edge Tools and the Edge Tools panel), selection growing (Edit menu and the Selection panel) and
// the Measure panel. The work itself is in core/edges.go.

func (a *App) toolSubdivide() {
	tris := a.toolTris()
	if len(tris) == 0 {
		a.showToast("Select one or more faces to subdivide (in Faces, or all three corners in Vertices).", "", nil)
		return
	}
	made := a.M.Subdivide(tris)
	if len(made.Tris) == 0 {
		a.showToast("Nothing to subdivide.", "", nil)
		return
	}
	from := a.selFrom
	a.selectMade(made)
	a.selFrom = from
	a.showToast("Subdivided "+plural(len(tris), "face", "faces")+" into "+plural(len(made.Tris), "face", "faces")+". Faces next to them were cut to match.", "Undo", a.undo)
}

func (a *App) toolSplitEdge() {
	if a.selFrom == ScrTris || len(a.nodes.set) != 2 {
		a.showToast("Select exactly two vertices that share an edge in Vertices, then Split Edge.", "", nil)
		return
	}
	ids := a.nodes.set.ids()
	mid, ok := a.M.SplitEdge(ids[0], ids[1])
	if !ok {
		a.showToast("Those two vertices are not joined by a face.", "", nil)
		return
	}
	a.nodes.only(mid)
	a.tris.clear()
	a.showToast("Added a vertex in the middle of the edge. It is selected.", "Undo", a.undo)
}

func (a *App) toolFillHoles() {
	ids, whole := a.toolVerts()
	if len(ids) == 0 {
		a.showToast("Add some faces first.", "", nil)
		return
	}
	if whole {
		ids = nil
	}
	made, n := a.M.FillHoles(ids)
	if n == 0 {
		if whole {
			a.showToast("No holes found: every edge has a face on both sides.", "", nil)
		} else {
			a.showToast("No open rim has all its vertices selected. Select the vertices round a hole, or select nothing to fill every hole.", "", nil)
		}
		return
	}
	from := a.selFrom
	a.selectMade(made)
	a.selFrom = from
	a.showToast("Closed "+plural(n, "hole", "holes")+" with "+plural(len(made.Tris), "face", "faces")+".", "Undo", a.undo)
}

// growSelection, shrinkSelection and selectBoundary work on the vertices or the faces of the open editor.
func (a *App) growSelection(grow bool) {
	nodes, tris := a.editingParts()
	switch {
	case nodes:
		if len(a.nodes.set) == 0 {
			a.showToast("Select a vertex first.", "", nil)
			return
		}
		var ids []int
		if grow {
			ids = a.M.GrowNodes(a.nodes.set.ids())
		} else {
			ids = a.M.ShrinkNodes(a.nodes.set.ids())
		}
		a.nodes.clear()
		for _, id := range ids {
			if !a.nodes.hide.effN[id] {
				a.nodes.set[id] = true
				a.nodes.sel = id
			}
		}
	case tris:
		if len(a.tris.set) == 0 {
			a.showToast("Select a face first.", "", nil)
			return
		}
		var ids []int
		if grow {
			ids = a.M.GrowTris(a.tris.set.ids())
		} else {
			ids = a.M.ShrinkTris(a.tris.set.ids())
		}
		a.tris.clear()
		for _, id := range ids {
			if !a.nodes.hide.effT[id] {
				a.tris.set[id] = true
				a.tris.sel = id
			}
		}
	default:
		a.showToast("Open Vertices or Faces to select.", "", nil)
	}
}

func (a *App) selectBoundary() {
	nodes, tris := a.editingParts()
	if !nodes && !tris {
		a.showToast("Open Vertices or Faces to select.", "", nil)
		return
	}
	ids := a.M.BoundaryNodes()
	if len(ids) == 0 {
		a.showToast("The mesh has no open edges.", "", nil)
		return
	}
	if nodes {
		a.nodes.clear()
		for _, id := range ids {
			if !a.nodes.hide.effN[id] {
				a.nodes.set[id] = true
				a.nodes.sel = id
			}
		}
		return
	}
	// in Faces: the faces that touch an open edge
	edge := map[int]bool{}
	for _, id := range ids {
		edge[id] = true
	}
	a.tris.clear()
	a.M.Lock()
	for _, k := range a.M.OrderedTriIDs() {
		t := a.M.Triangles[k]
		if (edge[t.IDs[0]] || edge[t.IDs[1]] || edge[t.IDs[2]]) && !a.nodes.hide.effT[k] {
			a.tris.set[k] = true
			a.tris.sel = k
		}
	}
	a.M.Unlock()
}

// ---- Measure

type measureKey struct {
	rev  uint64
	scr  Screen
	sel  [3]int
	n    int
	same bool
}

// measureLines are the lines the Measure panel shows for what is selected.
func (a *App) measureLines() []string {
	m := a.M
	f := core.F2
	var out []string
	nodes, tris := a.editingParts()
	switch {
	case nodes && len(a.nodes.set) == 2:
		ids := a.nodes.set.ids()
		if d, delta, ok := m.Distance(ids[0], ids[1]); ok {
			out = append(out, "Distance  "+f(d), "dX "+f(abs32(delta[0]))+"   dY "+f(abs32(delta[1]))+"   dZ "+f(abs32(delta[2])))
		}
	case nodes && len(a.nodes.set) == 3:
		ids := a.nodes.set.ids()
		at := a.nodes.sel
		if !a.nodes.set[at] {
			at = ids[0]
		}
		var o []int
		for _, id := range ids {
			if id != at {
				o = append(o, id)
			}
		}
		if deg, ok := m.Angle(o[0], at, o[1]); ok {
			d1, _, _ := m.Distance(at, o[0])
			d2, _, _ := m.Distance(at, o[1])
			d3, _, _ := m.Distance(o[0], o[1])
			out = append(out, "Angle at vertex "+itoa(at)+"  "+f(float32(math.Round(float64(deg)*10)/10))+" deg", "Sides "+f(d1)+"  "+f(d2)+"  "+f(d3))
		}
	case nodes && len(a.nodes.set) > 3:
		ids := a.nodes.set.ids()
		if w, h, d, ok := m.Dimensions(ids); ok {
			out = append(out, plural(len(ids), "vertex", "vertices")+" selected", "Box  X "+f(w)+"   Y "+f(h)+"   Z "+f(d))
		}
	case tris && len(a.tris.set) > 0:
		ids := a.tris.set.ids()
		s := m.Surface(ids)
		out = append(out, plural(s.Faces, "face", "faces")+"  area "+f(s.Area))
		if len(ids) == 1 {
			m.Lock()
			if t := m.Triangles[ids[0]]; t != nil {
				var l [3]float32
				for i := 0; i < 3; i++ {
					na, nb := m.Nodes[t.IDs[i]], m.Nodes[t.IDs[(i+1)%3]]
					if na != nil && nb != nil {
						dx, dy, dz := float64(nb.X-na.X), float64(nb.Y-na.Y), float64(nb.Z-na.Z)
						l[i] = float32(math.Sqrt(dx*dx + dy*dy + dz*dz))
					}
				}
				out = append(out, "Edges "+f(l[0])+"  "+f(l[1])+"  "+f(l[2]))
			}
			m.Unlock()
		}
	}
	if len(out) == 0 {
		switch {
		case nodes:
			out = append(out, "Select two vertices for a distance,", "or three for an angle.")
		case tris:
			out = append(out, "Select faces to measure their area.")
		default:
			out = append(out, "Open Vertices or Faces to measure.")
		}
	}
	return append(out, a.meshTotals())
}

// meshTotals is the line about the whole mesh, worked out again only when the mesh changes.
func (a *App) meshTotals() string {
	if a.mtRev != a.M.Rev() || a.mtText == "" {
		s := a.M.Surface(nil)
		a.mtRev = a.M.Rev()
		switch {
		case s.Faces == 0:
			a.mtText = "Whole mesh: no faces yet"
		case s.Closed:
			a.mtText = "Whole mesh  area " + core.F2(s.Area) + "  volume " + core.F2(s.Volume)
		default:
			a.mtText = "Whole mesh  area " + core.F2(s.Area) + " (open)"
		}
	}
	return a.mtText
}

// MeasureLines is what the Measure panel shows. The preview tests use it.
func (a *App) MeasureLines() []string { return a.measureLines() }

func (a *App) measurePanel(x, y, w float32, caption func(x, y, w float32, s string)) float32 {
	u := a.UI
	lines := a.measureLines()
	h := float32(len(lines))*u.dp(19) + u.dp(2)
	return a.panel("tool-measure", "Measure", x, y, w, h, false, func(px, py, pw float32) {
		for i, ln := range lines {
			col := u.Th.Text
			if i == len(lines)-1 {
				col = u.Th.Muted
			}
			cf := u.F(4, 12.5)
			u.Text(cf, cf.Fit(ln, pw), px, py+cf.Ascent, col)
			py += u.dp(19)
		}
	})
}

// MeasureOpen says whether the Measure panel is open (the viewport then draws the measuring line).
func (a *App) MeasureOpen() bool { return *a.panelState("tool-measure", false) }

// drawMeasure draws a line between the two selected vertices with the distance beside it.
func (cv *canvasView) drawMeasure(u *UI, m *core.Model, set pickSet) {
	if len(set) != 2 {
		return
	}
	ids := make([]int, 0, 2)
	for id := range set {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	na, nb := m.Nodes[ids[0]], m.Nodes[ids[1]]
	if na == nil || nb == nil {
		return
	}
	x0, y0, x1, y1 := cv.px(na), cv.py(na), cv.px(nb), cv.py(nb)
	th := u.Th
	u.C.Line(x0, y0, x1, y1, u.dp(1.5), th.Helper)
	dx, dy, dz := float64(nb.X-na.X), float64(nb.Y-na.Y), float64(nb.Z-na.Z)
	s := core.F2(float32(math.Sqrt(dx*dx + dy*dy + dz*dz)))
	f := u.F(5, 12.5)
	w := f.Width(s) + u.dp(12)
	mx, my := (x0+x1)/2, (y0+y1)/2
	u.C.FillRoundRect(mx-w/2, my-u.dp(10), w, u.dp(20), u.dp(5), th.Dialog)
	u.C.FillRoundRect(mx-w/2+1, my-u.dp(10)+1, w-2, u.dp(18), u.dp(4), th.Card)
	u.C.Text(f, s, mx-w/2+u.dp(6), my+(f.Ascent-f.Descent)/2, th.Helper)
}
