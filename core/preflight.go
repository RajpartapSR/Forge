package core

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Preflight looks over the scene file Forge is about to write and says what a person should know first: names that
// would not make a valid file, numbers that would not fit, faces and links that look wrong. It only reads the model.

// PreLevel is how serious a finding is.
type PreLevel int

const (
	PreOK      PreLevel = iota // checked, nothing to report
	PreNote                    // worth a look; the file is still written correctly
	PreProblem                 // the file would be wrong or unreadable as it stands
)

func (l PreLevel) String() string {
	switch l {
	case PreNote:
		return "Note"
	case PreProblem:
		return "Problem"
	}
	return "OK"
}

// PreCheck is one line of the report. Nodes, Faces and Links hold what to select to see the finding.
type PreCheck struct {
	Level  PreLevel
	Title  string
	Detail string
	Count  int
	Nodes  []int // vertex ids
	Faces  []int // face ids
	Links  []int // link ids
}

// PreReport is the whole result.
type PreReport struct {
	Checks                 []PreCheck
	Vertices, Faces, Links int
	Bytes                  int // about how large the file will be
}

// Worst is the most serious level among the checks.
func (r *PreReport) Worst() PreLevel {
	w := PreOK
	for _, c := range r.Checks {
		if c.Level > w {
			w = c.Level
		}
	}
	return w
}

// Count says how many checks are at the given level.
func (r *PreReport) Count(l PreLevel) int {
	n := 0
	for _, c := range r.Checks {
		if c.Level == l {
			n++
		}
	}
	return n
}

