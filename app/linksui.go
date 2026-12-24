package app

import (
	"sort"

	"forge/core"
)

// Links: the connections a scene file lists besides its faces (its edges). The Links panel in the Tools tab makes them
// between vertices, shows and edits the one between two selected vertices, and the editors draw them as thin blue lines.

// linkUI is what the Links panel keeps between frames.
type linkUI struct {
	off   bool     // the lines are hidden (the links themselves are kept)
	id    int      // the link whose details are in the fields below (0 = none)
	rev   uint64   // the model revision they were read at
	name  string   // its name
	vals  []string // the plain values of its settings, in order (tied settings keep an empty string)
	focus string   // the field that had the keyboard last frame
}

const maxLinkRows = 8 // settings shown in the panel; the rest stay as they are

// linkTemplate is the id of the newest link, whose settings new links copy (0 when there is none).
func (a *App) linkTemplate() int {
	all := a.M.LinkList()
	if len(all) == 0 {
		return 0
	}
	return all[len(all)-1].ID
}

// linkPair is the two selected vertices, when exactly two are selected.
func (a *App) linkPair() (int, int, bool) {
	if len(a.nodes.set) != 2 {
		return 0, 0, false
	}
	ids := a.nodes.set.ids()
	sort.Ints(ids)
	return ids[0], ids[1], true
}

func (a *App) linkMake() {
	p, q, ok := a.linkPair()
	if !ok {
		a.showToast("Select two vertices to link them.", "", nil)
		return
	}
	if _, made := a.M.AddLink(p, q, a.linkTemplate()); !made {
		a.showToast("Those two vertices are already linked.", "", nil)
		return
	}
	a.showToast("Linked the two vertices.", "Undo", a.undo)
}

// linkRemove removes the links between the selected vertices (or every link of a single selected vertex).
func (a *App) linkRemove() {
	sel := a.nodes.set
	if len(sel) == 0 {
		a.showToast("Select the vertices whose links should go.", "", nil)
		return
	}
	var ids []int
	for _, l := range a.M.LinksOf(sel.ids()) {
		if len(sel) == 1 || (sel[l.A] && sel[l.B]) {
			ids = append(ids, l.ID)
		}
	}
	if n := a.M.RemoveLinks(ids); n > 0 {
		a.showToast("Removed "+plural(n, "link", "links")+".", "Undo", a.undo)
	} else {
		a.showToast("No links to remove there.", "", nil)
	}
}

func (a *App) linkClear() {
	var ids []int
	for _, l := range a.M.LinkList() {
		ids = append(ids, l.ID)
	}
	if n := a.M.RemoveLinks(ids); n > 0 {
		a.showToast("Removed all "+plural(n, "link", "links")+".", "Undo", a.undo)
	} else {
		a.showToast("There are no links.", "", nil)
	}
}

// linkFromFaces adds a link along every side of the selected faces, or of every face when none is selected.
func (a *App) linkFromFaces() {
	var faces []int
	if a.selFrom == ScrTris && len(a.tris.set) > 0 {
		faces = a.tris.set.ids()
	}
	if n, _ := a.M.Counts(); n == 0 {
		a.showToast("Add some faces first.", "", nil)
		return
	}
	n := a.M.LinkFromFaces(faces, a.linkTemplate())
	if n == 0 {
		a.showToast("Every side already has a link.", "", nil)
		return
	}
	a.showToast("Added "+plural(n, "link", "links")+" along the sides of the faces.", "Undo", a.undo)
}

// linkRead loads the fields for the link joining two selected vertices; it does nothing while a field is being typed in.
func (a *App) linkRead(info core.LinkInfo, rev uint64) {
	k := &a.lk
	if k.id == info.ID && k.rev == rev {
		return
	}
	if k.id == info.ID && k.focus != "" && a.UI.focus == k.focus {
		return
	}
	k.id, k.rev, k.name = info.ID, rev, info.Name
	k.vals = make([]string, len(info.Attrs))
	for i, at := range info.Attrs {
		if at.Node < 0 {
			k.vals[i] = at.Val
		}
	}
}

// linkCommit writes a field back when it lost the keyboard (or Enter was pressed in it).
func (a *App) linkCommit(info core.LinkInfo) {
	u, k := a.UI, &a.lk
	now := ""
	if u.focus != k.focus && k.focus != "" || a.enterIn(k.focus) {
		now = k.focus
	}
	if now == "" {
		k.focus = u.focus
		if len(k.focus) < 3 || k.focus[:3] != "lk-" {
			k.focus = ""
		}
		return
	}
	var err error
	switch {
	case now == "lk-name":
		if k.name != info.Name {
			err = a.M.RenameLink(info.ID, k.name)
		}
	default:
		for i, at := range info.Attrs {
			if now == "lk-v"+itoa(i) && at.Node < 0 && i < len(k.vals) && k.vals[i] != at.Val {
				err = a.M.SetLinkAttr(info.ID, at.Key, k.vals[i])
			}
		}
	}
	if err != nil {
		a.showToast(err.Error()+".", "", nil)
	}
	k.rev = 0 // read the model again
	k.focus = u.focus
	if len(k.focus) < 3 || k.focus[:3] != "lk-" {
		k.focus = ""
	}
}

