package app

import (
	"image"
	"math"
	"strconv"
	"time"

	"forge/core"
)

// The Drape tab of the Cloth panel: pin a garment where it is held, let it fall and settle on the body (the result
// becomes the shape, one undo step), or record it moving as an animation, watch it in a small picture inside the panel
// and keep the picture you like. The maths is in core/drape.go.

type drapeUI struct {
	pins                                  map[int]bool
	gravity, wind, stiff, grip, gap, secs string
	windAxis, body                        int
	loop, play                            bool
	frame                                 string
	last                                  time.Time
	f                                     float32
	pv                                    *core.PosePreview
	pvClip                                *core.Clip
	pvRev                                 uint64
	pvAt                                  float32
	sc                                    *shotScene
	img                                   *image.RGBA
	imgKey                                string
	sig                                   float64 // where the clip's vertices were when it was recorded
	sigOK                                 bool
	yaw, pitch                            float32 // the angle of the little picture (drag it to turn)
	haveView, drag                        bool
	mx, my                                float32
}

func drapeDefaults() drapeUI {
	return drapeUI{gravity: "1", wind: "0", stiff: "0.2", grip: "0.5", gap: "0.3", secs: "3", frame: "0", loop: true, body: 1, windAxis: 0, pvAt: -1}
}

// drapeDrop forgets what belongs to the model that was open (its pins and the picture of its clip).
func (a *App) drapeDrop() {
	d := &a.cl.d
	d.pins, d.play, d.pv, d.pvClip, d.img, d.imgKey, d.sigOK = nil, false, nil, nil, nil, "", false
	d.f, d.frame, d.pvAt = 0, "0", -1
	d.haveView, d.drag = false, false
}

// drapeSig adds up where the clip's vertices are now.
func (a *App) drapeSig(c *core.Clip) float64 {
	if c == nil || c.Cache == nil {
		return 0
	}
	m := a.M
	m.Lock()
	defer m.Unlock()
	var s float64
	for _, id := range c.Cache.IDs {
		if n := m.Nodes[id]; n != nil {
			s += float64(n.X) + 2*float64(n.Y) + 3*float64(n.Z)
		}
	}
	return s
}

// drapePins are the pinned vertices that still exist, ascending.
func (a *App) drapePins() []int {
	d := &a.cl.d
	var out []int
	a.M.Lock()
	for id := range d.pins {
		if a.M.Nodes[id] != nil {
			out = append(out, id)
		}
	}
	a.M.Unlock()
	sortInts(out)
	return out
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j-1] > a[j]; j-- {
			a[j-1], a[j] = a[j], a[j-1]
		}
	}
}

func (a *App) drapePin(add bool) {
	d := &a.cl.d
	ids, whole := a.toolVerts()
	if whole {
		a.showToast("Select the vertices to pin first.", "", nil)
		return
	}
	if d.pins == nil {
		d.pins = map[int]bool{}
	}
	for _, id := range ids {
		if add {
			d.pins[id] = true
		} else {
			delete(d.pins, id)
		}
	}
	if add {
		a.showToast("Pinned "+plural(len(ids), "vertex", "vertices")+". Select the whole garment, then drape it.", "", nil)
	} else {
		a.showToast("Unpinned "+plural(len(ids), "vertex", "vertices")+".", "", nil)
	}
}

// drapeSettings reads the numbers of the tab.
func (a *App) drapeSettings() (core.DrapeOpts, bool) {
	d := &a.cl.d
	var o core.DrapeOpts
	var ok bool
	if o.Gravity, ok = a.clothNum(d.gravity, 0, 5, "Gravity"); !ok {
		return o, false
	}
	if o.Wind, ok = a.clothNum(d.wind, -5, 5, "Wind"); !ok {
		return o, false
	}
	if o.Stiff, ok = a.clothNum(d.stiff, 0, 1, "Stiffness"); !ok {
		return o, false
	}
	if o.Grip, ok = a.clothNum(d.grip, 0, 1, "Grip"); !ok {
		return o, false
	}
	if o.Gap, ok = a.clothNum(d.gap, 0, 1e4, "Gap"); !ok {
		return o, false
	}
	o.WindAxis = d.windAxis
	o.Body = core.DrapeBody(d.body)
	return o, true
}

// drapeStart makes the simulation for the selected cloth (or the whole mesh) and says why not when it cannot.
func (a *App) drapeStart() ([]int, []int, core.DrapeOpts, bool) {
	o, ok := a.drapeSettings()
	if !ok {
		return nil, nil, o, false
	}
	ids, whole := a.toolVerts()
	if whole && o.Body == core.DrapeRest {
		a.showToast("Select the garment first, so the rest of the model counts as the body.", "", nil)
		return nil, nil, o, false
	}
	return ids, a.drapePins(), o, true
}

