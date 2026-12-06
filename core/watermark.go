package core

import "strings"

// Watermark is the line Forge writes at the top of an exported file: a comment in a scene XML, a # line in an OBJ.
// The user can add their own name, tick or untick the Forge branding, or switch it off altogether.
type Watermark struct {
	On     bool   // write a watermark at all
	Name   string // the user's own name (empty: just "Made by Forge")
	Forge  bool   // add "using Forge." after the name
	Bottom bool   // write it again at the very end of the file, not only at the top
}

// DefaultWatermark is what a new installation has: no watermark at all until the user chooses one (the branding tick
// is already set, so a name alone gives "Made by NAME using Forge.").
func DefaultWatermark() Watermark { return Watermark{Forge: true} }

const maxMarkName = 60

// CleanMarkName turns what the user typed into something that is safe inside a file comment: one line, no control
// characters, no angle brackets, no double hyphens (they cannot appear in an XML comment) and no hyphen at the end.
func CleanMarkName(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		switch {
		case r < 32 || r == 127 || r == '<' || r == '>':
			space = true
			continue
		case r == ' ' || r == '\t' || r == ' ':
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	t := b.String()
	for strings.Contains(t, "--") {
		t = strings.ReplaceAll(t, "--", "-")
	}
	if r := []rune(t); len(r) > maxMarkName {
		t = string(r[:maxMarkName])
	}
	return strings.Trim(strings.TrimSpace(t), "-")
}

// Bottom returns the sentence for the end of the file ("" when it is not asked for).
func (w Watermark) EndText() string {
	if !w.Bottom {
		return ""
	}
	return w.Text()
}

// Text is the watermark sentence ("" when the watermark is off):
//
//	Made by NAME            (own name only)
//	Made by NAME using Forge.   (own name with the Forge branding)
//	Made by Forge           (no name)
func (w Watermark) Text() string {
	if !w.On {
		return ""
	}
	name := CleanMarkName(w.Name)
	switch {
	case name == "":
		return "Made by Forge"
	case w.Forge:
		return "Made by " + name + " using Forge."
	default:
		return "Made by " + name
	}
}

// ExportOBJFileMark is ExportOBJFile with a watermark line at the top of the OBJ (when top is not empty) and another at
// the end (when bottom is not empty).
func ExportOBJFileMark(path string, m *Model, scale, mx, my, mz float32, top, bottom string) error {
	return exportOBJ(path, m, scale, mx, my, mz, top, bottom)
}
