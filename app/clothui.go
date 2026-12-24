package app

import (
	"math"
	"strings"
	"time"

	"forge/core"
)

// The Cloth panel: shaping soft surfaces (capes, robes, padded armor, helmets) in the Vertices and Faces editors. The
// maths lives in core/cloth.go; this file is the panel and what the buttons say.

type clothUI struct {
	tab, deform, axis, style, target, mode, dir int
	keep, grow                                  bool
	strength, passes, amount, blend             string
	folds, depth, inflate                       string
	gap, wstr, reach, thick                     string
	ready                                       bool
	d                                           drapeUI
}

func (a *App) clothInit() {
	k := &a.cl
	if k.ready {
		return
	}
	*k = clothUI{ready: true, axis: 1, keep: true, strength: "0.5", passes: "3", amount: "45", blend: "0",
		folds: "8", depth: "0.5", inflate: "0.3", gap: "0.3", wstr: "1", reach: "0", thick: "0.2", d: drapeDefaults()}
}

// clothSeg draws a row of choices and returns the one that is chosen (cur when nothing was clicked).
func (a *App) clothSeg(id string, x, y, w float32, labels []string, cur int) int {
	if i := a.UI.Segments(id, x, y, w, a.UI.dp(toolBtnH), labels, cur, true); i >= 0 {
		return i
	}
	return cur
}

