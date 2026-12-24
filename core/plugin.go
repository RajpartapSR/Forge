package core

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Plugins. A plugin is a folder in the plugins directory with a plugin.json inside. This file reads and checks
// plugins that are only data (shapes, recipes, themes, accents and export presets): they cannot run code, open files
// or use the network. Everything a plugin file says is checked here before the app sees it, so the rest of the
// program works with values that are already safe: bounded sizes, finite numbers, known commands, valid colors.

const (
	pluginFile       = "plugin.json"
	maxPluginJSON    = 1 << 20  // the largest plugin.json
	maxPluginZip     = 16 << 20 // the largest zip file Forge will open
	maxPluginUnzip   = 32 << 20 // the most data a zip may expand to
	maxPluginFiles   = 200
	maxShapes        = 64
	maxShapePoints   = 20000
	maxShapeFaces    = 40000
	maxRecipes       = 64
	maxRecipeSteps   = 64
	maxThemes        = 16
	maxAccents       = 16
	maxPresets       = 32
	maxPluginNameLen = 60
	maxPluginTextLen = 300
	maxCommands      = 32
	maxFormats       = 8
	defaultTimeout   = 10
	maxTimeout       = 60
)

// Plugin kinds: data packs, and programs that Forge starts when the user runs one of their commands.
const (
	PluginData    = "data"
	PluginProgram = "program"
)

// PluginShape is a mesh a plugin adds to the Add list. Points lie in a box from -1 to 1 on each axis; the Size box
// of the tools scales them, as it does for the built-in shapes. Faces are triangles (three point numbers) or
// quads (four), counted from 0.
type PluginShape struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Points [][3]float64 `json:"points"`
	Faces  [][]int      `json:"faces"`
}

// PluginStep is one step of a recipe: the id of one of Forge's own commands (see RecipeCommands).
type PluginStep struct {
	Do string `json:"do"`
}

// UnmarshalJSON lets a step be written as just "mirror-x" or as {"do": "mirror-x"}.
func (s *PluginStep) UnmarshalJSON(b []byte) error {
	var str string
	if err := json.Unmarshal(b, &str); err == nil {
		s.Do = str
		return nil
	}
	type plain PluginStep
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = PluginStep(p)
	return nil
}

// PluginRecipe is a saved list of commands that run one after another as a single undo step.
type PluginRecipe struct {
	ID    string       `json:"id"`
	Name  string       `json:"name"`
	Steps []PluginStep `json:"steps"`
}

// PluginTheme is a color theme: a light or dark base with some of its surface and text colors replaced. Colors are
// "#rrggbb". Text colors that would be hard to read are corrected when the theme is built.
type PluginTheme struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Base   string            `json:"base"`   // "dark" or "light"
	Colors map[string]string `json:"colors"` // keys: see ThemeColorKeys
}

// ThemeColorKeys are the colors a theme may replace.
var ThemeColorKeys = []string{"bg", "card", "row", "header", "panelhead", "field", "canvas", "stroke", "seam", "text", "body", "muted"}

// PluginAccent is an accent color with its value on the dark and on the light theme.
type PluginAccent struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Dark  string `json:"dark"`
	Light string `json:"light"`
}

// PluginPreset is a saved choice of the export naming and scale fields.
type PluginPreset struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	NodePrefix string  `json:"vertexPrefix"`
	FacePrefix string  `json:"facePrefix"`
	Parent     string  `json:"parent"`
	ParentIDs  string  `json:"parentNumbers"`
	Scale      float64 `json:"scale"`
}

// PluginCommand is a command a program plugin offers. Needs is "selection" (the program is sent only the selected
// part, or the whole model when nothing is selected) or "model" (it is always sent the whole model).
type PluginCommand struct {
	ID    string `json:"id"`
	Name  string `json:"label"`
	Needs string `json:"needs"`
}

// PluginFormat is a file type a program plugin reads, writes or both.
type PluginFormat struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Ext    string `json:"ext"` // without the dot
	Import bool   `json:"import"`
	Export bool   `json:"export"`
}

