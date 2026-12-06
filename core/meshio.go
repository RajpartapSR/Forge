package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"path/filepath"
	"strconv"
	"strings"
)

// Readers and writers for STL, PLY and OFF meshes. glTF and GLB are in gltf.go. All of them work on vertices and
// faces; only glTF (and an OBJ) also carry texture coordinates and pictures.

// Extensions of the mesh formats Forge adds to XML, OBJ and its own project.
const (
	ExtSTL  = ".stl"
	ExtPLY  = ".ply"
	ExtOFF  = ".off"
	ExtGLB  = ".glb"
	ExtGLTF = ".gltf"
)

// IsMeshExt says whether ext (with its dot, any case) is one of the formats in this file and gltf.go.
func IsMeshExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ExtSTL, ExtPLY, ExtOFF, ExtGLB, ExtGLTF:
		return true
	}
	return false
}

var errNothingToWrite = errors.New("there is nothing to export")

// meshIn is what a reader collects before the model is built: positions, triangles that index them and, when the
// file has them, texture coordinates and a material per triangle.
type meshIn struct {
	verts []float32 // x, y, z per vertex
	tris  [][3]int32
	uv    [][3][2]float32 // nil until a triangle has coordinates, then one entry per triangle
	hasUV []bool
	mat   []int32 // material number (index into mats) per triangle, -1 for none; nil until one is used
	mats  []*Material

	index map[[3]uint32]int32
}

// vert returns the number of the vertex at the position, adding it the first time. Equal positions share one vertex,
// so a mesh whose triangles each carry their own corners (STL) comes out connected.
func (in *meshIn) vert(x, y, z float32) int32 {
	if in.index == nil {
		in.index = map[[3]uint32]int32{}
	}
	if x == 0 {
		x = 0 // -0 and 0 are the same place
	}
	if y == 0 {
		y = 0
	}
	if z == 0 {
		z = 0
	}
	k := [3]uint32{math.Float32bits(x), math.Float32bits(y), math.Float32bits(z)}
	if n, ok := in.index[k]; ok {
		return n
	}
	n := int32(len(in.verts) / 3)
	in.verts = append(in.verts, x, y, z)
	in.index[k] = n
	return n
}

// push adds a triangle. uv and mat are optional (nil / -1).
func (in *meshIn) push(t [3]int32, uv *[3][2]float32, mat int32) {
	n := len(in.tris)
	in.tris = append(in.tris, t)
	if uv != nil && in.uv == nil {
		in.uv = make([][3][2]float32, n, n+1)
		in.hasUV = make([]bool, n, n+1)
	}
	if in.uv != nil {
		if uv != nil {
			in.uv = append(in.uv, *uv)
			in.hasUV = append(in.hasUV, true)
		} else {
			in.uv = append(in.uv, [3][2]float32{})
			in.hasUV = append(in.hasUV, false)
		}
	}
	if mat >= 0 && in.mat == nil {
		in.mat = make([]int32, n, n+1)
		for i := range in.mat {
			in.mat[i] = -1
		}
	}
	if in.mat != nil {
		in.mat = append(in.mat, mat)
	}
}

func finite(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }

// addMeshIn builds the model from what a reader collected, as one undo step. Triangles that collapse to a line or a
// point are left out, and so are vertices no triangle uses.
func (m *Model) addMeshIn(in *meshIn) Result {
	var res Result
	m.mu.Lock()
	defer m.mu.Unlock()
	nv := len(in.verts) / 3
	if len(in.tris) > 0 {
		m.pushLocked()
	}
	ids := make([]int, nv)
	slots := map[int32]int{}
	for i, t := range in.tris {
		if t[0] == t[1] || t[1] == t[2] || t[0] == t[2] {
			continue
		}
		var tid [3]int
		ok := true
		for k := 0; k < 3; k++ {
			v := int(t[k])
			if v < 0 || v >= nv {
				ok = false
				break
			}
			if ids[v] == 0 {
				ids[v] = m.addNodeLocked(in.verts[v*3], in.verts[v*3+1], in.verts[v*3+2], "def") + 1
				res.Nodes++
			}
			tid[k] = ids[v] - 1
		}
		if !ok {
			continue
		}
		id := m.addTriLocked(tid[0], tid[1], tid[2])
		tr := m.Triangles[id]
		if in.uv != nil && in.hasUV[i] {
			tr.UV, tr.HasUV = in.uv[i], true
			res.UVFaces++
		}
		if in.mat != nil && in.mat[i] >= 0 && int(in.mat[i]) < len(in.mats) {
			n, have := slots[in.mat[i]]
			if !have {
				n = m.addMaterialLocked(in.mats[in.mat[i]])
				slots[in.mat[i]] = n
			}
			tr.Mat = n
		}
		res.Triangles++
	}
	return res
}

