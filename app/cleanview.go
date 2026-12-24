package app

import (
	"math"

	"forge/gfx"
)

// Clean View shows only the model: no vertex squares, no triangle lines, no grid, axes, gizmo or reference picture,
// and no side panel. Faces are lit from a light that sits a little above and to the left of the camera, so the shape
// still reads without its edges. The editors become view-only (zoom, pan and orbit still work), because a selection
// you cannot see must not be changed by a stray key press. Painting stays possible on the Paint screen.

// viewLook is the look of the viewports, shared by the Vertices, Faces and Paint screens.
type viewLook struct {
	clean    bool
	noVerts  bool   // the vertex dots are not drawn (and cannot be picked); the edges and faces stay
	noLinks  bool   // the Links panel hides the link lines
	noGuides bool   // the Guides panel hides the guide frames
	guideSel int    // the guide the Guides panel has selected (drawn heavier)
	tt       ttView // set while a turntable is being recorded (turntable.go)
	still    bool   // transition animations are off: the camera jumps instead of gliding
}

func (cv *canvasView) cleanOn() bool { return cv.look != nil && cv.look.clean }

// CleanView reports whether Clean View is on.
func (a *App) CleanView() bool { return a.look.clean }

// setClean turns Clean View on or off and drops whatever was half done in the viewports.
func (a *App) setClean(on bool) {
	if a.look.clean == on {
		return
	}
	a.look.clean = on
	for _, cv := range []*canvasView{a.nodes.canvasView, a.tris.canvasView, a.p3.canvasView} {
		cv.pressing, cv.nodeDrag, cv.panning, cv.boxing, cv.orbiting = false, false, false, false, false
	}
	a.tris.build, a.tris.nPicked = false, 0
	if on {
		a.showToast("Clean View on. Press C to bring the tools back.", "Show Tools", func() { a.setClean(false) })
	}
}

// vertsHidden says that the vertex dots are hidden now. The Faces screen still shows them while a face is being built,
// because the three corners are picked on them.
func (a *App) vertsHidden() bool { return a.look.noVerts }

// toggleVerts shows or hides the vertex dots (Hide Vertices).
func (a *App) toggleVerts() {
	a.look.noVerts = !a.look.noVerts
	if a.look.noVerts {
		a.nodes.clear() // nothing can be picked while the dots are gone
		for _, cv := range []*canvasView{a.nodes.canvasView, a.tris.canvasView} {
			cv.pressing, cv.nodeDrag, cv.boxing = false, false, false
		}
		a.nodes.place = false
	}
}

// vertsButton puts the Hide Vertices switch in an editor header.
func (a *App) vertsButton(hb *hbar, pre string) {
	label, icon := "Hide Vertices", IconDots
	if a.look.noVerts {
		label, icon = "Show Vertices", IconDotsOff
	}
	if hb.button(pre+"-verts", label, icon, a.look.noVerts, true) {
		a.toggleVerts()
	}
}

func (a *App) toggleClean() { a.setClean(!a.look.clean) }

// cleanButton puts the Clean View switch in an editor header.
// It always shows its name, even when the other tools of a crowded header are reduced to icons, because a bare eye
// icon is easy to take for a hide/show control.
func (a *App) cleanButton(hb *hbar, pre string) {
	was := hb.compact
	hb.compact = false
	clicked := hb.button(pre+"-clean", "Clean", IconEye, a.look.clean, true)
	hb.compact = was
	if clicked {
		a.toggleClean()
	}
}

// basisVecs gives the screen's right and up directions and the direction towards the viewer, in model space.
func (cv *canvasView) basisVecs() (r, u, t [3]float32) {
	if cv.view == orbitView {
		return cv.cam.basis()
	}
	rx, ry, rz := cv.delta(1, 0)
	ux, uy, uz := cv.delta(0, 1)
	return [3]float32{rx, ry, rz}, [3]float32{ux, uy, uz}, cv.toward()
}

// lightDir is the direction towards the light in model space: above, to the left of and in front of the camera.
func (cv *canvasView) lightDir() [3]float32 {
	r, u, t := cv.basisVecs()
	var l [3]float32
	var n float32
	for i := 0; i < 3; i++ {
		l[i] = -0.35*r[i] + 0.55*u[i] + 0.75*t[i]
		n += l[i] * l[i]
	}
	n = float32(math.Sqrt(float64(n)))
	if n == 0 {
		return t
	}
	return [3]float32{l[0] / n, l[1] / n, l[2] / n}
}

// cleanFill is the color of a face that takes diffuse light d (0 to 1): from a shaded gray to a lit one.
func cleanFill(base gfx.Color, d float32) gfx.Color {
	dark := base.Mix(gfx.RGB(0x000000), 0.5)
	lit := base.Mix(gfx.RGB(0xffffff), 0.2)
	return dark.Mix(lit, 0.16+0.84*d)
}

// ViewState is the zoom and pan of the editor on screen (scale, offset X, offset Y); the tests use it.
func (a *App) ViewState() [3]float32 {
	cv := a.nodes.canvasView
	switch a.scr {
	case ScrTris:
		cv = a.tris.canvasView
	case ScrPaint:
		cv = a.p3.canvasView
	}
	return [3]float32{cv.vp.Scale, cv.vp.OffX, cv.vp.OffY}
}