// clothBody lays the panel out (and draws it unless dry) and returns the y below the last row, so the panel can be
// given exactly the height it needs.
func (a *App) clothBody(dry bool, px, py, pw float32, hasMesh bool) float32 {
	u, th := a.UI, a.UI.Th
	k := &a.cl
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	cf := u.F(4, 12)
	capH := u.dp(18)
	sw := u.dp(28)
	y := py
	caption := func(s string) {
		if !dry {
			u.Text(cf, cf.Fit(s, pw), px, y+cf.Ascent, th.Muted)
		}
		y += capH
	}
	field := func(label, id string, val *string, digits bool) {
		if !dry {
			a.toolField(px, y, pw, label, id, val, digits)
		}
		y += row
	}
	toggle := func(id, label string, on *bool) {
		if !dry {
			u.Switch(id, px, y, pw, sw, label, on)
		}
		y += sw
	}
	button := func(id, label string) bool {
		clicked := false
		if !dry {
			clicked = u.Button(id, px, y, pw, u.dp(toolBtnH), label, BtnTonal, nil, hasMesh)
		}
		y += btn
		return clicked
	}
	seg := func(id string, labels []string, cur int) int {
		if !dry {
			cur = a.clothSeg(id, px, y, pw, labels, cur)
		}
		y += btn
		return cur
	}

	k.tab = seg("cl-tab", []string{"Shape", "Fit", "Drape"}, k.tab)
	if !dry {
		a.propLabel(px, y, pw, "Applies to", a.toolTarget(), th.Text)
	}
	y += row
	if k.tab == 0 {
		caption("Smooth lumps and wrinkles.")
		field("Strength", "cl-str", &k.strength, false)
		field("Passes", "cl-pass", &k.passes, true)
		toggle("cl-keep", "Keep the outline", &k.keep)
		if button("cl-smooth", "Smooth") {
			a.clothSmooth()
		}
		y += u.dp(6)
		caption("Bend, twist or taper along an axis.")
		k.axis = seg("cl-axis", []string{"X", "Y", "Z"}, k.axis)
		k.deform = seg("cl-kind", []string{"Bend", "Twist", "Taper"}, k.deform)
		field(map[int]string{0: "Bend (deg)", 1: "Twist (deg)", 2: "Taper (%)"}[k.deform], "cl-amt", &k.amount, false)
		field("Fade out", "cl-blend", &k.blend, false)
		if button("cl-deform", "Apply "+core.DeformNames[k.deform]) {
			a.clothDeform()
		}
		y += u.dp(6)
		caption("Pleats along the same axis.")
		k.style = seg("cl-style", []string{"Around", "Across"}, k.style)
		field("Folds", "cl-folds", &k.folds, true)
		field("Depth", "cl-depth", &k.depth, false)
		toggle("cl-grow", "Deeper toward the low end", &k.grow)
		if button("cl-pleat", "Make Pleats") {
			a.clothPleat()
		}
		y += u.dp(6)
		caption("Inflate (negative pulls in).")
		field("Distance", "cl-infl", &k.inflate, false)
		if button("cl-inflate", "Inflate") {
			a.clothInflate()
		}
	} else if k.tab == 2 {
		d := &k.d
		caption("Pins hold vertices in place.")
		if !dry {
			a.propLabel(px, y, pw, "Pinned", plural(len(a.drapePins()), "vertex", "vertices"), th.Text)
		}
		y += row
		if button("cl-pin", "Pin Selected") {
			a.drapePin(true)
		}
		if !dry {
			if i := a.btnRow("cl-unpin", px, y, pw, []string{"Unpin Selected", "Clear Pins"}, hasMesh); i == 0 {
				a.drapePin(false)
			} else if i == 1 {
				d.pins = nil
			}
		}
		y += btn
		y += u.dp(6)
		caption("Let the cloth fall and settle.")
		field("Gravity", "cl-grav", &d.gravity, false)
		field("Wind", "cl-wind", &d.wind, false)
		caption("Wind blows along:")
		d.windAxis = seg("cl-waxis", []string{"X", "Y", "Z"}, d.windAxis)
		field("Stiffness", "cl-stiff", &d.stiff, false)
		field("Grip", "cl-grip", &d.grip, false)
		field("Gap", "cl-dgap", &d.gap, false)
		caption("The cloth rests on:")
		d.body = seg("cl-body", []string{"Nothing", "Model", "Reference"}, d.body)
		if button("cl-drape", "Drape Now") {
			a.drapeNow()
		}
		caption("Select only the garment first.")
		y += u.dp(6)
		caption("Record it moving as an animation.")
		field("Seconds", "cl-secs", &d.secs, false)
		if button("cl-record", "Record") {
			a.drapeRecord()
		}
		if clip := a.M.DrapeClip(); clip != nil {
			if !dry {
				a.drapePreview(px, y, pw, u.dp(150), clip)
			}
			y += u.dp(150) + u.dp(8)
			if !dry && d.sigOK && math.Abs(a.drapeSig(clip)-d.sig) > 1e-3 {
				u.Text(cf, cf.Fit("The shape changed since it was recorded.", pw), px, y+cf.Ascent, th.Muted)
			}
			y += capH
			play := "Play"
			if d.play {
				play = "Pause"
			}
			if !dry {
				if i := a.btnRow("cl-play", px, y, pw, []string{play, "Apply Picture"}, hasMesh); i == 0 {
					d.play = !d.play
					d.last = time.Time{}
				} else if i == 1 {
					a.drapeApplyFrame(clip)
				}
			}
			y += btn
			if !dry && a.sliderField(px, y, pw, "Picture", "cl-frame", &d.frame, 0, float32(clip.Frames), 0) {
				d.play = false
				d.f = numOr(d.frame, 0, 0, float32(clip.Frames))
			}
			y += row
			toggle("cl-loop", "Play over and over", &d.loop)
			if !dry {
				if i := a.btnRow("cl-clip", px, y, pw, []string{"Remove", "Save Pictures..."}, hasMesh); i == 0 {
					a.drapeClear()
				} else if i == 1 {
					a.drapeExport(clip)
				}
			}
			y += btn
		}
	} else {
		caption("Wrap a garment onto a body.")
		k.target = seg("cl-target", []string{"Rest of model", "Reference"}, k.target)
		k.mode = seg("cl-mode", []string{"Fit", "Push Out"}, k.mode)
		field("Gap", "cl-gap", &k.gap, false)
		field("Strength", "cl-wstr", &k.wstr, false)
		field("Max reach", "cl-reach", &k.reach, false)
		if button("cl-wrap", "Wrap") {
			a.clothWrap()
		}
		caption("Select only the garment first.")
		y += u.dp(6)
		caption("Thicken a sheet into a shell.")
		k.dir = seg("cl-dir", []string{"Outward", "Inward"}, k.dir)
		field("Thickness", "cl-thick", &k.thick, false)
		if button("cl-thicken", "Thicken") {
			a.clothThicken()
		}
	}
	return y
}

func (a *App) clothPanel(x, y, w float32, hasMesh bool) float32 {
	u := a.UI
	a.clothInit()
	h := a.clothBody(true, 0, 0, w, hasMesh) - u.dp(6)
	return a.panel("tool-cloth", "Cloth", x, y, w, h, false, func(px, py, pw float32) {
		a.clothBody(false, px, py, pw, hasMesh)
	})
}

func (a *App) clothNum(s string, min, max float32, what string) (float32, bool) {
	v, ok := a.toolNumber(s)
	if !ok {
		return 0, false
	}
	if v < min || v > max {
		a.showToast(what+" has to be between "+core.F2(min)+" and "+core.F2(max)+".", "", nil)
		return 0, false
	}
	return v, true
}