// ---------------------------------------------------------------- STL

func looksLikeASCIISTL(data []byte) bool {
	h := bytes.TrimLeft(data, " \t\r\n\xef\xbb\xbf")
	if len(h) < 5 || !strings.EqualFold(string(h[:5]), "solid") {
		return false
	}
	end := len(h)
	if end > 4096 {
		end = 4096
	}
	return bytes.Contains(h[:end], []byte("facet")) || bytes.Contains(h[:end], []byte("vertex")) || bytes.Contains(h[:end], []byte("endsolid"))
}

// ImportSTL adds an STL mesh, binary or text. Corners with the same position become one vertex.
func (m *Model) ImportSTL(data []byte) Result {
	in := &meshIn{}
	bin := false
	if len(data) >= 84 {
		n := uint64(binary.LittleEndian.Uint32(data[80:84]))
		want := 84 + 50*n
		bin = want == uint64(len(data)) || !looksLikeASCIISTL(data) // a cut-off file is read as far as it goes
	}
	add := func(p [3][3]float32) {
		for _, c := range p {
			if !finite(c[0]) || !finite(c[1]) || !finite(c[2]) {
				return
			}
		}
		a, b, c := in.vert(p[0][0], p[0][1], p[0][2]), in.vert(p[1][0], p[1][1], p[1][2]), in.vert(p[2][0], p[2][1], p[2][2])
		in.push([3]int32{a, b, c}, nil, -1)
	}
	if bin {
		n := int(binary.LittleEndian.Uint32(data[80:84]))
		if max := (len(data) - 84) / 50; n > max {
			n = max
		}
		le := binary.LittleEndian
		f32 := func(o int) float32 { return math.Float32frombits(le.Uint32(data[o:])) }
		for i := 0; i < n; i++ {
			o := 84 + i*50 + 12 // the normal is not used: it is worked out again from the corners
			var p [3][3]float32
			for k := 0; k < 3; k++ {
				p[k] = [3]float32{f32(o + k*12), f32(o + k*12 + 4), f32(o + k*12 + 8)}
			}
			add(p)
		}
		return m.addMeshIn(in)
	}
	var p [3][3]float32
	have := 0
	text := string(data)
	for rest := text; rest != ""; {
		line := rest
		if k := strings.IndexByte(rest, '\n'); k >= 0 {
			line, rest = rest[:k], rest[k+1:]
		} else {
			rest = ""
		}
		f := strings.Fields(line)
		if len(f) >= 4 && strings.EqualFold(f[0], "vertex") {
			p[have] = [3]float32{Parse(f[1]), Parse(f[2]), Parse(f[3])}
			have++
			if have == 3 {
				add(p)
				have = 0
			}
		} else if len(f) >= 1 && strings.EqualFold(f[0], "endloop") {
			have = 0
		}
	}
	return m.addMeshIn(in)
}

// stlHeader makes the 80 bytes at the start of a binary STL. They must not begin with "solid", or readers take the
// file for a text one.
func stlHeader(note string) []byte {
	h := make([]byte, 80)
	for i := range h {
		h[i] = ' '
	}
	if note == "" {
		note = "Binary STL written by Forge"
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(note)), "solid") {
		note = "# " + note
	}
	b := []byte{}
	for _, r := range note {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b = append(b, ' ')
		case r >= 32 && r < 127:
			b = append(b, byte(r))
		default:
			b = append(b, '?')
		}
	}
	copy(h, b)
	return h
}

