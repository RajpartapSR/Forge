package app

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"forge/core"
	"forge/gfx"
)

// Recent models: the models you imported or exported, shown as cards with a small preview on the start screen and in
// File > Open Recent. It is off until you turn it on (a suggestion under the start options, or UI > Recent Models);
// then Forge keeps, on this computer only, each file's location, its vertex and face counts, when it was used and a
// small line drawing of the shape. The files themselves are never copied.

const maxRecent = 15

// RecentEntry is one remembered file.
type RecentEntry struct {
	Path        string
	Nodes, Tris int
	At          time.Time
	Thumb       string // the preview's file name in the "recent" folder ("" for none)
	Kind        string // the model kind label ("" for none)
}

func (a *App) recentOn() bool { return a.S.RecentMode == "on" }

// RecentMode is "on", "off" or "" (the question has not been answered). The preview tests use it.
func (a *App) RecentMode() string { return a.S.RecentMode }

// RecentFiles is the remembered list of file paths, newest first. The preview tests use it.
func (a *App) RecentFiles() []string {
	out := make([]string, len(a.S.Recent))
	for i, e := range a.S.Recent {
		out[i] = e.Path
	}
	return out
}

// RecentEntries is the list that Recent Models shows. The preview tests use it.
func (a *App) RecentEntries() []RecentEntry { return a.S.Recent }

// HeldEntries are the files of the model that is open now, kept back until it is discarded. The preview tests use it.
func (a *App) HeldEntries() []RecentEntry { return a.S.Held }

// ReleaseRecent lets the held files join Recent Models, as discarding the open model does. The preview tests use it.
func (a *App) ReleaseRecent() { a.releaseHeld() }

func (a *App) recentDir() string { return filepath.Join(a.dataDir, "recent") }

// SetRecentMode turns the Recent models list on or off. Turning it off forgets everything it kept.
func (a *App) SetRecentMode(on bool) {
	want := "off"
	if on {
		want = "on"
	}
	if a.S.RecentMode == want {
		return
	}
	a.S.RecentMode = want
	if !on {
		a.wipeRecent()
	}
	a.saveSettings()
}

func (a *App) wipeRecent() {
	a.S.Recent, a.S.Held = nil, nil
	a.thumbs = nil
	os.RemoveAll(a.recentDir())
}

func thumbName(path string) string {
	h := fnv.New64a()
	h.Write([]byte(strings.ToLower(filepath.Clean(path))))
	return strconv.FormatUint(h.Sum64(), 16) + ".thumb"
}

// rememberRecent adds a file to the list (when the list is on). With thumb set it also draws a preview of the model.
func (a *App) rememberRecent(path string, nodes, tris int, thumb bool) {
	if !a.recentOn() {
		return
	}
	path = filepath.Clean(path)
	now := time.Now()
	if a.UI != nil && a.UI.In != nil && !a.UI.In.Now.IsZero() {
		now = a.UI.In.Now
	}
	e := RecentEntry{Path: path, Nodes: nodes, Tris: tris, At: now, Kind: a.M.Kind()}
	name := thumbName(path)
	delete(a.thumbs, name)
	if thumb {
		if seg := thumbSegments(a.M); len(seg) > 0 {
			if os.MkdirAll(a.recentDir(), 0o755) == nil && core.WriteFileSafe(filepath.Join(a.recentDir(), name), encodeThumb(seg)) == nil {
				e.Thumb = name
			}
		}
	}
	if e.Thumb == "" {
		os.Remove(filepath.Join(a.recentDir(), name))
	}
	// The file belongs to the model that is open now, so it is held back: it takes its place in the list on Home once
	// that model has been discarded (Delete All, a new model, or one that replaces it), not while it is still open.
	var held []RecentEntry
	held = append(held, e)
	for _, o := range a.S.Held {
		if !strings.EqualFold(o.Path, path) && len(held) < maxRecent {
			held = append(held, o)
		} else if !strings.EqualFold(o.Path, path) {
			a.dropThumb(o)
		}
	}
	a.S.Held = held
	var vis []RecentEntry
	for _, o := range a.S.Recent {
		if !strings.EqualFold(o.Path, path) {
			vis = append(vis, o)
		}
	}
	a.S.Recent = vis
	a.saveSettings()
}

// releaseHeld lets the files of the model that was just discarded join the list of recent models, newest first.
func (a *App) releaseHeld() {
	if len(a.S.Held) == 0 {
		return
	}
	out := append([]RecentEntry(nil), a.S.Held...)
	for _, o := range a.S.Recent {
		dup := false
		for _, h := range a.S.Held {
			if strings.EqualFold(h.Path, o.Path) {
				dup = true
			}
		}
		if dup {
			continue
		}
		if len(out) < maxRecent {
			out = append(out, o)
		} else {
			a.dropThumb(o)
		}
	}
	if len(out) > maxRecent {
		for _, o := range out[maxRecent:] {
			a.dropThumb(o)
		}
		out = out[:maxRecent]
	}
	a.S.Recent, a.S.Held = out, nil
	a.saveSettings()
}