// Plugin is a plugin that was read and passed every check.
type Plugin struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Author      string         `json:"author"`
	Description string         `json:"description"`
	Kind        string         `json:"kind"`
	Min         string         `json:"forge"`
	Shapes      []PluginShape  `json:"shapes"`
	Recipes     []PluginRecipe `json:"recipes"`
	Themes      []PluginTheme  `json:"themes"`
	Accents     []PluginAccent `json:"accents"`
	Presets     []PluginPreset `json:"presets"`

	// program plugins only
	Run      string          `json:"run"`      // the program's file name, inside the plugin's folder
	Commands []PluginCommand `json:"commands"` // commands that run the program
	Formats  []PluginFormat  `json:"formats"`  // file types the program reads or writes
	Timeout  int             `json:"timeout"`  // seconds the program may take for one call (default 10, at most 60)

	Dir  string `json:"-"` // the folder it was read from
	Hash string `json:"-"` // SHA-256 of plugin.json and the program, for programs (see PluginHash)
}

// Provides lists what the plugin adds, for the Plugins page ("Adds shapes", "Adds commands"...).
func (p *Plugin) Provides() []string {
	var out []string
	if len(p.Shapes) > 0 {
		out = append(out, "Adds shapes")
	}
	if len(p.Recipes) > 0 || len(p.Commands) > 0 {
		out = append(out, "Adds commands")
	}
	if len(p.Themes) > 0 || len(p.Accents) > 0 {
		out = append(out, "Adds themes")
	}
	if len(p.Presets) > 0 {
		out = append(out, "Adds export presets")
	}
	if len(p.Formats) > 0 {
		out = append(out, "Adds file formats")
	}
	return out
}

// RecipeCommands are the commands a recipe step may name, in the order they are listed in the author guide. The app
// maps each one to the matching tool; a step that is not in this list makes the recipe invalid.
var RecipeCommands = []string{
	"mirror-x", "mirror-y", "mirror-z",
	"mirror-copy-x", "mirror-copy-y", "mirror-copy-z",
	"center", "duplicate", "extrude", "flip-faces", "merge", "clean-up",
	"subdivide", "fill-holes",
	"flip-xy", "flip-xz",
	"select-all", "deselect", "invert-selection",
}

var recipeCommandSet = func() map[string]bool {
	m := map[string]bool{}
	for _, c := range RecipeCommands {
		m[c] = true
	}
	return m
}()

// ---------------------------------------------------------------- checks

func validPluginID(s string) bool {
	if s == "" || len(s) > 48 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// cleanText returns s without control characters and line breaks, cut to n characters; ok is false when s is empty.
func cleanText(s string, n int) (string, bool) {
	var b strings.Builder
	cnt := 0
	for _, r := range s {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			r = ' '
		}
		if cnt >= n {
			break
		}
		b.WriteRune(r)
		cnt++
	}
	out := strings.TrimSpace(b.String())
	return out, out != ""
}

// ParsePluginColor reads "#rrggbb" (or "rrggbb") into three bytes.
func ParsePluginColor(s string) (r, g, b uint8, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(v >> 16), uint8(v >> 8), uint8(v), true
}

// versionAtLeast says whether version have is at least want ("1.0" against "0.9"). Missing or odd parts count as 0.
func versionAtLeast(have, want string) bool {
	parse := func(s string) [3]int {
		var out [3]int
		for i, p := range strings.SplitN(strings.TrimPrefix(strings.TrimSpace(s), "v"), ".", 3) {
			n, _ := strconv.Atoi(strings.TrimSpace(p))
			out[i] = n
		}
		return out
	}
	h, w := parse(have), parse(want)
	for i := range h {
		if h[i] != w[i] {
			return h[i] > w[i]
		}
	}
	return true
}