func (s *Snapshot) point(i int, scale, mx, my, mz float32) [3]float32 {
	return [3]float32{float32(s.X[i]*scale) + mx, float32(s.Y[i]*scale) + my, float32(s.Z[i]*scale) + mz}
}

func (s *Snapshot) nodeIndex() map[int]int {
	pos := make(map[int]int, len(s.NodeIDs))
	for i, id := range s.NodeIDs {
		pos[id] = i
	}
	return pos
}

// RenderSTL writes the model as a binary STL (scale first, then offset). note goes into the 80-byte header.
func RenderSTL(s *Snapshot, scale, mx, my, mz float32, note string) []byte {
	pos := s.nodeIndex()
	type tri struct{ a, b, c int }
	list := make([]tri, 0, len(s.Tris))
	for _, t := range s.Tris {
		a, ok1 := pos[t[0]]
		b, ok2 := pos[t[1]]
		c, ok3 := pos[t[2]]
		if ok1 && ok2 && ok3 {
			list = append(list, tri{a, b, c})
		}
	}
	out := make([]byte, 84+50*len(list))
	copy(out, stlHeader(note))
	binary.LittleEndian.PutUint32(out[80:], uint32(len(list)))
	put := func(o int, v float32) { binary.LittleEndian.PutUint32(out[o:], math.Float32bits(v)) }
	for i, t := range list {
		o := 84 + i*50
		p0, p1, p2 := s.point(t.a, scale, mx, my, mz), s.point(t.b, scale, mx, my, mz), s.point(t.c, scale, mx, my, mz)
		ux, uy, uz := float64(p1[0]-p0[0]), float64(p1[1]-p0[1]), float64(p1[2]-p0[2])
		vx, vy, vz := float64(p2[0]-p0[0]), float64(p2[1]-p0[1]), float64(p2[2]-p0[2])
		nx, ny, nz := uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > 0 && !math.IsInf(l, 0) {
			nx, ny, nz = nx/l, ny/l, nz/l
		} else {
			nx, ny, nz = 0, 0, 0
		}
		put(o, float32(nx))
		put(o+4, float32(ny))
		put(o+8, float32(nz))
		for k, p := range [3][3]float32{p0, p1, p2} {
			put(o+12+k*12, p[0])
			put(o+16+k*12, p[1])
			put(o+20+k*12, p[2])
		}
	}
	return out
}

// ---------------------------------------------------------------- PLY

type plyProp struct {
	name  string
	typ   string
	list  bool
	count string // the type of the length of a list
}

type plyElem struct {
	name  string
	count int
	props []plyProp
}

var plySizes = map[string]int{
	"char": 1, "int8": 1, "uchar": 1, "uint8": 1, "short": 2, "int16": 2, "ushort": 2, "uint16": 2,
	"int": 4, "int32": 4, "uint": 4, "uint32": 4, "float": 4, "float32": 4, "double": 8, "float64": 8,
}

type plyReader struct {
	data  []byte
	pos   int
	ascii bool
	order binary.ByteOrder
	bad   bool
}

