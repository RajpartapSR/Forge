package app

import (
	"fmt"
	"image"
	"math"
)

// SelectNodes makes exactly these vertices the selection of the Vertices editor. The preview tests use it.
func (a *App) SelectNodes(ids ...int) {
	a.nodes.clear()
	for _, id := range ids {
		a.nodes.set[id] = true
		a.nodes.sel = id
	}
	a.selFrom = ScrNodes
}

// ViewZoom is the zoom of the view the open editor shows (the preview tests use it).
func (a *App) ViewZoom() float32 {
	if a.scr == ScrTris {
		return a.tris.vp.Scale
	}
	return a.nodes.vp.Scale
}

// ViewCenter is the model point (along the two axes on screen) in the middle of the open editor view.
func (a *App) ViewCenter() (h, v float32) {
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	return cv.vp.OffX + cv.vp.Width/(2*cv.vp.Scale), cv.vp.OffY + cv.vp.Height/(2*cv.vp.Scale)
}

// GizmoEnd is where the end of an arm of the Orbit view's orientation widget is on the window (the preview tests use
// it); ok is false while the widget is not drawn.
func (a *App) GizmoEnd(axis int, neg bool) (x, y float32, ok bool) {
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	if cv.gizmo[2] <= 0 || axis < 0 || axis > 2 {
		return 0, 0, false
	}
	var p [3]float32
	p[axis] = 1
	h, v, _ := cv.cam.project(p[0], p[1], p[2])
	if neg {
		h, v = -h, -v
	}
	arm := cv.gizmo[2] - a.UI.dp(11)
	return cv.gizmo[0] + h*arm, cv.gizmo[1] - v*arm, true
}

// GizmoCenter is the middle of the orientation widget on the window (the preview tests use it).
func (a *App) GizmoCenter() (x, y float32, ok bool) {
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	return cv.gizmo[0], cv.gizmo[1], cv.gizmo[2] > 0
}

// SelectedNodeCount is how many vertices are selected in the Vertices editor.
func (a *App) SelectedNodeCount() int { return len(a.nodes.set) }

// OrbitGliding says whether the Orbit camera is in the middle of a smooth turn to an axis view.
func (a *App) OrbitGliding() bool { return a.nodes.cam.glide.on }

// OrbitState reports the pieces of the Orbit view's mouse handling that must never get stuck (the preview tests use
// it): a button is held on the canvas, the camera is being turned, a smooth turn is under way, and whether every
// number of the camera and the view is a real number.
func (a *App) OrbitState() (pressing, orbiting, gliding, sane bool) {
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	c, vp := cv.cam, cv.vp
	sane = finite(c.yaw) && finite(c.pitch) && finite(c.pivot[0]) && finite(c.pivot[1]) && finite(c.pivot[2]) &&
		finite(vp.OffX) && finite(vp.OffY) && finite(vp.Scale) && vp.Scale > 0
	return cv.pressing, cv.orbiting, c.glide.on, sane
}

// ActiveWidget is the id of the widget that holds the mouse right now ("" when none does).
func (a *App) ActiveWidget() string { return a.UI.active }

// PropsPanelWidth is how wide the Properties panel is drawn in the open editor, in window pixels (0 when none shows),
// and whether it is shrunk to its column of tab icons.
func (a *App) PropsPanelWidth() (w float32, mini bool) {
	x, _, ww, _, ok := a.WidgetRect(propsSplitID)
	if !ok {
		return 0, false
	}
	_ = x
	_ = ww
	return a.propsWidthNow, a.propsRailOn
}

// StuckIDs names the widgets whose mouse hold had to be dropped by the safety net (the first few; for the tests).
func (a *App) StuckIDs() []string { return a.UI.stuckIDs }

// SetOrbitAngles turns the Orbit camera of the open editor to the angles (the tests use it).
func (a *App) SetOrbitAngles(yaw, pitch float32) {
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	cv.cam.glide.on = false
	cv.orbitTo(yaw, pitch)
}

