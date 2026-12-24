package app

import (
	"math"
	"time"

	"forge/core"
	"forge/gfx"
)

// The editors show the mesh through one of three straight-on views. The two axes on screen are h (right)
// and v (up); d is the depth, the axis you look along.
type viewDef struct {
	name    string
	h, v, d int
}

var views = [4]viewDef{
	{"Top", 0, 1, 2},   // X right, Y up, looking down Z
	{"Front", 0, 2, 1}, // X right, Z up, looking along Y
	{"Side", 1, 2, 0},  // Y right, Z up, looking along X
	{"Orbit", 0, 2, 1}, // free view: the camera turns around the mesh (h, v, d are not used)
}

// orbitView is the index of the free view in views.
const orbitView = 3

// orbitCam is where the camera of the Orbit view looks from. It is shared by both editors, so the angle stays
// the same when you switch between Vertices and Faces. Z is up, as in the Front and Side views.
type orbitCam struct {
	yaw, pitch float32
	pivot      [3]float32 // the point the camera turns around: the middle of the mesh when the view was last framed
	glide      camGlide   // a smooth turn to an axis view that is under way
}

// camGlide is a turn to a chosen angle spread over a short time (a click on an axis of the orientation widget).
type camGlide struct {
	on     bool
	y0, p0 float32
	y1, p1 float32
	t0     time.Time
}

const (
	camDefaultYaw   = 0.62
	camDefaultPitch = 0.45
	camMaxPitch     = math.Pi / 2 // straight down is allowed; the angles never go past it
	camGlideTime    = 220 * time.Millisecond
)

func newOrbitCam() *orbitCam { return &orbitCam{yaw: camDefaultYaw, pitch: camDefaultPitch} }

func (o *orbitCam) reset() { o.yaw, o.pitch = camDefaultYaw, camDefaultPitch }

// set puts the camera at the angles: the yaw wraps round and the pitch stops at straight up and down.
func (o *orbitCam) set(yaw, pitch float32) {
	if !finite(yaw) || !finite(pitch) {
		return
	}
	yaw = wrapAngle(yaw)
	if pitch > camMaxPitch {
		pitch = camMaxPitch
	}
	if pitch < -camMaxPitch {
		pitch = -camMaxPitch
	}
	o.yaw, o.pitch = yaw, pitch
}

// wrapAngle brings an angle into -pi..pi, however far out it is (a loop would stall on a huge value).
func wrapAngle(a float32) float32 {
	if a >= -math.Pi && a <= math.Pi {
		return a
	}
	return float32(math.Remainder(float64(a), 2*math.Pi))
}

// turn adds to the angles.
func (o *orbitCam) turn(dyaw, dpitch float32) { o.set(o.yaw+dyaw, o.pitch+dpitch) }

// basis gives the camera's right, up and towards-the-viewer directions in model space.
func (o *orbitCam) basis() (r, u, t [3]float32) {
	sy, cy := float32(math.Sin(float64(o.yaw))), float32(math.Cos(float64(o.yaw)))
	sp, cp := float32(math.Sin(float64(o.pitch))), float32(math.Cos(float64(o.pitch)))
	r = [3]float32{cy, sy, 0}
	u = [3]float32{-sy * sp, cy * sp, cp}
	t = [3]float32{sy * cp, -cy * cp, sp}
	return
}

// project is a point's place on the screen (h right, v up) and its depth (bigger is closer to the camera).
func (o *orbitCam) project(x, y, z float32) (h, v, d float32) {
	r, u, t := o.basis()
	return x*r[0] + y*r[1] + z*r[2], x*u[0] + y*u[1] + z*u[2], x*t[0] + y*t[1] + z*t[2]
}

func axisOf(n *core.DataNode, a int) float32 {
	switch a {
	case 0:
		return n.X
	case 1:
		return n.Y
	}
	return n.Z
}

var axisNames = [3]string{"X", "Y", "Z"}

func (cv *canvasView) vdef() viewDef { return views[cv.view] }

