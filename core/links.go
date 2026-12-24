package core

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Links. A link joins vertices without being a face. A scene file calls them edges and keeps them in their own
// block beside the vertices and the faces; Forge calls them links because "edge" already means the side of a face.
//
// A link is a name and a list of attributes, kept exactly as the file had them and in the same order, so a file that
// is opened and saved again keeps every link it came with, whatever the attributes mean. An attribute whose value
// names one of the vertices is tied to that vertex by number (Node >= 0): its value is written afresh from the
// vertex's name when the file is saved, so it stays right when the vertices are renamed on export. Any other value is
// plain text that is carried along unchanged. A link whose vertices are gone is not live: it is not shown, saved or
// written, and comes back if the vertex does (undo).

// LinkAttr is one attribute of a link.
type LinkAttr struct {
	Key  string `json:"k"`
	Val  string `json:"v,omitempty"`   // plain text; ignored while Node >= 0
	Node int    `json:"n"`             // the vertex this value names, or -1 for plain text
	Len  bool   `json:"len,omitempty"` // the value is the distance between the link's two vertices, worked out when the file is written
}

// Link is a link between vertices (see above).
type Link struct {
	ID    int        `json:"id"`
	Name  string     `json:"name"`
	Attrs []LinkAttr `json:"attrs"`
}

// ends gives the vertices the link is tied to, in the order of its attributes.
func (l *Link) ends() []int {
	var out []int
	for _, a := range l.Attrs {
		if a.Node >= 0 {
			out = append(out, a.Node)
		}
	}
	return out
}

func (l *Link) clone() Link {
	c := *l
	c.Attrs = append([]LinkAttr(nil), l.Attrs...)
	return c
}

// Limits that keep a hostile or damaged file from using up memory.
const (
	maxLinks     = 200000
	maxLinkAttrs = 48
	maxLinkText  = 200
)

// aliveLocked says whether every vertex the link is tied to still exists.
func (m *Model) linkAliveLocked(l *Link) bool {
	for _, a := range l.Attrs {
		if a.Node >= 0 && m.Nodes[a.Node] == nil {
			return false
		}
	}
	return true
}

func (m *Model) liveLinkIDsLocked() []int {
	ids := make([]int, 0, len(m.Links))
	for id, l := range m.Links {
		if m.linkAliveLocked(l) {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

// linkNodesLocked is the set of vertices that a live link is tied to.
func (m *Model) linkNodesLocked() map[int]bool {
	out := map[int]bool{}
	for _, id := range m.liveLinkIDsLocked() {
		for _, n := range m.Links[id].ends() {
			out[n] = true
		}
	}
	return out
}

// remapLinksLocked moves links from vertices that were welded away to the vertex that took their place. A link that
// would then join a vertex to itself is dropped.
func (m *Model) remapLinksLocked(remap map[int]int) {
	if len(m.Links) == 0 || len(remap) == 0 {
		return
	}
	for id, l := range m.Links {
		for i := range l.Attrs {
			if r, ok := remap[l.Attrs[i].Node]; ok && l.Attrs[i].Node >= 0 {
				l.Attrs[i].Node = r
			}
		}
		if e := l.ends(); len(e) == 2 && e[0] == e[1] {
			delete(m.Links, id)
		}
	}
}

// LinkInfo describes a live link for the editors.
type LinkInfo struct {
	ID    int
	Name  string
	A, B  int // the first two vertices it is tied to; -1 when it has fewer
	Attrs []LinkAttr
}

func infoOf(l *Link) LinkInfo {
	in := LinkInfo{ID: l.ID, Name: l.Name, A: -1, B: -1, Attrs: append([]LinkAttr(nil), l.Attrs...)}
	if e := l.ends(); len(e) > 0 {
		in.A = e[0]
		if len(e) > 1 {
			in.B = e[1]
		}
	}
	return in
}

// LinkList lists the live links, oldest first.
func (m *Model) LinkList() []LinkInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []LinkInfo
	for _, id := range m.liveLinkIDsLocked() {
		out = append(out, infoOf(m.Links[id]))
	}
	return out
}

// LinkCount is how many live links there are.
func (m *Model) LinkCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.liveLinkIDsLocked())
}

// LinkNodes is the set of vertices that live links are tied to (a vertex used only by a link is not "loose").
func (m *Model) LinkNodes() map[int]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.linkNodesLocked()
}

// LinksOf lists the live links that touch any of the vertices.
func (m *Model) LinksOf(nodes []int) []LinkInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	want := map[int]bool{}
	for _, n := range nodes {
		want[n] = true
	}
	var out []LinkInfo
	for _, id := range m.liveLinkIDsLocked() {
		for _, n := range m.Links[id].ends() {
			if want[n] {
				out = append(out, infoOf(m.Links[id]))
				break
			}
		}
	}
	return out
}

