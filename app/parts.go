package app

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"forge/core"
)

// Parts are named groups of vertices ("Handle", "Blade"...). They let you select or hide a piece of a model
// in one click. A part is only a label on vertices: it is not saved in exported files, it follows the
// vertices by number, and it is kept between sessions in parts.txt next to the saved mesh.

type part struct {
	name  string
	nodes pickSet
}

const maxParts = 64

// partsPath is the file the parts are kept in.
func (a *App) partsPath() string { return filepath.Join(a.dataDir, "parts.txt") }

// partsSave writes the parts to disk (best effort).
func (a *App) partsSave() {
	if a.dataDir == "" {
		return
	}
	if len(a.parts) == 0 {
		os.Remove(a.partsPath())
		return
	}
	var sb strings.Builder
	for _, p := range a.parts {
		ids := p.nodes.ids()
		parts := make([]string, len(ids))
		for i, id := range ids {
			parts[i] = strconv.Itoa(id)
		}
		sb.WriteString(p.name + "\t" + strings.Join(parts, ",") + "\n")
	}
	core.WriteFileSafe(a.partsPath(), []byte(sb.String()))
}

// partsLoad reads the parts back, keeping only vertices that exist in the mesh that was just loaded.
func (a *App) partsLoad() {
	a.parts = nil
	if a.dataDir == "" {
		return
	}
	data, err := os.ReadFile(a.partsPath())
	if err != nil {
		return
	}
	a.M.Lock()
	defer a.M.Unlock()
	for _, line := range strings.Split(string(data), "\n") {
		name, list, ok := strings.Cut(strings.TrimRight(line, "\r"), "\t")
		name = cleanPartName(name)
		if !ok || name == "" || len(a.parts) >= maxParts {
			continue
		}
		p := &part{name: name, nodes: pickSet{}}
		for _, f := range strings.Split(list, ",") {
			if id, err := strconv.Atoi(strings.TrimSpace(f)); err == nil && a.M.Nodes[id] != nil {
				p.nodes[id] = true
			}
		}
		if len(p.nodes) > 0 {
			a.parts = append(a.parts, p)
		}
	}
}

// partsClear forgets every part (a new mesh was loaded or everything was deleted).
func (a *App) partsClear() {
	a.parts = nil
	a.partName = ""
	a.partsSave()
}

func cleanPartName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '\t' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 32 {
		s = string(r[:32])
	}
	return s
}

// uniquePartName makes the name unique among the parts by adding a number when needed.
func (a *App) uniquePartName(name string) string {
	if name == "" {
		name = "Part"
	}
	taken := func(n string) bool {
		for _, p := range a.parts {
			if strings.EqualFold(p.name, n) {
				return true
			}
		}
		return false
	}
	if !taken(name) {
		return name
	}
	for i := 2; ; i++ {
		if n := name + " " + strconv.Itoa(i); !taken(n) {
			return n
		}
	}
}

// selectedVerts are the vertices of the current selection (a selected face counts as its corners); nil if nothing is selected.
func (a *App) selectedVerts() []int {
	ids, whole := a.toolVerts()
	if whole {
		return nil
	}
	return ids
}

// partIDs are the vertices of a part that still exist.
func (a *App) partIDs(p *part) []int {
	a.M.Lock()
	defer a.M.Unlock()
	var out []int
	for id := range p.nodes {
		if a.M.Nodes[id] != nil {
			out = append(out, id)
		}
	}
	sort.Ints(out)
	return out
}

// newPart makes a part from the selection.
func (a *App) newPart() {
	ids := a.selectedVerts()
	if len(ids) == 0 {
		a.showToast("Select some vertices or faces first, then make them a part.", "", nil)
		return
	}
	if len(a.parts) >= maxParts {
		a.showToast("That is the most parts Forge keeps ("+itoa(maxParts)+"). Delete one first.", "", nil)
		return
	}
	name := a.uniquePartName(cleanPartName(a.partName))
	p := &part{name: name, nodes: pickSet{}}
	for _, id := range ids {
		p.nodes[id] = true
	}
	a.parts = append(a.parts, p)
	a.partName = ""
	a.partsSave()
	a.showToast("Made part \""+name+"\" from "+plural(len(ids), "vertex", "vertices")+".", "", nil)
}

// addToPart adds the selected vertices to a part; remove takes them out instead.
func (a *App) addToPart(p *part, remove bool) {
	ids := a.selectedVerts()
	if len(ids) == 0 {
		a.showToast("Select some vertices or faces first.", "", nil)
		return
	}
	for _, id := range ids {
		if remove {
			delete(p.nodes, id)
		} else {
			p.nodes[id] = true
		}
	}
	if len(p.nodes) == 0 { // an empty part is not worth keeping
		a.deletePart(p)
		return
	}
	a.partsSave()
	verb := "Added"
	if remove {
		verb = "Removed"
	}
	a.showToast(verb+" "+plural(len(ids), "vertex", "vertices")+" in \""+p.name+"\".", "", nil)
}

