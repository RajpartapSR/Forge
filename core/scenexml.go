package core

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

type Options struct {
	Doubled             bool
	MoveX, MoveY, MoveZ float32
	Scale               float32
	Parent              string
	NodeName            string
	TriName             string
	Nums                [4]string
	Watermark           string // the watermark sentence written as a comment at the top ("" = none)
	WatermarkEnd        string // the same at the very end of the file ("" = none)
}

func DefaultOptions() Options {
	return Options{Scale: 1, NodeName: "nd", TriName: "tr", Nums: [4]string{"1", "2", "3", "4"}}
}

// Result says what an import added. Parent and IDs are set when an imported scene file names its four
// reference nodes (see ParentTemplate), so the export screen can reuse them.
type Result struct {
	Nodes, Triangles int
	Links            int // links (scene file edges) that were read
	Parent, IDs      string
	NodePrefix       string   // the vertex name prefix of the file ("" when it could not be told)
	TriPrefix        string   // the face name prefix of the file
	UVFaces          int      // faces that came with texture coordinates (OBJ files)
	Textures         int      // pictures that were found and added as materials
	MissingTextures  []string // picture files an OBJ asked for that could not be read
}

// NamePrefixOf finds the prefix in a generated element name such as "Forge-Vertex12_1" (-> "Forge-Vertex").
func NamePrefixOf(tag string) (string, bool) {
	if i := strings.LastIndexByte(tag, '_'); i >= 0 {
		tag = tag[:i]
	}
	j := len(tag)
	for j > 0 && tag[j-1] >= '0' && tag[j-1] <= '9' {
		j--
	}
	if j == 0 || j == len(tag) {
		return "", false
	}
	p := tag[:j]
	return p, ValidNamePrefix(p)
}

// ParentTemplate turns the four reference-node names of a scene file (ChildNode1..4, for example
// Armature-Bone4_1 ... Armature-Bone1_1) into the Parent name pattern ("Armature-Bone%_1") and the
// comma-separated numbers ("4,3,2,1") that the export fields use. ok is false when the names do not
// differ only by one number.
func ParentTemplate(kids [4]string) (pattern, ids string, ok bool) {
	pre, suf := kids[0], kids[0]
	for _, k := range kids[1:] {
		for !strings.HasPrefix(k, pre) {
			pre = pre[:len(pre)-1]
		}
		for !strings.HasSuffix(k, suf) {
			suf = suf[1:]
		}
	}
	for pre != "" && pre[len(pre)-1] >= '0' && pre[len(pre)-1] <= '9' {
		pre = pre[:len(pre)-1]
	}
	for suf != "" && suf[0] >= '0' && suf[0] <= '9' {
		suf = suf[1:]
	}
	var nums [4]string
	for i, k := range kids {
		if len(k) < len(pre)+len(suf) || !strings.HasPrefix(k, pre) || !strings.HasSuffix(k, suf) {
			return "", "", false
		}
		mid := k[len(pre) : len(k)-len(suf)]
		if mid == "" {
			return "", "", false
		}
		for _, c := range mid {
			if c < '0' || c > '9' {
				return "", "", false
			}
		}
		nums[i] = mid
	}
	if strings.Contains(pre+suf, "%") {
		return "", "", false
	}
	// the pattern is kept in Forge's settings and written back into exported scenes, so a name that holds a line
	// break or another control character (a scene file can spell one as &#10;) is not taken over
	for _, r := range pre + suf {
		if r < 32 || r == 127 || r == 0xFFFD {
			return "", "", false
		}
	}
	return pre + "%" + suf, strings.Join(nums[:], ","), true
}

func esc(s string) string {
	if !strings.ContainsAny(s, "&<>\"") {
		return s
	}
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
	return r.Replace(s)
}

