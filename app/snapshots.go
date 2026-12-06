package app

import (
	"image"
	"strings"
	"time"

	"forge/core"
)

// Snapshots (Edit > Save Snapshot, and the Snapshots panel in Vertices and Faces): named save points of the mesh that
// stay with the project. A snapshot can be shown as a grey ghost behind the model to compare, and restored (one undo
// step). The storing is core/snapshots.go; this file is the panel, the ghost and the automatic checkpoints.

type snapState struct {
	name    string // what is typed in the name box
	sel     int    // the highlighted snapshot (its id)
	cmp     int    // the snapshot shown as a ghost (its id, 0 for none)
	cmpName string
	ghost   [][6]float32
	diff    core.SnapDiff
	diffRev uint64
	autoAt  time.Time
	autoRev uint64
}

const autoSnapEvery = 10 * time.Minute

// SnapshotCount is how many snapshots there are. The preview tests use it.
func (a *App) SnapshotCount() int { return len(a.M.Snapshots()) }

// Comparing is the name of the snapshot shown as a ghost ("" for none). The preview tests use it.
func (a *App) Comparing() string {
	if a.snap.cmp == 0 {
		return ""
	}
	return a.snap.cmpName
}

func (a *App) saveSnapshot(name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		n := 1
		for _, s := range a.M.Snapshots() {
			if !s.Auto {
				n++
			}
		}
		name = "Snapshot " + itoa(n)
	}
	if len(name) > 40 {
		name = name[:40]
	}
	id := a.M.SaveSnapshot(name, time.Now(), false)
	if id == 0 {
		a.showToast("There is nothing to save yet. Add or import a mesh first.", "", nil)
		return
	}
	a.snap.sel = id
	a.showToast("Saved the snapshot “"+name+"”. Find it in the Snapshots panel in Vertices or Faces.", "", nil)
}

// snapAuto saves an automatic checkpoint every ten minutes while the model is being changed.
func (a *App) snapAuto(now time.Time) {
	s := &a.snap
	if !a.ready() {
		return
	}
	if s.autoAt.IsZero() {
		s.autoAt, s.autoRev = now, a.M.Rev()
		return
	}
	if now.Sub(s.autoAt) < autoSnapEvery {
		return
	}
	s.autoAt = now
	if rev := a.M.Rev(); rev != s.autoRev {
		s.autoRev = rev
		a.M.SaveSnapshot("Auto "+now.Format("15:04"), now, true)
	}
}

func (a *App) stopCompare() {
	a.snap.cmp, a.snap.cmpName, a.snap.ghost = 0, "", nil
}

func (a *App) compareWith(e core.SnapEntry) {
	if a.snap.cmp == e.ID {
		a.stopCompare()
		return
	}
	a.snap.cmp, a.snap.cmpName = e.ID, e.Name
	a.snap.ghost = a.M.SnapshotSegments(e.ID, 60000)
	a.snap.diffRev = ^uint64(0)
}

func (a *App) restoreSnapshot(e core.SnapEntry) {
	if !a.M.RestoreSnapshot(e.ID) {
		return
	}
	a.stopCompare()
	a.nodes.clear()
	a.tris.clear()
	a.afterHistory()
	a.showToast("Restored “"+e.Name+"”.", "Undo", a.undo)
}

func (a *App) confirmDeleteSnapshot(e core.SnapEntry) {
	a.dlg = &Dialog{
		Icon: IconTrash, Title: "Delete this snapshot?", Danger: true,
		Message: "“" + e.Name + "” will be removed for good. Your model is not changed.",
		Primary: "Delete", Secondary: "Cancel",
		OnPrimary: func() {
			if a.snap.cmp == e.ID {
				a.stopCompare()
			}
			a.M.DeleteSnapshot(e.ID)
		},
	}
}

const snapRowDP = 28

// snapPanelHeight is the height the Snapshots panel needs for its content.
func (a *App) snapPanelHeight() float32 {
	u := a.UI
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	n := len(a.M.Snapshots())
	if n > 8 {
		n = 8
	}
	h := row + btn
	if n == 0 {
		h += u.dp(16)
	} else {
		h += float32(n)*u.dp(snapRowDP) + u.dp(8) + btn
		if a.snap.cmp != 0 {
			h += 3 * u.dp(18)
		}
	}
	return h
}

