package core

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// glTF 2.0 and GLB. Forge is Z-up and glTF is Y-up, so a model is turned a quarter turn about X on the way in and
// out (a proper rotation: nothing is mirrored and faces keep their winding). The picture's v axis points down in
// glTF, so v is flipped both ways.

const (
	maxGLTFTris   = 4000000
	maxGLTFBuffer = 512 << 20
	maxNodeDepth  = 64
)

type gltfDoc struct {
	Scene  *int `json:"scene"`
	Scenes []struct {
		Nodes []int `json:"nodes"`
	} `json:"scenes"`
	Nodes []struct {
		Mesh        *int      `json:"mesh"`
		Children    []int     `json:"children"`
		Matrix      []float64 `json:"matrix"`
		Translation []float64 `json:"translation"`
		Rotation    []float64 `json:"rotation"`
		Scale       []float64 `json:"scale"`
	} `json:"nodes"`
	Meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
			Indices    *int           `json:"indices"`
			Material   *int           `json:"material"`
			Mode       *int           `json:"mode"`
		} `json:"primitives"`
	} `json:"meshes"`
	Materials []struct {
		PBR *struct {
			BaseColorTexture *struct {
				Index    int `json:"index"`
				TexCoord int `json:"texCoord"`
			} `json:"baseColorTexture"`
		} `json:"pbrMetallicRoughness"`
	} `json:"materials"`
	Textures []struct {
		Source *int `json:"source"`
	} `json:"textures"`
	Images []struct {
		URI        string `json:"uri"`
		Name       string `json:"name"`
		BufferView *int   `json:"bufferView"`
	} `json:"images"`
	Buffers []struct {
		URI        string `json:"uri"`
		ByteLength int    `json:"byteLength"`
	} `json:"buffers"`
	BufferViews []struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		ByteStride int `json:"byteStride"`
	} `json:"bufferViews"`
	Accessors []struct {
		BufferView    *int            `json:"bufferView"`
		ByteOffset    int             `json:"byteOffset"`
		ComponentType int             `json:"componentType"`
		Normalized    bool            `json:"normalized"`
		Count         int             `json:"count"`
		Type          string          `json:"type"`
		Sparse        json.RawMessage `json:"sparse"`
	} `json:"accessors"`
}

type gltfReader struct {
	g     *gltfDoc
	bin   []byte // the GLB binary chunk
	load  FileLoader
	bufs  map[int][]byte
	bad   map[int]bool
	total int
}

func (r *gltfReader) buffer(i int) []byte {
	if b, ok := r.bufs[i]; ok {
		return b
	}
	if r.bad[i] || i < 0 || i >= len(r.g.Buffers) {
		return nil
	}
	var b []byte
	uri := r.g.Buffers[i].URI
	switch {
	case uri == "":
		if i == 0 {
			b = r.bin
		}
	case strings.HasPrefix(uri, "data:"):
		b = decodeDataURI(uri)
	default:
		b = r.file(uri)
	}
	if b == nil || len(b) > maxGLTFBuffer {
		r.bad[i] = true
		return nil
	}
	r.bufs[i] = b
	return b
}

func (r *gltfReader) file(uri string) []byte {
	if r.load == nil || strings.Contains(uri, "://") || len(uri) > 400 {
		return nil
	}
	name, err := url.PathUnescape(uri)
	if err != nil {
		name = uri
	}
	b, ok := r.load(name)
	if !ok {
		return nil
	}
	return b
}

func decodeDataURI(uri string) []byte {
	c := strings.IndexByte(uri, ',')
	if c < 0 || !strings.HasSuffix(strings.ToLower(uri[:c]), ";base64") {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(uri[c+1:])
	if err != nil {
		b, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(uri[c+1:], "="))
		if err != nil {
			return nil
		}
	}
	return b
}

func compSize(t int) int {
	switch t {
	case 5120, 5121:
		return 1
	case 5122, 5123:
		return 2
	case 5124, 5125, 5126:
		return 4
	}
	return 0
}

func typeComps(t string) int {
	switch t {
	case "SCALAR":
		return 1
	case "VEC2":
		return 2
	case "VEC3":
		return 3
	case "VEC4":
		return 4
	}
	return 0
}

// accessor is a checked view of the numbers an accessor points at.
type accessor struct {
	data    []byte
	off     int
	stride  int
	n, comp int
	ctype   int
	norm    bool
}

