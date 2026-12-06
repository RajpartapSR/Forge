package core

import (
	"sort"
	"strconv"
	"strings"
)

func objNumber(s string) float32 { return Parse(s) }

// FileLoader reads a file that sits next to the OBJ (a .mtl or a picture). The name is as written in the OBJ.
type FileLoader func(name string) ([]byte, bool)

// ImportOBJ adds the vertices and faces of an OBJ file. Polygons are split
// into triangles and shared vertices are merged.
func (m *Model) ImportOBJ(text string) Result { return m.ImportOBJFiles(text, nil) }

// objFace is kept small on purpose: a large OBJ has millions of them, and the importer holds every one until the
// model is built. Indexes fit in 32 bits (a model file is limited to 512 MB, far fewer than 2^31 vertices).
type objFace struct {
	v   [3]int32
	vt  [3]int32 // -1 when the corner has no texture coordinate
	mat int32    // number of the usemtl name in effect (0 for none), an index into the names the importer collects
}

// ImportOBJFiles is ImportOBJ for files that may come with texture coordinates, a .mtl file and pictures; load
// finds those next to the OBJ (nil means they can not be read).
func (m *Model) ImportOBJFiles(text string, load FileLoader) Result {
	var verts []float32
	var uvs [][2]float32
	var faces []objFace
	var mtllibs []string
	matNames := []string{""} // usemtl names in the order they appear; faces refer to them by number
	matIndex := map[string]int32{}
	var cur int32
	// the lines are walked in place: a slice of every line of a huge file would only add memory
	for rest := text; rest != ""; {
		raw := rest
		if k := strings.IndexByte(rest, '\n'); k >= 0 {
			raw, rest = rest[:k], rest[k+1:]
		} else {
			rest = ""
		}
		line := strings.TrimSpace(raw)
		if len(line) < 2 || line[0] == '#' {
			continue
		}
		c0, c1 := line[0], line[1]
		switch {
		case c0 == 'v' && (c1 == ' ' || c1 == '\t'):
			f := strings.Fields(line)
			var x, y, z float32
			if len(f) >= 4 {
				x, y, z = objNumber(f[1]), objNumber(f[2]), objNumber(f[3])
			}
			verts = append(verts, x, y, z)
		case c0 == 'v' && c1 == 't' && len(line) > 2 && (line[2] == ' ' || line[2] == '\t'):
			f := strings.Fields(line)
			var u, v float32
			if len(f) >= 2 {
				u = objNumber(f[1])
			}
			if len(f) >= 3 {
				v = objNumber(f[2])
			}
			if u != u || v != v || u > 1e6 || u < -1e6 || v > 1e6 || v < -1e6 {
				u, v = 0, 0
			}
			uvs = append(uvs, [2]float32{u, v})
		case strings.HasPrefix(line, "mtllib") && len(line) > 6 && (line[6] == ' ' || line[6] == '\t'):
			if n := strings.TrimSpace(line[6:]); n != "" {
				mtllibs = append(mtllibs, n)
			}
		case strings.HasPrefix(line, "usemtl") && len(line) > 6 && (line[6] == ' ' || line[6] == '\t'):
			name := strings.TrimSpace(line[6:])
			if name == "" {
				cur = 0
			} else if n, ok := matIndex[name]; ok {
				cur = n
			} else {
				cur = int32(len(matNames))
				matNames = append(matNames, name)
				matIndex[name] = cur
			}
		case c0 == 'f' && (c1 == ' ' || c1 == '\t'):
			f := strings.Fields(line)
			cnt := len(f) - 1
			if cnt < 3 {
				continue
			}
			idx := make([]int, cnt)
			tix := make([]int, cnt)
			ok := true
			vc, tc := len(verts)/3, len(uvs)
			for k := 0; k < cnt; k++ {
				tok := f[k+1]
				vt := ""
				if p := strings.IndexByte(tok, '/'); p >= 0 {
					rest := tok[p+1:]
					tok = tok[:p]
					if q := strings.IndexByte(rest, '/'); q >= 0 {
						rest = rest[:q]
					}
					vt = rest
				}
				v, err := strconv.Atoi(tok)
				if err != nil || v == 0 {
					ok = false
					break
				}
				var i int
				if v > 0 {
					i = v - 1
				} else {
					i = vc + v
				}
				if i < 0 || i >= vc {
					ok = false
					break
				}
				idx[k] = i
				tix[k] = -1
				if vt != "" {
					if t, err := strconv.Atoi(vt); err == nil && t != 0 {
						if t < 0 {
							t = tc + t
						} else {
							t--
						}
						if t >= 0 && t < tc {
							tix[k] = t
						}
					}
				}
			}
			if !ok {
				continue
			}
			for k := 1; k+1 < cnt; k++ {
				faces = append(faces, objFace{v: [3]int32{int32(idx[0]), int32(idx[k]), int32(idx[k+1])}, vt: [3]int32{int32(tix[0]), int32(tix[k]), int32(tix[k+1])}, mat: cur})
			}
		}
	}
	var res Result
	// pictures: usemtl name -> .mtl -> map_Kd -> file
	matOf := map[string]*Material{}
	if load != nil && len(mtllibs) > 0 {
		used := map[string]bool{}
		for _, f := range faces {
			if f.mat != 0 {
				used[matNames[f.mat]] = true
			}
		}
		pic := map[string]string{} // material name -> picture file
		for _, lib := range mtllibs {
			if data, ok := load(lib); ok {
				for n, f := range parseMTL(DecodeText(data)) {
					if _, dup := pic[n]; !dup {
						pic[n] = f
					}
				}
			}
		}
		byFile := map[string]*Material{}
		missing := map[string]bool{}
		names := make([]string, 0, len(used))
		for n := range used {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			file := pic[n]
			if file == "" {
				continue
			}
			if mt, ok := byFile[file]; ok {
				matOf[n] = mt
				continue
			}
			if len(byFile) >= MaxMaterials {
				continue
			}
			data, ok := load(file)
			var mt *Material
			if ok {
				mt, _ = DecodeTexture(n, file, data)
			}
			if mt == nil {
				if !missing[file] {
					missing[file] = true
					res.MissingTextures = append(res.MissingTextures, file)
				}
				mt = placeholderTexture(n, file) // the faces keep their material; the picture can be replaced later
				byFile[file] = mt
				matOf[n] = mt
				continue
			}
			byFile[file] = mt
			matOf[n] = mt
			res.Textures++
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(faces) > 0 {
		m.pushLocked()
	}
	slot := map[*Material]int{}
	merged := map[int]int{}
	for _, f := range faces {
		var ids [3]int
		for k := 0; k < 3; k++ {
			v := int(f.v[k])
			id, ok := merged[v]
			if !ok {
				id = m.addNodeLocked(verts[v*3], verts[v*3+1], verts[v*3+2], "def")
				merged[v] = id
				res.Nodes++
			}
			ids[k] = id
		}
		tid := m.addTriLocked(ids[0], ids[1], ids[2])
		t := m.Triangles[tid]
		if f.vt[0] >= 0 && f.vt[1] >= 0 && f.vt[2] >= 0 {
			for k := 0; k < 3; k++ {
				t.UV[k] = uvs[f.vt[k]]
			}
			t.HasUV = true
			res.UVFaces++
		}
		if mt := matOf[matNames[f.mat]]; mt != nil {
			n, ok := slot[mt]
			if !ok {
				n = m.addMaterialLocked(mt)
				slot[mt] = n
			}
			t.Mat = n
		}
		res.Triangles++
	}
	return res
}

// parseMTL reads which picture each material uses (the map_Kd line, the color picture).
func parseMTL(text string) map[string]string {
	out := map[string]string{}
	cur := ""
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "newmtl") && len(line) > 6 && (line[6] == ' ' || line[6] == '\t') {
			cur = strings.TrimSpace(line[6:])
		} else if cur != "" && len(line) > 6 && strings.EqualFold(line[:6], "map_Kd") && (line[6] == ' ' || line[6] == '\t') {
			if f := mtlPicture(line[6:]); f != "" {
				if _, dup := out[cur]; !dup {
					out[cur] = f
				}
			}
		}
	}
	return out
}

