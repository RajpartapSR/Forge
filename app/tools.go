package app

import (
	"sort"
	"strings"

	"forge/core"
)

// The modelling tools: transform, mirror, duplicate, extrude, merge, clean up and the primitives.
// This file is the logic; the Vertices and Faces editors show it as panels.

type toolInputs struct {
	rot, scale, merge, size, seg, symAt string
}

func (a *App) toolInit() {
	if a.tin.rot == "" {
		a.tin = toolInputs{rot: "90", scale: "2", merge: "0.01", size: "10", seg: "12", symAt: "0"}
	}
}

// toolVerts are the vertices a tool works on: the selection of the editor you were last in
// (a selected face counts as its three corners), or the whole mesh when nothing is selected.
func (a *App) toolVerts() (ids []int, whole bool) {
	m := a.M
	seen := map[int]bool{}
	if a.selFrom == ScrTris {
		m.Lock()
		for k := range a.tris.set {
			if t := m.Triangles[k]; t != nil {
				for _, v := range t.IDs {
					if m.Nodes[v] != nil && !seen[v] {
						seen[v] = true
						ids = append(ids, v)
					}
				}
			}
		}
		m.Unlock()
	} else {
		for id := range a.nodes.set {
			seen[id] = true
		}
		m.Lock()
		for id := range seen {
			if m.Nodes[id] != nil {
				ids = append(ids, id)
			}
		}
		m.Unlock()
	}
	if h := a.nodes.hide; h.any() { // a selection kept from before something was hidden must not reach hidden parts
		kept := ids[:0]
		for _, id := range ids {
			if !h.effN[id] {
				kept = append(kept, id)
			}
		}
		ids = kept
	}
	if len(ids) == 0 {
		m.Lock()
		for id := range m.Nodes {
			if !a.nodes.hide.effN[id] { // hidden parts are left alone
				ids = append(ids, id)
			}
		}
		m.Unlock()
		sort.Ints(ids)
		return ids, true
	}
	sort.Ints(ids)
	return ids, false
}

// toolTris are the faces for Extrude and Flip: the selected faces, or the faces whose three corners are all selected vertices.
func (a *App) toolTris() []int {
	if a.selFrom == ScrTris {
		var out []int
		for _, k := range a.tris.set.ids() {
			if !a.nodes.hide.effT[k] {
				out = append(out, k)
			}
		}
		return out
	}
	if len(a.nodes.set) == 0 {
		return nil
	}
	var out []int
	m := a.M
	m.Lock()
	for k, t := range m.Triangles {
		if a.nodes.set[t.IDs[0]] && a.nodes.set[t.IDs[1]] && a.nodes.set[t.IDs[2]] && !a.nodes.hide.effT[k] {
			out = append(out, k)
		}
	}
	m.Unlock()
	sort.Ints(out)
	return out
}

// toolInfoKey is everything the "Applies to" and "Size" lines depend on.
type toolInfoKey struct {
	rev        uint64
	from       Screen
	n          int
	sum, xr    uint64
	hideN      int
	hideT      int
	valid      bool
	target, sz string
}

// toolInfo gives the "Applies to" and "Size" lines. They look at the whole mesh when nothing is selected, so
// the answer is kept until the mesh, the selection or what is hidden changes (it is asked for in every frame).
func (a *App) toolInfo() (target, size string) {
	set := a.nodes.set
	if a.selFrom == ScrTris {
		set = a.tris.set
	}
	k := toolInfoKey{rev: a.M.Rev(), from: a.selFrom, n: len(set), hideN: len(a.nodes.hide.effN), hideT: len(a.nodes.hide.effT)}
	for id := range set {
		k.sum += uint64(id) + 1
		k.xr ^= uint64(id)*0x9e3779b97f4a7c15 + 1
	}
	c := &a.toolMemo
	if c.valid && c.rev == k.rev && c.from == k.from && c.n == k.n && c.sum == k.sum && c.xr == k.xr && c.hideN == k.hideN && c.hideT == k.hideT {
		return c.target, c.sz
	}
	k.target, k.sz, k.valid = a.toolTargetNow(), a.toolSizeNow(), true
	*c = k
	return k.target, k.sz
}

func (a *App) toolTarget() string { t, _ := a.toolInfo(); return t }
func (a *App) toolSize() string   { _, s := a.toolInfo(); return s }

// toolTargetNow is the sentence the panels show under "Applies to".
func (a *App) toolTargetNow() string {
	ids, whole := a.toolVerts()
	if whole {
		if len(ids) == 0 {
			return "Nothing yet"
		}
		return "Whole mesh"
	}
	return plural(len(ids), "vertex", "vertices")
}