// ParsePlugin reads and checks the text of a plugin.json. forgeVersion is the version of this program (a plugin may
// ask for a newer one). A plugin with any problem is rejected as a whole, with a sentence that says what is wrong.
func ParsePlugin(data []byte, forgeVersion string) (*Plugin, error) {
	if len(data) > maxPluginJSON {
		return nil, errors.New("plugin.json is too large")
	}
	var p Plugin
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, errors.New("plugin.json is not valid: " + shortJSONError(err))
	}
	if !validPluginID(p.ID) {
		return nil, errors.New(`"id" must be 1 to 48 lowercase letters, digits, "-" or "_"`)
	}
	var ok bool
	if p.Name, ok = cleanText(p.Name, maxPluginNameLen); !ok {
		return nil, errors.New(`"name" is missing`)
	}
	p.Version, _ = cleanText(p.Version, 20)
	if p.Version == "" {
		p.Version = "1.0.0"
	}
	p.Author, _ = cleanText(p.Author, maxPluginNameLen)
	p.Description, _ = cleanText(p.Description, maxPluginTextLen)
	switch p.Kind {
	case "", PluginData:
		p.Kind = PluginData
		if p.Run != "" || len(p.Commands) > 0 || len(p.Formats) > 0 {
			return nil, errors.New(`"run", "commands" and "formats" need "kind": "program"`)
		}
	case PluginProgram:
		if err := checkProgram(&p); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New(`"kind" must be "data" or "program"`)
	}
	if p.Min != "" && !versionAtLeast(forgeVersion, strings.TrimLeft(p.Min, ">= ")) {
		return nil, errors.New("this plugin needs Forge " + strings.TrimLeft(p.Min, ">= ") + " or newer")
	}
	if len(p.Shapes) > maxShapes || len(p.Recipes) > maxRecipes || len(p.Themes) > maxThemes ||
		len(p.Accents) > maxAccents || len(p.Presets) > maxPresets {
		return nil, errors.New("the plugin lists too many items")
	}
	ids := map[string]bool{}
	use := func(kind, id string) error {
		if !validPluginID(id) {
			return fmt.Errorf(`%s "id" must be 1 to 48 lowercase letters, digits, "-" or "_"`, kind)
		}
		if ids[kind+"/"+id] {
			return fmt.Errorf("two %ss have the id %q", kind, id)
		}
		ids[kind+"/"+id] = true
		return nil
	}
	for i := range p.Shapes {
		if err := checkShape(&p.Shapes[i], use); err != nil {
			return nil, err
		}
	}
	for i := range p.Recipes {
		r := &p.Recipes[i]
		if err := use("recipe", r.ID); err != nil {
			return nil, err
		}
		if r.Name, ok = cleanText(r.Name, maxPluginNameLen); !ok {
			return nil, fmt.Errorf("recipe %q has no name", r.ID)
		}
		if len(r.Steps) == 0 || len(r.Steps) > maxRecipeSteps {
			return nil, fmt.Errorf("recipe %q needs 1 to %d steps", r.Name, maxRecipeSteps)
		}
		for _, s := range r.Steps {
			if !recipeCommandSet[s.Do] {
				return nil, fmt.Errorf("recipe %q uses %q, which is not a Forge command a recipe can run", r.Name, s.Do)
			}
		}
	}
	for i := range p.Accents {
		x := &p.Accents[i]
		if err := use("accent", x.ID); err != nil {
			return nil, err
		}
		if x.Name, ok = cleanText(x.Name, 30); !ok {
			return nil, fmt.Errorf("accent %q has no name", x.ID)
		}
		if _, _, _, ok1 := ParsePluginColor(x.Dark); !ok1 {
			return nil, fmt.Errorf(`accent %q: "dark" must be a color like #ff8800`, x.Name)
		}
		if _, _, _, ok1 := ParsePluginColor(x.Light); !ok1 {
			return nil, fmt.Errorf(`accent %q: "light" must be a color like #ff8800`, x.Name)
		}
	}
	for i := range p.Themes {
		t := &p.Themes[i]
		if err := use("theme", t.ID); err != nil {
			return nil, err
		}
		if t.Name, ok = cleanText(t.Name, 30); !ok {
			return nil, fmt.Errorf("theme %q has no name", t.ID)
		}
		if t.Base != "dark" && t.Base != "light" {
			return nil, fmt.Errorf(`theme %q: "base" must be "dark" or "light"`, t.Name)
		}
		if len(t.Colors) == 0 || len(t.Colors) > len(ThemeColorKeys) {
			return nil, fmt.Errorf("theme %q needs at least one color", t.Name)
		}
		for k, v := range t.Colors {
			known := false
			for _, kk := range ThemeColorKeys {
				if kk == k {
					known = true
				}
			}
			if !known {
				return nil, fmt.Errorf("theme %q: %q is not a color a theme can set", t.Name, k)
			}
			if _, _, _, ok1 := ParsePluginColor(v); !ok1 {
				return nil, fmt.Errorf("theme %q: %s must be a color like #202020", t.Name, k)
			}
		}
	}
	for i := range p.Presets {
		if err := checkPreset(&p.Presets[i], use); err != nil {
			return nil, err
		}
	}
	if len(p.Shapes)+len(p.Recipes)+len(p.Themes)+len(p.Accents)+len(p.Presets)+len(p.Commands)+len(p.Formats) == 0 {
		return nil, errors.New("the plugin adds nothing")
	}
	return &p, nil
}