func (a *App) dropThumb(e RecentEntry) {
	if e.Thumb != "" {
		os.Remove(filepath.Join(a.recentDir(), e.Thumb))
		delete(a.thumbs, e.Thumb)
	}
}

func (a *App) forgetRecent(path string) {
	var keep []RecentEntry
	for _, e := range a.S.Held {
		if e.Path != path {
			keep = append(keep, e)
		}
	}
	a.S.Held = keep
	var out []RecentEntry
	for _, e := range a.S.Recent {
		if e.Path == path {
			a.dropThumb(e)
			continue
		}
		out = append(out, e)
	}
	a.S.Recent = out
	a.saveSettings()
}

func (a *App) clearRecent() {
	if len(a.S.Recent) == 0 {
		return
	}
	for _, e := range a.S.Recent { // the list on Home goes; the files of the model that is open now are still held back
		a.dropThumb(e)
	}
	a.S.Recent = nil
	a.saveSettings()
}

// rememberImported notes a file that was just imported: its own counts, and a preview when the model holds nothing
// but that file.
func (a *App) rememberImported(path string, nodes, tris int) {
	n, t := a.M.Counts()
	a.rememberRecent(path, nodes, tris, n == nodes && t == tris)
}

// openRecent imports one of the remembered files, or says it has gone.
func (a *App) openRecent(path string) {
	if _, err := os.Stat(path); err != nil {
		a.forgetRecent(path)
		a.showToast("“"+filepath.Base(path)+"” is not there any more, so it was taken off the list.", "", nil)
		return
	}
	a.importFile(path)
}

// recentMenu is the File > Open Recent item (nothing when the list is empty or off).
func (a *App) recentMenu() []menuItem {
	if !a.recentOn() || len(a.S.Recent) == 0 {
		return nil
	}
	sub := make([]menuItem, 0, len(a.S.Recent)+1)
	for i, e := range a.S.Recent {
		p := e.Path
		sub = append(sub, menuItem{label: filepath.Base(p), key: "r" + itoa(i), act: func() { a.openRecent(p) }})
	}
	sub = append(sub, menuItem{label: "Clear List", key: "clear", act: a.clearRecent})
	return []menuItem{{sep: true}, {label: "Open Recent", icon: IconHistory, key: "recent", value: func() string { return itoa(len(a.S.Recent)) }, sub: sub}}
}

// ---- the preview: a few hundred line segments, each four numbers 0 to 255, kept in a small file

const thumbMaxEdges = 640

// thumbSegments projects the model from a fixed angle and returns its edges, fitted into a 255 x 255 box.
func thumbSegments(m *core.Model) [][4]uint8 {
	m.Lock()
	defer m.Unlock()
	type pt struct{ x, y float64 }
	proj := map[int]pt{}
	const yaw, pitch = 35 * math.Pi / 180, 26 * math.Pi / 180
	sy, cy := math.Sin(yaw), math.Cos(yaw)
	sp, cp := math.Sin(pitch), math.Cos(pitch)
	get := func(id int) (pt, bool) {
		if p, ok := proj[id]; ok {
			return p, true
		}
		n := m.Nodes[id]
		if n == nil {
			return pt{}, false
		}
		x, y, z := float64(n.X), float64(n.Y), float64(n.Z)
		x1 := x*cy + z*sy
		z1 := -x*sy + z*cy
		y2 := y*cp - z1*sp
		p := pt{x1, -y2}
		proj[id] = p
		return p, true
	}
	seen := map[[2]int]bool{}
	var edges [][2]int
	for _, k := range m.OrderedTriIDs() {
		t := m.Triangles[k]
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			if a > b {
				a, b = b, a
			}
			if a == b || seen[[2]int{a, b}] {
				continue
			}
			if _, ok := get(a); !ok {
				continue
			}
			if _, ok := get(b); !ok {
				continue
			}
			seen[[2]int{a, b}] = true
			edges = append(edges, [2]int{a, b})
		}
	}
	if len(edges) == 0 {
		return nil
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i][0] != edges[j][0] {
			return edges[i][0] < edges[j][0]
		}
		return edges[i][1] < edges[j][1]
	})
	if len(edges) > thumbMaxEdges { // a big mesh: every few-th edge still shows its shape
		step := float64(len(edges)) / thumbMaxEdges
		kept := make([][2]int, 0, thumbMaxEdges)
		for f := 0.0; int(f) < len(edges) && len(kept) < thumbMaxEdges; f += step {
			kept = append(kept, edges[int(f)])
		}
		edges = kept
	}
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, e := range edges {
		for _, id := range e {
			p := proj[id]
			minX, maxX = math.Min(minX, p.x), math.Max(maxX, p.x)
			minY, maxY = math.Min(minY, p.y), math.Max(maxY, p.y)
		}
	}
	span := math.Max(maxX-minX, maxY-minY)
	if !(span > 0) || math.IsInf(span, 0) || math.IsNaN(span) {
		return nil
	}
	ox, oy := (span-(maxX-minX))/2, (span-(maxY-minY))/2
	q := func(p pt) (uint8, uint8) {
		return uint8(math.Round((p.x - minX + ox) / span * 255)), uint8(math.Round((p.y - minY + oy) / span * 255))
	}
	out := make([][4]uint8, 0, len(edges))
	for _, e := range edges {
		x0, y0 := q(proj[e[0]])
		x1, y1 := q(proj[e[1]])
		out = append(out, [4]uint8{x0, y0, x1, y1})
	}
	return out
}

