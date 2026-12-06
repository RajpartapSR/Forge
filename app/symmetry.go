package app

import (
	"image"
	"strings"

	"forge/core"
)

// Live symmetry (Mesh > Symmetry, or the Symmetry panel in Vertices and Faces): while it is on, moving a vertex moves
// its twin across the mirror plane, and vertices on the plane stay on it. The work is core.Model.SymSync, run after
// every frame; this file is the panel, the plane line in the views and the Make Symmetric button.

// SetSymmetry switches live symmetry on or off.
func (a *App) SetSymmetry(on bool) {
	if on == a.sym.On {
		return
	}
	a.sym.On = on
	a.sym.Reset()
	if !on {
		a.showToast("Symmetry is off.", "", nil)
		return
	}
	a.M.SymSync(&a.sym) // find the twins now
	p, pl := a.sym.Pairs()
	n, _ := a.M.Counts()
	switch {
	case n == 0:
		a.showToast("Symmetry is on across "+axisLetter(a.sym.Axis)+" = "+core.F2(a.sym.About)+".", "", nil)
	case p == 0:
		a.showToast("Symmetry is on, but no vertex has a twin across "+axisLetter(a.sym.Axis)+" = "+core.F2(a.sym.About)+" yet. Use Keep low side or Keep high side to build one.", "", nil)
	default:
		a.showToast("Symmetry is on across "+axisLetter(a.sym.Axis)+" = "+core.F2(a.sym.About)+": "+plural(p, "pair", "pairs")+" of vertices and "+plural(pl, "vertex", "vertices")+" on the plane.", "", nil)
	}
}

// SymmetryOn says whether live symmetry is on. The preview tests use it.
func (a *App) SymmetryOn() bool { return a.sym.On }

// SetSymmetryAxis picks the axis the mirror plane cuts across (0 X, 1 Y, 2 Z).
func (a *App) SetSymmetryAxis(i int) {
	if i < 0 || i > 2 || i == a.sym.Axis {
		return
	}
	a.sym.Axis = i
	a.sym.Reset()
	if a.sym.On {
		a.M.SymSync(&a.sym)
	}
}

// SymmetryPairs is how many twin pairs live symmetry found. The preview tests use it.
func (a *App) SymmetryPairs() int { p, _ := a.sym.Pairs(); return p }

func (a *App) symPanel(px, py, pw float32, hasMesh bool, caption func(x, y, w float32, s string)) {
	u := a.UI
	th := u.Th
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	capH := u.dp(18)
	if i := u.Segments("sym-ax", px, py, pw, u.dp(toolBtnH), []string{"X", "Y", "Z"}, a.sym.Axis, true); i >= 0 {
		a.SetSymmetryAxis(i)
	}
	py += btn
	a.toolField(px, py, pw, "Plane at", "sym-at", &a.tin.symAt, false)
	if v, ok := core.ParseFloat(strings.TrimSpace(a.tin.symAt)); ok && v != a.sym.About {
		a.sym.About = v
		a.sym.Reset()
	}
	py += row
	status := "Off"
	if a.sym.On {
		p, pl := a.sym.Pairs()
		status = plural(p, "pair", "pairs") + ", " + itoa(pl) + " on the plane"
	}
	_ = th
	caption(px, py, pw, status)
	py += capH
	if i := a.btnRow("sym-mk", px, py, pw, []string{"Keep low side", "Keep high side"}, hasMesh); i >= 0 {
		a.toolMakeSymmetric(i == 1)
	}
	py += btn
}

func (a *App) toolMakeSymmetric(keepHigh bool) {
	about := a.sym.About
	added, removed := a.M.MakeSymmetric(a.sym.Axis, about, keepHigh, a.sym.Tol)
	if added == 0 && removed == 0 {
		a.showToast("Nothing to mirror: no vertices are on either side of the plane.", "", nil)
		return
	}
	a.nodes.clear()
	a.tris.clear()
	a.afterHistory()
	side := "low"
	if keepHigh {
		side = "high"
	}
	a.sym.Reset()
	a.showToast("Made the model symmetric from its "+side+" side across "+axisLetter(a.sym.Axis)+" = "+core.F2(about)+": added "+plural(added, "vertex", "vertices")+", removed "+plural(removed, "vertex", "vertices")+".", "Undo", a.undo)
}

// drawSymPlane draws the mirror plane as a dashed line in the flat views (the plane is edge-on when it cuts one of
// the two axes on screen).
func (cv *canvasView) drawSymPlane(u *UI, w, h float32) {
	c, th := u.C, u.Th
	vd := cv.vdef()
	t := maxi(1, int(u.Sc+0.5))
	dash := int(u.dp(7))
	col := th.Accent
	label := "Mirror " + axisLetter(cv.symAxis) + " = " + core.F2(cv.symAt)
	f := u.F(5, 12)
	switch cv.symAxis {
	case vd.h:
		x := round(cv.sx(cv.symAt))
		if float32(x) < cv.ox || float32(x) > cv.ox+w {
			return
		}
		for y := round(cv.oy); y < round(cv.oy+h); y += 2 * dash {
			c.FillRect(image.Rect(x, y, x+t, minInt(y+dash, round(cv.oy+h))), col)
		}
		c.Text(f, label, float32(x)+u.dp(6), cv.oy+h-u.dp(10), col)
	case vd.v:
		y := round(cv.sy(cv.symAt))
		if float32(y) < cv.oy || float32(y) > cv.oy+h {
			return
		}
		for x := round(cv.ox); x < round(cv.ox+w); x += 2 * dash {
			c.FillRect(image.Rect(x, y, minInt(x+dash, round(cv.ox+w)), y+t), col)
		}
		c.Text(f, label, cv.ox+u.dp(12), float32(y)-u.dp(6), col)
	default:
		c.Text(f, label+" (the plane faces you)", cv.ox+u.dp(12), cv.oy+h-u.dp(10), col)
	}
}