func (a *App) snapPanel(px, py, pw float32, hasMesh bool, caption func(x, y, w float32, s string)) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	s := &a.snap
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	a.propField(px, py, pw, "Name", "snap-name", &s.name, TextOpts{Hint: "Snapshot name", MaxLen: 40})
	py += row
	if u.Button("snap-save", px, py, pw, u.dp(toolBtnH), "Save Snapshot", BtnTonal, nil, hasMesh) {
		a.saveSnapshot(s.name)
		s.name = ""
		u.focus = ""
	}
	py += btn
	all := a.M.Snapshots()
	if len(all) == 0 {
		caption(px, py, pw, "No snapshots yet.")
		return
	}
	// newest first, at most eight rows
	list := make([]core.SnapEntry, 0, len(all))
	for i := len(all) - 1; i >= 0; i-- {
		list = append(list, all[i])
	}
	more := 0
	if len(list) > 8 {
		more = len(list) - 8
		list = list[:8]
	}
	_ = more
	found := false
	for _, e := range list {
		if e.ID == s.sel {
			found = true
		}
	}
	if !found {
		s.sel = list[0].ID
	}
	rh := u.dp(snapRowDP)
	f, sf := u.F(4, 13), u.F(4, 11.5)
	var cur core.SnapEntry
	for i, e := range list {
		ry := py + float32(i)*rh
		id := "snap-r" + itoa(e.ID)
		hover, _, clicked := u.behave(id, px, ry, pw, rh, true)
		if clicked {
			s.sel = e.ID
		}
		if e.ID == s.sel {
			cur = e
			c.FillRoundRect(px, ry+u.dp(1), pw, rh-u.dp(2), u.dp(4), th.PillBg)
		} else if hover {
			c.FillRoundRect(px, ry+u.dp(1), pw, rh-u.dp(2), u.dp(4), th.Row)
		}
		when := e.At.Format("Jan 2 15:04")
		if time.Since(e.At) < 24*time.Hour && e.At.Day() == time.Now().Day() {
			when = e.At.Format("15:04")
		}
		ww := sf.Width(when)
		name := e.Name
		if e.Auto {
			name = "⟲ " + name
		}
		nameCol := th.Text
		if s.cmp == e.ID {
			nameCol = th.AccentText
		}
		c.Text(f, f.Fit(name, pw-ww-u.dp(22)), px+u.dp(8), ry+rh/2+(f.Ascent-f.Descent)/2, nameCol)
		c.Text(sf, when, px+pw-ww-u.dp(8), ry+rh/2+(sf.Ascent-sf.Descent)/2, th.Muted)
	}
	py += float32(len(list))*rh + u.dp(8)
	cmpLabel := "Compare"
	if s.cmp == cur.ID {
		cmpLabel = "Stop"
	}
	if i := a.btnRow("snap-act", px, py, pw, []string{cmpLabel, "Restore", "Delete"}, true); i >= 0 {
		switch i {
		case 0:
			a.compareWith(cur)
		case 1:
			a.restoreSnapshot(cur)
		case 2:
			a.confirmDeleteSnapshot(cur)
		}
	}
	py += btn
	if s.cmp != 0 {
		if rev := a.M.Rev(); rev != s.diffRev {
			if d, ok := a.M.CompareSnapshot(s.cmp); ok {
				s.diff = d
			}
			s.diffRev = rev
		}
		d := s.diff
		caption(px, py, pw, "Against “"+s.cmpName+"” (grey ghost)")
		py += u.dp(18)
		caption(px, py, pw, itoa(d.Moved)+" moved, "+itoa(d.Added)+" added, "+itoa(d.Removed)+" removed")
		py += u.dp(18)
		caption(px, py, pw, "Size change  X "+signed(d.Size[0])+"  Y "+signed(d.Size[1])+"  Z "+signed(d.Size[2]))
	}
}

func signed(v float32) string {
	if v > 0 {
		return "+" + core.F2(v)
	}
	return core.F2(v)
}

// drawGhost draws the snapshot being compared as thin grey lines behind the model.
func (cv *canvasView) drawGhost(u *UI) {
	if len(cv.ghost) == 0 || cv.cleanOn() {
		return
	}
	col := u.Th.Muted.WithAlpha(0xa0)
	vd := cv.vdef()
	for _, s := range cv.ghost {
		var x0, y0, x1, y1 float32
		if cv.view == orbitView {
			h0, v0, _ := cv.cam.project(s[0], s[1], s[2])
			h1, v1, _ := cv.cam.project(s[3], s[4], s[5])
			x0, y0, x1, y1 = cv.sx(h0), cv.sy(v0), cv.sx(h1), cv.sy(v1)
		} else {
			x0, y0 = cv.sx(s[vd.h]), cv.sy(s[vd.v])
			x1, y1 = cv.sx(s[3+vd.h]), cv.sy(s[3+vd.v])
		}
		if (x0 < cv.ox && x1 < cv.ox) || (y0 < cv.oy && y1 < cv.oy) ||
			(x0 > cv.ox+cv.vp.Width*cv.sc && x1 > cv.ox+cv.vp.Width*cv.sc) || (y0 > cv.oy+cv.vp.Height*cv.sc && y1 > cv.oy+cv.vp.Height*cv.sc) {
			continue
		}
		u.C.LineFast(x0, y0, x1, y1, col)
	}
	_ = image.Rect
}