func checkShape(s *PluginShape, use func(kind, id string) error) error {
	if err := use("shape", s.ID); err != nil {
		return err
	}
	var ok bool
	if s.Name, ok = cleanText(s.Name, 30); !ok {
		return fmt.Errorf("shape %q has no name", s.ID)
	}
	if len(s.Points) < 3 || len(s.Points) > maxShapePoints {
		return fmt.Errorf("shape %q needs 3 to %d points", s.Name, maxShapePoints)
	}
	if len(s.Faces) < 1 || len(s.Faces) > maxShapeFaces {
		return fmt.Errorf("shape %q needs 1 to %d faces", s.Name, maxShapeFaces)
	}
	for _, p := range s.Points {
		for _, v := range p {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1000 {
				return fmt.Errorf("shape %q has a point outside the allowed range", s.Name)
			}
		}
	}
	for _, f := range s.Faces {
		if len(f) != 3 && len(f) != 4 {
			return fmt.Errorf("shape %q: every face needs 3 or 4 point numbers", s.Name)
		}
		for i, v := range f {
			if v < 0 || v >= len(s.Points) {
				return fmt.Errorf("shape %q: a face uses point number %d, which does not exist", s.Name, v)
			}
			for _, w := range f[:i] {
				if w == v {
					return fmt.Errorf("shape %q: a face uses the same point twice", s.Name)
				}
			}
		}
	}
	return nil
}

func checkPreset(p *PluginPreset, use func(kind, id string) error) error {
	if err := use("preset", p.ID); err != nil {
		return err
	}
	var ok bool
	if p.Name, ok = cleanText(p.Name, 40); !ok {
		return fmt.Errorf("export preset %q has no name", p.ID)
	}
	if p.NodePrefix != "" && !ValidNamePrefix(p.NodePrefix) {
		return fmt.Errorf("export preset %q: the vertex prefix may only use letters, digits, - _ . and must start with a letter", p.Name)
	}
	if p.FacePrefix != "" && !ValidNamePrefix(p.FacePrefix) {
		return fmt.Errorf("export preset %q: the face prefix may only use letters, digits, - _ . and must start with a letter", p.Name)
	}
	if (p.Parent == "") != (p.ParentIDs == "") {
		return fmt.Errorf("export preset %q: parent and parentNumbers go together", p.Name)
	}
	if p.Parent != "" {
		if !strings.Contains(p.Parent, "%") || len(p.Parent) > 80 || strings.ContainsAny(p.Parent, "<>&\"'\r\n\x00") {
			return fmt.Errorf("export preset %q: the parent name needs a %% where the number goes", p.Name)
		}
		for _, f := range strings.Split(p.ParentIDs, ",") {
			n, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil || n < 0 || n > 99999 {
				return fmt.Errorf("export preset %q: parentNumbers must be whole numbers separated by commas", p.Name)
			}
		}
	}
	if p.Scale != 0 && (math.IsNaN(p.Scale) || p.Scale <= 0 || p.Scale > 100000) {
		return fmt.Errorf("export preset %q: the scale must be more than 0", p.Name)
	}
	return nil
}

func shortJSONError(err error) string {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return "a syntax error near character " + strconv.FormatInt(se.Offset, 10)
	}
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		if te.Field != "" {
			return `"` + te.Field + `" has the wrong kind of value`
		}
		return "a value has the wrong kind"
	}
	return "it could not be read"
}

// ---------------------------------------------------------------- the folder

// PluginProblem is a plugin folder that could not be loaded, with the reason for the Plugins page.
type PluginProblem struct {
	Folder string
	Reason string
}