// mtlPicture drops the options (-s 1 1 1 and the like) in front of a picture name.
func mtlPicture(s string) string {
	f := strings.Fields(s)
	args := map[string]int{"-blendu": 1, "-blendv": 1, "-cc": 1, "-clamp": 1, "-imfchan": 1, "-mm": 2, "-o": 3, "-s": 3, "-t": 3, "-texres": 1, "-bm": 1, "-type": 1}
	i := 0
	for i < len(f) && strings.HasPrefix(f[i], "-") {
		n, ok := args[strings.ToLower(f[i])]
		if !ok {
			break
		}
		i += 1 + n
	}
	if i >= len(f) {
		return ""
	}
	return strings.Join(f[i:], " ")
}

// objTextured reports whether the snapshot has any face that should be written with coordinates.
func (s *Snapshot) objTextured() bool {
	for i := range s.TriKeys {
		if s.TriHasUV[i] {
			return true
		}
	}
	return false
}

// RenderOBJ writes the model as an OBJ mesh (scale first, then offset).
func RenderOBJ(s *Snapshot, scale, mx, my, mz float32) string {
	txt, _ := RenderOBJTex(s, scale, mx, my, mz, "", nil)
	return txt
}

func fmtUV(f float32) string { return strconv.FormatFloat(float64(f), 'f', -1, 32) }

