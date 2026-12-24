package app

import (
	"errors"
	"os"
	"sort"
	"strings"

	"forge/core"
)

// Program plugins: the app's side of core/pluginhost.go. A program plugin is a separate program that Forge starts for
// one call at a time. It only runs after the user has approved it, and the approval belongs to the exact files that
// were approved (their hash): a plugin whose files change must be approved again.

const pluginFailLimit = 3 // after this many failed calls in a row the plugin is switched off

// pluginNeedsApproval says whether p is a program that has not been approved in its present form.
func (a *App) pluginNeedsApproval(p *core.Plugin) bool {
	return p.Kind == core.PluginProgram && (p.Hash == "" || a.S.PluginsApproved[p.ID] != p.Hash)
}

// pluginApprovedHash is the hash a call may run with: the approved one, or "" when there is none.
func (a *App) pluginApprovedHash(p *core.Plugin) string {
	if a.pluginNeedsApproval(p) {
		return ""
	}
	return p.Hash
}

// pluginPermissions describes, in plain words, what the plugin says it does (declared, not enforced).
func pluginPermissions(p *core.Plugin) []string {
	var out []string
	if len(p.Commands) > 0 {
		out = append(out, "receives your model (the selected part, or all of it) when you run one of its commands")
	}
	var imp, exp []string
	for _, f := range p.Formats {
		if f.Import {
			imp = append(imp, "."+f.Ext)
		}
		if f.Export {
			exp = append(exp, "."+f.Ext)
		}
	}
	if len(imp) > 0 {
		out = append(out, "reads the "+strings.Join(imp, ", ")+" files you open")
	}
	if len(exp) > 0 {
		out = append(out, "writes the "+strings.Join(exp, ", ")+" files you save, and receives your whole model to do it")
	}
	return out
}

// askApprovePlugin asks the user to approve a program plugin and turns it on if they do.
func (a *App) askApprovePlugin(p *core.Plugin) {
	msg := "This plugin is a program, not only data. When you use its commands or file types, Forge starts it outside Forge, with the same rights as you have on this computer."
	if perms := pluginPermissions(p); len(perms) > 0 {
		msg += "\n\nBy its own description, it " + strings.Join(perms, "; it ") + "."
	}
	msg += "\n\nForge cannot limit what a program does on your computer, and it cannot check that the description is true. Turn it on only if you trust where it came from."
	a.dlg = &Dialog{
		Icon: IconWarning, Title: "Turn on “" + p.Name + "”?", Message: msg,
		Primary: "Turn on", Secondary: "Cancel",
		OnPrimary: func() {
			if a.S.PluginsApproved == nil {
				a.S.PluginsApproved = map[string]string{}
			}
			a.S.PluginsApproved[p.ID] = p.Hash
			delete(a.S.PluginsOff, p.ID)
			a.plug.fails[p.ID] = 0
			a.pluginSettle()
			a.saveSettings()
			a.showToast("Turned on "+p.Name+".", "", nil)
		},
	}
}