// NodeLine writes one macro node with the four reference nodes and the weights.
func NodeLine(x, y, z float32, id int, o *Options, first bool) string {
	f4 := z / 50
	f5 := (x + 150) / 50
	f6 := (y - 150) / 100
	f7 := float32(1) - float32(float32(f4+f5)+f6)
	suffix := "2"
	if first {
		suffix = "1"
	}
	var b strings.Builder
	b.Grow(320)
	b.WriteString("<" + o.NodeName + itoa(id) + "_" + suffix)
	b.WriteString(" Type=\"MacroNode\"  X=\"" + FormatFloat(x))
	b.WriteString("\" Y=\"" + FormatFloat(y))
	b.WriteString("\" Z=\"" + FormatFloat(z))
	b.WriteString("\"  Mass=\"\"  Fixed=\"0\"  Visible=\"1\"  NodesCount=\"4\"  ChildNode1=\"")
	b.WriteString(esc(strings.ReplaceAll(o.Parent, "%", o.Nums[0])))
	b.WriteString("\"  ChildNode2=\"" + esc(strings.ReplaceAll(o.Parent, "%", o.Nums[1])))
	b.WriteString("\"  ChildNode3=\"" + esc(strings.ReplaceAll(o.Parent, "%", o.Nums[2])))
	b.WriteString("\"  ChildNode4=\"" + esc(strings.ReplaceAll(o.Parent, "%", o.Nums[3])))
	b.WriteString("\"  LCC1=\"" + LCC(f4))
	b.WriteString("\" LCC2=\"" + LCC(f5))
	b.WriteString("\" LCC3=\"" + LCC(f7))
	b.WriteString("\" LCC4=\"" + LCC(f6))
	b.WriteString("\" />")
	return b.String()
}

func TriangleLine(a, b, c, id int, o *Options, first bool) string {
	suffix := "2"
	if first {
		suffix = "1"
	}
	return "<" + o.TriName + itoa(id) + "_" + suffix +
		" Type=\"Triangle\"  Node1=\"" + o.NodeName + itoa(a) + "_" + suffix +
		"\" Node2=\"" + o.NodeName + itoa(b) + "_" + suffix +
		"\" Node3=\"" + o.NodeName + itoa(c) + "_" + suffix +
		"\"  DoubleSided=\"-1\" />"
}

// RenderXML builds the scene text (before encoding to Windows-1251).
func RenderXML(s *Snapshot, o *Options) string {
	var w strings.Builder
	w.WriteString("<?xml version=\"1.0\" encoding=\"Windows-1251\"?>\n")
	if o.Watermark != "" {
		w.WriteString("<!--" + o.Watermark + "-->\n")
	}
	w.WriteString("<Scene>\n<Nodes>\n")
	copies := 1
	if o.Doubled {
		copies = 2
	}
	for c := 0; c < copies; c++ {
		for i, id := range s.NodeIDs {
			x := float32(s.X[i]*o.Scale) + o.MoveX
			y := float32(s.Y[i]*o.Scale) + o.MoveY
			z := float32(s.Z[i]*o.Scale) + o.MoveZ
			w.WriteString(NodeLine(x, y, z, id, o, c == 0))
			w.WriteByte('\n')
		}
	}
	w.WriteString("</Nodes>\n<Edges>\n")
	dist := linkDist(s, o)
	for c := 0; c < copies; c++ {
		suffix := "2"
		if c == 0 {
			suffix = "1"
		}
		for _, l := range s.Links {
			w.WriteString(LinkLine(l, o, suffix, dist))
			w.WriteByte('\n')
		}
	}
	w.WriteString("</Edges>\n<Figures>\n")
	for c := 0; c < copies; c++ {
		for i, k := range s.TriKeys {
			t := s.Tris[i]
			w.WriteString(TriangleLine(t[0], t[1], t[2], k, o, c == 0))
			w.WriteByte('\n')
		}
	}
	w.WriteString("</Figures>\n</Scene>\n")
	if o.WatermarkEnd != "" {
		w.WriteString("<!--" + o.WatermarkEnd + "-->\n")
	}
	return w.String()
}

// EncodeWin1251 encodes text as Windows-1251, the encoding scene files use ('?' for characters it cannot hold).
func EncodeWin1251(s string) []byte {
	var out bytes.Buffer
	out.Grow(len(s))
	enc := charmap.Windows1251.NewEncoder()
	for _, r := range s {
		if r < 0x80 {
			out.WriteByte(byte(r))
			continue
		}
		b, err := enc.String(string(r))
		if err != nil || len(b) != 1 {
			out.WriteByte('?')
		} else {
			out.WriteString(b)
		}
	}
	return out.Bytes()
}

// DecodeText reads file bytes as UTF-8, falling back to Windows-1251 (the
// encoding Forge writes) when the bytes are not valid UTF-8.
func DecodeText(b []byte) string {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(b) {
		return string(b)
	}
	s, err := charmap.Windows1251.NewDecoder().Bytes(b)
	if err != nil {
		return strings.ToValidUTF8(string(b), "�")
	}
	return string(s)
}

