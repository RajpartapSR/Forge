package app

import (
	"os"
	"path/filepath"
	"strings"

	"forge/core"
)

// filtModel is the one file type of the Import dialog: scene XML, the mesh formats and Forge projects together.
var filtModel = []Filter{{Name: "Models and projects", Exts: []string{"xml", "obj", "stl", "ply", "off", "glb", "gltf", "forge"}}}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

// modelChanged refreshes the screens after nodes or triangles arrive.
func (a *App) modelChanged() {
	a.texs.sel = 0
	a.nodes.reset()
	a.tris.reset()
	a.p3.fit = true
	a.nodes.hide.clear()
	a.partsClear()
	a.exp.refreshOffsets(a.M)
	a.exp.fitOnOpen = true
}

// pickModel asks for one .xml or .obj file and imports it.
func (a *App) pickModel() {
	if p, ok := a.Host.OpenFile("Import model", a.modelFilter(), a.S.LastDir); ok {
		a.importFile(p)
	}
}

// importFile imports a file by what it is: .xml as a scene, .obj as a mesh.
func (a *App) importFile(path string) {
	if strings.EqualFold(filepath.Ext(path), core.ProjectExt) {
		a.openProjectAsk(path)
		return
	}
	if !a.S.Started { // from the start screen: a saved session that Continue offers is about to be replaced
		a.replaceSessionThen("Importing "+filepath.Base(path), func() { a.importFileNow(path) })
		return
	}
	a.importFileNow(path)
}

func (a *App) importFileNow(path string) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".xml":
		a.guardImport(path, ext, func() { a.importXML(path) })
	case ".obj":
		a.guardImport(path, ext, func() { a.importOBJ(path) })
	case core.ExtSTL, core.ExtPLY, core.ExtOFF, core.ExtGLB, core.ExtGLTF:
		a.guardImport(path, ext, func() { a.importMesh(path, ext) })
	case ".forge":
		a.guardImport(path, ext, func() { a.importProject(path) })
	default:
		if pf, ok := a.pluginImportFor(ext); ok {
			a.importPluginFile(pf, path)
			return
		}
		a.showToast("Forge opens .xml, .obj, .stl, .ply, .off, .glb, .gltf and .forge files.", "", nil)
	}
}

// openProjectAsk opens a .forge project. A project replaces the model that is open, so when there is one (or a saved
// session waiting) Forge asks first.
func (a *App) openProjectAsk(path string) {
	if !a.S.Accepted {
		return
	}
	if n, t := a.M.Counts(); a.S.Started && n+t > 0 {
		a.dlg = &Dialog{
			Icon: IconFolder, Title: "Open this project?", Danger: true,
			Message: "Opening " + filepath.Base(path) + " replaces the model you have open (" + plural(n, "vertex", "vertices") + " and " + plural(t, "face", "faces") +
				") together with its reference pictures and snapshots. It cannot be brought back, so save it as a project or export it first if you want to keep it.",
			Primary: "Open project", Secondary: "Cancel",
			OnPrimary: func() { a.importFileNow(path) },
		}
		return
	}
	if !a.S.Started {
		a.replaceSessionThen("Opening "+filepath.Base(path), func() { a.importFileNow(path) })
		return
	}
	a.importFileNow(path)
}

func (a *App) importXML(path string) {
	a.rememberDir(path)
	a.importJob(path, func() func() {
		b, err := os.ReadFile(path)
		if err != nil {
			return func() { a.showToast("Could not open "+filepath.Base(path)+".", "", nil) }
		}
		res := a.M.ParseXML(core.DecodeText(b))
		return func() {
			if res.Nodes == 0 && res.Triangles == 0 {
				a.showToast("No vertices or faces were found in that file.", "", nil)
				return
			}
			a.claimNewSession()
			a.start.ok = true
			a.modelChanged()
			a.rememberImported(path, res.Nodes, res.Triangles)
			if res.Parent != "" { // an older scene file: keep its own reference-node names
				a.S.Parent, a.S.ParentIDs = res.Parent, res.IDs
				a.exp.useParent(res.Parent, res.IDs)
				a.saveSettings()
			}
			if res.NodePrefix != "" || res.TriPrefix != "" { // and its own vertex and face names
				a.S.NodePrefix, a.S.TriPrefix = res.NodePrefix, res.TriPrefix
				a.exp.useNames(res.NodePrefix, res.TriPrefix)
				a.saveSettings()
			}
			a.showToast("Added "+plural(res.Nodes, "vertex", "vertices")+" and "+plural(res.Triangles, "face", "faces")+".", "", nil)
		}
	})
}