// hv is a vertex's position on the two axes that are on screen.
func (cv *canvasView) hv(n *core.DataNode) (float32, float32) {
	if cv.view == orbitView {
		h, v, _ := cv.cam.project(n.X, n.Y, n.Z)
		return h, v
	}
	d := cv.vdef()
	return axisOf(n, d.h), axisOf(n, d.v)
}

func (cv *canvasView) px(n *core.DataNode) float32 { h, _ := cv.hv(n); return cv.sx(h) }
func (cv *canvasView) py(n *core.DataNode) float32 { _, v := cv.hv(n); return cv.sy(v) }

// projectPoint is a model point's place on the screen (h right, v up) and its depth.
func (cv *canvasView) projectPoint(x, y, z float32) (h, v, d float32) {
	if cv.view == orbitView {
		return cv.cam.project(x, y, z)
	}
	vd := cv.vdef()
	p := [3]float32{x, y, z}
	t := cv.toward()
	return p[vd.h], p[vd.v], x*t[0] + y*t[1] + z*t[2]
}

// toward is the direction from the mesh to the viewer, in model space.
func (cv *canvasView) toward() [3]float32 {
	switch cv.view {
	case 0:
		return [3]float32{0, 0, 1} // Top looks down the Z axis
	case 1:
		return [3]float32{0, -1, 0} // Front looks along Y
	case 2:
		return [3]float32{1, 0, 0} // Side looks along -X
	}
	_, _, t := cv.cam.basis()
	return t
}

// depth is how close a vertex is to the viewer (bigger is closer). The straight views only use it where faces are
// drawn back to front (depthSort).
func (cv *canvasView) depth(n *core.DataNode) float32 {
	t := cv.toward()
	return n.X*t[0] + n.Y*t[1] + n.Z*t[2]
}

// delta turns a move on screen (dh right, dv up) into a move along X, Y and Z.
func (cv *canvasView) delta(dh, dv float32) (dx, dy, dz float32) {
	if cv.view == orbitView {
		r, u, _ := cv.cam.basis()
		return r[0]*dh + u[0]*dv, r[1]*dh + u[1]*dv, r[2]*dh + u[2]*dv
	}
	var d [3]float32
	vd := cv.vdef()
	d[vd.h], d[vd.v] = dh, dv
	return d[0], d[1], d[2]
}

// place turns a point on screen into a point in the model with the depth at zero.
func (cv *canvasView) place(h, v float32) (x, y, z float32) { return cv.delta(h, v) }

func (cv *canvasView) modeName() string {
	if cv.view == orbitView {
		return "Orbit  |  Yaw " + itoa(int(math.Round(float64(cv.cam.yaw)*180/math.Pi))) + "  Pitch " + itoa(int(math.Round(float64(cv.cam.pitch)*180/math.Pi)))
	}
	return cv.vdef().name + " Orthographic"
}

// setView switches the view and frames the mesh again, because the other axes have other ranges.
func (cv *canvasView) setView(i int) {
	if i < 0 || i >= len(views) || i == cv.view {
		return
	}
	cv.view = i
	cv.fit = true
	cv.pressing, cv.nodeDrag, cv.panning, cv.boxing, cv.orbiting = false, false, false, false, false
}

// planeBounds is the box of the mesh on the two axes on screen.
func (cv *canvasView) planeBounds(m *core.Model) (b [4]float32, ok bool) {
	m.Lock()
	defer m.Unlock()
	for _, n := range m.Nodes {
		h, v := cv.hv(n)
		if !ok {
			b, ok = [4]float32{h, h, v, v}, true
			continue
		}
		if h < b[0] {
			b[0] = h
		}
		if h > b[1] {
			b[1] = h
		}
		if v < b[2] {
			b[2] = v
		}
		if v > b[3] {
			b[3] = v
		}
	}
	return b, ok
}

func (u *UI) axisColor(a int) (c gfx.Color) {
	switch a {
	case 0:
		return u.Th.AxisX
	case 1:
		return u.Th.AxisY
	}
	return u.Th.AxisZ
}