func encodeThumb(seg [][4]uint8) []byte {
	b := make([]byte, 2, 2+4*len(seg))
	binary.LittleEndian.PutUint16(b, uint16(len(seg)))
	for _, s := range seg {
		b = append(b, s[:]...)
	}
	return b
}

func decodeThumb(b []byte) [][4]uint8 {
	if len(b) < 2 {
		return nil
	}
	n := int(binary.LittleEndian.Uint16(b))
	if n == 0 || n > thumbMaxEdges || len(b) != 2+4*n {
		return nil
	}
	out := make([][4]uint8, n)
	for i := range out {
		copy(out[i][:], b[2+4*i:])
	}
	return out
}

// thumbFor loads a preview once and keeps it.
func (a *App) thumbFor(e RecentEntry) [][4]uint8 {
	if e.Thumb == "" {
		return nil
	}
	if s, ok := a.thumbs[e.Thumb]; ok {
		return s
	}
	if a.thumbs == nil {
		a.thumbs = map[string][][4]uint8{}
	}
	b, err := os.ReadFile(filepath.Join(a.recentDir(), e.Thumb))
	var s [][4]uint8
	if err == nil {
		s = decodeThumb(b)
	}
	a.thumbs[e.Thumb] = s
	return s
}

func drawThumb(c *gfx.Canvas, seg [][4]uint8, x, y, w, h, lw float32, col gfx.Color) {
	s := minf(w, h) * 0.82 / 255
	ox, oy := x+(w-255*s)/2, y+(h-255*s)/2
	for _, e := range seg {
		c.Line(ox+float32(e[0])*s, oy+float32(e[1])*s, ox+float32(e[2])*s, oy+float32(e[3])*s, lw, col)
	}
}

// ---- time words

func recentWhen(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
	}
	d := int(day(now).Sub(day(at.In(now.Location()))).Hours()/24 + 0.5)
	switch {
	case d <= 0:
		return "today, " + at.In(now.Location()).Format("15:04")
	case d == 1:
		return "yesterday"
	case d < 7:
		return itoa(d) + " days ago"
	}
	return at.In(now.Location()).Format("Jan 2, 2006")
}

// ---- the cards on the start screen

type recentLayout struct {
	cols       int
	cardW      float32
	thumbH     float32
	cardH      float32
	gap        float32
	rows       int
	totalH     float32
	headerH    float32
	footnoteH  float32
	empty      bool
	footnoteTx string
}

const recentNote = "Click a card to open it again. Only each file's location, its counts and a small line drawing of the shape are remembered, on this computer."

func (a *App) recentLayoutFor(w float32) recentLayout {
	u := a.UI
	var l recentLayout
	l.gap = u.dp(12)
	switch {
	case w >= u.dp(900):
		l.cols = 4
	case w >= u.dp(640):
		l.cols = 3
	case w >= u.dp(380):
		l.cols = 2
	default:
		l.cols = 1
	}
	l.cardW = (w - l.gap*float32(l.cols-1)) / float32(l.cols)
	l.thumbH = l.cardW * 0.56
	if l.thumbH > u.dp(150) {
		l.thumbH = u.dp(150)
	}
	if l.thumbH < u.dp(84) {
		l.thumbH = u.dp(84)
	}
	l.cardH = l.thumbH + u.dp(16) + 3*u.dp(19) + u.dp(10)
	n := len(a.S.Recent)
	l.empty = n == 0
	l.rows = (n + l.cols - 1) / l.cols
	l.headerH = u.dp(30)
	if l.empty {
		l.totalH = l.headerH + u.dp(96)
	} else {
		l.totalH = l.headerH + float32(l.rows)*l.cardH + float32(l.rows-1)*l.gap
	}
	f := u.F(4, 12.5)
	l.footnoteH = u.dp(14) + u.ParaHeight(f, recentNote, w, 1.35)
	l.totalH += l.footnoteH
	return l
}

