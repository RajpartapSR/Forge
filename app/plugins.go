package app

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"forge/core"
	"forge/gfx"
)

// Plugins: the app's side of core/plugin.go. A plugin is a zip the user adds (Help > Plugins > Add plugin); Forge
// checks it, unpacks plugin.json into the plugins folder inside its data folder (%APPDATA%\Forge\plugins) and reads it
// from there at every start. What a plugin can add is data only: shapes for the Add list, recipes (lists of Forge's
// own commands) for the Mesh menu and the Command Palette, themes and accents for the UI menu, and export presets.

// pluginThemePrefix starts the setting value of a theme that comes from a plugin: "plugin:<plugin id>/<theme id>".
const pluginThemePrefix = "plugin:"

// pluginAccents are the accents of the plugins that are switched on, added to the built-in ones in accentDefs.
var pluginAccents []accentDef

type plugState struct {
	list      []*core.Plugin
	bad       []core.PluginProblem
	search    string
	themes    map[string]*Theme // plugin themes built on first use
	themeDefs map[string]core.PluginTheme
	themeBase map[string]string
	fails     map[string]int // failed calls in a row, per program plugin
}

func (a *App) pluginsDir() string { return filepath.Join(a.dataDir, "plugins") }

// loadPlugins reads the plugins folder. It runs before the settings are read, so a saved plugin accent or theme can be
// recognized; pluginSettle then puts the choices of plugins that are off or gone back to the built-in ones.
func (a *App) loadPlugins() {
	a.plug.list, a.plug.bad = core.LoadPlugins(a.pluginsDir(), a.Version)
	a.plug.themes = map[string]*Theme{}
	a.plug.themeDefs = map[string]core.PluginTheme{}
	a.plug.themeBase = map[string]string{}
	if a.plug.fails == nil {
		a.plug.fails = map[string]int{}
	}
	for _, p := range a.plug.list {
		for _, t := range p.Themes {
			k := pluginThemePrefix + p.ID + "/" + t.ID
			a.plug.themeDefs[k] = t
		}
	}
	a.pluginAccentsFrom(false)
}

// pluginAccentsFrom rebuilds pluginAccents from the plugins that are on (or from all of them while the settings are
// still being read).
func (a *App) pluginAccentsFrom(onlyOn bool) {
	pluginAccents = nil
	for _, p := range a.plug.list {
		if onlyOn && !a.pluginOn(p.ID) {
			continue
		}
		for _, x := range p.Accents {
			dr, dg, db, _ := core.ParsePluginColor(x.Dark)
			lr, lg, lb, _ := core.ParsePluginColor(x.Light)
			pluginAccents = append(pluginAccents, accentDef{
				ID: p.ID + "/" + x.ID, Name: x.Name,
				Dark:  gfx.RGB(uint32(dr)<<16 | uint32(dg)<<8 | uint32(db)),
				Light: gfx.RGB(uint32(lr)<<16 | uint32(lg)<<8 | uint32(lb)),
			})
		}
	}
}

// pluginOn says whether a loaded plugin is switched on. New data plugins start on; a program plugin is on only when
// it has been approved in its present form (see pluginprog.go).
func (a *App) pluginOn(id string) bool {
	if a.S.PluginsOff[id] {
		return false
	}
	for _, p := range a.plug.list {
		if p.ID == id {
			return !a.pluginNeedsApproval(p)
		}
	}
	return true
}

// pluginThemeKnown says whether key names a theme of a plugin that is loaded.
func (a *App) pluginThemeKnown(key string) bool {
	_, ok := a.plug.themeDefs[key]
	return ok
}

// pluginSettle returns the accent or theme to the built-in ones when the plugin that supplied it is off or gone.
func (a *App) pluginSettle() {
	a.pluginAccentsFrom(true)
	changed := false
	if !validAccent(a.S.Accent) {
		a.S.Accent, changed = defaultAccent, true
	}
	if strings.HasPrefix(a.S.Theme, pluginThemePrefix) {
		pid, _, _ := strings.Cut(strings.TrimPrefix(a.S.Theme, pluginThemePrefix), "/")
		if !a.pluginThemeKnown(a.S.Theme) || !a.pluginOn(pid) {
			a.S.Theme, changed = "auto", true
		}
	}
	if changed {
		a.saveSettings()
	}
}

func (a *App) enabledPlugins() []*core.Plugin {
	var out []*core.Plugin
	for _, p := range a.plug.list {
		if a.pluginOn(p.ID) {
			out = append(out, p)
		}
	}
	return out
}