// viewKeys switches views with 1 (Front), 3 (Side), 7 (Top) and 0 (Orbit), on the number row or the keypad.
func (a *App) viewKeys(in *Input) {
	for _, k := range in.Keys {
		switch {
		case a.keyIs(k, "view-top"):
			a.view = 0
		case a.keyIs(k, "view-front"):
			a.view = 1
		case a.keyIs(k, "view-side"):
			a.view = 2
		case a.keyIs(k, "view-orbit"):
			a.view = orbitView
		case a.keyIs(k, "clean"):
			a.toggleClean()
		case a.keyIs(k, "hide-verts"):
			a.toggleVerts()
		}
	}
}

// viewButtons puts Top / Front / Side / Orbit in an editor header.
func (a *App) viewButtons(hb *hbar, pre string) {
	names := make([]string, len(views))
	for i, d := range views {
		names[i] = d.name
	}
	hb.segBegin(names...)
	for i, d := range views {
		if hb.button(pre+"-view-"+d.name, d.name, nil, a.view == i, true) {
			a.view = i
		}
	}
	hb.segEnd()
}

// ViewName is the view the editors show: Top, Front, Side or Orbit.
func (a *App) ViewName() string { return views[a.view].name }

// OrbitAngles is where the Orbit camera looks from, in radians.
func (a *App) OrbitAngles() (yaw, pitch float32) { return a.nodes.cam.yaw, a.nodes.cam.pitch }

// panWord is what the right mouse button does in the current view: it pans the flat views and turns the Orbit camera.
func (a *App) panWord() string {
	if a.view == orbitView {
		return "Orbit"
	}
	return "Pan"
}

// orbitTo turns the Orbit camera to the angles around the point in the middle of the view: the part of the model
// that is in the middle of the window stays there while everything else swings round it. (Turning around the
// origin instead would throw a model that was panned away off the screen.) The pivot is the point of the model the
// camera turns around; before each turn it is slid along the sight line to the middle of the view, so panning and
// zooming move it with the view.
func (cv *canvasView) orbitTo(yaw, pitch float32) {
	cam, vp := cv.cam, cv.vp
	if !finite(vp.OffX) || !finite(vp.OffY) || !finite(vp.Scale) || vp.Scale <= 0 {
		cam.set(yaw, pitch)
		return
	}
	hc := vp.OffX + vp.Width/(2*vp.Scale)
	vc := vp.OffY + vp.Height/(2*vp.Scale)
	r, u, _ := cam.basis()
	h, v, _ := cam.project(cam.pivot[0], cam.pivot[1], cam.pivot[2])
	for i := range cam.pivot {
		cam.pivot[i] += r[i]*(hc-h) + u[i]*(vc-v)
	}
	cam.set(yaw, pitch)
	h2, v2, _ := cam.project(cam.pivot[0], cam.pivot[1], cam.pivot[2])
	vp.OffX += h2 - hc
	vp.OffY += v2 - vc
}

// orbitBy turns the Orbit camera by the angles (a drag of the mouse).
func (cv *canvasView) orbitBy(dyaw, dpitch float32) {
	cv.cam.glide.on = false
	cv.orbitTo(cv.cam.yaw+dyaw, cv.cam.pitch+dpitch)
}

// glideTo turns the Orbit camera to the angles, smoothly unless animations are off (or now is zero).
func (cv *canvasView) glideTo(yaw, pitch float32, now time.Time, smooth bool) {
	g := &cv.cam.glide
	if !smooth || now.IsZero() {
		g.on = false
		cv.orbitTo(yaw, pitch)
		return
	}
	if !finite(yaw) || !finite(pitch) {
		g.on = false
		return
	}
	dy := wrapAngle(yaw - cv.cam.yaw)
	*g = camGlide{on: true, y0: cv.cam.yaw, p0: cv.cam.pitch, y1: cv.cam.yaw + dy, p1: pitch, t0: now}
}