func (a *App) drapeNow() {
	ids, pins, o, ok := a.drapeStart()
	if !ok {
		return
	}
	a.runJob("Draping the cloth...", func() func() {
		d, err := a.M.NewDrape(ids, pins, o)
		if err != nil {
			return func() { a.showToast(capFirst(err.Error())+".", "", nil) }
		}
		if d.Count()*150 > 900000 {
			return func() {
				a.showToast("That is a lot of cloth to drape at once ("+plural(d.Count(), "vertex", "vertices")+"). Select a smaller part.", "", nil)
			}
		}
		frames := d.Settle(150, nil)
		return func() {
			n := a.M.SetPositions(d.IDs(), d.Positions())
			if n == 0 {
				a.showToast("Nothing moved: the cloth is already at rest.", "", nil)
				return
			}
			a.showToast("Draped "+plural(n, "vertex", "vertices")+" ("+strconv.Itoa(frames)+" steps).", "Undo", a.undo)
		}
	})
}

func (a *App) drapeRecord() {
	d := &a.cl.d
	secs, ok := a.clothNum(d.secs, 1, 10, "Seconds")
	if !ok {
		return
	}
	ids, pins, o, ok := a.drapeStart()
	if !ok {
		return
	}
	frames := int(math.Round(float64(secs) * 24))
	a.runJob("Recording the cloth...", func() func() {
		sim, err := a.M.NewDrape(ids, pins, o)
		if err != nil {
			return func() { a.showToast(capFirst(err.Error())+".", "", nil) }
		}
		if sim.Count()*frames > 900000 {
			return func() {
				a.showToast("That is too much to record at once ("+plural(sim.Count(), "vertex", "vertices")+" for "+plural(frames, "picture", "pictures")+"). Select a smaller part or record fewer seconds.", "", nil)
			}
		}
		rest := a.M.RestOf()
		clip := sim.Record("Drape", frames, rest, nil)
		return func() {
			a.M.SetClip(clip)
			dd := &a.cl.d
			dd.pv, dd.pvClip, dd.img, dd.imgKey, dd.pvAt = nil, nil, nil, "", -1
			dd.f, dd.frame, dd.play, dd.last = 0, "0", true, time.Time{}
			dd.sig, dd.sigOK = a.drapeSig(clip), true
			a.showToast("Recorded "+plural(frames, "picture", "pictures")+" of "+plural(sim.Count(), "vertex", "vertices")+".", "", nil)
		}
	})
}

func (a *App) drapeApplyFrame(c *core.Clip) {
	d := &a.cl.d
	n := a.M.ApplyClipFrame(c, d.f)
	if n == 0 {
		a.showToast("Nothing moved: the model already looks like this picture.", "", nil)
		return
	}
	a.showToast("Picture "+strconv.Itoa(int(d.f))+" is now the shape of the model.", "Undo", a.undo)
}

func (a *App) drapeClear() {
	a.M.SetClip(nil)
	a.drapeDrop()
	a.showToast("The recorded animation was removed.", "", nil)
}

func (a *App) drapeExport(c *core.Clip) {
	e := a.exp
	if f := e.badNumber(); f != "" {
		a.showToast("Enter a number for "+f+" on the Export screen. Nothing was written.", "", nil)
		return
	}
	scale := core.Parse(e.scales)
	mx, my, mz := core.Parse(e.offx), core.Parse(e.offy), core.Parse(e.offz)
	path, ok := a.askExportPath("OBJ frames", "obj")
	if !ok {
		return
	}
	mark, markEnd := a.markText(), a.S.Mark.EndText()
	a.runJob("Saving the pictures...", func() func() {
		n, err := core.ExportClipOBJ(path, a.M, c, scale, mx, my, mz, mark, markEnd)
		return func() {
			if err != nil {
				a.exportDone(path, err)
				return
			}
			a.exportNote = ""
			a.showToast("Saved "+plural(n, "model file", "model files")+" numbered one after another, next to "+baseName(path)+".", "", nil)
		}
	})
}