func (a *accessor) get(k, c int) float64 {
	if a.data == nil { // an accessor without a buffer view is all zeros
		return 0
	}
	o := a.off + k*a.stride + c*compSize(a.ctype)
	le := binary.LittleEndian
	switch a.ctype {
	case 5120:
		v := float64(int8(a.data[o]))
		if a.norm {
			return math.Max(v/127, -1)
		}
		return v
	case 5121:
		v := float64(a.data[o])
		if a.norm {
			return v / 255
		}
		return v
	case 5122:
		v := float64(int16(le.Uint16(a.data[o:])))
		if a.norm {
			return math.Max(v/32767, -1)
		}
		return v
	case 5123:
		v := float64(le.Uint16(a.data[o:]))
		if a.norm {
			return v / 65535
		}
		return v
	case 5124:
		return float64(int32(le.Uint32(a.data[o:])))
	case 5125:
		return float64(le.Uint32(a.data[o:]))
	}
	return float64(math.Float32frombits(le.Uint32(a.data[o:])))
}

func (r *gltfReader) accessor(i int) (*accessor, bool) {
	g := r.g
	if i < 0 || i >= len(g.Accessors) {
		return nil, false
	}
	ac := g.Accessors[i]
	if len(ac.Sparse) > 0 && string(ac.Sparse) != "null" {
		return nil, false
	}
	cs, nc := compSize(ac.ComponentType), typeComps(ac.Type)
	if cs == 0 || nc == 0 || ac.Count < 0 || ac.Count > 1<<26 || ac.ByteOffset < 0 {
		return nil, false
	}
	a := &accessor{n: ac.Count, comp: nc, ctype: ac.ComponentType, norm: ac.Normalized}
	if ac.BufferView == nil || ac.Count == 0 {
		return a, true
	}
	bv := *ac.BufferView
	if bv < 0 || bv >= len(g.BufferViews) {
		return nil, false
	}
	v := g.BufferViews[bv]
	buf := r.buffer(v.Buffer)
	if buf == nil || v.ByteOffset < 0 || v.ByteLength < 0 || v.ByteStride < 0 {
		return nil, false
	}
	end := v.ByteOffset + v.ByteLength
	if end > len(buf) || end < v.ByteOffset {
		return nil, false
	}
	elem := cs * nc
	stride := v.ByteStride
	if stride == 0 {
		stride = elem
	}
	if stride < elem {
		return nil, false
	}
	start := v.ByteOffset + ac.ByteOffset
	last := start + (ac.Count-1)*stride + elem
	if start < v.ByteOffset || last > end || last < start {
		return nil, false
	}
	a.data, a.off, a.stride = buf, start, stride
	return a, true
}

type mat4 [16]float64 // column-major, as glTF stores it

func identity() mat4 { return mat4{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1} }

func (a mat4) mul(b mat4) mat4 {
	var o mat4
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			var s float64
			for k := 0; k < 4; k++ {
				s += a[k*4+r] * b[c*4+k]
			}
			o[c*4+r] = s
		}
	}
	return o
}

func (a mat4) point(x, y, z float64) (float64, float64, float64) {
	return a[0]*x + a[4]*y + a[8]*z + a[12], a[1]*x + a[5]*y + a[9]*z + a[13], a[2]*x + a[6]*y + a[10]*z + a[14]
}

func (a mat4) det3() float64 {
	return a[0]*(a[5]*a[10]-a[9]*a[6]) - a[4]*(a[1]*a[10]-a[9]*a[2]) + a[8]*(a[1]*a[6]-a[5]*a[2])
}

func nodeMatrix(m, t, q, s []float64) mat4 {
	if len(m) == 16 {
		var o mat4
		copy(o[:], m)
		return o
	}
	tx, ty, tz := 0.0, 0.0, 0.0
	if len(t) == 3 {
		tx, ty, tz = t[0], t[1], t[2]
	}
	sx, sy, sz := 1.0, 1.0, 1.0
	if len(s) == 3 {
		sx, sy, sz = s[0], s[1], s[2]
	}
	x, y, z, w := 0.0, 0.0, 0.0, 1.0
	if len(q) == 4 {
		x, y, z, w = q[0], q[1], q[2], q[3]
		if l := math.Sqrt(x*x + y*y + z*z + w*w); l > 0 {
			x, y, z, w = x/l, y/l, z/l, w/l
		} else {
			x, y, z, w = 0, 0, 0, 1
		}
	}
	return mat4{
		(1 - 2*(y*y+z*z)) * sx, (2 * (x*y + z*w)) * sx, (2 * (x*z - y*w)) * sx, 0,
		(2 * (x*y - z*w)) * sy, (1 - 2*(x*x+z*z)) * sy, (2 * (y*z + x*w)) * sy, 0,
		(2 * (x*z + y*w)) * sz, (2 * (y*z - x*w)) * sz, (1 - 2*(x*x+y*y)) * sz, 0,
		tx, ty, tz, 1,
	}
}

