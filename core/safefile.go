package core

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// WriteFileSafe writes to name.part and renames it into place, so a failed
// write never leaves a half-written file behind. The data is flushed to the disk before the rename, so a power cut
// right after a save cannot leave an empty file under the real name.
func WriteFileSafe(path string, data []byte) error {
	tmp := path + ".part"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	// On Windows a rename replaces an existing file, so a failure leaves the old file untouched.
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ValidNamePrefix reports whether s can start the names Forge gives to exported vertices and faces.
// The names become element names in the scene file, so the prefix must start with a letter or an
// underscore and contain only letters, digits, "-", "_" and ".": no spaces and no XML symbols.
func ValidNamePrefix(s string) bool {
	n := 0
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || r == '_':
		case n > 0 && (unicode.IsDigit(r) || r == '-' || r == '.'):
		default:
			return false
		}
		n++
	}
	return n > 0 && n <= 60
}

// ErrOutOfRange is returned by the exports when Scale and the offsets push a vertex past the largest number a model
// file can hold; writing it would put "Infinity" or "NaN" into the file.
var ErrOutOfRange = errors.New("the Scale and offset values are too large: some vertices would fall outside the numbers a model file can hold")

// CheckExportRange says whether every vertex of s stays a finite number after the export's scale and offset, worked out
// exactly as the writers do it. The scene file also derives weights from the coordinates, so those are checked too.
func CheckExportRange(s *Snapshot, scale, mx, my, mz float32) error {
	bad := func(v float32) bool { return math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) }
	if bad(scale) || bad(mx) || bad(my) || bad(mz) {
		return ErrOutOfRange
	}
	for i := range s.NodeIDs {
		x := float32(s.X[i]*scale) + mx
		y := float32(s.Y[i]*scale) + my
		z := float32(s.Z[i]*scale) + mz
		if bad(x) || bad(y) || bad(z) || bad(x+150) || bad(y-150) {
			return ErrOutOfRange
		}
	}
	return nil
}

// ExportXMLFile and ExportOBJFile write the finished model files.
func ExportXMLFile(path string, m *Model, o *Options) error {
	s := m.Snapshot()
	if err := CheckExportRange(s, o.Scale, o.MoveX, o.MoveY, o.MoveZ); err != nil {
		return err
	}
	return WriteFileSafe(path, EncodeWin1251(RenderXML(s, o)))
}

func ExportOBJFile(path string, m *Model, scale, mx, my, mz float32) error {
	return exportOBJ(path, m, scale, mx, my, mz, "", "")
}

func exportOBJ(path string, m *Model, scale, mx, my, mz float32, top, bottom string) error {
	head, tail := "", ""
	if top != "" {
		head = "# " + top + "\n"
	}
	if bottom != "" {
		tail = "# " + bottom + "\n"
	}
	s := m.Snapshot()
	if err := CheckExportRange(s, scale, mx, my, mz); err != nil {
		return err
	}
	pics := objPictureNames(s, trimExt(filepath.Base(path)))
	if len(pics) == 0 {
		return WriteFileSafe(path, []byte(head+RenderOBJ(s, scale, mx, my, mz)+tail))
	}
	// pictures and the .mtl go beside the OBJ first, so the OBJ never points at files that are missing
	dir := filepath.Dir(path)
	base := trimExt(filepath.Base(path))
	for n, file := range pics {
		if s.Mats[n-1].Missing {
			continue
		}
		if err := WriteFileSafe(filepath.Join(dir, file), s.Mats[n-1].PNG); err != nil {
			return err
		}
	}
	obj, mtl := RenderOBJTex(s, scale, mx, my, mz, base+".mtl", pics)
	if err := WriteFileSafe(filepath.Join(dir, base+".mtl"), []byte(mtl)); err != nil {
		return err
	}
	return WriteFileSafe(path, []byte(head+obj+tail))
}

func trimExt(name string) string { return strings.TrimSuffix(name, filepath.Ext(name)) }

// CleanName turns whatever the user typed into a safe file name (no extension).
func CleanName(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r < 32 || r == 127, r == '\\', r == '/', r == ':', r == '*', r == '?', r == '"', r == '<', r == '>', r == '|':
			out = append(out, '_')
		default:
			out = append(out, r)
		}
	}
	t := trimSpaceDots(string(out))
	for _, ext := range []string{".xml", ".obj"} {
		if len(t) >= len(ext) && equalFold(t[len(t)-len(ext):], ext) {
			t = t[:len(t)-len(ext)]
			break
		}
	}
	t = trimSpaceDots(t)
	if r := []rune(t); len(r) > 100 {
		t = string(r[:100])
	}
	if t == "" {
		return "export"
	}
	return t
}

func trimSpaceDots(s string) string {
	// trim blanks both ends, and leading dots
	b := []rune(s)
	i, j := 0, len(b)
	for i < j && (b[i] == ' ' || b[i] == '\t') {
		i++
	}
	for i < j && b[i] == '.' {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\t') {
		j--
	}
	return string(b[i:j])
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 32
		}
		if y >= 'A' && y <= 'Z' {
			y += 32
		}
		if x != y {
			return false
		}
	}
	return true
}