func (a *App) clothSmooth() {
	st, ok := a.clothNum(a.cl.strength, 0.01, 1, "Strength")
	if !ok {
		return
	}
	p, ok := a.clothNum(a.cl.passes, 1, 100, "Passes")
	if !ok {
		return
	}
	ids, _ := a.toolVerts()
	n := a.M.SmoothNodes(ids, st, int(p), a.cl.keep)
	if n == 0 {
		a.showToast("Nothing to smooth: there are no vertices with neighbors here, or they are all on the outline.", "", nil)
		return
	}
	a.showToast("Smoothed "+plural(n, "vertex", "vertices")+".", "Undo", a.undo)
}

func (a *App) clothDeform() {
	k := &a.cl
	lo, hi := float32(-720), float32(720)
	what := "The angle"
	if k.deform == 2 {
		lo, hi, what = -99, 99, "The taper"
	}
	amt, ok := a.clothNum(k.amount, lo, hi, what)
	if !ok {
		return
	}
	bl, ok := a.clothNum(k.blend, 0, 1e6, "Fade out")
	if !ok {
		return
	}
	ids, _ := a.toolVerts()
	if !a.M.DeformNodes(ids, core.Deform(k.deform), k.axis, amt, bl) {
		a.showToast("Nothing changed: the amount is 0, or the part has no length along "+axisLetter(k.axis)+".", "", nil)
		return
	}
	a.showToast(core.DeformNames[k.deform]+" applied to "+a.targetWords(len(ids))+" along "+axisLetter(k.axis)+".", "Undo", a.undo)
}

func (a *App) clothPleat() {
	k := &a.cl
	f, ok := a.clothNum(k.folds, 1, 64, "Folds")
	if !ok {
		return
	}
	d, ok := a.clothNum(k.depth, -1e4, 1e4, "Depth")
	if !ok {
		return
	}
	ids, _ := a.toolVerts()
	if !a.M.PleatNodes(ids, k.style == 0, k.axis, int(f), d, k.grow) {
		a.showToast("Nothing changed: the depth is 0.", "", nil)
		return
	}
	a.showToast("Made "+plural(int(f), "fold", "folds")+" along "+axisLetter(k.axis)+".", "Undo", a.undo)
}

func (a *App) clothInflate() {
	d, ok := a.clothNum(a.cl.inflate, -1e4, 1e4, "Distance")
	if !ok {
		return
	}
	ids, _ := a.toolVerts()
	n := a.M.InflateNodes(ids, d)
	if n == 0 {
		a.showToast("Nothing moved: the distance is 0, or there are no faces here.", "", nil)
		return
	}
	a.showToast("Moved "+plural(n, "vertex", "vertices")+" "+core.F2(d)+" along the surface.", "Undo", a.undo)
}

func (a *App) clothWrap() {
	k := &a.cl
	gap, ok := a.clothNum(k.gap, 0, 1e4, "Gap")
	if !ok {
		return
	}
	st, ok := a.clothNum(k.wstr, 0.01, 1, "Strength")
	if !ok {
		return
	}
	reach, ok := a.clothNum(k.reach, 0, 1e6, "Reach")
	if !ok {
		return
	}
	ids, whole := a.toolVerts()
	if whole && k.target == 0 {
		a.showToast("Select the garment first, so the rest of the model counts as the body.", "", nil)
		return
	}
	n, err := a.M.WrapNodes(ids, k.target == 1, gap, st, reach, core.WrapMode(k.mode))
	if err != nil {
		msg := err.Error()
		a.showToast(strings.ToUpper(msg[:1])+msg[1:]+".", "", nil)
		return
	}
	if n == 0 {
		a.showToast("Nothing moved: everything is already where it should be, or out of reach.", "", nil)
		return
	}
	a.showToast("Wrapped "+plural(n, "vertex", "vertices")+" onto the body.", "Undo", a.undo)
}

func (a *App) clothThicken() {
	k := &a.cl
	t, ok := a.clothNum(k.thick, 0.001, 1e4, "Thickness")
	if !ok {
		return
	}
	if k.dir == 1 {
		t = -t
	}
	tris := a.toolTris()
	whole := false
	if len(tris) == 0 {
		tris, whole = a.M.SortedTriIDs(), true
	}
	made := a.M.Thicken(tris, t)
	if len(made.Nodes) == 0 {
		a.showToast("Nothing to thicken.", "", nil)
		return
	}
	a.selectMade(made)
	a.selFrom = a.scr
	what := plural(len(tris), "face", "faces")
	if whole {
		what = "the whole mesh"
	}
	a.showToast("Thickened "+what+" by "+core.F2(float32(math.Abs(float64(t))))+". The new layer is selected.", "Undo", a.undo)
}