func (a *App) enterIn(id string) bool {
	if id == "" || a.UI.focus != id {
		return false
	}
	for _, k := range a.UI.In.Keys {
		if k.Key == KeyEnter {
			return true
		}
	}
	return false
}

// linksPanelHeight is the height of the panel body for the links panel, which grows with the details of a pair.
func (a *App) linksPanelHeight(info *core.LinkInfo) float32 {
	u := a.UI
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	cf := u.F(4, 12)
	h := row + 2*btn + (cf.Ascent + cf.Descent)
	if info != nil {
		rows := len(info.Attrs)
		if rows > maxLinkRows {
			rows = maxLinkRows
		}
		h += u.dp(8) + row*float32(rows+1) // the name and each setting
		if len(info.Attrs) > maxLinkRows {
			h += cf.Ascent + cf.Descent + u.dp(4)
		}
	}
	return h
}

// linksPanel draws the Links section and returns the y below it.
func (a *App) linksPanel(x, y, w float32, hasMesh bool, caption func(px, py, pw float32, s string)) float32 {
	u, th := a.UI, a.UI.Th
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	cf := u.F(4, 12)
	count := a.M.LinkCount()
	var info *core.LinkInfo
	if p, q, ok := a.linkPair(); ok {
		if l, found := a.M.LinkBetween(p, q); found {
			info = &l
			a.linkRead(l, a.M.Rev())
		}
	}
	if info == nil {
		a.lk.id, a.lk.focus = 0, ""
	}
	showOn := !a.lk.off
	a.panelSumFor("tool-links", plural(count, "link", "links"), false)
	a.panelTogFor("tool-links", "lk-show", &showOn, "")
	y = a.panel("tool-links", "Links", x, y, w, a.linksPanelHeight(info), false, func(px, py, pw float32) {
		a.propLabel(px, py, pw, "Links", itoa(count), th.Text)
		py += row
		if i := a.btnRow("lk-a", px, py, pw, []string{"Link Two", "Unlink"}, hasMesh); i == 0 {
			a.linkMake()
		} else if i == 1 {
			a.linkRemove()
		}
		py += btn
		if i := a.btnRow("lk-b", px, py, pw, []string{"From Faces", "Clear All"}, hasMesh); i == 0 {
			a.linkFromFaces()
		} else if i == 1 {
			a.linkClear()
		}
		py += btn
		caption(px, py, pw, "From Faces: selected faces, or all.")
		py += cf.Ascent + cf.Descent
		if info == nil {
			return
		}
		py += u.dp(8)
		a.linkCommit(*info)
		a.propField(px, py, pw, "Name", "lk-name", &a.lk.name, TextOpts{Invalid: !validLinkNameText(a.lk.name)})
		py += row
		for i, at := range info.Attrs {
			if i >= maxLinkRows {
				caption(px, py, pw, "and "+itoa(len(info.Attrs)-maxLinkRows)+" more, kept as they are.")
				break
			}
			if at.Node >= 0 {
				a.propLabel(px, py, pw, at.Key, "vertex "+itoa(at.Node), th.Muted)
			} else if i < len(a.lk.vals) {
				a.propField(px, py, pw, at.Key, "lk-v"+itoa(i), &a.lk.vals[i], TextOpts{})
			}
			py += row
		}
	})
	if showOn == a.lk.off {
		a.lk.off = !showOn
	}
	a.look.noLinks = a.lk.off
	return y
}

func validLinkNameText(s string) bool {
	if s == "" || len(s) > 120 {
		return false
	}
	for _, r := range s {
		switch r {
		case ' ', '\t', '\r', '\n', '<', '>', '&', '"', '\'', '/', '=', 0:
			return false
		}
	}
	return true
}

// drawLinks draws the live links as thin blue lines between their vertices.
func (cv *canvasView) drawLinks(u *UI, m *core.Model) {
	if cv.look != nil && (cv.look.noLinks || cv.look.clean) {
		return
	}
	pairs := m.LinkPairsLocked()
	if len(pairs) == 0 {
		return
	}
	c, th := u.C, u.Th
	col := th.Helper.WithAlpha(0xe0)
	w, h := cv.vp.Width*cv.sc+cv.ox, cv.vp.Height*cv.sc+cv.oy
	thick := u.dp(1.5) * cv.sc
	for _, p := range pairs {
		a, b := m.Nodes[p[1]], m.Nodes[p[2]]
		if a == nil || b == nil || cv.hide.effN[p[1]] || cv.hide.effN[p[2]] {
			continue
		}
		x0, y0, x1, y1 := cv.px(a), cv.py(a), cv.px(b), cv.py(b)
		if (x0 < cv.ox && x1 < cv.ox) || (x0 > w && x1 > w) || (y0 < cv.oy && y1 < cv.oy) || (y0 > h && y1 > h) {
			continue
		}
		if len(pairs) > 4000 {
			c.LineFast(x0, y0, x1, y1, col)
		} else {
			c.Line(x0, y0, x1, y1, thick, col)
		}
	}
}