// pluginApprovedLines are the settings lines that remember approvals: "pluginok=<id>:<hash>".
func (a *App) pluginApprovedLines() string {
	var ids []string
	for id := range a.S.PluginsApproved {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	for _, id := range ids {
		b.WriteString("pluginok=" + oneLine(id) + ":" + oneLine(a.S.PluginsApproved[id]) + "\n")
	}
	return b.String()
}

// parsePluginApproved reads the value of a pluginok line.
func (a *App) parsePluginApproved(v string) {
	id, hash, ok := strings.Cut(v, ":")
	if !ok || id == "" || len(id) > 48 || len(hash) != 64 {
		return
	}
	if a.S.PluginsApproved == nil {
		a.S.PluginsApproved = map[string]string{}
	}
	a.S.PluginsApproved[id] = hash
}

// ---------------------------------------------------------------- commands

// pluginProgramCommands are the commands of the program plugins that are on.
func (a *App) pluginProgramCommands() []plugCmd {
	var out []plugCmd
	for _, p := range a.enabledPlugins() {
		if p.Kind != core.PluginProgram {
			continue
		}
		p := p
		for _, c := range p.Commands {
			c := c
			out = append(out, plugCmd{p.Name, c.Name, func() { a.runPluginCommand(p, c) }})
		}
	}
	return out
}

// runPluginCommand sends the program the selection (or the whole model) and applies what it answers as one undo step.
func (a *App) runPluginCommand(p *core.Plugin, c core.PluginCommand) {
	if !a.ready() {
		a.showToast("Create or import a model first.", "", nil)
		return
	}
	a.toolInit()
	var ids []int
	scope := "model"
	if c.Needs == "selection" {
		if sel, whole := a.toolVerts(); !whole && len(sel) > 0 {
			ids, scope = sel, "selection"
		}
	}
	pm, ns, ts := a.M.BuildPluginModel(ids)
	if len(pm.Vertices) == 0 {
		a.showToast("There is nothing in the model to send to "+p.Name+".", "", nil)
		return
	}
	req := core.PluginRequest{Op: "command", Command: c.ID, Scope: scope, Model: pm}
	hash := a.pluginApprovedHash(p)
	a.runJob("Running "+c.Name+"...", func() func() {
		rep, err := core.RunPlugin(p, hash, req)
		return func() {
			if err != nil {
				a.pluginFailed(p, c.Name, err)
				return
			}
			depth := a.M.UndoDepth()
			ed, err := a.M.ApplyPluginOps(rep.Ops, ns, ts)
			if err != nil {
				a.pluginFailed(p, c.Name, err)
				return
			}
			a.plug.fails[p.ID] = 0
			if len(ed.Made.Nodes)+len(ed.Made.Tris) > 0 {
				a.selectMade(ed.Made)
			}
			if len(ed.Selected) > 0 {
				a.nodes.clear()
				for _, id := range ed.Selected {
					a.nodes.set[id] = true
					a.nodes.sel = id
				}
				a.tris.clear()
			}
			text := rep.Message
			if a.M.UndoDepth() > depth {
				if text == "" {
					text = "Ran " + c.Name + "."
				}
				a.showToast(text, "Undo", a.undo)
			} else if text != "" {
				a.showToast(text, "", nil)
			} else {
				a.showToast(c.Name+" changed nothing.", "", nil)
			}
		}
	})
}

// pluginFailed tells the user a call did not work. A message the program gave itself is shown as it is. Anything
// else counts as a failure; after pluginFailLimit in a row the plugin is switched off and a Crash Reports entry is made.
func (a *App) pluginFailed(p *core.Plugin, what string, err error) {
	var said *core.PluginSaid
	switch {
	case errors.Is(err, core.ErrPluginChanged):
		delete(a.S.PluginsApproved, p.ID)
		a.loadPlugins()
		a.pluginSettle()
		a.saveSettings()
		a.dlg = &Dialog{
			Icon: IconWarning, Title: "Plugin changed", Primary: "OK",
			Message: "The files of “" + p.Name + "” are not the ones you approved, so Forge did not run it. It is switched off until you approve it again on the Plugins page.",
		}
		return
	case errors.As(err, &said):
		a.dlg = &Dialog{Icon: IconInfo, Title: p.Name, Message: capFirst(said.Msg) + ".", Primary: "OK"}
		return
	}
	a.plug.fails[p.ID]++
	msg := capFirst(err.Error()) + "."
	if a.plug.fails[p.ID] >= pluginFailLimit {
		a.plug.fails[p.ID] = 0
		a.RecordCrash(errors.New("plugin "+p.ID+" "+p.Version+": "+what+": "+err.Error()), "plugin")
		if a.S.PluginsOff == nil {
			a.S.PluginsOff = map[string]bool{}
		}
		a.S.PluginsOff[p.ID] = true
		a.pluginSettle()
		a.saveSettings()
		msg += " It has failed " + itoa(pluginFailLimit) + " times in a row, so Forge switched it off. You can turn it on again on the Plugins page."
	}
	a.dlg = &Dialog{Icon: IconWarning, Title: "“" + p.Name + "” could not finish", Message: msg, Primary: "OK"}
}

// ---------------------------------------------------------------- file formats

type plugFormat struct {
	p *core.Plugin
	f core.PluginFormat
}

func (a *App) pluginFormats(imp bool) []plugFormat {
	var out []plugFormat
	for _, p := range a.enabledPlugins() {
		if p.Kind != core.PluginProgram {
			continue
		}
		for _, f := range p.Formats {
			if (imp && f.Import) || (!imp && f.Export) {
				out = append(out, plugFormat{p, f})
			}
		}
	}
	return out
}

// modelFilter is the file type of the Import dialog, with the types of plugins that read files added.
func (a *App) modelFilter() []Filter {
	exts := append([]string(nil), filtModel[0].Exts...)
	for _, pf := range a.pluginFormats(true) {
		exts = append(exts, pf.f.Ext)
	}
	return []Filter{{Name: filtModel[0].Name, Exts: exts}}
}

// pluginImportFor finds the plugin format that reads files with this extension (with the dot).
func (a *App) pluginImportFor(ext string) (plugFormat, bool) {
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	for _, pf := range a.pluginFormats(true) {
		if pf.f.Ext == ext {
			return pf, true
		}
	}
	return plugFormat{}, false
}

// importPluginFile reads a file with a plugin's program and adds the mesh it answers with.
func (a *App) importPluginFile(pf plugFormat, path string) {
	a.rememberDir(path)
	hash := a.pluginApprovedHash(pf.p)
	req := core.PluginRequest{Op: "import", Format: pf.f.ID, Path: path}
	a.importJob(path, func() func() {
		rep, err := core.RunPlugin(pf.p, hash, req)
		var res core.Result
		if err == nil {
			res, err = a.M.ImportPluginMesh(rep.Mesh)
		}
		return func() {
			if err != nil {
				a.pluginFailed(pf.p, "Open "+pf.f.Name, err)
				return
			}
			a.plug.fails[pf.p.ID] = 0
			a.claimNewSession()
			a.start.ok = true
			a.modelChanged()
			a.rememberImported(path, res.Nodes, res.Triangles)
			a.showToast(importedMessage(res), "", nil)
		}
	})
}

// pluginExportOptions are the cards the plugins' export formats add to the Model Files tab of the chooser.
func (a *App) pluginExportOptions() []exportOption {
	var out []exportOption
	for _, pf := range a.pluginFormats(false) {
		out = append(out, exportOption{
			id: "ex-pl-" + pf.p.ID + "-" + pf.f.ID, title: pf.f.Name, ext: "." + pf.f.Ext, btn: "Save as ." + pf.f.Ext + "...", icon: IconObj,
			best: "A file type added by the plugin " + pf.p.Name + ". The plugin's program writes the file.",
			notes: []string{
				"Forge sends the program the whole model: vertices and faces. Colors, textures and the export names are not sent, and Scale and Move are not applied.",
				"The program runs outside Forge, which cannot limit what it does.",
			},
		})
	}
	return out
}

// exportPluginFormat saves the model with a plugin's program, to a path chosen in Forge's file window.
func (a *App) exportPluginFormat(optID string) {
	var pf plugFormat
	found := false
	for _, x := range a.pluginFormats(false) {
		if "ex-pl-"+x.p.ID+"-"+x.f.ID == optID {
			pf, found = x, true
		}
	}
	if !found || a.emptyMesh() {
		return
	}
	path, ok := a.askExportPath(pf.f.Name+" file", pf.f.Ext)
	if !ok {
		return
	}
	pm, _, _ := a.M.BuildPluginModel(nil)
	hash := a.pluginApprovedHash(pf.p)
	req := core.PluginRequest{Op: "export", Format: pf.f.ID, Path: path, Model: pm}
	os.Remove(path) // so a file that is there afterwards was written by the program
	a.runJob("Creating your model file...", func() func() {
		rep, err := core.RunPlugin(pf.p, hash, req)
		if err == nil {
			if st, serr := os.Stat(path); serr != nil || st.IsDir() || st.Size() == 0 {
				err = errors.New("the program did not write the file")
			}
		}
		return func() {
			if err != nil {
				a.pluginFailed(pf.p, "Save "+pf.f.Name, err)
				return
			}
			a.plug.fails[pf.p.ID] = 0
			if rep != nil && rep.Message != "" {
				a.exportNote = rep.Message
			}
			a.exportDone(path, nil)
		}
	})
}