// drapePreview draws the clip in a small picture and keeps it playing.
func (a *App) drapePreview(x, y, w, h float32, c *core.Clip) {
	u, th, cv := a.UI, a.UI.Th, a.nodes.canvasView
	d := &a.cl.d
	now := u.In.Now
	if now.IsZero() {
		now = time.Now()
	}
	n := float32(c.Frames + 1) // pictures
	if d.play {
		if !d.last.IsZero() {
			dt := float32(now.Sub(d.last).Seconds())
			if dt > 0.1 {
				dt = 0.1
			}
			d.f += dt * float32(c.Fps)
		}
		d.last = now
		if d.f >= n-1 {
			if d.loop {
				d.f = float32(math.Mod(float64(d.f), float64(n)))
			} else {
				d.f, d.play = n-1, false
			}
		}
		if !u.Focused("cl-frame") {
			d.frame = strconv.Itoa(int(d.f))
		}
		u.Wake(16 * time.Millisecond)
	} else {
		d.last = time.Time{}
	}
	if d.f < 0 || d.f != d.f {
		d.f = 0
	}
	if d.pv == nil || d.pvClip != c || d.pvRev != a.M.Rev() {
		d.pv = a.M.NewPosePreview(c)
		d.pvClip, d.pvRev, d.pvAt, d.img = c, a.M.Rev(), -1, nil
		d.sc = a.newScene()
		lo, hi := d.pv.Lo, d.pv.Hi
		sph := ttView{cx: (lo[0] + hi[0]) / 2, cy: (lo[1] + hi[1]) / 2, cz: (lo[2] + hi[2]) / 2}
		dx, dy, dz := hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2]
		sph.r = float32(math.Sqrt(float64(dx*dx+dy*dy+dz*dz))) / 2 * 0.62 // the box's corners may leave the picture
		if !finite(sph.r) || sph.r < 1e-3 {
			sph, _ = a.ttBounds()
		}
		d.sc.sph = sph
		d.sc.src = d.pv.M
		if !d.haveView {
			d.yaw, d.pitch, _ = bestView(d.pv.M)
			d.haveView = true
		}
	}
	// dragging the picture turns it
	in := u.In
	inside := in.MX >= x && in.MX < x+w && in.MY >= y && in.MY < y+h
	if in.Pressed[0] && inside {
		d.drag, d.mx, d.my = true, in.MX, in.MY
	}
	if d.drag {
		if !in.Down[0] {
			d.drag = false
		} else {
			d.yaw -= (in.MX - d.mx) * 0.01
			d.pitch += (in.MY - d.my) * 0.01
			d.pitch = float32(math.Max(-1.5, math.Min(1.5, float64(d.pitch))))
			d.mx, d.my = in.MX, in.MY
		}
	}
	rw, rh := maxInt(int(w-2), 16), maxInt(int(h-2), 16)
	ss := 1
	if !d.play && !d.drag && len(d.pv.M.Triangles) <= 12000 {
		ss = 2
	}
	frame := int(d.f)
	key := strconv.Itoa(frame) + "|" + strconv.Itoa(rw) + "x" + strconv.Itoa(rh) + "|" + strconv.Itoa(ss) + "|" +
		ftoa(d.yaw) + "," + ftoa(d.pitch) + "|" + strconv.Itoa(int(th.Canvas.R)) + "|" + strconv.FormatUint(d.pvRev, 10)
	if !u.C.Skip && (d.img == nil || d.imgKey != key) {
		d.pv.Show(float32(frame))
		d.img = shrinkOpaque(a.shotRender(d.sc, rw, rh, ss, d.yaw, d.pitch, false, bgTheme))
		d.imgKey = key
	}
	_ = cv
	if d.img != nil {
		u.C.DrawImageRounded(d.img, imageRect(x+1, y+1, w-2, h-2), round(u.dp(4)))
	}
}

// drawPins marks the pinned vertices with a small blue diamond.
func (cv *canvasView) drawPins(u *UI, m *core.Model, pins map[int]bool) {
	if len(pins) == 0 || (cv.look != nil && cv.look.clean) {
		return
	}
	c, th := u.C, u.Th
	col := th.Helper
	r := cv.nodeHalf(u) + u.dp(4)
	for id := range pins {
		n := m.Nodes[id]
		if n == nil || cv.hide.effN[id] {
			continue
		}
		x, y := cv.px(n), cv.py(n)
		if x < cv.ox-r || y < cv.oy-r {
			continue
		}
		c.Line(x, y-r, x+r, y, 1.5*u.Sc, col)
		c.Line(x+r, y, x, y+r, 1.5*u.Sc, col)
		c.Line(x, y+r, x-r, y, 1.5*u.Sc, col)
		c.Line(x-r, y, x, y-r, 1.5*u.Sc, col)
	}
}