// drawRecentSection draws the heading, the cards and the note, and returns the height it used.
func (a *App) drawRecentSection(x, y, w float32) float32 {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	l := a.recentLayoutFor(w)
	now := u.In.Now
	u.SectionLabel("Recent models", x+u.dp(2), y+u.dp(5))
	if !l.empty {
		cf := u.F(4, 12.5)
		cw := cf.Width("Clear list") + u.dp(18)
		if u.Button("st-recent-clear", x+w-cw, y, cw, u.dp(26), "Clear list", BtnText, nil, true) {
			a.clearRecent()
			return l.totalH
		}
	}
	top := y + l.headerH
	if l.empty {
		h := u.dp(84)
		c.StrokeRoundRect(x, top, w, h, u.dp(6), 1, th.Stroke)
		f, sf := u.F(5, 14), u.F(4, 12.5)
		msg := "No recent models yet"
		sub := "Models you import or export will show up here."
		c.Text(f, msg, x+(w-f.Width(msg))/2, top+h/2-u.dp(2), th.Text)
		c.Text(sf, sub, x+(w-sf.Width(sub))/2, top+h/2+u.dp(6)+sf.Ascent, th.Muted)
	}
	nf, pf := u.F(5, 14), u.F(4, 12)
	for i, e := range a.S.Recent {
		col, row := i%l.cols, i/l.cols
		cx := x + float32(col)*(l.cardW+l.gap)
		cy := top + float32(row)*(l.cardH+l.gap)
		mine := strings.HasPrefix(u.active, "st-recent") || strings.HasPrefix(u.active, "st-rc-") // the card or one of its small buttons
		over := u.Over(cx, cy, l.cardW, l.cardH) && (u.active == "" || mine)
		edge, fill := th.Stroke, th.Card
		if over {
			edge, fill = th.Accent, th.Card.Mix(th.Row, 0.4)
		}
		c.FillRoundRect(cx, cy, l.cardW, l.cardH, u.dp(6), edge)
		c.FillRoundRect(cx+1.5, cy+1.5, l.cardW-3, l.cardH-3, u.dp(6)-1, fill)
		// the preview on a slightly darker plate
		pw := l.cardW - u.dp(16)
		c.FillRoundRect(cx+u.dp(8), cy+u.dp(8), pw, l.thumbH-u.dp(8), u.dp(4), th.Canvas)
		if seg := a.thumbFor(e); len(seg) > 0 {
			c.PushClip(imageRect(cx+u.dp(8), cy+u.dp(8), pw, l.thumbH-u.dp(8)))
			drawThumb(c, seg, cx+u.dp(8), cy+u.dp(8), pw, l.thumbH-u.dp(8), u.dp(1.1), th.Helper.WithAlpha(0xe0))
			c.PopClip()
		} else {
			is := u.dp(34)
			c.DrawIcon(IconDoc, cx+u.dp(8)+(pw-is)/2, cy+u.dp(8)+(l.thumbH-u.dp(8)-is)/2, is, th.Muted.WithAlpha(0x90))
		}
		// small buttons while the pointer is over the card (they take the click first)
		hit := false
		if over {
			ib := u.dp(26)
			bx := cx + l.cardW - u.dp(12) - ib
			by := cy + u.dp(12)
			if u.IconButton("st-rc-x"+itoa(i), bx, by, ib, IconClose, th.Text) {
				a.forgetRecent(e.Path)
				return l.totalH
			}
			if u.IconButton("st-rc-show"+itoa(i), bx-ib-u.dp(4), by, ib, IconFolder, th.Text) {
				a.Host.RevealFile(e.Path)
			}
			hit = u.active != "" && !mine
		}
		ty := cy + l.thumbH + u.dp(10)
		tw := l.cardW - u.dp(24)
		c.Text(nf, nf.Fit(filepath.Base(e.Path), tw), cx+u.dp(12), ty+nf.Ascent, th.Text)
		counts := plural(e.Nodes, "vertex", "vertices") + " · " + plural(e.Tris, "face", "faces")
		c.Text(pf, pf.Fit(counts, tw), cx+u.dp(12), ty+u.dp(19)+pf.Ascent, th.Muted)
		c.Text(pf, pf.Fit("Opened "+recentWhen(e.At, now), tw), cx+u.dp(12), ty+2*u.dp(19)+pf.Ascent, th.Muted)
		if _, _, clicked := u.behave("st-recent"+itoa(i), cx, cy, l.cardW, l.cardH, !hit); clicked {
			a.openRecent(e.Path)
			return l.totalH
		}
	}
	ny := top + l.totalH - l.headerH - l.footnoteH + u.dp(14)
	u.Para(u.F(4, 12.5), recentNote, x, ny, w, th.Muted, 1.35)
	return l.totalH
}