// ---------------------------------------------------------------- parsing

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// ParseXML imports nodes and triangles from scene XML text into the model.
func (m *Model) ParseXML(text string) Result {
	var names []string
	var coords [][3]float32
	var tris [][3]string
	var kids [4]string
	var tri1 string
	var raws []rawLink
	inEdges := false
	n := len(text)
	i := 0
	for i < n {
		if text[i] != '<' {
			i++
			continue
		}
		switch {
		case strings.HasPrefix(text[i:], "<!--"):
			i = skipPast(text, i+4, "-->")
		case strings.HasPrefix(text[i:], "<![CDATA["):
			i = skipPast(text, i+9, "]]>")
		case strings.HasPrefix(text[i:], "<?"):
			i = skipPast(text, i+2, "?>")
		case strings.HasPrefix(text[i:], "<!") || strings.HasPrefix(text[i:], "</"):
			if len(text) >= i+8 && strings.EqualFold(text[i:i+8], "</Edges>") {
				inEdges = false
			}
			i = skipPast(text, i+2, ">")
		case inEdges:
			var r rawLink
			r, i = readLink(text, i+1)
			if len(raws) < maxLinks {
				raws = append(raws, r)
			}
		case isTagNamed(text, i+1, "Edges"):
			end := skipPast(text, i+1, ">")
			inEdges = !(end >= 2 && text[end-2] == '/') // <Edges /> holds nothing
			i = end
		default:
			i = readTag(text, i+1, &names, &coords, &tris, &kids, &tri1)
		}
	}
	res := m.applyParsed(names, coords, tris, raws)
	if p, ids, ok := ParentTemplate(kids); ok {
		res.Parent, res.IDs = p, ids
	}
	// a prefix is only taken over when it is one Forge accepts for export, so an odd scene file cannot leave the
	// Names fields holding something the export would refuse
	if len(names) > 0 {
		if p, ok := NamePrefixOf(names[0]); ok {
			res.NodePrefix = p
		}
	}
	if p, ok := NamePrefixOf(tri1); ok {
		res.TriPrefix = p
	}
	return res
}

// isTagNamed says whether the element name that starts at s[i] is name (any case).
func isTagNamed(s string, i int, name string) bool {
	if i+len(name) > len(s) || !strings.EqualFold(s[i:i+len(name)], name) {
		return false
	}
	if i+len(name) == len(s) {
		return true
	}
	c := s[i+len(name)]
	return isSpace(c) || c == '>' || c == '/'
}

// readLink reads one element of the Edges block: its name and every attribute, in order, with the case kept. It returns
// where the element ends.
func readLink(s string, i int) (rawLink, int) {
	n := len(s)
	j := i
	for j < n && !isSpace(s[j]) && s[j] != '/' && s[j] != '>' {
		j++
	}
	r := rawLink{name: s[i:j]}
	for j < n {
		for j < n && isSpace(s[j]) {
			j++
		}
		if j >= n {
			break
		}
		c := s[j]
		if c == '>' {
			return r, j + 1
		}
		if c == '/' {
			j++
			continue
		}
		k := j
		for k < n && !isSpace(s[k]) && s[k] != '=' && s[k] != '>' && s[k] != '/' {
			k++
		}
		key := s[j:k]
		for k < n && isSpace(s[k]) {
			k++
		}
		val := ""
		if k < n && s[k] == '=' {
			k++
			for k < n && isSpace(s[k]) {
				k++
			}
			if k < n && (s[k] == '"' || s[k] == '\'') {
				q := s[k]
				st := k + 1
				e := st
				for e < n && s[e] != q {
					e++
				}
				val = decodeEntities(s[st:e])
				if e < n {
					k = e + 1
				} else {
					k = n
				}
			} else {
				e := k
				for e < n && !isSpace(s[e]) && s[e] != '>' {
					e++
				}
				val = decodeEntities(s[k:e])
				k = e
			}
		}
		if len(r.attrs) <= maxLinkAttrs {
			r.attrs = append(r.attrs, [2]string{key, val})
		}
		if k == j { // no progress guard
			k++
		}
		j = k
	}
	return r, j
}

func skipPast(s string, from int, end string) int {
	if from > len(s) {
		return len(s)
	}
	k := strings.Index(s[from:], end)
	if k < 0 {
		return len(s)
	}
	return from + k + len(end)
}

