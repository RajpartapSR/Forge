package app

import "forge/gfx"

// Quad View (Vertices > Quad View, or Tab to enlarge one pane): the editor shows Top, Front, Side and Orbit together.
// Each pane is its own canvasView with its own zoom and pan; they share the selection, the hidden parts, the pictures
// and the tool switches. While a pane is being handled nodesEditor.canvasView points at it, so the editing code
// that works on "the view" needs no change.

var IconQuad = fill("M3,3h8v8H3V3zM13,3h8v8h-8V3zM3,13h8v8H3v-8zM13,13h8v8h-8v-8z")

var _ *gfx.Icon = IconQuad

// QuadView says whether the four-pane layout is on. The preview tests use it.
func (a *App) QuadView() bool { return a.quad }

// SetQuadView switches the four-pane layout on or off.
func (a *App) SetQuadView(on bool) {
	if a.quad == on {
		return
	}
	a.quad = on
	a.quadMax = false
	if on {
		a.quadAct = a.view
		for _, p := range a.quadPanes {
			if p != nil {
				p.fit = true
			}
		}
	}
}

// QuadActive is the pane that keys and tools act on: 0 Top, 1 Front, 2 Side, 3 Orbit. QuadMaximized says whether
// it fills the whole area. The preview tests use them.
func (a *App) QuadActive() int     { return a.quadAct }
func (a *App) QuadMaximized() bool { return a.quadMax }

// quadPane is the pane for view i, created when first needed and set up like the single view.
func (a *App) quadPane(i int, single *canvasView) *canvasView {
	p := a.quadPanes[i]
	if p == nil {
		p = newCanvasView()
		p.view = i
		p.fit = true
		if i == orbitView {
			p.cam = single.cam // the same camera angle as the single Orbit view
		}
		a.quadPanes[i] = p
	}
	p.hide, p.refs, p.tex, p.look = single.hide, single.refs, single.tex, single.look
	p.grid, p.boxMode, p.depthSort = single.grid, single.boxMode, single.depthSort
	p.symOn, p.symAxis, p.symAt = single.symOn, single.symAxis, single.symAt
	p.ghost, p.ghostName = single.ghost, single.ghostName
	if i == orbitView {
		p.cam = single.cam
	}
	return p
}

// quadRects are the four pane rectangles (x, y, w, h) in a region, in the order Top, Front, Side, Orbit; with a
// pane maximized the other three are empty.
func (a *App) quadRects(x, y, w, h float32) (r [4][4]float32) {
	gap := a.UI.dp(2)
	if a.quadMax {
		r[a.quadAct] = [4]float32{x, y, w, h}
		return r
	}
	pw, ph := (w-gap)/2, (h-gap)/2
	for i := 0; i < 4; i++ {
		col, row := float32(i%2), float32(i/2)
		r[i] = [4]float32{x + col*(pw+gap), y + row*(ph+gap), pw, ph}
	}
	return r
}

// drawQuadFrame marks the active pane with a thin accent border.
func (a *App) drawQuadFrame(r [4]float32) {
	if a.quadMax {
		return
	}
	u, c := a.UI, a.UI.C
	t := float32(maxi(1, int(u.Sc+0.5)))
	col := u.Th.Accent
	c.FillRectF(r[0], r[1], r[2], t, col)
	c.FillRectF(r[0], r[1]+r[3]-t, r[2], t, col)
	c.FillRectF(r[0], r[1], t, r[3], col)
	c.FillRectF(r[0]+r[2]-t, r[1], t, r[3], col)
}

// QuadNodeScreenPos is where a vertex is on screen in one pane. The preview tests use it.
func (a *App) QuadNodeScreenPos(pane, id int) (x, y float32, ok bool) {
	a.M.Lock()
	defer a.M.Unlock()
	n := a.M.Nodes[id]
	p := a.quadPanes[pane]
	if n == nil || p == nil {
		return 0, 0, false
	}
	return p.px(n), p.py(n), true
}
