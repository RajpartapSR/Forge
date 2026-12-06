package core

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
)

// A material is a picture (a texture) that faces can be dressed in. The picture is kept as PNG bytes that are
// never changed after the material is made, so undo steps can share them for free.

const (
	MaxTextureSide   = 4096     // larger pictures are shrunk to this
	maxTexturePixels = 64000000 // pictures with more pixels than this are refused
	MaxMaterials     = 64
)

type Material struct {
	Name string // shown in the lists and written as the OBJ material name
	File string // the picture's file name when it was added (used to name it again on export)
	PNG  []byte
	W, H int
	// Missing marks a stand-in picture: an OBJ named a picture that could not be found. The faces keep their
	// material so replacing the picture later puts the texture right; export points at the original file name.
	Missing bool
}

var errTexture = errors.New("that picture can not be used as a texture")

// DecodeTexture reads a PNG, JPEG or GIF picture and turns it into a material.
func DecodeTexture(name, file string, data []byte) (*Material, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxTexturePixels {
		return nil, errTexture
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errTexture
	}
	b := im.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > MaxTextureSide || h > MaxTextureSide {
		f := float64(MaxTextureSide) / float64(max(w, h))
		w, h = max(1, int(float64(w)*f)), max(1, int(float64(h)*f))
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), im, b.Min, draw.Src)
	} else {
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), im, b, xdraw.Src, nil)
	}
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&out, dst); err != nil || out.Len() > 96<<20 {
		return nil, errTexture
	}
	return &Material{Name: cleanMatName(name, file), File: filepath.Base(file), PNG: out.Bytes(), W: w, H: h}, nil
}

// cleanMatName gives a material a name that is safe in a file and has no spaces.
func cleanMatName(name, file string) string {
	if strings.TrimSpace(name) == "" {
		name = strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	}
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r <= 32 || r == 127 || r == '\\' || r == '/' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|':
			out = append(out, '_')
		default:
			out = append(out, r)
		}
	}
	s := string(out)
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	if strings.Trim(s, "_.") == "" {
		return "Material"
	}
	return s
}

func (m *Model) liveMats() int {
	n := 0
	for _, x := range m.Mats {
		if x != nil {
			n++
		}
	}
	return n
}

func (m *Model) addMaterialLocked(mt *Material) int {
	if mt == nil || m.liveMats() >= MaxMaterials {
		return 0
	}
	m.Mats = append(m.Mats, mt)
	m.rev++
	return len(m.Mats)
}

// AddMaterial adds a material (as one undo step) and returns its number, or 0 when there is no room.
func (m *Model) AddMaterial(mt *Material) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mt == nil || m.liveMats() >= MaxMaterials {
		return 0
	}
	m.pushLocked()
	return m.addMaterialLocked(mt)
}

// MaterialAt is the material with that number (1 is the first), or nil.
func (m *Model) MaterialAt(i int) *Material {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i < 1 || i > len(m.Mats) {
		return nil
	}
	return m.Mats[i-1]
}

type MatInfo struct {
	Num   int // 1-based
	Mat   *Material
	Faces int // faces that use it
}

// MaterialList lists the materials that still exist, with how many faces use each.
func (m *Model) MaterialList() []MatInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []MatInfo
	use := map[int]int{}
	for _, t := range m.Triangles {
		if t.Mat > 0 {
			use[t.Mat]++
		}
	}
	for i, x := range m.Mats {
		if x != nil {
			out = append(out, MatInfo{Num: i + 1, Mat: x, Faces: use[i+1]})
		}
	}
	return out
}

// HasTextures reports whether any face carries texture coordinates or a material.
func (m *Model) HasTextures() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.Triangles {
		if t.HasUV || t.Mat > 0 {
			return true
		}
	}
	return m.liveMats() > 0
}

// AssignMaterial dresses the faces in a material (0 takes it away). It returns how many faces changed.
func (m *Model) AssignMaterial(tris []int, mat int) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mat < 0 || mat > len(m.Mats) || (mat > 0 && m.Mats[mat-1] == nil) {
		return 0
	}
	n := 0
	for _, k := range tris {
		if t := m.Triangles[k]; t != nil && t.Mat != mat {
			n++
		}
	}
	if n == 0 {
		return 0
	}
	m.pushLocked()
	for _, k := range tris {
		if t := m.Triangles[k]; t != nil {
			t.Mat = mat
		}
	}
	m.rev++
	return n
}

// RemoveMaterial deletes a material; the faces that used it go back to plain color (they keep their
// texture coordinates).
func (m *Model) RemoveMaterial(i int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i < 1 || i > len(m.Mats) || m.Mats[i-1] == nil {
		return false
	}
	m.pushLocked()
	m.Mats[i-1] = nil
	for _, t := range m.Triangles {
		if t.Mat == i {
			t.Mat = 0
		}
	}
	m.rev++
	return true
}

// SetTriUV sets the texture coordinates of one face.
func (m *Model) SetTriUV(tri int, uv [3][2]float32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.Triangles[tri]
	if t == nil {
		return false
	}
	m.pushLocked()
	t.UV, t.HasUV = cleanUV(uv), true
	m.rev++
	return true
}

// cleanUV replaces values that are not numbers or are absurdly large.
func cleanUV(uv [3][2]float32) [3][2]float32 {
	for i := range uv {
		for k := range uv[i] {
			v := uv[i][k]
			if v != v || v > 1e6 || v < -1e6 {
				uv[i][k] = 0
			}
		}
	}
	return uv
}

// placeholderTexture is a small checker picture for a material whose picture file was not found.
func placeholderTexture(name, file string) *Material {
	im := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			c := color.NRGBA{0xd0, 0x30, 0xc0, 255}
			if (x/4+y/4)%2 == 1 {
				c = color.NRGBA{0x30, 0x30, 0x38, 255}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	png.Encode(&out, im)
	return &Material{Name: cleanMatName(name, file), File: filepath.Base(file), PNG: out.Bytes(), W: 16, H: 16, Missing: true}
}

// ReplaceMaterial swaps the picture of a material (the faces and their coordinates stay as they are).
func (m *Model) ReplaceMaterial(i int, mt *Material) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if mt == nil || i < 1 || i > len(m.Mats) || m.Mats[i-1] == nil {
		return false
	}
	m.pushLocked()
	mt.Name = m.Mats[i-1].Name
	m.Mats[i-1] = mt
	m.rev++
	return true
}

// AddMat adds a material with the model already locked and no undo step (for building a model in code).
func (m *Model) AddMat(mt *Material) int { return m.addMaterialLocked(mt) }