// Summary is the one-line verdict.
func (r *PreReport) Summary() string {
	p, n := r.Count(PreProblem), r.Count(PreNote)
	switch {
	case p > 0:
		return plural(p, "problem") + " to fix before exporting"
	case n > 0:
		return "Ready to export, with " + plural(n, "note")
	}
	return "Ready to export"
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Text is the report as plain text, for copying.
func (r *PreReport) Text() string {
	var b strings.Builder
	b.WriteString("Preflight: " + r.Summary() + "\r\n")
	b.WriteString(fmt.Sprintf("%s, %s, %s, about %s\r\n\r\n", countWord(r.Vertices, "vertex", "vertices"),
		plural(r.Faces, "face"), plural(r.Links, "link"), SizeText(r.Bytes)))
	for _, c := range r.Checks {
		b.WriteString("[" + c.Level.String() + "] " + c.Title)
		if c.Detail != "" {
			b.WriteString(" - " + c.Detail)
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

func countWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// SizeText writes a byte count the way people read it.
func SizeText(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d bytes", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

const preIDLimit = 2000 // how many ids one check keeps for selecting

func capIDs(ids []int) []int {
	if len(ids) > preIDLimit {
		ids = ids[:preIDLimit]
	}
	return ids
}

// encodable reports whether s survives being written as Windows-1251.
func encodable(s string) bool { return DecodeText(EncodeWin1251(s)) == s }

func hasControl(s string) bool {
	for _, r := range s {
		if r < 32 && r != '\t' || r == 127 {
			return true
		}
	}
	return false
}

// Preflight checks the model against the export options o.
func (m *Model) Preflight(o *Options) *PreReport {
	snap := m.Snapshot()
	h := m.Check()
	m.mu.Lock()
	hidden := len(m.Links) - len(snap.Links)
	m.mu.Unlock()
	if hidden < 0 {
		hidden = 0
	}

	rep := &PreReport{Vertices: len(snap.NodeIDs), Faces: len(snap.TriKeys), Links: len(snap.Links)}
	add := func(level PreLevel, title, detail string) *PreCheck {
		rep.Checks = append(rep.Checks, PreCheck{Level: level, Title: title, Detail: detail})
		return &rep.Checks[len(rep.Checks)-1]
	}

	// ---- the mesh itself
	if len(snap.NodeIDs) == 0 {
		add(PreProblem, "The mesh is empty", "Add or import vertices before exporting.")
		return rep
	}
	if len(snap.TriKeys) == 0 {
		add(PreNote, "No faces", "The file will hold vertices only.")
	} else {
		add(PreOK, "Mesh", countWord(len(snap.NodeIDs), "vertex", "vertices")+" and "+countWord(len(snap.TriKeys), "face", "faces"))
	}

	// ---- names and numbers the export fields hold
	if !ValidNamePrefix(o.NodeName) {
		add(PreProblem, "Vertex prefix is not valid", "Start with a letter and use only letters, numbers, - _ and . (no spaces).")
	} else if !ValidNamePrefix(o.TriName) {
		add(PreProblem, "Face prefix is not valid", "Start with a letter and use only letters, numbers, - _ and . (no spaces).")
	} else if o.NodeName == o.TriName {
		add(PreProblem, "Vertex and face prefixes are the same", "Vertices and faces would get the same names.")
	} else {
		add(PreOK, "Names", "Vertices start with "+o.NodeName+", faces with "+o.TriName)
	}
	parentOK := strings.Contains(o.Parent, "%") && !hasControl(o.Parent) && !strings.ContainsAny(o.Parent, " \t")
	numsOK := true
	for _, n := range o.Nums {
		if n == "" || strings.Trim(n, "0123456789") != "" {
			numsOK = false
		}
	}
	switch {
	case !parentOK:
		add(PreProblem, "Parent name is not valid", "It needs a % where the number goes and no spaces.")
	case !numsOK:
		add(PreProblem, "Parent numbers are not valid", "Use four whole numbers, like 4,3,2,1.")
	default:
		add(PreOK, "Parent nodes", strings.ReplaceAll(o.Parent, "%", o.Nums[0])+" and three more")
	}

	// ---- numbers
	switch {
	case o.Scale == 0:
		add(PreProblem, "Scale is zero", "Every vertex would land on one point.")
	case CheckExportRange(snap, o.Scale, o.MoveX, o.MoveY, o.MoveZ) != nil:
		add(PreProblem, "Numbers too large", "With this Scale and location some vertices fall outside the numbers a file can hold.")
	case o.Scale < 0:
		add(PreNote, "Scale is negative", "The model is mirrored and its faces point the other way.")
	default:
		big := 0
		for i := range snap.NodeIDs {
			if math.Abs(float64(snap.X[i]*o.Scale)) > 1e5 || math.Abs(float64(snap.Y[i]*o.Scale)) > 1e5 || math.Abs(float64(snap.Z[i]*o.Scale)) > 1e5 {
				big++
			}
		}
		if big > 0 {
			add(PreNote, "Very large coordinates", countWord(big, "vertex is", "vertices are")+" farther than 100,000 units from the center.")
		} else {
			add(PreOK, "Numbers", "Every coordinate fits")
		}
	}

	// ---- faces
	if c := add(map[bool]PreLevel{true: PreProblem, false: PreOK}[len(h.Degenerate) > 0], "Flat faces", "None"); len(h.Degenerate) > 0 {
		c.Count, c.Faces = len(h.Degenerate), capIDs(h.Degenerate)
		c.Detail = countWord(len(h.Degenerate), "face has", "faces have") + " no area or use a vertex twice."
	}
	if c := add(map[bool]PreLevel{true: PreProblem, false: PreOK}[len(h.Duplicate) > 0], "Repeated faces", "None"); len(h.Duplicate) > 0 {
		c.Count, c.Faces = len(h.Duplicate), capIDs(h.Duplicate)
		c.Detail = countWord(len(h.Duplicate), "face repeats", "faces repeat") + " an earlier face."
	}
	if c := add(map[bool]PreLevel{true: PreNote, false: PreOK}[len(h.Flipped) > 0], "Face direction", "All faces agree"); len(h.Flipped) > 0 {
		c.Count, c.Faces = len(h.Flipped), capIDs(h.Flipped)
		c.Detail = countWord(len(h.Flipped), "face points", "faces point") + " the opposite way to its neighbors."
		if len(h.Flipped) == len(snap.TriKeys) {
			c.Detail = "Every face points inward. That is fine if the file was made that way; use Fix in Mesh Health if the mesh looks inside out."
		}
	}
	if c := add(map[bool]PreLevel{true: PreNote, false: PreOK}[len(h.Loose) > 0], "Loose vertices", "None"); len(h.Loose) > 0 {
		c.Count, c.Nodes = len(h.Loose), capIDs(h.Loose)
		c.Detail = countWord(len(h.Loose), "vertex is", "vertices are") + " used by no face and no link."
	}
	if c := add(map[bool]PreLevel{true: PreNote, false: PreOK}[h.Overlapping > 0], "Stacked vertices", "None"); h.Overlapping > 0 {
		c.Count, c.Nodes = h.Overlapping, capIDs(h.OverlapIDs)
		c.Detail = countWord(h.Overlapping, "vertex sits", "vertices sit") + " on top of another one."
	}

	// ---- links
	rep.checkLinks(m, snap, o, hidden)

	// ---- text the file cannot hold
	var badText []string
	chk := func(what, s string) {
		if !encodable(s) {
			badText = append(badText, what)
		}
	}
	chk("the watermark", o.Watermark)
	chk("the end watermark", o.WatermarkEnd)
	chk("the parent name", o.Parent)
	chk("the vertex prefix", o.NodeName)
	chk("the face prefix", o.TriName)
	for _, l := range snap.Links {
		chk("link "+l.Name, l.Name)
		for _, a := range l.Attrs {
			if a.Node < 0 {
				chk("link "+l.Name, a.Key+a.Val)
			}
		}
	}
	badText = uniqueStrings(badText)
	if len(badText) > 0 {
		add(PreNote, "Characters outside the file's alphabet", "Some characters in "+joinSome(badText, 3)+" are written as ? in the file.")
	}
	for _, w := range []struct{ what, s string }{{"The watermark", o.Watermark}, {"The end watermark", o.WatermarkEnd}} {
		if strings.Contains(w.s, "-->") {
			add(PreProblem, w.what+" breaks the file", "It contains -->, which closes a comment early.")
		} else if strings.Contains(w.s, "--") {
			add(PreNote, w.what+" holds two dashes in a row", "Some readers reject that inside a comment.")
		}
	}

	// ---- size
	rep.Bytes = estimateSize(snap, o)
	if rep.Bytes > 50<<20 {
		add(PreNote, "Large file", "About "+SizeText(rep.Bytes)+"; some tools open files this large slowly.")
	} else {
		add(PreOK, "File size", "About "+SizeText(rep.Bytes))
	}
	// what needs attention comes first; within a level the order stays as above
	sort.SliceStable(rep.Checks, func(i, j int) bool { return rep.Checks[i].Level > rep.Checks[j].Level })
	return rep
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func joinSome(items []string, max int) string {
	if len(items) <= max {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:max], ", ") + fmt.Sprintf(" and %d more", len(items)-max)
}

func estimateSize(s *Snapshot, o *Options) int {
	copies := 1
	if o.Doubled {
		copies = 2
	}
	// the header and footer plus a typical line of each kind; line widths vary a little with the numbers
	size := 160 + len(o.Watermark) + len(o.WatermarkEnd)
	per := 0
	if len(s.NodeIDs) > 0 {
		i := len(s.NodeIDs) / 2
		per = len(NodeLine(s.X[i]*o.Scale+o.MoveX, s.Y[i]*o.Scale+o.MoveY, s.Z[i]*o.Scale+o.MoveZ, s.NodeIDs[i], o, true)) + 1
	}
	size += copies * per * len(s.NodeIDs)
	if len(s.TriKeys) > 0 {
		i := len(s.TriKeys) / 2
		t := s.Tris[i]
		size += copies * (len(TriangleLine(t[0], t[1], t[2], s.TriKeys[i], o, true)) + 1) * len(s.TriKeys)
	}
	for _, l := range s.Links {
		size += copies * (len(LinkLine(l, o, "1", nil)) + 1)
	}
	return size
}

// checkLinks adds the checks about links.
func (r *PreReport) checkLinks(m *Model, s *Snapshot, o *Options, hidden int) {
	add := func(level PreLevel, title, detail string) *PreCheck {
		r.Checks = append(r.Checks, PreCheck{Level: level, Title: title, Detail: detail})
		return &r.Checks[len(r.Checks)-1]
	}
	if len(s.Links) == 0 && hidden == 0 {
		return
	}
	suffixes := []string{"1"}
	if o.Doubled {
		suffixes = append(suffixes, "2")
	}

	// names: a link must not share its element name with another link, a vertex or a face
	taken := map[string]string{}
	for _, suf := range suffixes {
		for _, id := range s.NodeIDs {
			taken[o.NodeName+itoa(id)+"_"+suf] = "a vertex"
		}
		for _, k := range s.TriKeys {
			taken[o.TriName+itoa(k)+"_"+suf] = "a face"
		}
	}
	var clash []int
	seen := map[string]bool{}
	for _, l := range s.Links {
		bad := false
		for _, suf := range suffixes {
			n := linkOutName(l.Name, suf)
			if taken[n] != "" || seen[n] {
				bad = true
			}
			seen[n] = true
		}
		if bad {
			clash = append(clash, l.ID)
		}
	}
	if len(clash) > 0 {
		c := add(PreProblem, "Link names clash", countWord(len(clash), "link shares", "links share")+" a name with a vertex, a face or another link.")
		c.Count, c.Links = len(clash), capIDs(clash)
	}

	// duplicates and zero length
	type pair struct{ a, b int }
	pairs := map[pair]int{}
	var dup, zero, foreign []int
	sets := map[string]int{}
	setOf := make([]string, len(s.Links))
	pos := map[int][3]float32{}
	for i, id := range s.NodeIDs {
		pos[id] = [3]float32{s.X[i], s.Y[i], s.Z[i]}
	}
	for i, l := range s.Links {
		e := l.ends()
		if len(e) >= 2 {
			a, b := e[0], e[1]
			if a > b {
				a, b = b, a
			}
			if pairs[pair{a, b}] > 0 {
				dup = append(dup, l.ID)
			}
			pairs[pair{a, b}]++
			if pos[a] == pos[b] {
				zero = append(zero, l.ID)
			}
		}
		keys := make([]string, len(l.Attrs))
		for j, a := range l.Attrs {
			keys[j] = a.Key
			if a.Node < 0 {
				if _, ok := NamePrefixOf(a.Val); ok && (strings.HasSuffix(a.Val, "_1") || strings.HasSuffix(a.Val, "_2")) {
					foreign = append(foreign, l.ID)
				}
			}
		}
		sort.Strings(keys)
		setOf[i] = strings.Join(keys, " ")
		sets[setOf[i]]++
	}
	foreign = dedupInts(foreign)
	if len(dup) > 0 {
		c := add(PreNote, "Repeated links", countWord(len(dup), "link joins", "links join")+" the same two vertices as an earlier link.")
		c.Count, c.Links = len(dup), capIDs(dup)
	}
	if len(zero) > 0 {
		c := add(PreNote, "Links of no length", countWord(len(zero), "link joins", "links join")+" two vertices at the same spot.")
		c.Count, c.Links = len(zero), capIDs(zero)
	}
	if len(foreign) > 0 {
		c := add(PreNote, "Links to vertices outside this mesh", countWord(len(foreign), "link names", "links name")+" a vertex that is not here. The names are written as they were.")
		c.Count, c.Links = len(foreign), capIDs(foreign)
	}
	if len(sets) > 1 {
		best, bestN := "", 0
		for k, n := range sets {
			if n > bestN || n == bestN && k < best {
				best, bestN = k, n
			}
		}
		var odd []int
		for i, l := range s.Links {
			if setOf[i] != best {
				odd = append(odd, l.ID)
			}
		}
		c := add(PreNote, "Links differ in their settings", countWord(len(odd), "link has", "links have")+" a different set of settings from most links.")
		c.Count, c.Links = len(odd), capIDs(odd)
	}
	if hidden > 0 {
		add(PreNote, "Links without their vertices", countWord(hidden, "link is", "links are")+" left out because a vertex it joins was deleted.").Count = hidden
	}
	if len(clash) == 0 && len(dup) == 0 && len(zero) == 0 && len(foreign) == 0 && len(sets) <= 1 && hidden == 0 {
		add(PreOK, "Links", countWord(len(s.Links), "link", "links")+", all fine")
	}
}

func dedupInts(in []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