// LoadPlugins reads every plugin in dir. Folders that cannot be read are listed as problems and never stop the others.
// Two plugins with the same id: the first one by folder name is kept.
func LoadPlugins(dir, forgeVersion string) ([]*Plugin, []PluginProblem) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	var out []*Plugin
	var bad []PluginProblem
	seen := map[string]bool{}
	for _, e := range ents {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		pd := filepath.Join(dir, e.Name())
		data, err := readSmall(filepath.Join(pd, pluginFile), maxPluginJSON)
		if err != nil {
			bad = append(bad, PluginProblem{e.Name(), "there is no readable plugin.json"})
			continue
		}
		p, err := ParsePlugin(data, forgeVersion)
		if err != nil {
			bad = append(bad, PluginProblem{e.Name(), err.Error()})
			continue
		}
		if seen[p.ID] {
			bad = append(bad, PluginProblem{e.Name(), "another plugin already uses the id " + p.ID})
			continue
		}
		p.Dir = pd
		if p.Kind == PluginProgram {
			if p.Hash, err = PluginHash(pd, p.Run); err != nil {
				bad = append(bad, PluginProblem{e.Name(), "the program " + p.Run + " is missing or cannot be read"})
				continue
			}
		}
		seen[p.ID] = true
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, bad
}

func readSmall(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, errors.New("not a file")
	}
	if st.Size() > max {
		return nil, errors.New("too large")
	}
	return io.ReadAll(io.LimitReader(f, max+1))
}

// ---------------------------------------------------------------- installing a zip

// InstallPluginZip checks the zip file at src and unpacks it into a new folder of dir. The zip must hold plugin.json
// at its top level or inside one folder. Nothing is written until the plugin has passed every check, and only plugin.json
// (and a small icon.png, if there is one) is kept: a data plugin has no use for other files. It returns the plugin that
// was installed. An installed plugin with the same id is replaced.
func InstallPluginZip(dir, src, forgeVersion string) (*Plugin, error) {
	st, err := os.Stat(src)
	if err != nil {
		return nil, errors.New("the file could not be opened")
	}
	if st.Size() > maxPluginZip {
		return nil, errors.New("the zip file is too large for a plugin")
	}
	raw, err := os.ReadFile(src)
	if err != nil {
		return nil, errors.New("the file could not be read")
	}
	return InstallPluginZipBytes(dir, raw, forgeVersion)
}

