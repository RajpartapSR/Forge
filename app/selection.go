package app

import (
	"sort"
	"time"

	"forge/core"
)

// pickSet is a set of selected vertex or face numbers.
type pickSet map[int]bool

func (p pickSet) ids() []int {
	out := make([]int, 0, len(p))
	for id := range p {
		out = append(out, id)
	}
	sort.Ints(out)
	return out
}

// drawBox paints the selection box while one is being dragged.
func (cv *canvasView) drawBox(u *UI) {
	if !cv.boxing || !cv.boxMoved {
		return
	}
	in, c, th := u.In, u.C, u.Th
	x0, y0 := minf(cv.pressX, in.MX), minf(cv.pressY, in.MY)
	x1, y1 := maxf(cv.pressX, in.MX), maxf(cv.pressY, in.MY)
	c.FillRectF(x0, y0, x1-x0, y1-y0, th.Helper.WithAlpha(0x2a))
	t := float32(maxi(1, int(u.Sc+0.5)))
	c.FillRectF(x0, y0, x1-x0, t, th.Helper)
	c.FillRectF(x0, y1-t, x1-x0, t, th.Helper)
	c.FillRectF(x0, y0, t, y1-y0, th.Helper)
	c.FillRectF(x1-t, y0, t, y1-y0, th.Helper)
	u.Wake(16 * time.Millisecond)
}

// nodesIn lists the vertices whose screen position is inside the box.
func (cv *canvasView) nodesIn(m *core.Model, x0, y0, x1, y1 float32) []int {
	m.Lock()
	defer m.Unlock()
	var out []int
	for _, id := range m.OrderedNodeIDs() {
		if cv.hide.effN[id] {
			continue
		}
		n := m.Nodes[id]
		sx, sy := cv.px(n), cv.py(n)
		if sx >= x0 && sx <= x1 && sy >= y0 && sy <= y1 {
			out = append(out, id)
		}
	}
	return out
}

// trisIn lists the faces whose middle is inside the box.
func (cv *canvasView) trisIn(m *core.Model, x0, y0, x1, y1 float32) []int {
	m.Lock()
	defer m.Unlock()
	var out []int
	for _, id := range m.OrderedTriIDs() {
		if cv.hide.effT[id] {
			continue
		}
		t := m.Triangles[id]
		a, b, c := m.Nodes[t.IDs[0]], m.Nodes[t.IDs[1]], m.Nodes[t.IDs[2]]
		if a == nil || b == nil || c == nil {
			continue
		}
		ah, av := cv.hv(a)
		bh, bv := cv.hv(b)
		ch, cvv := cv.hv(c)
		sx, sy := cv.sx((ah+bh+ch)/3), cv.sy((av+bv+cvv)/3)
		if sx >= x0 && sx <= x1 && sy >= y0 && sy <= y1 {
			out = append(out, id)
		}
	}
	return out
}

// ---- Edit menu: Select All / Deselect / Invert Selection, for whichever editor is open.

func (a *App) selectAll() {
	switch a.scr {
	case ScrNodes:
		a.nodes.all(a.M)
	case ScrTris:
		if !a.tris.build {
			a.tris.all(a.M)
		}
	case ScrUV:
		a.uv.selectAll(a.M)
	default:
		a.showToast("Open Vertices or Faces to select.", "", nil)
	}
}

func (a *App) deselect() {
	switch a.scr {
	case ScrNodes:
		a.nodes.clear()
	case ScrTris:
		a.tris.clear()
	case ScrUV:
		a.uv.sel = map[core.UVRef]bool{}
	}
}

func (a *App) invertSelection() {
	switch a.scr {
	case ScrNodes:
		a.nodes.invert(a.M)
	case ScrTris:
		if !a.tris.build {
			a.tris.invert(a.M)
		}
	default:
		a.showToast("Open Vertices or Faces to select.", "", nil)
	}
}