// toolSize is the size of the box around what the tools work on.
func (a *App) toolSizeNow() string {
	ids, _ := a.toolVerts()
	w, h, d, ok := a.M.Dimensions(ids)
	if !ok {
		return "-"
	}
	return "X " + core.F2(w) + "  Y " + core.F2(h) + "  Z " + core.F2(d)
}

// selectMade selects what a tool created, in both editors.
func (a *App) selectMade(made core.Made) {
	a.nodes.clear()
	for _, id := range made.Nodes {
		a.nodes.set[id] = true
		a.nodes.sel = id
	}
	a.tris.clear()
	for _, k := range made.Tris {
		a.tris.set[k] = true
		a.tris.sel = k
	}
}

func (a *App) toolNumber(s string) (float32, bool) {
	v, ok := core.ParseFloat(strings.TrimSpace(s))
	if !ok {
		a.showToast("Type a number in the box first.", "", nil)
	}
	return v, ok
}

func axisLetter(a int) string { return axisNames[a] }

func (a *App) toolRotate(axis int) {
	deg, ok := a.toolNumber(a.tin.rot)
	if !ok {
		return
	}
	ids, _ := a.toolVerts()
	if !a.M.RotateNodes(ids, axis, deg) {
		a.showToast("Nothing to rotate.", "", nil)
		return
	}
	a.showToast("Rotated "+a.targetWords(len(ids))+" "+core.F2(deg)+" degrees around "+axisLetter(axis)+".", "Undo", a.undo)
}

// toolScale scales all axes (axis 3) or just one.
func (a *App) toolScale(axis int) {
	f, ok := a.toolNumber(a.tin.scale)
	if !ok {
		return
	}
	if f == 0 {
		a.showToast("A scale of 0 would flatten the mesh. Use Flatten Z for that.", "", nil)
		return
	}
	ids, _ := a.toolVerts()
	s := [3]float32{1, 1, 1}
	if axis == 3 {
		s = [3]float32{f, f, f}
	} else {
		s[axis] = f
	}
	if !a.M.ScaleNodes(ids, s[0], s[1], s[2]) {
		a.showToast("Nothing changed: a scale of 1 leaves the mesh as it is.", "", nil)
		return
	}
	what := "all axes"
	if axis < 3 {
		what = axisLetter(axis)
	}
	a.showToast("Scaled "+a.targetWords(len(ids))+" by "+core.F2(f)+" on "+what+".", "Undo", a.undo)
}

func (a *App) toolMirror(axis int) {
	ids, _ := a.toolVerts()
	if !a.M.MirrorNodes(ids, axis, 0, true) {
		a.showToast("Nothing to mirror.", "", nil)
		return
	}
	a.showToast("Mirrored "+a.targetWords(len(ids))+" across "+axisLetter(axis)+".", "Undo", a.undo)
}

func (a *App) toolMirrorCopy(axis int) {
	ids, _ := a.toolVerts()
	made := a.M.MirrorCopy(ids, axis, 0)
	if len(made.Nodes) == 0 {
		a.showToast("Nothing to copy.", "", nil)
		return
	}
	a.selectMade(made)
	a.showToast("Added a mirrored copy across "+axisLetter(axis)+" = 0. The copy is selected.", "Undo", a.undo)
}

func (a *App) toolCenter() {
	ids, _ := a.toolVerts()
	if !a.M.CenterNodes(ids, [3]bool{true, true, true}) {
		a.showToast("Already centered on the origin.", "", nil)
		return
	}
	a.showToast("Centered "+a.targetWords(len(ids))+" on the origin.", "Undo", a.undo)
}

func (a *App) toolDuplicate() {
	ids, whole := a.toolVerts()
	if len(ids) == 0 {
		a.showToast("Add some vertices first.", "", nil)
		return
	}
	made := a.M.Duplicate(ids)
	a.selectMade(made)
	what := "the whole mesh"
	if !whole {
		what = plural(len(ids), "vertex", "vertices")
	}
	a.showToast("Duplicated "+what+". The copy sits on top of the original and is selected: drag or nudge it away.", "Undo", a.undo)
}

func (a *App) toolExtrude() {
	tris := a.toolTris()
	if len(tris) == 0 {
		a.showToast("Select one or more faces to extrude (in Faces, or all three corners in Vertices).", "", nil)
		return
	}
	made := a.M.ExtrudeTris(tris)
	if len(made.Nodes) == 0 {
		a.showToast("Nothing to extrude.", "", nil)
		return
	}
	a.selectMade(made)
	a.selFrom = a.scr
	a.showToast("Extruded "+plural(len(tris), "face", "faces")+". The new vertices are selected: move them to pull the shape out.", "Undo", a.undo)
}