func (r *plyReader) num(typ string) float64 {
	if r.bad {
		return 0
	}
	if r.ascii {
		for r.pos < len(r.data) && (r.data[r.pos] == ' ' || r.data[r.pos] == '\t' || r.data[r.pos] == '\r' || r.data[r.pos] == '\n') {
			r.pos++
		}
		st := r.pos
		for r.pos < len(r.data) && !(r.data[r.pos] == ' ' || r.data[r.pos] == '\t' || r.data[r.pos] == '\r' || r.data[r.pos] == '\n') {
			r.pos++
		}
		if st == r.pos {
			r.bad = true
			return 0
		}
		v, err := strconv.ParseFloat(string(r.data[st:r.pos]), 64)
		if err != nil {
			r.bad = true
			return 0
		}
		return v
	}
	n := plySizes[typ]
	if n == 0 || r.pos+n > len(r.data) {
		r.bad = true
		return 0
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	switch typ {
	case "char", "int8":
		return float64(int8(b[0]))
	case "uchar", "uint8":
		return float64(b[0])
	case "short", "int16":
		return float64(int16(r.order.Uint16(b)))
	case "ushort", "uint16":
		return float64(r.order.Uint16(b))
	case "int", "int32":
		return float64(int32(r.order.Uint32(b)))
	case "uint", "uint32":
		return float64(r.order.Uint32(b))
	case "float", "float32":
		return float64(math.Float32frombits(r.order.Uint32(b)))
	}
	return math.Float64frombits(r.order.Uint64(b))
}

// ImportPLY adds a PLY mesh (text, or binary in either byte order). Texture coordinates are read when the file has
// them, and a "comment TextureFile name.png" line is followed when load can find the picture.
func (m *Model) ImportPLY(data []byte, load FileLoader) Result {
	if !bytes.HasPrefix(data, []byte("ply")) {
		return Result{}
	}
	var elems []plyElem
	r := &plyReader{data: data, ascii: true, order: binary.LittleEndian}
	pos := 0
	texFile := ""
	headerOK := false
	for pos < len(data) {
		end := bytes.IndexByte(data[pos:], '\n')
		var line string
		if end < 0 {
			line, pos = string(data[pos:]), len(data)
		} else {
			line, pos = string(data[pos:pos+end]), pos+end+1
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "format":
			if len(f) < 2 {
				return Result{}
			}
			switch f[1] {
			case "ascii":
			case "binary_little_endian":
				r.ascii = false
			case "binary_big_endian":
				r.ascii, r.order = false, binary.BigEndian
			default:
				return Result{}
			}
		case "comment":
			if len(f) >= 3 && strings.EqualFold(f[1], "TextureFile") {
				texFile = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "comment"))
				texFile = strings.TrimSpace(texFile[len("TextureFile"):])
			}
		case "element":
			if len(f) < 3 {
				return Result{}
			}
			n, err := strconv.Atoi(f[2])
			if err != nil || n < 0 || n > len(data) {
				return Result{}
			}
			elems = append(elems, plyElem{name: f[1], count: n})
		case "property":
			if len(elems) == 0 {
				return Result{}
			}
			e := &elems[len(elems)-1]
			if len(f) >= 5 && f[1] == "list" {
				if plySizes[f[2]] == 0 || plySizes[f[3]] == 0 {
					return Result{}
				}
				e.props = append(e.props, plyProp{name: f[4], typ: f[3], list: true, count: f[2]})
			} else if len(f) >= 3 && plySizes[f[1]] != 0 {
				e.props = append(e.props, plyProp{name: f[2], typ: f[1]})
			} else {
				return Result{}
			}
		}
		if f[0] == "end_header" {
			headerOK = true
			break
		}
	}
	if !headerOK {
		return Result{}
	}
	r.pos = pos

	in := &meshIn{}
	var vuv []float32 // per-vertex texture coordinates, 2 per vertex, when the file has them
	nvert := 0
	hasFaceUV := false
	type face struct {
		idx []int32
		tc  []float32
	}
	var faces []face
	for _, e := range elems {
		switch e.name {
		case "vertex":
			xi, yi, zi, ui, vi := -1, -1, -1, -1, -1
			for i, p := range e.props {
				if p.list {
					continue
				}
				switch p.name {
				case "x":
					xi = i
				case "y":
					yi = i
				case "z":
					zi = i
				case "s", "u", "texture_u", "texture_s":
					if ui < 0 {
						ui = i
					}
				case "t", "v", "texture_v", "texture_t":
					if vi < 0 {
						vi = i
					}
				}
			}
			if xi < 0 || yi < 0 || zi < 0 {
				return Result{}
			}
			nvert = e.count
			in.verts = make([]float32, 0, minInt(e.count, 1<<22)*3)
			if ui >= 0 && vi >= 0 {
				vuv = make([]float32, 0, minInt(e.count, 1<<22)*2)
			}
			val := make([]float64, len(e.props))
			for n := 0; n < e.count && !r.bad; n++ {
				for i, p := range e.props {
					if p.list {
						c := int(r.num(p.count))
						for k := 0; k < c && !r.bad; k++ {
							r.num(p.typ)
						}
						continue
					}
					val[i] = r.num(p.typ)
				}
				if r.bad {
					break
				}
				in.verts = append(in.verts, float32(val[xi]), float32(val[yi]), float32(val[zi]))
				if vuv != nil {
					vuv = append(vuv, float32(val[ui]), float32(val[vi]))
				}
			}
		case "face":
			for n := 0; n < e.count && !r.bad; n++ {
				var fc face
				for _, p := range e.props {
					if !p.list {
						r.num(p.typ)
						continue
					}
					c := int(r.num(p.count))
					if c < 0 || c > len(data) {
						r.bad = true
						break
					}
					switch p.name {
					case "vertex_indices", "vertex_index":
						fc.idx = make([]int32, 0, c)
						for k := 0; k < c && !r.bad; k++ {
							fc.idx = append(fc.idx, int32(r.num(p.typ)))
						}
					case "texcoord":
						fc.tc = make([]float32, 0, c)
						for k := 0; k < c && !r.bad; k++ {
							fc.tc = append(fc.tc, float32(r.num(p.typ)))
						}
						hasFaceUV = true
					default:
						for k := 0; k < c && !r.bad; k++ {
							r.num(p.typ)
						}
					}
				}
				if !r.bad {
					faces = append(faces, fc)
				}
			}
		default: // another element (edges, materials, ...): read past it
			for n := 0; n < e.count && !r.bad; n++ {
				for _, p := range e.props {
					if !p.list {
						r.num(p.typ)
						continue
					}
					c := int(r.num(p.count))
					if c < 0 || c > len(data) {
						r.bad = true
						break
					}
					for k := 0; k < c && !r.bad; k++ {
						r.num(p.typ)
					}
				}
			}
		}
	}
	var res Result
	var mat int32 = -1
	if (vuv != nil || hasFaceUV) && texFile != "" && load != nil {
		var mt *Material
		if b, ok := load(texFile); ok {
			mt, _ = DecodeTexture("", texFile, b)
		}
		if mt != nil {
			res.Textures = 1
		} else {
			mt = placeholderTexture("", texFile)
			res.MissingTextures = append(res.MissingTextures, texFile)
		}
		in.mats, mat = []*Material{mt}, 0
	}
	for _, fc := range faces {
		c := len(fc.idx)
		ok := c >= 3
		for _, v := range fc.idx {
			if v < 0 || int(v) >= nvert || int(v) >= len(in.verts)/3 {
				ok = false
			}
		}
		if !ok {
			continue
		}
		corner := func(k int) (float32, float32, bool) {
			if len(fc.tc) >= 2*c {
				return fc.tc[2*k], fc.tc[2*k+1], true
			}
			if vuv != nil {
				v := int(fc.idx[k])
				return vuv[2*v], vuv[2*v+1], true
			}
			return 0, 0, false
		}
		for k := 1; k+1 < c; k++ {
			t := [3]int32{fc.idx[0], fc.idx[k], fc.idx[k+1]}
			var uvp *[3][2]float32
			if u0, v0, ok0 := corner(0); ok0 {
				u1, v1, _ := corner(k)
				u2, v2, _ := corner(k + 1)
				uv := [3][2]float32{{u0, v0}, {u1, v1}, {u2, v2}}
				bad := false
				for _, c := range uv {
					if !finite(c[0]) || !finite(c[1]) || c[0] > 1e6 || c[0] < -1e6 || c[1] > 1e6 || c[1] < -1e6 {
						bad = true
					}
				}
				if !bad {
					uvp = &uv
				}
			}
			mm := int32(-1)
			if uvp != nil {
				mm = mat
			}
			in.push(t, uvp, mm)
		}
	}
	got := m.addMeshIn(in)
	got.Textures, got.MissingTextures = res.Textures, res.MissingTextures
	return got
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// RenderPLY writes the model as a binary little-endian PLY (scale first, then offset). note goes into a comment line.
func RenderPLY(s *Snapshot, scale, mx, my, mz float32, note string) []byte {
	pos := s.nodeIndex()
	type tri struct{ a, b, c int32 }
	list := make([]tri, 0, len(s.Tris))
	for _, t := range s.Tris {
		a, ok1 := pos[t[0]]
		b, ok2 := pos[t[1]]
		c, ok3 := pos[t[2]]
		if ok1 && ok2 && ok3 {
			list = append(list, tri{int32(a), int32(b), int32(c)})
		}
	}
	var h strings.Builder
	h.WriteString("ply\nformat binary_little_endian 1.0\ncomment Written by Forge\n")
	for _, ln := range strings.Split(strings.ReplaceAll(note, "\r", ""), "\n") {
		if ln = strings.TrimSpace(ln); ln != "" {
			h.WriteString("comment " + ln + "\n")
		}
	}
	h.WriteString("element vertex " + strconv.Itoa(len(s.NodeIDs)) + "\nproperty float x\nproperty float y\nproperty float z\n")
	h.WriteString("element face " + strconv.Itoa(len(list)) + "\nproperty list uchar int vertex_indices\nend_header\n")
	out := make([]byte, 0, h.Len()+len(s.NodeIDs)*12+len(list)*13)
	out = append(out, h.String()...)
	le := binary.LittleEndian
	for i := range s.NodeIDs {
		p := s.point(i, scale, mx, my, mz)
		out = le.AppendUint32(out, math.Float32bits(p[0]))
		out = le.AppendUint32(out, math.Float32bits(p[1]))
		out = le.AppendUint32(out, math.Float32bits(p[2]))
	}
	for _, t := range list {
		out = append(out, 3)
		out = le.AppendUint32(out, uint32(t.a))
		out = le.AppendUint32(out, uint32(t.b))
		out = le.AppendUint32(out, uint32(t.c))
	}
	return out
}