// stepGlide moves a smooth turn along; it asks for another frame while one is under way.
func (cv *canvasView) stepGlide(u *UI) {
	g := &cv.cam.glide
	if !g.on {
		return
	}
	k := clamp01(float32(u.In.Now.Sub(g.t0)) / float32(camGlideTime))
	e := easeOutCubic(k)
	cv.orbitTo(g.y0+(g.y1-g.y0)*e, g.p0+(g.p1-g.p0)*e)
	if k >= 1 {
		g.on = false
	} else {
		u.Wake(16 * time.Millisecond)
	}
}

// aimAtMesh makes the middle of the mesh the point the Orbit camera turns around.
func (cv *canvasView) aimAtMesh(m *core.Model) {
	m.Lock()
	defer m.Unlock()
	var lo, hi [3]float32
	any := false
	for _, n := range m.Nodes {
		p := [3]float32{n.X, n.Y, n.Z}
		for a := range p {
			if !any || p[a] < lo[a] {
				lo[a] = p[a]
			}
			if !any || p[a] > hi[a] {
				hi[a] = p[a]
			}
		}
		any = true
	}
	if !any {
		cv.cam.pivot = [3]float32{}
		return
	}
	for a := range lo {
		cv.cam.pivot[a] = (lo[a] + hi[a]) / 2
	}
}

// the angles that look straight along each axis, for the axes of the orientation widget: X, Y and Z, positive first
// then negative. The camera looks from that side of the model.
func axisViewAngles(axis int, neg bool) (yaw, pitch float32) {
	switch axis {
	case 0:
		yaw = math.Pi / 2
	case 1:
		yaw = math.Pi
	default:
		pitch = math.Pi / 2
	}
	if neg {
		if axis == 1 {
			yaw = 0
		} else if axis == 0 {
			yaw = -yaw
		} else {
			pitch = -pitch
		}
	}
	return
}

// frameNodes zooms and centers the view on the vertices (in the Orbit view the camera turns around their middle from
// then on). A single vertex, or a few very close together, are shown at a sensible size instead of as close as the zoom
// goes: the box is never smaller than a quarter of the whole mesh.
func (cv *canvasView) frameNodes(m *core.Model, ids []int) {
	box, ok := cv.planeBounds(m)
	if !ok {
		return
	}
	minSpan := maxf(box[1]-box[0], box[3]-box[2]) * 0.25
	if minSpan < 1e-3 {
		minSpan = 20
	}
	m.Lock()
	var b [4]float32
	var lo, hi [3]float32
	got := false
	for _, id := range ids {
		n := m.Nodes[id]
		if n == nil {
			continue
		}
		h, v := cv.hv(n)
		p := [3]float32{n.X, n.Y, n.Z}
		if !got {
			b, lo, hi, got = [4]float32{h, h, v, v}, p, p, true
			continue
		}
		b[0], b[1] = minf(b[0], h), maxf(b[1], h)
		b[2], b[3] = minf(b[2], v), maxf(b[3], v)
		for a := range p {
			lo[a], hi[a] = minf(lo[a], p[a]), maxf(hi[a], p[a])
		}
	}
	m.Unlock()
	if !got {
		return
	}
	if w := b[1] - b[0]; w < minSpan {
		b[0], b[1] = b[0]-(minSpan-w)/2, b[1]+(minSpan-w)/2
	}
	if h := b[3] - b[2]; h < minSpan {
		b[2], b[3] = b[2]-(minSpan-h)/2, b[3]+(minSpan-h)/2
	}
	cv.vp.Fit(b[0], b[1], b[2], b[3])
	if cv.view == orbitView {
		for a := range lo {
			cv.cam.pivot[a] = (lo[a] + hi[a]) / 2
		}
	}
}

// modeSwitch is the choice between Vertices and Faces at the left of the Modeling header.
func (a *App) modeSwitch(hb *hbar) {
	hb.segBeginIcon("Vertices", "Faces")
	if hb.button("mode-Vertices", "Vertices", IconNodes, a.scr == ScrNodes, true) && a.scr != ScrNodes {
		a.modePend, a.modeTo = true, ScrNodes
	}
	if hb.button("mode-Faces", "Faces", IconTri, a.scr == ScrTris, true) && a.scr != ScrTris {
		a.modePend, a.modeTo = true, ScrTris
	}
	hb.segEnd()
}