func readTag(s string, i int, names *[]string, coords *[][3]float32, tris *[][3]string, kids *[4]string, tri1 *string) int {
	n := len(s)
	j := i
	for j < n && !isSpace(s[j]) && s[j] != '/' && s[j] != '>' {
		j++
	}
	tag := s[i:j]
	var typ string
	var sx, sy, sz string
	var n1, n2, n3 string
	var ck [4]string
	for j < n {
		for j < n && isSpace(s[j]) {
			j++
		}
		if j >= n {
			break
		}
		c := s[j]
		if c == '>' {
			j++
			break
		}
		if c == '/' {
			j++
			continue
		}
		k := j
		for k < n && !isSpace(s[k]) && s[k] != '=' && s[k] != '>' && s[k] != '/' {
			k++
		}
		name := strings.ToLower(s[j:k])
		for k < n && isSpace(s[k]) {
			k++
		}
		val := ""
		if k < n && s[k] == '=' {
			k++
			for k < n && isSpace(s[k]) {
				k++
			}
			if k < n && (s[k] == '"' || s[k] == '\'') {
				q := s[k]
				st := k + 1
				e := st
				for e < n && s[e] != q {
					e++
				}
				val = decodeEntities(s[st:e])
				if e < n {
					k = e + 1
				} else {
					k = n
				}
			} else {
				e := k
				for e < n && !isSpace(s[e]) && s[e] != '>' {
					e++
				}
				val = decodeEntities(s[k:e])
				k = e
			}
		}
		if len(val) != 0 {
			switch name {
			case "type":
				typ = strings.ToLower(val)
			case "x":
				sx = val
			case "y":
				sy = val
			case "z":
				sz = val
			case "node1":
				n1 = val
			case "node2":
				n2 = val
			case "node3":
				n3 = val
			case "childnode1":
				ck[0] = val
			case "childnode2":
				ck[1] = val
			case "childnode3":
				ck[2] = val
			case "childnode4":
				ck[3] = val
			}
		}
		if k == j { // no progress guard
			k++
		}
		j = k
	}
	if typ == "macronode" || typ == "node" {
		*names = append(*names, tag)
		*coords = append(*coords, [3]float32{Parse(sx), Parse(sy), Parse(sz)})
		if kids[0] == "" && ck[0] != "" && ck[1] != "" && ck[2] != "" && ck[3] != "" {
			*kids = ck
		}
	} else if typ == "triangle" {
		*tris = append(*tris, [3]string{n1, n2, n3})
		if *tri1 == "" {
			*tri1 = tag
		}
	}
	return j
}

func decodeEntities(s string) string {
	if strings.IndexByte(s, '&') < 0 {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c == '&' {
			if e := strings.IndexByte(s[i:], ';'); e > 0 && e <= 10 {
				ent := s[i+1 : i+e]
				rep, ok := "", true
				switch ent {
				case "lt":
					rep = "<"
				case "gt":
					rep = ">"
				case "amp":
					rep = "&"
				case "quot":
					rep = "\""
				case "apos":
					rep = "'"
				default:
					ok = false
					if strings.HasPrefix(ent, "#") {
						var v int64
						var err error
						if strings.HasPrefix(ent, "#x") || strings.HasPrefix(ent, "#X") {
							v, err = parseInt(ent[2:], 16)
						} else {
							v, err = parseInt(ent[1:], 10)
						}
						if err == nil && v >= 0 && v <= 0x10FFFF {
							rep, ok = string(rune(v)), true
						}
					}
				}
				if ok {
					b.WriteString(rep)
					i += e + 1
					continue
				}
			}
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func parseInt(s string, base int) (int64, error) {
	if s == "" {
		return 0, io.ErrUnexpectedEOF
	}
	var v int64
	for _, c := range s {
		d := int64(-1)
		switch {
		case c >= '0' && c <= '9':
			d = int64(c - '0')
		case c >= 'a' && c <= 'f':
			d = int64(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int64(c-'A') + 10
		}
		if d < 0 || d >= int64(base) {
			return 0, io.ErrUnexpectedEOF
		}
		v = v*int64(base) + d
		if v > 0x10FFFF {
			return 0, io.ErrUnexpectedEOF
		}
	}
	return v, nil
}

func (m *Model) applyParsed(names []string, coords [][3]float32, tris [][3]string, links []rawLink) Result {
	var res Result
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(names) > 0 || len(tris) > 0 || len(links) > 0 {
		m.pushLocked()
	}
	byName := make(map[string]int, len(names))
	for i, nm := range names {
		id := m.NextNode
		m.NextNode++
		m.Nodes[id] = &DataNode{ID: id, X: ClampCoord(coords[i][0]), Y: ClampCoord(coords[i][1]), Z: ClampCoord(coords[i][2]), Name: nm}
		byName[nm] = id
		res.Nodes++
	}
	for _, t := range tris {
		a, ok1 := byName[t[0]]
		b, ok2 := byName[t[1]]
		c, ok3 := byName[t[2]]
		if ok1 && ok2 && ok3 {
			m.addTriLocked(a, b, c)
			res.Triangles++
		}
	}
	res.Links = m.addReadLinksLocked(links, byName)
	m.rev++
	return res
}
