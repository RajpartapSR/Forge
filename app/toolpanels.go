package app

import "forge/core"

// The modelling tools as Properties panels in the Vertices and Faces editors.

const toolBtnH = 26

// btnRow draws equal-width buttons side by side and returns which one was clicked (-1 for none).
func (a *App) btnRow(prefix string, x, y, w float32, labels []string, enabled bool) int {
	return a.UI.Segments(prefix, x, y, w, a.UI.dp(toolBtnH), labels, -1, enabled)
}

func (a *App) toolField(x, y, w float32, label, id string, val *string, digits bool) {
	f := NumberRune
	if digits {
		f = DigitRune
	}
	a.propField(x, y, w, label, id, val, TextOpts{Filter: f, Invalid: !core.IsNumber(*val), Hint: "-"})
}

func (a *App) toolPanels(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	a.toolInit()
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	capH := u.dp(18)
	cf := u.F(4, 12)
	caption := func(px, py, pw float32, s string) {
		u.Text(cf, cf.Fit(s, pw), px, py+cf.Ascent, th.Muted)
	}
	xyz := []string{"X", "Y", "Z"}
	hasMesh := func() bool { n, _ := a.M.Counts(); return n > 0 }()

	h := 4*row + 5*btn - u.dp(6) + 2*capH
	y = a.panel("tool-xform", "Transform", x, y, w, h, true, func(px, py, pw float32) {
		a.propLabel(px, py, pw, "Applies to", a.toolTarget(), th.Text)
		py += row
		a.propLabel(px, py, pw, "Size", a.toolSize(), th.Text)
		py += row
		a.toolField(px, py, pw, "Rotate (deg)", "tl-rot", &a.tin.rot, false)
		py += row
		if i := a.btnRow("tl-rot", px, py, pw, []string{"Rotate X", "Rotate Y", "Rotate Z"}, hasMesh); i >= 0 {
			a.toolRotate(i)
		}
		py += btn
		a.toolField(px, py, pw, "Scale by", "tl-scale", &a.tin.scale, false)
		py += row
		if i := a.btnRow("tl-scale", px, py, pw, []string{"All", "X", "Y", "Z"}, hasMesh); i >= 0 {
			if i == 0 {
				a.toolScale(3)
			} else {
				a.toolScale(i - 1)
			}
		}
		py += btn
		caption(px, py, pw, "Mirror in place")
		py += capH
		if i := a.btnRow("tl-mir", px, py, pw, xyz, hasMesh); i >= 0 {
			a.toolMirror(i)
		}
		py += btn
		caption(px, py, pw, "Mirror copy (across 0)")
		py += capH
		if i := a.btnRow("tl-mc", px, py, pw, xyz, hasMesh); i >= 0 {
			a.toolMirrorCopy(i)
		}
		py += btn
		if u.Button("tl-center", px, py, pw, u.dp(toolBtnH), "Center on Origin", BtnTonal, nil, hasMesh) {
			a.toolCenter()
		}
	})

	h = row + 4*btn - u.dp(6)
	y = a.panel("tool-mesh", "Mesh Tools", x, y, w, h, true, func(px, py, pw float32) {
		if i := a.btnRow("tl-dx", px, py, pw, []string{"Duplicate", "Extrude"}, hasMesh); i == 0 {
			a.toolDuplicate()
		} else if i == 1 {
			a.toolExtrude()
		}
		py += btn
		if i := a.btnRow("tl-ff", px, py, pw, []string{"Make Face", "Flip Faces"}, hasMesh); i == 0 {
			a.toolMakeFace()
		} else if i == 1 {
			a.toolFlip()
		}
		py += btn
		a.toolField(px, py, pw, "Merge dist.", "tl-merge", &a.tin.merge, false)
		py += row
		if u.Button("tl-mg", px, py, pw, u.dp(toolBtnH), "Merge by Distance", BtnTonal, nil, hasMesh) {
			a.toolMerge()
		}
		py += btn
		if i := a.btnRow("tl-cc", px, py, pw, []string{"Mesh Health", "Clean Up"}, hasMesh); i == 0 {
			a.OpenHealth()
		} else if i == 1 {
			a.toolCleanUp()
		}
	})

	capText := cf.Ascent + cf.Descent
	h = btn + capText
	y = a.panel("tool-edge", "Edge Tools", x, y, w, h, false, func(px, py, pw float32) {
		if i := a.btnRow("tl-ed", px, py, pw, []string{"Subdivide", "Split Edge", "Fill Holes"}, hasMesh); i == 0 {
			a.toolSubdivide()
		} else if i == 1 {
			a.toolSplitEdge()
		} else if i == 2 {
			a.toolFillHoles()
		}
		py += btn
		caption(px, py, pw, "Split Edge: pick two joined vertices.")
	})

	y = a.clothPanel(x, y, w, hasMesh)
	y = a.linksPanel(x, y, w, hasMesh, caption)
	y = a.guidesPanel(x, y, w, hasMesh, caption)

	h = btn + capText
	a.panelSumFor("tool-sel", "Grow · Shrink", false)
	y = a.panel("tool-sel", "Selection", x, y, w, h, false, func(px, py, pw float32) {
		if i := a.btnRow("tl-sg", px, py, pw, []string{"Grow", "Shrink", "Boundary"}, hasMesh); i == 0 {
			a.growSelection(true)
		} else if i == 1 {
			a.growSelection(false)
		} else if i == 2 {
			a.selectBoundary()
		}
		py += btn
		caption(px, py, pw, "Boundary: vertices on open edges.")
	})

	y = a.measurePanel(x, y, w, caption)

	h = 2*btn + row + capH - u.dp(6)
	symOn := a.sym.On
	a.panelTogFor("tool-sym", "sym-on", &symOn, "")
	y = a.panel("tool-sym", "Symmetry", x, y, w, h, false, func(px, py, pw float32) {
		a.symPanel(px, py, pw, hasMesh, caption)
	})
	if symOn != a.sym.On {
		a.SetSymmetry(symOn)
	}

	if n := len(a.M.Snapshots()); n > 0 {
		a.panelSumFor("tool-snap", itoa(n)+" saved", false)
	} else {
		a.panelSumFor("tool-snap", "0 saved", false)
	}
	y = a.panel("tool-snap", "Snapshots", x, y, w, a.snapPanelHeight(), false, func(px, py, pw float32) {
		a.snapPanel(px, py, pw, hasMesh, caption)
	})

	shapes := a.pluginShapes()
	shapeRows := (len(shapes) + 1) / 2
	h = 2*row + 5*btn - u.dp(6) + float32(shapeRows)*btn
	y = a.panel("tool-add", "Add Mesh", x, y, w, h, true, func(px, py, pw float32) {
		a.toolField(px, py, pw, "Size", "tl-size", &a.tin.size, false)
		py += row
		a.toolField(px, py, pw, "Segments", "tl-seg", &a.tin.seg, true)
		py += row
		kinds := core.PrimitiveNames
		if i := a.btnRow("tl-p1", px, py, pw, []string{"Plane", "Cube", "Cylinder"}, true); i >= 0 {
			a.toolAdd(kinds[i])
		}
		py += btn
		if i := a.btnRow("tl-p2", px, py, pw, []string{"Cone", "Sphere", "Capsule"}, true); i >= 0 {
			a.toolAdd(kinds[3+i])
		}
		py += btn
		if i := a.btnRow("tl-p3", px, py, pw, []string{"Dome", "Disc", "Ring"}, true); i >= 0 {
			a.toolAdd(kinds[6+i])
		}
		py += btn
		if i := a.btnRow("tl-p4", px, py, pw, []string{"Star", "Blade"}, true); i >= 0 {
			a.toolAdd(kinds[9+i])
		}
		py += btn
		if i := a.btnRow("tl-pic", px, py, pw, []string{"From Picture"}, true); i == 0 {
			a.pickPictureMesh()
		}
		for r := 0; r < shapeRows; r++ {
			py += btn
			var labels []string
			for _, s := range shapes[r*2 : min(r*2+2, len(shapes))] {
				labels = append(labels, s.shape.Name)
			}
			if i := a.btnRow("tl-ps"+itoa(r), px, py, pw, labels, true); i >= 0 {
				a.toolAddShape(shapes[r*2+i].shape)
			}
		}
	})
	return y
}