func (r *gltfReader) texture(mat *int, in *meshIn, res *Result, cache map[int]int32) (int32, int) {
	g := r.g
	if mat == nil || *mat < 0 || *mat >= len(g.Materials) {
		return -1, 0
	}
	pbr := g.Materials[*mat].PBR
	if pbr == nil || pbr.BaseColorTexture == nil {
		return -1, 0
	}
	bt := pbr.BaseColorTexture
	if bt.Index < 0 || bt.Index >= len(g.Textures) || g.Textures[bt.Index].Source == nil {
		return -1, 0
	}
	src := *g.Textures[bt.Index].Source
	if src < 0 || src >= len(g.Images) {
		return -1, 0
	}
	if n, ok := cache[src]; ok {
		return n, bt.TexCoord
	}
	im := g.Images[src]
	var data []byte
	file := ""
	switch {
	case im.BufferView != nil:
		if bv := *im.BufferView; bv >= 0 && bv < len(g.BufferViews) {
			v := g.BufferViews[bv]
			if buf := r.buffer(v.Buffer); buf != nil && v.ByteOffset >= 0 && v.ByteLength >= 0 && v.ByteOffset+v.ByteLength <= len(buf) && v.ByteOffset+v.ByteLength >= v.ByteOffset {
				data = buf[v.ByteOffset : v.ByteOffset+v.ByteLength]
			}
		}
	case strings.HasPrefix(im.URI, "data:"):
		data = decodeDataURI(im.URI)
	case im.URI != "":
		file = im.URI
		if n, err := url.PathUnescape(im.URI); err == nil {
			file = n
		}
		data = r.file(im.URI)
	}
	name := im.Name
	if name == "" && file == "" {
		name = "Texture" + strconv.Itoa(src+1)
	}
	var mt *Material
	if data != nil {
		mt, _ = DecodeTexture(name, file, data)
	}
	if mt != nil {
		res.Textures++
	} else {
		label := file
		if label == "" {
			label = name
		}
		mt = placeholderTexture(name, label)
		if file != "" {
			res.MissingTextures = append(res.MissingTextures, file)
		} else {
			res.MissingTextures = append(res.MissingTextures, name)
		}
	}
	in.mats = append(in.mats, mt)
	n := int32(len(in.mats) - 1)
	cache[src] = n
	return n, bt.TexCoord
}