// selectPart selects the part in the open editor: its vertices, or the faces whose three corners are all in it.
func (a *App) selectPart(p *part) {
	ids := a.partIDs(p)
	if len(ids) == 0 {
		return
	}
	h := a.nodes.hide
	if a.scr == ScrTris || a.scr == ScrUV {
		a.selectPartFaces(p)
		return
	}
	a.nodes.clear()
	for _, id := range ids {
		if !h.effN[id] {
			a.nodes.set[id] = true
			a.nodes.sel = id
		}
	}
}

// selectPartFaces selects in Faces the faces whose three corners are all in the part.
func (a *App) selectPartFaces(p *part) {
	h := a.nodes.hide
	a.tris.clear()
	a.M.Lock()
	for k, t := range a.M.Triangles {
		if p.nodes[t.IDs[0]] && p.nodes[t.IDs[1]] && p.nodes[t.IDs[2]] && !h.effT[k] {
			a.tris.set[k] = true
			a.tris.sel = k
		}
	}
	a.M.Unlock()
	if len(a.tris.set) == 0 {
		a.showToast("No whole face lies inside \""+p.name+"\".", "", nil)
	}
}

// partHidden reports whether every vertex of the part is hidden.
func (a *App) partHidden(p *part) bool {
	ids := a.partIDs(p)
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if !a.nodes.hide.nodes[id] {
			return false
		}
	}
	return true
}

// togglePartHidden hides the part, or shows it again when it is already hidden.
func (a *App) togglePartHidden(p *part) {
	h := a.nodes.hide
	ids := a.partIDs(p)
	if a.partHidden(p) {
		for _, id := range ids {
			delete(h.nodes, id)
		}
	} else {
		for _, id := range ids {
			h.nodes[id] = true
		}
	}
	a.refreshHide()
}

func (a *App) deletePart(p *part) {
	for i, q := range a.parts {
		if q == p {
			a.parts = append(a.parts[:i], a.parts[i+1:]...)
			break
		}
	}
	a.partsSave()
}

// partsPanel is the Parts section of the Properties panel.
func (a *App) partsPanel(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	row := u.dp(propFieldH) + u.dp(6)
	line := u.dp(30)
	cf := u.F(4, 12.5)
	h := row + u.dp(toolBtnH)
	if len(a.parts) == 0 {
		h += u.dp(8) + cf.Ascent + cf.Descent
	} else {
		h += u.dp(8) + float32(len(a.parts))*line
	}
	if len(a.parts) == 0 {
		a.panelSumFor("parts", "None", false)
	} else {
		a.panelSumFor("parts", plural(len(a.parts), "part", "parts"), false)
	}
	return a.panel("parts", "Parts", x, y, w, h, true, func(px, py, pw float32) {
		a.propField(px, py, pw, "Name", "part-name", &a.partName, TextOpts{Hint: a.uniquePartName(""), MaxLen: 32})
		py += row
		if u.Button("part-new", px, py, pw, u.dp(toolBtnH), "Make Part from Selection", BtnTonal, nil, len(a.selectedVerts()) > 0 && len(a.parts) < maxParts) {
			a.newPart()
		}
		py += u.dp(toolBtnH) + u.dp(8)
		if len(a.parts) == 0 {
			u.Text(cf, cf.Fit("No parts yet.", pw), px, py+cf.Ascent, th.Muted)
			return
		}
		ib := u.dp(24)
		for i, p := range a.parts {
			id := "part" + itoa(i)
			n := len(a.partIDs(p))
			bx := px + pw - 4*ib - 3*u.dp(2)
			label := p.name + "  " + itoa(n)
			if u.Button(id+"-sel", px, py, bx-px-u.dp(4), ib+u.dp(2), cf.Fit(label, bx-px-u.dp(16)), BtnTonal, nil, n > 0) {
				a.selectPart(p)
			}
			hidden := a.partHidden(p)
			eye := IconEye
			if hidden {
				eye = IconEyeOff
			}
			if u.IconButton(id+"-add", bx, py, ib, IconAdd, th.Text) {
				a.addToPart(p, false)
			}
			if u.IconButton(id+"-rem", bx+ib+u.dp(2), py, ib, IconMinus, th.Text) {
				a.addToPart(p, true)
			}
			if u.IconButton(id+"-eye", bx+2*(ib+u.dp(2)), py, ib, eye, th.Text) {
				a.togglePartHidden(p)
			}
			if u.IconButton(id+"-del", bx+3*(ib+u.dp(2)), py, ib, IconTrash, th.Text) {
				a.deletePart(p)
				return
			}
			py += line
		}
	})
}