// DefaultLinkAttrs are the attributes of a link made from nothing.
func defaultLinkAttrs(a, b int) []LinkAttr {
	return []LinkAttr{
		{Key: "Type", Val: "Edge", Node: -1}, {Key: "Length", Val: "0", Node: -1, Len: true},
		{Key: "WithSign", Val: "0", Node: -1}, {Key: "Fixed", Val: "0", Node: -1}, {Key: "Visible", Val: "1", Node: -1},
		{Key: "Collisible", Val: "0", Node: -1}, {Key: "SubNodesCount", Val: "0", Node: -1},
		{Key: "End1", Node: a}, {Key: "End2", Node: b},
	}
}

// isLengthKey says whether an attribute is the length of a link.
func isLengthKey(k string) bool { return strings.EqualFold(k, "Length") }

// linkLike makes the attributes of a new link between a and b in the pattern of an existing link: same keys, same
// plain values, and the first two vertex-tied attributes pointing at a and b. A link made this way is written the
// way the file's own links are.
func (m *Model) linkLikeLocked(template int, a, b int) []LinkAttr {
	t := m.Links[template]
	if t == nil || len(t.ends()) < 2 {
		return defaultLinkAttrs(a, b)
	}
	attrs := append([]LinkAttr(nil), t.Attrs...)
	e := t.ends()
	for i := range attrs {
		switch {
		case attrs[i].Node >= 0 && attrs[i].Node == e[0]:
			attrs[i].Node = a
		case attrs[i].Node >= 0 && attrs[i].Node == e[1]:
			attrs[i].Node = b
		case attrs[i].Node < 0 && isLengthKey(attrs[i].Key):
			attrs[i].Len = true // the old length does not fit the new vertices
		}
	}
	return attrs
}

func (m *Model) linkExistsLocked(a, b int) bool {
	for _, id := range m.liveLinkIDsLocked() {
		if e := m.Links[id].ends(); len(e) >= 2 && ((e[0] == a && e[1] == b) || (e[0] == b && e[1] == a)) {
			return true
		}
	}
	return false
}

func (m *Model) newLinkNameLocked(id int) string { return "Forge-Link" + itoa(id) + "_1" }

// AddLink joins two vertices with a link, as one undo step. It copies the pattern of the link template (a link id) when
// that exists, otherwise it makes a plain link. It says false when a vertex is missing, the vertices are the same one, or
// they are already linked.
func (m *Model) AddLink(a, b, template int) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a == b || m.Nodes[a] == nil || m.Nodes[b] == nil || m.linkExistsLocked(a, b) || len(m.Links) >= maxLinks {
		return 0, false
	}
	m.pushLocked()
	return m.addLinkLocked(a, b, template), true
}

func (m *Model) addLinkLocked(a, b, template int) int {
	if m.Links == nil {
		m.Links = map[int]*Link{}
	}
	id := m.NextLink
	m.NextLink++
	m.Links[id] = &Link{ID: id, Name: m.newLinkNameLocked(id), Attrs: m.linkLikeLocked(template, a, b)}
	m.rev++
	return id
}

// LinkFromFaces adds a link along every side of the given faces that does not have one yet (all faces when faces is
// nil), one undo step in all. It says how many were added.
func (m *Model) LinkFromFaces(faces []int, template int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	var keys []int
	if faces == nil {
		for k := range m.Triangles {
			keys = append(keys, k)
		}
	} else {
		for _, k := range faces {
			if m.Triangles[k] != nil {
				keys = append(keys, k)
			}
		}
	}
	sort.Ints(keys)
	have := map[[2]int]bool{}
	for _, id := range m.liveLinkIDsLocked() {
		if e := m.Links[id].ends(); len(e) >= 2 {
			have[[2]int{min(e[0], e[1]), max(e[0], e[1])}] = true
		}
	}
	var todo [][2]int
	for _, k := range keys {
		t := m.Triangles[k]
		for i := 0; i < 3; i++ {
			a, b := t.IDs[i], t.IDs[(i+1)%3]
			if a == b || m.Nodes[a] == nil || m.Nodes[b] == nil {
				continue
			}
			e := [2]int{min(a, b), max(a, b)}
			if !have[e] {
				have[e] = true
				todo = append(todo, e)
			}
		}
	}
	if len(todo) == 0 || len(m.Links)+len(todo) > maxLinks {
		return 0
	}
	m.pushLocked()
	for _, e := range todo {
		m.addLinkLocked(e[0], e[1], template)
	}
	return len(todo)
}

// RemoveLinks deletes links as one undo step and says how many went.
func (m *Model) RemoveLinks(ids []int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	var del []int
	for _, id := range ids {
		if m.Links[id] != nil {
			del = append(del, id)
		}
	}
	if len(del) == 0 {
		return 0
	}
	m.pushLocked()
	for _, id := range del {
		delete(m.Links, id)
	}
	m.rev++
	return len(del)
}