func (a *App) importOBJ(path string) {
	a.rememberDir(path)
	a.importJob(path, func() func() {
		b, err := os.ReadFile(path)
		if err != nil {
			return func() { a.showToast("Could not open "+filepath.Base(path)+".", "", nil) }
		}
		res := a.M.ImportOBJFiles(core.DecodeText(b), objLoader(filepath.Dir(path)))
		return func() {
			if res.Nodes == 0 && res.Triangles == 0 {
				a.showToast("No vertices or faces were found in that file.", "", nil)
				return
			}
			a.claimNewSession()
			a.start.ok = true
			a.modelChanged()
			a.rememberImported(path, res.Nodes, res.Triangles)
			msg := "Added " + plural(res.Nodes, "vertex", "vertices") + " and " + plural(res.Triangles, "face", "faces") + "."
			if res.Textures > 0 {
				msg += " " + plural(res.Textures, "texture picture", "texture pictures") + " loaded."
				a.texs.mode = texFull
			}
			if len(res.MissingTextures) > 0 {
				msg += " Picture not found: " + res.MissingTextures[0]
				if len(res.MissingTextures) > 1 {
					msg += " and " + plural(len(res.MissingTextures)-1, "other", "others")
				}
				msg += ". Use Replace in the Material panel."
			}
			a.showToast(msg, "", nil)
		}
	})
}

// importMesh opens an STL, PLY, OFF, glTF or GLB file. Pictures and .bin files a glTF or PLY names are looked for
// next to the model, the same way an OBJ finds its textures.
func (a *App) importMesh(path, ext string) {
	a.rememberDir(path)
	a.importJob(path, func() func() {
		b, err := readSmallFile(path, maxImportSize)
		if err != nil {
			return func() { a.showToast("Could not open "+filepath.Base(path)+".", "", nil) }
		}
		var res core.Result
		switch ext {
		case core.ExtSTL:
			res = a.M.ImportSTL(b)
		case core.ExtPLY:
			res = a.M.ImportPLY(b, objLoader(filepath.Dir(path)))
		case core.ExtOFF:
			res = a.M.ImportOFF(core.DecodeText(b))
		default:
			res = a.M.ImportGLTF(b, objLoader(filepath.Dir(path)))
		}
		return func() {
			if res.Nodes == 0 && res.Triangles == 0 {
				a.showToast("No vertices or faces were found in that file.", "", nil)
				return
			}
			a.claimNewSession()
			a.start.ok = true
			a.modelChanged()
			a.rememberImported(path, res.Nodes, res.Triangles)
			a.showToast(importedMessage(res), "", nil)
			if res.Textures > 0 {
				a.texs.mode = texFull
			}
		}
	})
}

// importedMessage is the note shown after a mesh file is opened.
func importedMessage(res core.Result) string {
	msg := "Added " + plural(res.Nodes, "vertex", "vertices") + " and " + plural(res.Triangles, "face", "faces") + "."
	if res.Textures > 0 {
		msg += " " + plural(res.Textures, "texture picture", "texture pictures") + " loaded."
	}
	if len(res.MissingTextures) > 0 {
		msg += " Picture not found: " + res.MissingTextures[0]
		if len(res.MissingTextures) > 1 {
			msg += " and " + plural(len(res.MissingTextures)-1, "other", "others")
		}
		msg += ". Use Replace in the Material panel."
	}
	return msg
}

func (a *App) killZ() {
	a.dlg = &Dialog{
		Icon: IconZero, Title: "Flatten Z?",
		Message: "This flattens the whole mesh onto one plane. Undo brings the depth back until you close Forge, so export a backup first if you need it for good.",
		Primary: "Flatten Z", Secondary: "Cancel",
		OnPrimary: func() {
			a.M.ZeroZ()
			a.exp.refreshOffsets(a.M)
			a.showToast("Every vertex's Z is now 0.", "", nil)
		},
	}
}
