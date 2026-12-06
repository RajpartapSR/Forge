package app

import (
	"forge/core"
)

// Hiding clears the view of parts you are not working on. Hidden parts are only out of sight: they are still
// in the mesh, they stay in exports and in the Mesh menu commands, and they come back with Reveal Hidden.
// They cannot be picked or selected, so the tools and Delete never touch them.

// hideState is what is hidden, shared by the Vertices and Faces editors.
type hideState struct {
	nodes, tris pickSet // what you hid
	effN, effT  pickSet // what is out of sight because of that (derived, see refresh)
}

func newHideState() *hideState {
	return &hideState{nodes: pickSet{}, tris: pickSet{}, effN: pickSet{}, effT: pickSet{}}
}

func (h *hideState) any() bool { return len(h.nodes) > 0 || len(h.tris) > 0 }

// clear reveals everything.
func (h *hideState) clear() {
	h.nodes, h.tris, h.effN, h.effT = pickSet{}, pickSet{}, pickSet{}, pickSet{}
}

// refresh works out what is out of sight. A face is hidden when you hid it or any of its corners. A vertex is
// hidden when you hid it, or when you hid one of its faces and every face it has is now hidden (so hiding a
// face does not leave its loose corners floating around). Hiding vertices leaves their neighbors visible.
// Hidden things that no longer exist are forgotten.
func (h *hideState) refresh(m *core.Model) {
	if !h.any() {
		if len(h.effN)+len(h.effT) > 0 {
			h.effN, h.effT = pickSet{}, pickSet{}
		}
		return
	}
	m.Lock()
	defer m.Unlock()
	for id := range h.nodes {
		if m.Nodes[id] == nil {
			delete(h.nodes, id)
		}
	}
	for id := range h.tris {
		if m.Triangles[id] == nil {
			delete(h.tris, id)
		}
	}
	effN, effT := pickSet{}, pickSet{}
	for id := range h.nodes {
		effN[id] = true
	}
	shown := map[int]bool{}   // vertices that have a face you can see
	faceHid := map[int]bool{} // vertices of a face you hid yourself
	for k, t := range m.Triangles {
		if h.tris[k] {
			for _, v := range t.IDs {
				faceHid[v] = true
			}
		}
		if h.tris[k] || h.nodes[t.IDs[0]] || h.nodes[t.IDs[1]] || h.nodes[t.IDs[2]] {
			effT[k] = true
			continue
		}
		for _, v := range t.IDs {
			shown[v] = true
		}
	}
	for v := range faceHid {
		if !shown[v] {
			effN[v] = true
		}
	}
	h.effN, h.effT = effN, effT
}

func (a *App) refreshHide() { a.nodes.hide.refresh(a.M) }

// hideKeys: H hides the selection, Shift+H hides everything else, Ctrl+H reveals, L selects what is linked.
func (a *App) hideKeys(in *Input) {
	for _, k := range in.Keys {
		switch {
		case a.keyIs(k, "hide"):
			a.hideSelection(false)
		case a.keyIs(k, "hide-others"):
			a.hideSelection(true)
		case a.keyIs(k, "reveal"):
			a.revealAll()
		case a.keyIs(k, "linked"):
			a.selectLinked()
		}
	}
}

// editingParts reports which kind of part the open editor selects: vertices, faces, or neither.
func (a *App) editingParts() (nodes, tris bool) {
	return a.scr == ScrNodes, a.scr == ScrTris && !a.tris.build
}

// hideSelection hides the selected vertices or faces of the open editor, or everything else when others is set.
func (a *App) hideSelection(others bool) {
	nodes, tris := a.editingParts()
	if !nodes && !tris {
		a.showToast("Open Vertices or Faces to hide parts.", "", nil)
		return
	}
	h := a.nodes.hide
	m := a.M
	var sel pickSet
	var all []int
	if nodes {
		sel = a.nodes.set
		m.Lock()
		all = m.SortedNodeIDs()
		m.Unlock()
	} else {
		sel = a.tris.set
		m.Lock()
		all = m.SortedTriIDs()
		m.Unlock()
	}
	if len(sel) == 0 {
		a.showToast("Select something first, then hide it.", "", nil)
		return
	}
	var target pickSet
	if nodes {
		target = h.nodes
	} else {
		target = h.tris
	}
	n := 0
	for _, id := range all {
		if sel[id] != others && !target[id] {
			target[id] = true
			n++
		}
	}
	if n == 0 {
		a.showToast("Nothing to hide.", "", nil)
		return
	}
	a.refreshHide()
	if !others {
		if nodes {
			a.nodes.clear()
		} else {
			a.tris.clear()
		}
	}
	what := plural(n, "vertex", "vertices")
	if tris {
		what = plural(n, "face", "faces")
	}
	a.showToast("Hid "+what+". Ctrl+H brings them back.", "Reveal", a.revealAll)
}

// revealAll shows everything again.
func (a *App) revealAll() {
	h := a.nodes.hide
	if !h.any() {
		a.showToast("Nothing is hidden.", "", nil)
		return
	}
	h.clear()
	a.showToast("Everything is visible again.", "", nil)
}

// selectLinked selects everything joined to the selection by faces.
func (a *App) selectLinked() {
	if a.scr == ScrUV {
		e := a.uv
		if len(e.sel) == 0 {
			a.showToast("Select a corner or a face first, then press L to select its whole island.", "", nil)
			return
		}
		for _, r := range a.M.LinkedUV(e.refs()) {
			e.sel[r] = true
		}
		return
	}
	nodes, tris := a.editingParts()
	switch {
	case nodes:
		if len(a.nodes.set) == 0 {
			a.showToast("Select a vertex first, then press L to select its connected parts.", "", nil)
			return
		}
		for _, id := range a.M.LinkedNodes(a.nodes.set.ids()) {
			if !a.nodes.hide.effN[id] {
				a.nodes.set[id] = true
				a.nodes.sel = id
			}
		}
	case tris:
		if len(a.tris.set) == 0 {
			a.showToast("Select a face first, then press L to select its connected parts.", "", nil)
			return
		}
		for _, id := range a.M.LinkedTriangles(a.tris.set.ids()) {
			if !a.tris.hide.effT[id] {
				a.tris.set[id] = true
				a.tris.sel = id
			}
		}
	default:
		a.showToast("Open Vertices or Faces to select.", "", nil)
	}
}

// hiddenText is the note shown in the corner of the view while something is hidden.
func (cv *canvasView) hiddenText(faces bool) string {
	if !cv.hide.any() {
		return ""
	}
	if faces {
		return "  |  " + itoa(len(cv.hide.effT)) + " hidden"
	}
	return "  |  " + itoa(len(cv.hide.effN)) + " hidden"
}

// HiddenCount is how many vertices are out of sight right now.
func (a *App) HiddenCount() int { return len(a.nodes.hide.effN) }

// NodeScreenPos is where a vertex is drawn in the Vertices editor, in window pixels. The preview tests use it
// to aim at vertices instead of hard-coding pixel positions that change when the framing changes.
func (a *App) NodeScreenPos(id int) (x, y float32, ok bool) {
	a.M.Lock()
	defer a.M.Unlock()
	n := a.M.Nodes[id]
	if n == nil {
		return 0, 0, false
	}
	e := a.nodes
	return e.px(n), e.py(n), true
}
