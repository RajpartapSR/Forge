package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
)

// Texture data lives next to state.bin in two small files, so the main saved-state format stays as it was:
//   textures.bin  the pictures (rewritten only when the set of materials changes)
//   uvs.bin       each face's texture coordinates and material (rewritten with every save)

const (
	texMagic  = 0x46545831 // "FTX1"
	uvMagic   = 0x46555631 // "FUV1"
	texBudget = 512 << 20  // all pictures together
)

var lastTexSaved []*Material // what textures.bin holds right now (guarded by fileLock)

func (j *stateReader) u8() byte {
	b, err := j.r.ReadByte()
	if err != nil {
		j.err = err
	}
	return b
}

func (j *stateReader) bytes(n int) []byte {
	if n < 0 || n > j.r.Len() {
		j.err = io.ErrUnexpectedEOF
		return nil
	}
	b := make([]byte, n)
	io.ReadFull(j.r, b)
	return b
}

type stateWriter struct{ buf bytes.Buffer }

func (w *stateWriter) i32(v int) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(int32(v)))
	w.buf.Write(b[:])
}
func (w *stateWriter) f32(v float32) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
	w.buf.Write(b[:])
}
func (w *stateWriter) utf(s string) {
	u := encodeModifiedUTF8(s)
	w.buf.WriteByte(byte(len(u) >> 8))
	w.buf.WriteByte(byte(len(u)))
	w.buf.Write(u)
}

func encodeTextures(mats []*Material) []byte {
	any := false
	for _, x := range mats {
		if x != nil {
			any = true
		}
	}
	if !any {
		return nil
	}
	var w stateWriter
	w.i32(texMagic)
	w.i32(len(mats))
	for _, x := range mats {
		if x == nil {
			w.buf.WriteByte(0)
			continue
		}
		if x.Missing {
			w.buf.WriteByte(2)
		} else {
			w.buf.WriteByte(1)
		}
		w.utf(x.Name)
		w.utf(x.File)
		w.i32(x.W)
		w.i32(x.H)
		w.i32(len(x.PNG))
		w.buf.Write(x.PNG)
	}
	return w.buf.Bytes()
}

func decodeTextures(data []byte) ([]*Material, error) {
	r := &stateReader{r: bytes.NewReader(data)}
	if r.i32() != texMagic {
		return nil, errors.New("bad magic")
	}
	n := r.i32()
	if r.err != nil || n < 0 || n > 4*MaxMaterials {
		return nil, errors.New("bad count")
	}
	out := make([]*Material, 0, n)
	total := 0
	for i := 0; i < n; i++ {
		flag := r.u8()
		if flag == 0 {
			out = append(out, nil)
			continue
		}
		name, file := r.utf(), r.utf()
		r.i32() // width and height are read again from the picture itself
		r.i32()
		l := r.i32()
		if r.err != nil || l < 0 || l > 96<<20 {
			return nil, errors.New("bad picture")
		}
		total += l
		if total > texBudget {
			return nil, errors.New("too much picture data")
		}
		png := r.bytes(l)
		if r.err != nil {
			return nil, r.err
		}
		// Forge keeps every picture as a PNG no larger than MaxTextureSide, so anything else in a saved file is not
		// something Forge wrote: it only loses its own material (the viewers decode pictures in full, so an oversized
		// one in a hostile file could take hundreds of megabytes)
		cfg, format, err := image.DecodeConfig(bytes.NewReader(png))
		if err != nil || format != "png" || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxTextureSide || cfg.Height > MaxTextureSide {
			out = append(out, nil)
			continue
		}
		out = append(out, &Material{Name: cleanMatName(name, file), File: filepath.Base(file), PNG: png, W: cfg.Width, H: cfg.Height, Missing: flag == 2})
	}
	return out, nil
}

func encodeUVs(s *Snapshot) []byte {
	n := 0
	for i := range s.TriKeys {
		if s.TriHasUV[i] || s.TriMat[i] > 0 {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	var w stateWriter
	w.i32(uvMagic)
	w.i32(n)
	for i, k := range s.TriKeys {
		if !(s.TriHasUV[i] || s.TriMat[i] > 0) {
			continue
		}
		w.i32(k)
		w.i32(s.TriMat[i])
		if s.TriHasUV[i] {
			w.buf.WriteByte(1)
		} else {
			w.buf.WriteByte(0)
		}
		for c := 0; c < 3; c++ {
			w.f32(s.TriUV[i][c][0])
			w.f32(s.TriUV[i][c][1])
		}
	}
	return w.buf.Bytes()
}

// applyUVs puts saved coordinates and materials onto the faces of a model that was just loaded.
func applyUVs(data []byte, m *Model) error {
	r := &stateReader{r: bytes.NewReader(data)}
	if r.i32() != uvMagic {
		return errors.New("bad magic")
	}
	n := r.i32()
	if r.err != nil || n < 0 || n > stateLimit {
		return errors.New("bad count")
	}
	type ent struct {
		key, mat int
		has      bool
		uv       [3][2]float32
	}
	list := make([]ent, 0, min(n, 1<<20))
	for i := 0; i < n; i++ {
		var e ent
		e.key, e.mat = r.i32(), r.i32()
		e.has = r.u8() == 1
		for c := 0; c < 3; c++ {
			e.uv[c][0], e.uv[c][1] = r.f32(), r.f32()
		}
		if r.err != nil {
			return r.err
		}
		list = append(list, e)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range list {
		t := m.Triangles[e.key]
		if t == nil {
			continue
		}
		if e.mat >= 1 && e.mat <= len(m.Mats) && m.Mats[e.mat-1] != nil {
			t.Mat = e.mat
		}
		if e.has {
			t.UV, t.HasUV = cleanUV(e.uv), true
		}
	}
	return nil
}

// loadTextureState restores pictures and coordinates after LoadState has restored the mesh.
func loadTextureState(dir string, m *Model) {
	if data, err := os.ReadFile(filepath.Join(dir, "textures.bin")); err == nil {
		mats, err := decodeTextures(data)
		if err != nil {
			os.Rename(filepath.Join(dir, "textures.bin"), filepath.Join(dir, "textures.bad"))
		} else {
			m.mu.Lock()
			m.Mats = mats
			m.mu.Unlock()
			fileLock.Lock()
			lastTexSaved = append([]*Material(nil), mats...)
			fileLock.Unlock()
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "uvs.bin")); err == nil {
		if err := applyUVs(data, m); err != nil {
			os.Rename(filepath.Join(dir, "uvs.bin"), filepath.Join(dir, "uvs.bad"))
		}
	}
}

func sameMats(a, b []*Material) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// saveTextureState is called by SaveState with fileLock held.
func saveTextureState(dir string, s *Snapshot) {
	if uv := encodeUVs(s); uv != nil {
		WriteFileSafe(filepath.Join(dir, "uvs.bin"), uv)
	} else {
		os.Remove(filepath.Join(dir, "uvs.bin"))
	}
	if _, err := os.Stat(filepath.Join(dir, "textures.bin")); err == nil && sameMats(lastTexSaved, s.Mats) {
		return
	}
	if tex := encodeTextures(s.Mats); tex != nil {
		if WriteFileSafe(filepath.Join(dir, "textures.bin"), tex) == nil {
			lastTexSaved = append([]*Material(nil), s.Mats...)
		}
	} else {
		os.Remove(filepath.Join(dir, "textures.bin"))
		lastTexSaved = nil
	}
}