// ImportGLTF adds the meshes of a .glb or .gltf file, placed by the node tree of its scene. Pictures and sibling
// .bin files are fetched through load.
func (m *Model) ImportGLTF(data []byte, load FileLoader) Result {
	r := &gltfReader{load: load, bufs: map[int][]byte{}, bad: map[int]bool{}}
	var js []byte
	if len(data) >= 12 && string(data[:4]) == "glTF" {
		le := binary.LittleEndian
		total := int(le.Uint32(data[8:12]))
		if total > len(data) || total < 12 {
			total = len(data)
		}
		for p := 12; p+8 <= total; {
			n := int(le.Uint32(data[p:]))
			typ := le.Uint32(data[p+4:])
			p += 8
			if n < 0 || p+n > total {
				n = total - p
			}
			switch typ {
			case 0x4E4F534A:
				if js == nil {
					js = data[p : p+n]
				}
			case 0x004E4942:
				if r.bin == nil {
					r.bin = data[p : p+n]
				}
			}
			p += (n + 3) &^ 3
		}
	} else {
		js = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	}
	if js == nil {
		return Result{}
	}
	var g gltfDoc
	if err := json.Unmarshal(js, &g); err != nil {
		return Result{}
	}
	r.g = &g

	// the nodes to start from
	var roots []int
	if len(g.Scenes) > 0 {
		sc := 0
		if g.Scene != nil && *g.Scene >= 0 && *g.Scene < len(g.Scenes) {
			sc = *g.Scene
		}
		roots = g.Scenes[sc].Nodes
	} else {
		child := make([]bool, len(g.Nodes))
		for _, n := range g.Nodes {
			for _, c := range n.Children {
				if c >= 0 && c < len(child) {
					child[c] = true
				}
			}
		}
		for i := range g.Nodes {
			if !child[i] {
				roots = append(roots, i)
			}
		}
	}

	in := &meshIn{}
	var res Result
	cache := map[int]int32{}
	if len(g.Nodes) == 0 {
		for i := range g.Meshes {
			r.mesh(i, identity(), in, &res, cache)
		}
	} else {
		var walk func(i int, parent mat4, depth int)
		visits := 0
		walk = func(i int, parent mat4, depth int) {
			if i < 0 || i >= len(g.Nodes) || depth > maxNodeDepth || visits > 200000 || len(in.tris) >= maxGLTFTris {
				return
			}
			visits++
			n := g.Nodes[i]
			w := parent.mul(nodeMatrix(n.Matrix, n.Translation, n.Rotation, n.Scale))
			if n.Mesh != nil {
				r.mesh(*n.Mesh, w, in, &res, cache)
			}
			for _, c := range n.Children {
				walk(c, w, depth+1)
			}
		}
		for _, i := range roots {
			walk(i, identity(), 0)
		}
	}
	got := m.addMeshIn(in)
	got.Textures, got.MissingTextures = res.Textures, res.MissingTextures
	return got
}

// mesh adds the triangles of one mesh, moved by world.
func (r *gltfReader) mesh(mi int, world mat4, in *meshIn, res *Result, cache map[int]int32) {
	g := r.g
	if mi < 0 || mi >= len(g.Meshes) || res == nil {
		return
	}
	flip := world.det3() < 0
	for _, p := range g.Meshes[mi].Primitives {
		mode := 4
		if p.Mode != nil {
			mode = *p.Mode
		}
		if mode < 4 || mode > 6 {
			continue
		}
		pi, ok := p.Attributes["POSITION"]
		if !ok {
			continue
		}
		pos, ok := r.accessor(pi)
		if !ok || pos.comp != 3 {
			continue
		}
		var idx *accessor
		if p.Indices != nil {
			if idx, ok = r.accessor(*p.Indices); !ok || idx.comp != 1 {
				continue
			}
		}
		mat, tc := r.texture(p.Material, in, res, cache)
		var uv *accessor
		if ti, ok := p.Attributes["TEXCOORD_"+strconv.Itoa(tc)]; ok {
			if a, ok := r.accessor(ti); ok && a.comp == 2 && a.n == pos.n {
				uv = a
			}
		}
		// the corners of the primitive, in order
		count := pos.n
		if idx != nil {
			count = idx.n
		}
		corner := func(k int) int {
			if idx != nil {
				return int(idx.get(k, 0))
			}
			return k
		}
		// the vertices of this primitive, moved to Forge's axes
		cv := make([]int32, pos.n)
		for i := range cv {
			cv[i] = -1
		}
		vert := func(v int) int32 {
			if cv[v] >= 0 {
				return cv[v]
			}
			x, y, z := world.point(pos.get(v, 0), pos.get(v, 1), pos.get(v, 2))
			fx, fy, fz := float32(x), float32(-z), float32(y)
			if !finite(fx) || !finite(fy) || !finite(fz) {
				fx, fy, fz = 0, 0, 0
			}
			cv[v] = in.vert(fx, fy, fz)
			return cv[v]
		}
		tri := func(a, b, c int) {
			if a < 0 || b < 0 || c < 0 || a >= pos.n || b >= pos.n || c >= pos.n || len(in.tris) >= maxGLTFTris {
				return
			}
			if flip {
				b, c = c, b
			}
			t := [3]int32{vert(a), vert(b), vert(c)}
			var uvp *[3][2]float32
			mm := int32(-1)
			if uv != nil {
				var q [3][2]float32
				good := true
				for k, v := range [3]int{a, b, c} {
					u, w := uv.get(v, 0), uv.get(v, 1)
					q[k] = [2]float32{float32(u), float32(1 - w)}
					if !finite(q[k][0]) || !finite(q[k][1]) || math.Abs(u) > 1e6 || math.Abs(w) > 1e6 {
						good = false
					}
				}
				if good {
					uvp, mm = &q, mat
				}
			}
			in.push(t, uvp, mm)
		}
		switch mode {
		case 4:
			for k := 0; k+2 < count; k += 3 {
				tri(corner(k), corner(k+1), corner(k+2))
			}
		case 5:
			for k := 0; k+2 < count; k++ {
				if k%2 == 0 {
					tri(corner(k), corner(k+1), corner(k+2))
				} else {
					tri(corner(k+1), corner(k), corner(k+2))
				}
			}
		case 6:
			for k := 1; k+1 < count; k++ {
				tri(corner(0), corner(k), corner(k+1))
			}
		}
	}
}