// InstallPluginZipBytes is InstallPluginZip for a zip that is already in memory.
func InstallPluginZipBytes(dir string, raw []byte, forgeVersion string) (*Plugin, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, errors.New("this is not a zip file")
	}
	if len(zr.File) > maxPluginFiles {
		return nil, errors.New("the zip holds too many files for a plugin")
	}
	var total uint64
	var manifest *zip.File
	var icon *zip.File
	var prefix string // "" or "folder/": where plugin.json sits
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if total > maxPluginUnzip {
			return nil, errors.New("the zip expands to too much data for a plugin")
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
			return nil, errors.New("the zip contains a path that is not allowed")
		}
		parts := strings.Split(strings.TrimSuffix(name, "/"), "/")
		for _, p := range parts {
			if p == ".." {
				return nil, errors.New("the zip contains a path that is not allowed")
			}
		}
		if f.FileInfo().IsDir() || f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		switch {
		case len(parts) == 1 && parts[0] == pluginFile, len(parts) == 2 && parts[1] == pluginFile:
			if manifest != nil {
				return nil, errors.New("the zip holds more than one plugin.json")
			}
			manifest = f
			if len(parts) == 2 {
				prefix = parts[0] + "/"
			}
		case len(parts) <= 2 && parts[len(parts)-1] == "icon.png":
			if icon == nil {
				icon = f
			}
		}
	}
	if manifest == nil {
		return nil, errors.New("there is no plugin.json at the top of the zip")
	}
	data, err := readZipFile(manifest, maxPluginJSON)
	if err != nil {
		return nil, errors.New("plugin.json could not be read")
	}
	p, err := ParsePlugin(data, forgeVersion)
	if err != nil {
		return nil, err
	}
	// a program plugin keeps all its files (checked here); a data plugin keeps only plugin.json and icon.png
	var keep []*zip.File
	var keepNames []string
	if p.Kind == PluginProgram {
		var haveRun bool
		for _, f := range zr.File {
			name := strings.ReplaceAll(f.Name, "\\", "/")
			if f.FileInfo().IsDir() || f.Mode()&os.ModeSymlink != 0 || !strings.HasPrefix(name, prefix) {
				continue
			}
			rel := strings.TrimPrefix(name, prefix)
			if rel == pluginFile || rel == "" {
				continue
			}
			parts := strings.Split(rel, "/")
			if len(parts) > 4 {
				return nil, errors.New("the zip nests folders too deeply for a plugin")
			}
			for _, part := range parts {
				if part == "" || strings.HasPrefix(part, ".") || strings.ContainsAny(part, "<>\"|?*") || len(part) > 100 {
					return nil, errors.New("the zip contains a file name that is not allowed")
				}
			}
			if rel == p.Run {
				haveRun = true
			}
			keep = append(keep, f)
			keepNames = append(keepNames, rel)
		}
		if !haveRun {
			return nil, errors.New("the program " + p.Run + " is not in the zip")
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, errors.New("the plugins folder could not be made")
	}
	dest := filepath.Join(dir, p.ID)
	tmp := dest + ".new"
	os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return nil, errors.New("the plugin could not be saved")
	}
	// the manifest is stored as Forge read it (a copy of the original text), so what is on disk is what was checked
	if err := os.WriteFile(filepath.Join(tmp, pluginFile), data, 0o644); err != nil {
		os.RemoveAll(tmp)
		return nil, errors.New("the plugin could not be saved")
	}
	if p.Kind == PluginProgram {
		for i, f := range keep {
			b, err := readZipFile(f, maxPluginUnzip)
			if err == nil {
				out := filepath.Join(tmp, filepath.FromSlash(keepNames[i]))
				if err = os.MkdirAll(filepath.Dir(out), 0o755); err == nil {
					err = os.WriteFile(out, b, 0o755)
				}
			}
			if err != nil {
				os.RemoveAll(tmp)
				return nil, errors.New("the plugin could not be saved")
			}
		}
	} else if icon != nil {
		if b, err := readZipFile(icon, 256<<10); err == nil {
			os.WriteFile(filepath.Join(tmp, "icon.png"), b, 0o644)
		}
	}
	os.RemoveAll(dest)
	if err := os.Rename(tmp, dest); err != nil {
		os.RemoveAll(tmp)
		return nil, errors.New("the plugin could not be saved")
	}
	p.Dir = dest
	if p.Kind == PluginProgram {
		if p.Hash, err = PluginHash(dest, p.Run); err != nil {
			os.RemoveAll(dest)
			return nil, errors.New("the program could not be read after saving")
		}
	}
	return p, nil
}

func readZipFile(f *zip.File, max int64) ([]byte, error) {
	if int64(f.UncompressedSize64) > max {
		return nil, errors.New("too large")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("too large")
	}
	return b, nil
}

// RemovePlugin deletes the folder of the plugin with that id from dir.
func RemovePlugin(dir, id string) error {
	if !validPluginID(id) {
		return errors.New("not a plugin id")
	}
	return os.RemoveAll(filepath.Join(dir, id))
}

// ---------------------------------------------------------------- shapes and recipes in the model

// AddCustomShape adds a plugin shape the way AddPrimitive adds a built-in one: scaled by size, centered on c and laid
// out on the axes of the view (h, v, d).
func (m *Model) AddCustomShape(s PluginShape, size float32, c [3]float32, h, v, d int) Made {
	if size <= 0 || len(s.Points) == 0 {
		return Made{}
	}
	p := &primMesh{}
	r := float64(size) / 2
	for _, q := range s.Points {
		p.add(q[0]*r, q[1]*r, q[2]*r)
	}
	for _, f := range s.Faces {
		if len(f) == 3 {
			p.tris = append(p.tris, [3]int{f[0], f[1], f[2]})
		} else if len(f) == 4 {
			p.quad(f[0], f[1], f[2], f[3])
		}
	}
	return m.addPrimMesh(p, c, h, v, d)
}

// UndoDepth is the number of steps that can be undone now.
func (m *Model) UndoDepth() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.hist.undo)
}