// ---------------------------------------------------------------- OFF

// ImportOFF adds an OFF mesh (also the COFF and NOFF variants: colors and normals are skipped).
func (m *Model) ImportOFF(text string) Result {
	in := &meshIn{}
	nextLine := func() ([]string, bool) {
		for text != "" {
			line := text
			if k := strings.IndexByte(text, '\n'); k >= 0 {
				line, text = text[:k], text[k+1:]
			} else {
				text = ""
			}
			if c := strings.IndexByte(line, '#'); c >= 0 {
				line = line[:c]
			}
			if f := strings.Fields(line); len(f) > 0 {
				return f, true
			}
		}
		return nil, false
	}
	text = strings.TrimPrefix(text, "\xef\xbb\xbf")
	head, ok := nextLine()
	if !ok || !strings.HasSuffix(strings.ToUpper(head[0]), "OFF") || strings.ToUpper(head[0]) == "4OFF" || (len(head[0]) > 3 && head[0][0] >= '0' && head[0][0] <= '9') {
		return Result{}
	}
	counts := head[1:]
	if len(counts) < 2 {
		c, ok := nextLine()
		if !ok {
			return Result{}
		}
		counts = c
	}
	if len(counts) < 2 {
		return Result{}
	}
	nv, err1 := strconv.Atoi(counts[0])
	nf, err2 := strconv.Atoi(counts[1])
	if err1 != nil || err2 != nil || nv < 0 || nf < 0 || nv > len(text)+16 || nf > len(text)+16 {
		return Result{}
	}
	in.verts = make([]float32, 0, minInt(nv, 1<<22)*3)
	for i := 0; i < nv; i++ {
		f, ok := nextLine()
		if !ok {
			return Result{}
		}
		var p [3]float32
		for k := 0; k < 3 && k < len(f); k++ {
			p[k] = Parse(f[k])
		}
		in.verts = append(in.verts, p[0], p[1], p[2])
	}
	for i := 0; i < nf; i++ {
		f, ok := nextLine()
		if !ok {
			break
		}
		c, err := strconv.Atoi(f[0])
		if err != nil || c < 3 || len(f) < c+1 {
			continue
		}
		idx := make([]int32, c)
		good := true
		for k := 0; k < c; k++ {
			v, err := strconv.Atoi(f[1+k])
			if err != nil || v < 0 || v >= nv {
				good = false
				break
			}
			idx[k] = int32(v)
		}
		if !good {
			continue
		}
		for k := 1; k+1 < c; k++ {
			in.push([3]int32{idx[0], idx[k], idx[k+1]}, nil, -1)
		}
	}
	for i := range in.verts {
		if !finite(in.verts[i]) {
			in.verts[i] = 0
		}
	}
	return m.addMeshIn(in)
}