// SetLinkAttr changes (or adds) a plain-text attribute of a link, as one undo step. Attributes that are tied to a
// vertex cannot be changed this way.
func (m *Model) SetLinkAttr(id int, key, val string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.Links[id]
	if l == nil {
		return errors.New("that link is gone")
	}
	key = strings.TrimSpace(key)
	if !validAttrKey(key) {
		return errors.New("a name may only hold letters, digits, - and _")
	}
	if len(val) > maxLinkText || strings.ContainsAny(val, "\r\n\x00") {
		return errors.New("that value is too long or has a line break")
	}
	for i := range l.Attrs {
		if l.Attrs[i].Key == key {
			if l.Attrs[i].Node >= 0 {
				return errors.New(key + " is tied to a vertex")
			}
			if l.Attrs[i].Val == val {
				return nil
			}
			m.pushLocked()
			l.Attrs[i].Val = val
			l.Attrs[i].Len = false // a value typed in stays as typed
			m.rev++
			return nil
		}
	}
	if len(l.Attrs) >= maxLinkAttrs {
		return errors.New("a link can hold at most 48 attributes")
	}
	m.pushLocked()
	l.Attrs = append(l.Attrs, LinkAttr{Key: key, Val: val, Node: -1})
	m.rev++
	return nil
}

func validAttrKey(k string) bool {
	if k == "" || len(k) > 40 {
		return false
	}
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' || r == ':') {
			return false
		}
	}
	return true
}

// validLinkName says whether s can be written as the name of an element in a scene file.
func validLinkName(s string) bool {
	if s == "" || len(s) > 120 {
		return false
	}
	return !strings.ContainsAny(s, " \t\r\n<>&\"'/=\x00")
}

// RenameLink gives a link another name (letters, digits, - and _), as one undo step.
func (m *Model) RenameLink(id int, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.Links[id]
	if l == nil {
		return errors.New("that link is gone")
	}
	name = strings.TrimSpace(name)
	if !validLinkName(name) {
		return errors.New("a name may not hold spaces or the characters < > & \" ' / =")
	}
	for _, o := range m.Links {
		if o.ID != id && o.Name == name {
			return errors.New("another link already has that name")
		}
	}
	if l.Name == name {
		return nil
	}
	m.pushLocked()
	l.Name = name
	m.rev++
	return nil
}

// ---------------------------------------------------------------- reading a scene file

// rawLink is a link as it was read from a scene file, before its vertices are known.
type rawLink struct {
	name  string
	attrs [][2]string
}

// linkFrom turns a read link into a Link, tying attributes to the vertices whose names they hold.
func linkFrom(r rawLink, byName map[string]int) (Link, bool) {
	if len(r.attrs) > maxLinkAttrs || !validLinkName(r.name) {
		return Link{}, false
	}
	l := Link{Name: r.name}
	for _, kv := range r.attrs {
		if !validAttrKey(kv[0]) {
			continue
		}
		a := LinkAttr{Key: kv[0], Val: kv[1], Node: -1}
		if len(a.Val) > maxLinkText {
			a.Val = a.Val[:maxLinkText]
		}
		if id, ok := byName[kv[1]]; ok && kv[1] != "" {
			a.Node, a.Val = id, ""
		}
		l.Attrs = append(l.Attrs, a)
	}
	return l, true
}

// addReadLinksLocked adds the links of a scene file that was just read (the caller holds the lock and has made the
// undo step). It says how many were kept.
func (m *Model) addReadLinksLocked(raws []rawLink, byName map[string]int) int {
	if m.Links == nil {
		m.Links = map[int]*Link{}
	}
	used := map[string]bool{}
	for _, l := range m.Links {
		used[l.Name] = true
	}
	n := 0
	for _, r := range raws {
		if len(m.Links) >= maxLinks {
			break
		}
		l, ok := linkFrom(r, byName)
		if !ok {
			continue
		}
		l.ID = m.NextLink
		m.NextLink++
		if used[l.Name] {
			l.Name = m.newLinkNameLocked(l.ID)
		}
		used[l.Name] = true
		cp := l
		m.Links[l.ID] = &cp
		n++
	}
	return n
}

// ---------------------------------------------------------------- writing a scene file

// linkOutName is the element name a link is written under; the copy of a doubled mesh swaps a trailing _1 for _2.
func linkOutName(name, suffix string) string {
	if suffix == "2" {
		return strings.TrimSuffix(name, "_1") + "_2"
	}
	return name
}