// ---------------------------------------------------------------- writing

func noNegZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

type gltfGroup struct {
	slot  int // material number (1-based), 0 for faces with no picture
	pos   []float32
	uv    []float32
	idx   []uint32
	index map[[3]uint32]uint32
}

// RenderGLTF writes the model as a .glb (glb true) or a single self-contained .gltf. Faces dressed in a picture are
// written with it; scale is applied first, then the offset.
func RenderGLTF(s *Snapshot, scale, mx, my, mz float32, copyright string, glb bool) ([]byte, error) {
	if len(s.NodeIDs) == 0 {
		return nil, errNothingToWrite
	}
	pts := make([][3]float32, len(s.NodeIDs)) // already in glTF's axes
	for i := range s.NodeIDs {
		p := s.point(i, scale, mx, my, mz)
		if !finite(p[0]) || !finite(p[1]) || !finite(p[2]) {
			return nil, ErrOutOfRange
		}
		pts[i] = [3]float32{noNegZero(p[0]), noNegZero(p[2]), noNegZero(-p[1])}
	}
	pos := s.nodeIndex()

	groups := map[int]*gltfGroup{}
	for i, t := range s.Tris {
		a, ok1 := pos[t[0]]
		b, ok2 := pos[t[1]]
		c, ok3 := pos[t[2]]
		if !ok1 || !ok2 || !ok3 {
			continue
		}
		slot := 0
		if i < len(s.TriMat) && i < len(s.TriHasUV) && s.TriHasUV[i] {
			if n := s.TriMat[i]; n >= 1 && n <= len(s.Mats) && s.Mats[n-1] != nil && !s.Mats[n-1].Missing && len(s.Mats[n-1].PNG) > 0 {
				slot = n
			}
		}
		g := groups[slot]
		if g == nil {
			g = &gltfGroup{slot: slot, index: map[[3]uint32]uint32{}}
			groups[slot] = g
		}
		for k, v := range [3]int{a, b, c} {
			var key [3]uint32
			key[0] = uint32(v)
			var u, w float32
			if slot != 0 {
				u, w = s.TriUV[i][k][0], 1-s.TriUV[i][k][1]
				if !finite(u) || !finite(w) {
					u, w = 0, 0
				}
				key[1], key[2] = math.Float32bits(u), math.Float32bits(w)
			}
			n, ok := g.index[key]
			if !ok {
				n = uint32(len(g.pos) / 3)
				g.pos = append(g.pos, pts[v][0], pts[v][1], pts[v][2])
				if slot != 0 {
					g.uv = append(g.uv, u, w)
				}
				g.index[key] = n
			}
			g.idx = append(g.idx, n)
		}
	}
	order := make([]int, 0, len(groups))
	for k := range groups {
		order = append(order, k)
	}
	sort.Ints(order)

	var bin []byte
	pad := func() {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
	}
	var views, accs, prims, mats, texs, imgs []any
	addView := func(data []byte, target int) int {
		pad()
		v := map[string]any{"buffer": 0, "byteOffset": len(bin), "byteLength": len(data)}
		if target != 0 {
			v["target"] = target
		}
		bin = append(bin, data...)
		views = append(views, v)
		return len(views) - 1
	}
	f32s := func(v []float32) []byte {
		b := make([]byte, 4*len(v))
		for i, x := range v {
			binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(x))
		}
		return b
	}
	addPositions := func(p []float32) int {
		mn, mxv := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for i := 0; i < len(p); i += 3 {
			for c := 0; c < 3; c++ {
				mn[c] = math.Min(mn[c], float64(p[i+c]))
				mxv[c] = math.Max(mxv[c], float64(p[i+c]))
			}
		}
		v := addView(f32s(p), 34962)
		accs = append(accs, map[string]any{"bufferView": v, "componentType": 5126, "count": len(p) / 3, "type": "VEC3", "min": mn[:], "max": mxv[:]})
		return len(accs) - 1
	}
	matOf := map[int]int{}
	defaultMat := -1
	for _, k := range order {
		g := groups[k]
		prim := map[string]any{"mode": 4}
		attrs := map[string]any{"POSITION": addPositions(g.pos)}
		if k != 0 {
			v := addView(f32s(g.uv), 34962)
			accs = append(accs, map[string]any{"bufferView": v, "componentType": 5126, "count": len(g.uv) / 2, "type": "VEC2"})
			attrs["TEXCOORD_0"] = len(accs) - 1
			mt := s.Mats[k-1]
			iv := addView(mt.PNG, 0)
			imgs = append(imgs, map[string]any{"bufferView": iv, "mimeType": "image/png", "name": mt.Name})
			texs = append(texs, map[string]any{"source": len(imgs) - 1})
			mats = append(mats, map[string]any{
				"name":        mt.Name,
				"doubleSided": true,
				"pbrMetallicRoughness": map[string]any{
					"baseColorTexture": map[string]any{"index": len(texs) - 1},
					"metallicFactor":   0, "roughnessFactor": 1,
				},
			})
			matOf[k] = len(mats) - 1
			prim["material"] = matOf[k]
		} else {
			if defaultMat < 0 {
				mats = append(mats, map[string]any{
					"name":        "Default",
					"doubleSided": true,
					"pbrMetallicRoughness": map[string]any{
						"baseColorFactor": []float64{0.8, 0.8, 0.8, 1},
						"metallicFactor":  0, "roughnessFactor": 1,
					},
				})
				defaultMat = len(mats) - 1
			}
			prim["material"] = defaultMat
		}
		ib := make([]byte, 4*len(g.idx))
		for i, x := range g.idx {
			binary.LittleEndian.PutUint32(ib[i*4:], x)
		}
		iv := addView(ib, 34963)
		accs = append(accs, map[string]any{"bufferView": iv, "componentType": 5125, "count": len(g.idx), "type": "SCALAR"})
		prim["indices"] = len(accs) - 1
		prim["attributes"] = attrs
		prims = append(prims, prim)
	}
	if len(prims) == 0 { // no faces: write the vertices as points
		flat := make([]float32, 0, len(pts)*3)
		for _, p := range pts {
			flat = append(flat, p[0], p[1], p[2])
		}
		prims = append(prims, map[string]any{"mode": 0, "attributes": map[string]any{"POSITION": addPositions(flat)}})
	}
	pad()

	asset := map[string]any{"version": "2.0", "generator": "Forge"}
	if strings.TrimSpace(copyright) != "" {
		asset["copyright"] = strings.TrimSpace(copyright)
	}
	buffer := map[string]any{"byteLength": len(bin)}
	if !glb {
		buffer["uri"] = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin)
	}
	doc := map[string]any{
		"asset":       asset,
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{map[string]any{"name": "Forge model", "mesh": 0}},
		"meshes":      []any{map[string]any{"name": "Forge model", "primitives": prims}},
		"buffers":     []any{buffer},
		"bufferViews": views,
		"accessors":   accs,
	}
	if len(mats) > 0 {
		doc["materials"] = mats
	}
	if len(texs) > 0 {
		doc["textures"], doc["images"] = texs, imgs
	}
	var jb bytes.Buffer
	enc := json.NewEncoder(&jb)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return nil, errors.New("could not write the glTF file")
	}
	js := bytes.TrimRight(jb.Bytes(), "\n")
	if !glb {
		return append(js, '\n'), nil
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	le := binary.LittleEndian
	out := make([]byte, 0, 12+8+len(js)+8+len(bin))
	out = append(out, "glTF"...)
	out = le.AppendUint32(out, 2)
	out = le.AppendUint32(out, uint32(12+8+len(js)+8+len(bin)))
	out = le.AppendUint32(out, uint32(len(js)))
	out = le.AppendUint32(out, 0x4E4F534A)
	out = append(out, js...)
	out = le.AppendUint32(out, uint32(len(bin)))
	out = le.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	return out, nil
}