// SetPluginOn switches a plugin on or off and remembers it.
func (a *App) SetPluginOn(id string, on bool) {
	if on == a.pluginOn(id) {
		return
	}
	if p, ok := a.pluginByID(id); ok && on && a.pluginNeedsApproval(p) {
		a.askApprovePlugin(p)
		return
	}
	if a.S.PluginsOff == nil {
		a.S.PluginsOff = map[string]bool{}
	}
	if on {
		delete(a.S.PluginsOff, id)
	} else {
		a.S.PluginsOff[id] = true
	}
	a.pluginSettle()
	a.saveSettings()
}

// Plugins lists the names of the plugins that were loaded (the preview tests use it).
func (a *App) Plugins() []string {
	var out []string
	for _, p := range a.plug.list {
		out = append(out, p.Name)
	}
	return out
}

// pickPluginZip asks for a plugin zip and adds it.
func (a *App) pickPluginZip() {
	p, ok := a.Host.OpenFile("Add plugin", []Filter{{Name: "Plugin (zip)", Exts: []string{"zip"}}}, a.S.LastDir)
	if !ok {
		return
	}
	a.rememberDir(p)
	a.AddPluginZip(p)
}

// AddPluginZip checks the zip at path and installs the plugin in it.
func (a *App) AddPluginZip(path string) bool {
	if !strings.EqualFold(filepath.Ext(path), ".zip") {
		a.showToast("A plugin is a .zip file.", "", nil)
		return false
	}
	p, err := core.InstallPluginZip(a.pluginsDir(), path, a.Version)
	if err != nil {
		a.dlg = &Dialog{Icon: IconWarning, Title: "Could not add the plugin", Message: capFirst(err.Error()) + ".", Primary: "OK"}
		return false
	}
	updated := false
	for _, q := range a.plug.list {
		if q.ID == p.ID {
			updated = true
		}
	}
	a.loadPlugins()
	a.pluginSettle()
	if p.Kind == core.PluginProgram && a.pluginNeedsApproval(p) {
		a.showToast("Added "+p.Name+". It is off until you approve it on the Plugins page.", "", nil)
	} else if updated {
		a.showToast("Updated "+p.Name+".", "", nil)
	} else {
		a.showToast("Added "+p.Name+".", "", nil)
	}
	return true
}

func (a *App) pluginByID(id string) (*core.Plugin, bool) {
	for _, p := range a.plug.list {
		if p.ID == id {
			return p, true
		}
	}
	return nil, false
}

func (a *App) confirmRemovePlugin(p *core.Plugin) {
	a.dlg = &Dialog{
		Icon: IconTrash, Title: "Remove " + p.Name + "?", Danger: true,
		Message: "The plugin is deleted from the plugins folder. Models you made with it stay as they are.",
		Primary: "Remove", Secondary: "Cancel",
		OnPrimary: func() {
			if err := core.RemovePlugin(a.pluginsDir(), p.ID); err != nil {
				a.showToast("Could not remove the plugin.", "", nil)
				return
			}
			delete(a.S.PluginsOff, p.ID)
			delete(a.S.PluginsApproved, p.ID)
			a.loadPlugins()
			a.pluginSettle()
			a.saveSettings()
			a.showToast("Removed "+p.Name+".", "", nil)
		},
	}
}