// OrbitDepthCheck compares the last drawn frame of a Clean View Orbit viewport with a slow, obviously correct
// reference: for sampled pixels, the nearest face at that pixel (found by testing every face) must have the color
// that face is painted with. Pixels close to a face edge are skipped. It returns the pixels checked and wrong
// (the tests use it).
func (a *App) OrbitDepthCheck(img *image.RGBA, step int) (total, wrong int, first string) {
	cv := a.nodes.canvasView
	if a.scr == ScrTris {
		cv = a.tris.canvasView
	}
	m := a.M
	light := cv.lightDir()
	t := cv.toward()
	type tri struct {
		x, y [3]float32
		d    [3]float32
		col  [3]uint8
	}
	var ts []tri
	for _, tr := range m.Triangles {
		a0, b0, d0 := m.Nodes[tr.IDs[0]], m.Nodes[tr.IDs[1]], m.Nodes[tr.IDs[2]]
		if a0 == nil || b0 == nil || d0 == nil {
			continue
		}
		e1 := [3]float32{b0.X - a0.X, b0.Y - a0.Y, b0.Z - a0.Z}
		e2 := [3]float32{d0.X - a0.X, d0.Y - a0.Y, d0.Z - a0.Z}
		n := [3]float32{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
		ln := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])))
		var sh float32
		if ln > 0 {
			facing := float32(1)
			if n[0]*t[0]+n[1]*t[1]+n[2]*t[2] < 0 {
				facing = -1
			}
			sh = maxf((n[0]*light[0]+n[1]*light[1]+n[2]*light[2])*facing/ln, 0)
		}
		f := cleanFill(a.UI.Th.FaceFill, sh)
		ts = append(ts, tri{
			x:   [3]float32{cv.px(a0), cv.px(b0), cv.px(d0)},
			y:   [3]float32{cv.py(a0), cv.py(b0), cv.py(d0)},
			d:   [3]float32{cv.depth(a0), cv.depth(b0), cv.depth(d0)},
			col: [3]uint8{f.R, f.G, f.B},
		})
	}
	x0, y0 := int(cv.ox)+4, int(cv.oy)+4
	x1, y1 := int(cv.vp.Width*cv.sc+cv.ox)-4, int(cv.vp.Height*cv.sc+cv.oy)-90 // the bottom strip may hold a note
	for y := y0; y < y1; y += step {
		for x := x0; x < x1; x += step {
			px, py := float32(x)+0.5, float32(y)+0.5
			best, bestD := -1, float32(-3e38)
			margin := float32(0)
			for i, q := range ts {
				det := (q.x[1]-q.x[0])*(q.y[2]-q.y[0]) - (q.x[2]-q.x[0])*(q.y[1]-q.y[0])
				if det > -1e-6 && det < 1e-6 {
					continue
				}
				l1 := ((px-q.x[0])*(q.y[2]-q.y[0]) - (q.x[2]-q.x[0])*(py-q.y[0])) / det
				l2 := ((q.x[1]-q.x[0])*(py-q.y[0]) - (px-q.x[0])*(q.y[1]-q.y[0])) / det
				l0 := 1 - l1 - l2
				if l0 < 0 || l1 < 0 || l2 < 0 {
					continue
				}
				z := l0*q.d[0] + l1*q.d[1] + l2*q.d[2]
				if z > bestD {
					best, bestD = i, z
					// distance to the nearest edge, in pixels, from the weights and the edge lengths
					mn := float32(1e9)
					for k := 0; k < 3; k++ {
						ax, ay := q.x[(k+1)%3], q.y[(k+1)%3]
						bx, by := q.x[(k+2)%3], q.y[(k+2)%3]
						el := float32(math.Hypot(float64(bx-ax), float64(by-ay)))
						w := [3]float32{l0, l1, l2}[k]
						if el > 0 {
							if dd := w * float32(math.Abs(float64(det))) / el; dd < mn {
								mn = dd
							}
						}
					}
					margin = mn
				}
			}
			if best < 0 || margin < 2.5 {
				continue
			}
			// a second face at almost the same depth (a neighbor across a seam) makes the answer ambiguous
			amb := false
			for i, q := range ts {
				if i == best {
					continue
				}
				det := (q.x[1]-q.x[0])*(q.y[2]-q.y[0]) - (q.x[2]-q.x[0])*(q.y[1]-q.y[0])
				if det > -1e-6 && det < 1e-6 {
					continue
				}
				l1 := ((px-q.x[0])*(q.y[2]-q.y[0]) - (q.x[2]-q.x[0])*(py-q.y[0])) / det
				l2 := ((q.x[1]-q.x[0])*(py-q.y[0]) - (px-q.x[0])*(q.y[1]-q.y[0])) / det
				if l1 < -0.02 || l2 < -0.02 || 1-l1-l2 < -0.02 {
					continue
				}
				z := (1-l1-l2)*q.d[0] + l1*q.d[1] + l2*q.d[2]
				if math.Abs(float64(z-bestD)) < 0.02 {
					amb = true
					break
				}
			}
			if amb {
				continue
			}
			got := img.RGBAAt(x, y)
			exp := ts[best].col
			total++
			if absInt(int(got.R)-int(exp[0])) > 3 || absInt(int(got.G)-int(exp[1])) > 3 || absInt(int(got.B)-int(exp[2])) > 3 {
				wrong++
				if first == "" {
					first = fmt.Sprintf("pixel %d,%d is %v, the nearest face is painted %v", x, y, [3]uint8{got.R, got.G, got.B}, exp)
				}
			}
		}
	}
	return
}

func absInt(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// ProportionalOn says whether Proportional Editing is on in the Vertices editor (the tests use it).
func (a *App) ProportionalOn() bool { return a.nodes.prop }

// FieldText is the text of a few number boxes of the Paint panel (the tests use it).
func (a *App) FieldText(id string) string {
	p := a.uv.paint
	switch id {
	case "paint-op":
		return p.opacity
	case "paint-size":
		return p.size
	case "paint-hard":
		return p.hard
	}
	return ""
}

// ReloadSessionFiles reads the parts and reference pictures from Forge's folder again. The preview tests write those
// files by hand and use it to bring them in.
func (a *App) ReloadSessionFiles() { a.partsLoad(); a.refsLoad() }

// PartCount is how many parts the model has. The preview tests use it.
func (a *App) PartCount() int { return len(a.parts) }

// SaveProjectForTest saves the open model as a project the way Export > Forge Project does. The preview tests use it.
func (a *App) SaveProjectForTest() { a.exportProject() }

// PlaceOn says whether the Place tool of the Vertices editor is on (the preview tests use it).
func (a *App) PlaceOn() bool { return a.nodes.place }

// VertsHidden says whether Hide Vertices is on (the preview tests use it).
func (a *App) VertsHidden() bool { return a.look.noVerts }