// MergeUndo joins every undo step made since the history had depth steps into one, so a command that changed the mesh
// several times is undone with a single Undo.
func (m *Model) MergeUndo(depth int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := &m.hist
	if depth < 0 || depth >= len(h.undo) {
		return
	}
	if h.undo[depth].patch != nil {
		h.undo[depth] = m.fullMemoBeforeLocked(depth) // the kept step must bring everything back, not just a few vertices
	}
	h.undo = h.undo[:depth+1]
	h.redo = nil
	h.lastKey = ""
}

// ---------------------------------------------------------------- program plugins

var builtinExts = map[string]bool{"xml": true, "obj": true, "stl": true, "ply": true, "off": true, "glb": true,
	"gltf": true, "forge": true, "zip": true, "png": true, "gif": true, "txt": true}

// ValidRunName says whether s can be the program of a plugin: a plain file name ending in .exe, in the plugin's folder.
func ValidRunName(s string) bool {
	if len(s) < 5 || len(s) > 64 || !strings.HasSuffix(strings.ToLower(s), ".exe") || strings.HasPrefix(s, ".") {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' || r == ' ') {
			return false
		}
	}
	return !strings.Contains(s, "..")
}

func checkProgram(p *Plugin) error {
	if !ValidRunName(p.Run) {
		return errors.New(`"run" must be the file name of a program (ending in .exe) in the plugin's folder`)
	}
	if p.Timeout == 0 {
		p.Timeout = defaultTimeout
	}
	if p.Timeout < 1 || p.Timeout > maxTimeout {
		return fmt.Errorf(`"timeout" must be 1 to %d seconds`, maxTimeout)
	}
	if len(p.Commands) > maxCommands || len(p.Formats) > maxFormats {
		return errors.New("the plugin lists too many commands or formats")
	}
	seen := map[string]bool{}
	var ok bool
	for i := range p.Commands {
		c := &p.Commands[i]
		if !validPluginID(c.ID) || seen["c"+c.ID] {
			return fmt.Errorf("command %q needs a unique id of lowercase letters, digits, - or _", c.ID)
		}
		seen["c"+c.ID] = true
		if c.Name, ok = cleanText(c.Name, maxPluginNameLen); !ok {
			return fmt.Errorf("command %q has no label", c.ID)
		}
		switch c.Needs {
		case "":
			c.Needs = "selection"
		case "selection", "model":
		default:
			return fmt.Errorf(`command %q: "needs" must be "selection" or "model"`, c.Name)
		}
	}
	for i := range p.Formats {
		f := &p.Formats[i]
		if !validPluginID(f.ID) || seen["f"+f.ID] {
			return fmt.Errorf("format %q needs a unique id of lowercase letters, digits, - or _", f.ID)
		}
		seen["f"+f.ID] = true
		if f.Name, ok = cleanText(f.Name, 30); !ok {
			return fmt.Errorf("format %q has no name", f.ID)
		}
		f.Ext = strings.ToLower(strings.TrimPrefix(f.Ext, "."))
		if len(f.Ext) < 1 || len(f.Ext) > 8 || builtinExts[f.Ext] {
			return fmt.Errorf("format %q: the extension must be 1 to 8 letters or digits and not one Forge already uses", f.Name)
		}
		for _, r := range f.Ext {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
				return fmt.Errorf("format %q: the extension must be 1 to 8 letters or digits", f.Name)
			}
		}
		if !f.Import && !f.Export {
			return fmt.Errorf(`format %q must have "import" or "export" set`, f.Name)
		}
		if seen["e"+f.Ext] {
			return fmt.Errorf("two formats use the extension .%s", f.Ext)
		}
		seen["e"+f.Ext] = true
	}
	if len(p.Commands)+len(p.Formats) == 0 {
		return errors.New("a program plugin needs at least one command or format")
	}
	return nil
}

// PluginHash is the SHA-256 (hex) of plugin.json and the program of a program plugin in dir. An approval belongs to
// one hash: if either file changes, the plugin must be approved again.
func PluginHash(dir, run string) (string, error) {
	h := sha256.New()
	for _, name := range []string{pluginFile, run} {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || st.Size() > maxPluginUnzip {
			f.Close()
			return "", errors.New("not a usable file: " + name)
		}
		fmt.Fprintf(h, "%s:%d\n", name, st.Size())
		_, err = io.Copy(h, io.LimitReader(f, maxPluginUnzip+1))
		f.Close()
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