func (a *App) pluginPluginsOffLines() string {
	var ids []string
	for id, off := range a.S.PluginsOff {
		if off {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	var b strings.Builder
	for _, id := range ids {
		b.WriteString("pluginoff=" + oneLine(id) + "\n")
	}
	return b.String()
}

// ---------------------------------------------------------------- shapes

type plugShape struct {
	plugin string
	shape  core.PluginShape
}

func (a *App) pluginShapes() []plugShape {
	var out []plugShape
	for _, p := range a.enabledPlugins() {
		for _, s := range p.Shapes {
			out = append(out, plugShape{p.Name, s})
		}
	}
	return out
}

// toolAddShape drops a plugin shape in the way toolAdd drops a built-in one.
func (a *App) toolAddShape(s core.PluginShape) {
	size, ok := a.toolNumber(a.tin.size)
	if !ok {
		return
	}
	if size <= 0 {
		a.showToast("The size must be more than 0.", "", nil)
		return
	}
	cv := a.nodes.canvasView
	if a.selFrom == ScrTris {
		cv = a.tris.canvasView
	}
	vd := views[a.view]
	var c [3]float32
	if a.view == orbitView {
		vd = views[0]
	} else {
		c[vd.h] = cv.wx(cv.ox + cv.vp.Width*cv.sc/2)
		c[vd.v] = cv.wy(cv.oy + cv.vp.Height*cv.sc/2)
	}
	made := a.M.AddCustomShape(s, size, c, vd.h, vd.v, vd.d)
	if len(made.Nodes) == 0 {
		a.showToast("Could not add that shape.", "", nil)
		return
	}
	a.selectMade(made)
	a.showToast("Added "+s.Name+" in the "+vd.name+" view. It is selected.", "Undo", a.undo)
}

// ---------------------------------------------------------------- recipes and presets

// recipeStep runs one command of a recipe.
func (a *App) recipeStep(do string) {
	axis := func(s string) int { return int(s[len(s)-1] - 'x') }
	switch {
	case strings.HasPrefix(do, "mirror-copy-"):
		a.toolMirrorCopy(axis(do))
	case strings.HasPrefix(do, "mirror-"):
		a.toolMirror(axis(do))
	}
	switch do {
	case "center":
		a.toolCenter()
	case "duplicate":
		a.toolDuplicate()
	case "extrude":
		a.toolExtrude()
	case "flip-faces":
		a.toolFlip()
	case "merge":
		a.toolMerge()
	case "clean-up":
		a.toolCleanUp()
	case "subdivide":
		a.toolSubdivide()
	case "fill-holes":
		a.toolFillHoles()
	case "flip-xy":
		a.flipAxes(0, 1, "X and Y")
	case "flip-xz":
		a.flipAxes(0, 2, "X and Z")
	case "select-all":
		a.selectAll()
	case "deselect":
		a.deselect()
	case "invert-selection":
		a.invertSelection()
	}
}

// runRecipe runs the steps of a recipe on the current selection (the whole model when nothing is selected), as one
// undo step.
func (a *App) runRecipe(p *core.Plugin, r core.PluginRecipe) {
	if !a.ready() {
		a.showToast("Create or import a model first.", "", nil)
		return
	}
	a.toolInit()
	depth := a.M.UndoDepth()
	for _, s := range r.Steps {
		a.recipeStep(s.Do)
	}
	a.M.MergeUndo(depth)
	if a.M.UndoDepth() > depth {
		a.showToast("Ran "+r.Name+".", "Undo", a.undo)
	} else {
		a.showToast(r.Name+" changed nothing.", "", nil)
	}
}

// applyPreset fills the Export naming and scale fields from a preset.
func (a *App) applyPreset(ps core.PluginPreset) {
	node, tri := a.exp.nodeName, a.exp.triName
	if ps.NodePrefix != "" {
		node = ps.NodePrefix
	}
	if ps.FacePrefix != "" {
		tri = ps.FacePrefix
	}
	a.exp.useNames(node, tri)
	a.S.NodePrefix, a.S.TriPrefix = a.exp.nodeName, a.exp.triName
	if ps.Parent != "" {
		a.exp.useParent(ps.Parent, ps.ParentIDs)
		a.S.Parent, a.S.ParentIDs = a.exp.parent, a.exp.ids
	}
	if ps.Scale > 0 {
		a.exp.scales = strconv.FormatFloat(ps.Scale, 'f', -1, 64)
	}
	a.saveSettings()
	a.showToast("Export settings set from "+ps.Name+".", "", nil)
}

type plugCmd struct {
	plugin string
	label  string
	run    func()
}

// pluginCommands lists what the plugins that are on offer as commands: recipes, then export presets.
func (a *App) pluginCommands() []plugCmd {
	var out []plugCmd
	for _, p := range a.enabledPlugins() {
		p := p
		for _, r := range p.Recipes {
			r := r
			out = append(out, plugCmd{p.Name, r.Name, func() { a.runRecipe(p, r) }})
		}
		for _, ps := range p.Presets {
			ps := ps
			out = append(out, plugCmd{p.Name, "Export preset: " + ps.Name, func() { a.applyPreset(ps) }})
		}
	}
	return append(out, a.pluginProgramCommands()...)
}

// pluginMenuItems is the list under Mesh > Plugins.
func (a *App) pluginMenuItems() []menuItem {
	var out []menuItem
	for i, c := range a.pluginCommands() {
		c := c
		out = append(out, menuItem{label: c.label, key: "p" + itoa(i), closes: true, act: c.run})
	}
	out = append(out, menuItem{label: "Manage Plugins", key: "manage", closes: true, act: func() { a.openInfo(ScrPlugins) }})
	return out
}

func (a *App) pluginMenuValue() string {
	n := len(a.pluginCommands())
	if n == 0 {
		return "None"
	}
	return itoa(n)
}

// ---------------------------------------------------------------- themes

func relLum(c gfx.Color) float64 { return relLuminance(c) }

// pluginThemeBase builds (once) the theme a plugin theme describes: the dark or light theme with the colors the
// plugin sets. Surfaces it leaves out follow from its background, and text that would be hard to read is moved until
// it reaches a contrast of 4.6 : 1 on every surface.
func (a *App) pluginThemeBase(key string) *Theme {
	if t := a.plug.themes[key]; t != nil {
		return t
	}
	def, ok := a.plug.themeDefs[key]
	if !ok {
		return nil
	}
	base := a.lightTh
	if def.Base == "dark" {
		base = a.darkTh
	}
	t := *base
	col := func(k string) (gfx.Color, bool) {
		v, ok := def.Colors[k]
		if !ok {
			return gfx.Color{}, false
		}
		r, g, b, ok := core.ParsePluginColor(v)
		return gfx.RGB(uint32(r)<<16 | uint32(g)<<8 | uint32(b)), ok
	}
	set := func(k string, dst *gfx.Color) bool {
		if c, ok := col(k); ok {
			*dst = c
			return true
		}
		return false
	}
	set("bg", &t.Bg)
	_, hasBg := col("bg")
	dir := white // the way surfaces lift away from the background, and text moves
	if relLum(t.Bg) >= 0.4 {
		dir = black
	}
	away, awayAmt := black, float32(0.28) // an input field sinks away from the surfaces
	if dir == black {
		away, awayAmt = white, 0.5
	}
	lift := func(k string, dst *gfx.Color, amount float32, to gfx.Color) {
		if !set(k, dst) && hasBg {
			*dst = t.Bg.Mix(to, amount)
		}
	}
	lift("card", &t.Card, 0.06, dir)
	lift("row", &t.Row, 0.14, dir)
	lift("header", &t.Header, 0.03, dir)
	lift("panelhead", &t.PanelHead, 0.10, dir)
	lift("field", &t.Field, awayAmt, away)
	lift("canvas", &t.Canvas, 0.12, dir)
	lift("stroke", &t.Stroke, 0.3, black)
	lift("seam", &t.Seam, 0.45, black)
	t.Dialog = t.Card
	t.TabActive, t.KeyCap = t.Row, t.Row
	t.TabHover = t.Row.Mix(t.Bg, 0.5)
	t.RowPressed = t.Row.Mix(dir, 0.1)
	set("text", &t.Text)
	set("body", &t.Body)
	set("muted", &t.Muted)
	t.Dark = relLum(t.Bg) < 0.4
	surf := []gfx.Color{t.Bg, t.Card, t.Row, t.Field, t.PanelHead, t.Header}
	text := white
	if !t.Dark {
		text = black
	}
	t.Text = ensureContrast(t.Text, text, 7, surf...)
	t.Body = ensureContrast(t.Body, text, 4.6, surf...)
	t.Muted = ensureContrast(t.Muted, text, 4.6, surf...)
	t.AccentText = ensureContrast(t.AccentText, text, 4.6, t.Bg, t.Card, t.PanelHead)
	t.PillText = ensureContrast(t.PillText, text, 4.6, t.PillBg, t.Bg, t.Card)
	a.plug.themes[key] = &t
	return &t
}

func (a *App) pluginThemeName(key string) string {
	if d, ok := a.plug.themeDefs[key]; ok {
		return d.Name
	}
	return ""
}

// pluginThemeChoices are the theme choices the plugins that are on add to the UI menu.
func (a *App) pluginThemeChoices() []menuItem {
	var out []menuItem
	for _, p := range a.enabledPlugins() {
		for _, t := range p.Themes {
			k := pluginThemePrefix + p.ID + "/" + t.ID
			out = append(out, menuItem{label: t.Name, key: k,
				check: func() bool { return a.S.Theme == k }, act: func() { a.SetThemeMode(k) }})
		}
	}
	return out
}

// themeSegIndex is the segment of the System / Light / Dark control that shows as chosen (none for a plugin theme).
func (a *App) themeSegIndex() int {
	switch a.S.Theme {
	case "auto":
		return 0
	case "light":
		return 1
	case "dark":
		return 2
	}
	return -1
}

// PluginOn says whether the plugin with that id is loaded and switched on (the preview tests use it).
func (a *App) PluginOn(id string) bool {
	_, ok := a.pluginByID(id)
	return ok && a.pluginOn(id)
}

// Busy says whether a job with a progress window is running (the preview tests use it).
func (a *App) Busy() bool { return a.busy != "" }