// RenderOBJTex is RenderOBJ with texture coordinates. When mtlName is not empty and faces have materials, the
// OBJ names that .mtl file; picFile gives the picture file name of each material number, and the .mtl text is
// returned as well.
func RenderOBJTex(s *Snapshot, scale, mx, my, mz float32, mtlName string, picFile map[int]string) (string, string) {
	var w strings.Builder
	useMtl := mtlName != "" && len(picFile) > 0
	if useMtl {
		w.WriteString("mtllib " + mtlName + "\n")
	}
	pos := make(map[int]int, len(s.NodeIDs))
	for i, id := range s.NodeIDs {
		x := float32(s.X[i]*scale) + mx
		y := float32(s.Y[i]*scale) + my
		z := float32(s.Z[i]*scale) + mz
		w.WriteString("v " + FormatFloat(x) + " " + FormatFloat(y) + " " + FormatFloat(z) + "\n")
		pos[id] = i + 1
	}
	uvIdx := map[[2]float32]int{}
	var uvList [][2]float32
	if s.TriHasUV != nil {
		for i := range s.TriKeys {
			if !s.TriHasUV[i] {
				continue
			}
			for c := 0; c < 3; c++ {
				k := s.TriUV[i][c]
				if _, ok := uvIdx[k]; !ok {
					uvList = append(uvList, k)
					uvIdx[k] = len(uvList)
				}
			}
		}
	}
	for _, uv := range uvList {
		w.WriteString("vt " + fmtUV(uv[0]) + " " + fmtUV(uv[1]) + "\n")
	}
	// faces, grouped by material so each usemtl line is written once
	order := make([]int, 0, len(s.Tris))
	for i := range s.Tris {
		order = append(order, i)
	}
	matOf := func(i int) int {
		if useMtl && s.TriMat != nil && s.TriHasUV[i] {
			if _, ok := picFile[s.TriMat[i]]; ok {
				return s.TriMat[i]
			}
		}
		return 0
	}
	if useMtl {
		sort.SliceStable(order, func(a, b int) bool { return matOf(order[a]) < matOf(order[b]) })
	}
	curMat := 0
	for _, i := range order {
		t := s.Tris[i]
		a, ok1 := pos[t[0]]
		b, ok2 := pos[t[1]]
		c, ok3 := pos[t[2]]
		if !(ok1 && ok2 && ok3) {
			continue
		}
		if mt := matOf(i); mt != curMat {
			curMat = mt
			w.WriteString("usemtl " + matName(s, mt) + "\n")
		}
		if s.TriHasUV != nil && s.TriHasUV[i] {
			u := s.TriUV[i]
			w.WriteString("f " + itoa(a) + "/" + itoa(uvIdx[u[0]]) + " " + itoa(b) + "/" + itoa(uvIdx[u[1]]) + " " + itoa(c) + "/" + itoa(uvIdx[u[2]]) + "\n")
		} else {
			w.WriteString("f " + itoa(a) + " " + itoa(b) + " " + itoa(c) + "\n")
		}
	}
	var mtl strings.Builder
	if useMtl {
		nums := make([]int, 0, len(picFile))
		for n := range picFile {
			nums = append(nums, n)
		}
		sort.Ints(nums)
		for _, n := range nums {
			mtl.WriteString("newmtl " + matName(s, n) + "\nKd 1.000 1.000 1.000\nmap_Kd " + picFile[n] + "\n\n")
		}
	}
	return w.String(), mtl.String()
}

func matName(s *Snapshot, n int) string {
	if n >= 1 && n <= len(s.Mats) && s.Mats[n-1] != nil {
		return s.Mats[n-1].Name
	}
	return "Material" + itoa(n)
}

// objPictureNames decides the picture file written for each material that faces use: <obj name>-<material>.png.
func objPictureNames(s *Snapshot, base string) map[int]string {
	out := map[int]string{}
	taken := map[string]bool{strings.ToLower(base + ".obj"): true, strings.ToLower(base + ".mtl"): true}
	for i := range s.TriKeys {
		n := s.TriMat[i]
		if n < 1 || n > len(s.Mats) || s.Mats[n-1] == nil || !s.TriHasUV[i] {
			continue
		}
		if _, ok := out[n]; ok {
			continue
		}
		if mt := s.Mats[n-1]; mt.Missing && mt.File != "" {
			out[n] = mt.File // the original picture was never found: point at it again, write nothing
			continue
		}
		name := base + "-" + s.Mats[n-1].Name
		file := name + ".png"
		for k := 2; taken[strings.ToLower(file)]; k++ {
			file = name + "-" + itoa(k) + ".png"
		}
		taken[strings.ToLower(file)] = true
		out[n] = file
	}
	return out
}