func offNum(f float32) string { return strconv.FormatFloat(float64(f), 'g', -1, 32) }

// RenderOFF writes the model as an OFF mesh (scale first, then offset). top and bottom are written as comments.
func RenderOFF(s *Snapshot, scale, mx, my, mz float32, top, bottom string) []byte {
	pos := s.nodeIndex()
	var tris [][3]int
	for _, t := range s.Tris {
		a, ok1 := pos[t[0]]
		b, ok2 := pos[t[1]]
		c, ok3 := pos[t[2]]
		if ok1 && ok2 && ok3 {
			tris = append(tris, [3]int{a, b, c})
		}
	}
	var w strings.Builder
	w.WriteString("OFF\n")
	if top != "" {
		w.WriteString("# " + strings.ReplaceAll(top, "\n", " ") + "\n")
	}
	w.WriteString(strconv.Itoa(len(s.NodeIDs)) + " " + strconv.Itoa(len(tris)) + " 0\n")
	for i := range s.NodeIDs {
		p := s.point(i, scale, mx, my, mz)
		w.WriteString(offNum(p[0]) + " " + offNum(p[1]) + " " + offNum(p[2]) + "\n")
	}
	for _, t := range tris {
		w.WriteString("3 " + strconv.Itoa(t[0]) + " " + strconv.Itoa(t[1]) + " " + strconv.Itoa(t[2]) + "\n")
	}
	if bottom != "" {
		w.WriteString("# " + strings.ReplaceAll(bottom, "\n", " ") + "\n")
	}
	return []byte(w.String())
}