// LinkLine writes one link. suffix is "1" or "2" (the copy of a doubled mesh). dist gives the distance between two
// vertices in the units of the file; it may be nil, and then a length is written as it is stored.
func LinkLine(l Link, o *Options, suffix string, dist func(a, b int) (float64, bool)) string {
	name := linkOutName(l.Name, suffix)
	var b strings.Builder
	b.WriteString("<" + esc(name))
	e := l.ends()
	for _, a := range l.Attrs {
		v := a.Val
		if a.Node >= 0 {
			v = o.NodeName + itoa(a.Node) + "_" + suffix
		} else if a.Len && dist != nil && len(e) >= 2 {
			if d, ok := dist(e[0], e[1]); ok {
				v = FormatFloat(float32(d))
			}
		}
		b.WriteString(" " + a.Key + "=\"" + esc(v) + "\"")
	}
	b.WriteString(" />")
	return b.String()
}

// linkDist measures the distance between two vertices of a snapshot as the file will hold them (with the scale).
func linkDist(s *Snapshot, o *Options) func(a, b int) (float64, bool) {
	var at map[int]int
	return func(a, b int) (float64, bool) {
		if at == nil {
			at = make(map[int]int, len(s.NodeIDs))
			for i, id := range s.NodeIDs {
				at[id] = i
			}
		}
		i, ok1 := at[a]
		j, ok2 := at[b]
		if !ok1 || !ok2 {
			return 0, false
		}
		dx, dy, dz := float64(s.X[i]-s.X[j]), float64(s.Y[i]-s.Y[j]), float64(s.Z[i]-s.Z[j])
		return math.Sqrt(dx*dx+dy*dy+dz*dz) * math.Abs(float64(o.Scale)), true
	}
}

// ---------------------------------------------------------------- keeping links between sessions

const linksFile = "links.json"

type linksDoc struct {
	Version int    `json:"version"`
	Next    int    `json:"next"`
	Links   []Link `json:"links"`
}

func encodeLinks(m *Model) []byte {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.Links) == 0 {
		return nil
	}
	d := linksDoc{Version: 1, Next: m.NextLink}
	ids := make([]int, 0, len(m.Links))
	for id := range m.Links {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		d.Links = append(d.Links, *m.Links[id])
	}
	b, _ := json.Marshal(d)
	return b
}

// decodeLinks reads saved links; anything wrong with an entry drops that entry, anything wrong with the file drops it all.
func decodeLinks(data []byte) (map[int]*Link, int, error) {
	if len(data) > 256<<20 {
		return nil, 0, errors.New("too big")
	}
	var d linksDoc
	if err := json.Unmarshal(data, &d); err != nil || d.Version != 1 {
		return nil, 0, errors.New("not a links file")
	}
	out := map[int]*Link{}
	next := d.Next
	for i := range d.Links {
		l := d.Links[i]
		if len(out) >= maxLinks || l.ID < 0 || !validLinkName(l.Name) || len(l.Attrs) > maxLinkAttrs || out[l.ID] != nil {
			continue
		}
		ok := true
		for j := range l.Attrs {
			if !validAttrKey(l.Attrs[j].Key) || len(l.Attrs[j].Val) > maxLinkText || l.Attrs[j].Node < -1 {
				ok = false
			}
		}
		if !ok {
			continue
		}
		cp := l
		out[l.ID] = &cp
		if l.ID >= next {
			next = l.ID + 1
		}
	}
	return out, next, nil
}

func saveLinks(dir string, m *Model) {
	data := encodeLinks(m)
	p := filepath.Join(dir, linksFile)
	if data == nil {
		os.Remove(p)
		return
	}
	WriteFileSafe(p, data)
}

func loadLinks(dir string, m *Model) {
	data, err := os.ReadFile(filepath.Join(dir, linksFile))
	if err != nil {
		return
	}
	links, next, err := decodeLinks(data)
	if err != nil {
		os.Rename(filepath.Join(dir, linksFile), filepath.Join(dir, "links.bad"))
		return
	}
	m.mu.Lock()
	m.Links, m.NextLink = links, next
	m.mu.Unlock()
}

// LinkPairsLocked lists the live links that join two vertices as {link id, first vertex, second vertex}. The caller
// holds the model lock (Lock), which is how the editors draw.
func (m *Model) LinkPairsLocked() [][3]int {
	var out [][3]int
	for _, id := range m.liveLinkIDsLocked() {
		if e := m.Links[id].ends(); len(e) >= 2 {
			out = append(out, [3]int{id, e[0], e[1]})
		}
	}
	return out
}

// LinkBetween finds the live link that joins the two vertices, in either order.
func (m *Model) LinkBetween(a, b int) (LinkInfo, bool) {
	for _, l := range m.LinksOf([]int{a, b}) {
		if (l.A == a && l.B == b) || (l.A == b && l.B == a) {
			return l, true
		}
	}
	return LinkInfo{}, false
}
