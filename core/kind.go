package core

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// The model's kind is a short label for what the model is (a character, a weapon, a prop, or a word of your own). It
// is kept with the project and shown on Home and in Recent Models; it changes nothing in an export and is not part of
// the undo list.

// KindPresets are the kinds the Model Kind window offers; any other short text works too.
var KindPresets = []string{"Character", "Creature", "Weapon", "Armor", "Prop", "Vehicle", "Building", "Plant"}

const (
	maxKindLen = 24
	kindFile   = "kind.txt"
)

// CleanKind trims a kind and keeps it short, on one line and free of control characters and the bar the settings file
// uses as a separator.
func CleanKind(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r < 32:
			b.WriteByte(' ') // a tab or a line break becomes a space
		case r == 127 || r == '|' || r == utf8.RuneError:
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	if n := []rune(out); len(n) > maxKindLen {
		out = strings.TrimSpace(string(n[:maxKindLen]))
	}
	return out
}

// Kind is the model's label ("" when it has none).
func (m *Model) Kind() string { m.mu.Lock(); defer m.mu.Unlock(); return m.kind }

// SetKind sets or clears the label. It reports whether anything changed.
func (m *Model) SetKind(s string) bool {
	s = CleanKind(s)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.kind == s {
		return false
	}
	m.kind = s
	m.rev++
	return true
}

// SaveKind writes the label next to the project (or removes the file when there is none).
func SaveKind(dir string, m *Model) {
	k := m.Kind()
	p := filepath.Join(dir, kindFile)
	if k == "" {
		os.Remove(p)
		return
	}
	if os.MkdirAll(dir, 0o755) == nil {
		WriteFileSafe(p, []byte(k+"\n"))
	}
}

// LoadKind brings the saved label back; with no usable file the model has none.
func LoadKind(dir string, m *Model) {
	k := ""
	if data, err := os.ReadFile(filepath.Join(dir, kindFile)); err == nil && len(data) < 512 {
		k = CleanKind(string(data))
	}
	m.mu.Lock()
	m.kind = k
	m.mu.Unlock()
}