func (a *App) toolMakeFace() {
	if a.selFrom == ScrTris || len(a.nodes.set) != 3 {
		a.showToast("Select exactly three vertices in Vertices, then Make Face.", "", nil)
		return
	}
	ids := a.nodes.set.ids()
	k := a.M.AddTriangle(ids[0], ids[1], ids[2])
	a.tris.clear()
	a.tris.only(k)
	a.showToast("Made a face from the three vertices.", "Undo", a.undo)
}

func (a *App) toolFlip() {
	tris := a.toolTris()
	if len(tris) == 0 {
		a.showToast("Select faces to flip (in Faces, or all three corners in Vertices).", "", nil)
		return
	}
	n := a.M.FlipTris(tris)
	a.showToast("Flipped "+plural(n, "face", "faces")+" to face the other way.", "Undo", a.undo)
}

func (a *App) toolMerge() {
	d, ok := a.toolNumber(a.tin.merge)
	if !ok {
		return
	}
	if d < 0 {
		a.showToast("The merge distance cannot be negative.", "", nil)
		return
	}
	ids, _ := a.toolVerts()
	n := a.M.MergeByDistance(ids, d)
	if n == 0 {
		a.showToast("No vertices are that close together.", "", nil)
		return
	}
	a.showToast("Merged "+plural(n, "vertex", "vertices")+" into their neighbors.", "Undo", a.undo)
}

func (a *App) toolCheck() {
	h := a.M.Check()
	if h.Problems() == 0 {
		a.showToast("Mesh check: no problems found.", "", nil)
		return
	}
	var parts []string
	if n := len(h.Loose); n > 0 {
		parts = append(parts, plural(n, "loose vertex", "loose vertices"))
	}
	if n := len(h.Degenerate); n > 0 {
		parts = append(parts, plural(n, "flat face", "flat faces"))
	}
	if n := len(h.Duplicate); n > 0 {
		parts = append(parts, plural(n, "repeated face", "repeated faces"))
	}
	if n := h.Overlapping; n > 0 {
		parts = append(parts, plural(n, "overlapping vertex", "overlapping vertices"))
	}
	a.showToast("Mesh check: "+strings.Join(parts, ", ")+".", "Clean Up", a.toolCleanUp)
}

func (a *App) toolCleanUp() {
	v, t := a.M.CleanUp()
	if v == 0 && t == 0 {
		a.showToast("Nothing to clean up.", "", nil)
		return
	}
	a.nodes.clear()
	a.tris.clear()
	a.showToast("Cleaned up: removed "+plural(v, "vertex", "vertices")+" and "+plural(t, "face", "faces")+".", "Undo", a.undo)
}

// toolAdd drops a primitive in at the middle of the current view, facing it.
func (a *App) toolAdd(kind string) {
	size, ok := a.toolNumber(a.tin.size)
	if !ok {
		return
	}
	if size <= 0 {
		a.showToast("The size must be more than 0.", "", nil)
		return
	}
	seg := 12
	if v, ok := core.ParseFloat(strings.TrimSpace(a.tin.seg)); ok && v >= 1 {
		seg = int(v)
	}
	cv := a.nodes.canvasView
	if a.selFrom == ScrTris {
		cv = a.tris.canvasView
	}
	vd := views[a.view]
	var c [3]float32
	if a.view == orbitView {
		vd = views[0] // the free view has no flat plane to center on: the shape is built flat on the Top plane at the origin
	} else {
		c[vd.h] = cv.wx(cv.ox + cv.vp.Width*cv.sc/2)
		c[vd.v] = cv.wy(cv.oy + cv.vp.Height*cv.sc/2)
	}
	made := a.M.AddPrimitive(kind, size, seg, c, vd.h, vd.v, vd.d)
	if len(made.Nodes) == 0 {
		a.showToast("Could not add that shape.", "", nil)
		return
	}
	a.selectMade(made)
	a.showToast("Added a "+kind+" in the "+vd.name+" view. It is selected.", "Undo", a.undo)
}

// toolWhole says whether the tools would work on the whole mesh (nothing usable is selected). It stops at the
// first selected vertex, so it is cheap enough to ask in every frame.
func (a *App) toolWhole() bool {
	m := a.M
	m.Lock()
	defer m.Unlock()
	if a.selFrom == ScrTris {
		for k := range a.tris.set {
			if t := m.Triangles[k]; t != nil {
				for _, v := range t.IDs {
					if m.Nodes[v] != nil && !a.nodes.hide.effN[v] {
						return false
					}
				}
			}
		}
		return true
	}
	for id := range a.nodes.set {
		if m.Nodes[id] != nil && !a.nodes.hide.effN[id] {
			return false
		}
	}
	return true
}

func (a *App) targetWords(n int) string {
	if a.toolWhole() {
		return "the whole mesh"
	}
	return plural(n, "vertex", "vertices")
}