// ---------------------------------------------------------------- writing the files

// ExportMeshFile writes the model in the format the extension of path names (.stl, .ply, .off, .glb or .gltf).
// mark and markEnd are the watermark texts (empty for none); each format keeps them where it has room for a note.
func ExportMeshFile(path string, m *Model, scale, mx, my, mz float32, mark, markEnd string) error {
	s := m.Snapshot()
	if len(s.NodeIDs) == 0 {
		return errNothingToWrite
	}
	if err := CheckExportRange(s, scale, mx, my, mz); err != nil {
		return err
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ExtSTL:
		return WriteFileSafe(path, RenderSTL(s, scale, mx, my, mz, mark))
	case ExtPLY:
		note := mark
		if markEnd != "" && markEnd != mark {
			note += "\n" + markEnd
		}
		return WriteFileSafe(path, RenderPLY(s, scale, mx, my, mz, note))
	case ExtOFF:
		return WriteFileSafe(path, RenderOFF(s, scale, mx, my, mz, mark, markEnd))
	case ExtGLB:
		b, err := RenderGLTF(s, scale, mx, my, mz, mark, true)
		if err != nil {
			return err
		}
		return WriteFileSafe(path, b)
	case ExtGLTF:
		b, err := RenderGLTF(s, scale, mx, my, mz, mark, false)
		if err != nil {
			return err
		}
		return WriteFileSafe(path, b)
	}
	return errors.New("unknown file type")
}
