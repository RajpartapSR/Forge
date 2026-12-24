package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"forge/core"
)

// Forge projects (.forge) and the check that runs before a model is imported.
//
// A project file holds the whole model state in one file (core/project.go): see Help > File Formats. Saving one reads the
// files Forge keeps for the open model and packs them; opening one unpacks them into Forge's folder, replacing the open
// model, and loads them the way Continue does. Nothing leaves the computer.

// filtForge is the Save and Open window's filter for projects.
var filtForge = []Filter{{Name: "Forge project", Exts: []string{"forge"}}}

// the files of a session, in the order they are packed
var sessionFiles = []string{"state.bin", "uvs.bin", "textures.bin", "snapshots.bin", "anim.bin", "links.json", "guides.json", "kind.txt", "parts.txt", "references.txt", "reference-top.png", "reference-front.png", "reference-side.png"}

// ---------------------------------------------------------------- saving

// exportProject asks where to save a project and writes it.
func (a *App) exportProject() {
	if a.emptyMesh() {
		return
	}
	name := a.exp.lastName
	if name == "" {
		name = "Model"
	}
	p, ok := a.Host.SaveFile("Save Forge project", name+core.ProjectExt, filtForge, a.S.LastDir)
	if !ok {
		return
	}
	if !strings.EqualFold(filepath.Ext(p), core.ProjectExt) {
		p += core.ProjectExt
	}
	a.rememberDir(p)
	savedAt := a.M.Rev()
	a.partsSave()
	a.refsSave()
	dir := a.dataDir
	n, t := a.M.Counts()
	info := a.projectInfo(n, t)
	a.runJob("Saving your project...", func() func() {
		core.SaveState(dir, a.M) // what is on disk now is what the project keeps
		files := map[string][]byte{}
		for _, f := range sessionFiles {
			if b, err := os.ReadFile(filepath.Join(dir, f)); err == nil {
				files[f] = b
			}
		}
		files["project.txt"] = []byte(info)
		names := append(append([]string{}, sessionFiles...), "project.txt")
		data, err := core.PackProject(names, files)
		if err == nil {
			err = core.WriteFileSafe(p, data)
		}
		return func() {
			if err != nil {
				a.Host.Notify("Save failed", "Could not save "+filepath.Base(p), "")
				a.showToast("Could not save "+filepath.Base(p)+".", "", nil)
				return
			}
			a.projRev, a.projName = savedAt, filepath.Base(p)
			a.rememberRecent(p, n, t, true)
			a.Host.Notify("Project saved", "Saved as "+filepath.Base(p)+"\n"+p, p)
			a.showToast("Project saved: "+filepath.Base(p)+". It keeps the model, pictures, snapshots and reference pictures.", "Show in folder", func() { a.Host.RevealFile(p) })
		}
	})
}

// projectInfo is the small text block saved beside the data: who saved it and the settings that belong to the model.
func (a *App) projectInfo(n, t int) string {
	var b strings.Builder
	b.WriteString("format=" + strconv.Itoa(core.ProjectVersion) + "\n")
	b.WriteString("forge=" + a.Version + "\n")
	b.WriteString("saved=" + strconv.FormatInt(time.Now().Unix(), 10) + "\n")
	b.WriteString("vertices=" + strconv.Itoa(n) + "\n")
	b.WriteString("faces=" + strconv.Itoa(t) + "\n")
	b.WriteString("screen=" + a.S.LastScr + "\n")
	b.WriteString("parent=" + oneLine(a.S.Parent) + "\n")
	b.WriteString("parentids=" + oneLine(a.S.ParentIDs) + "\n")
	b.WriteString("nodeprefix=" + oneLine(a.S.NodePrefix) + "\n")
	b.WriteString("triprefix=" + oneLine(a.S.TriPrefix) + "\n")
	return b.String()
}

func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		return r
	}, s)
}

// ---------------------------------------------------------------- opening

// openedProject is a project that was read and checked off the UI thread.
type openedProject struct {
	files map[string][]byte
	n, t  int
	info  map[string]string
}

func parseInfo(b []byte) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(strings.TrimRight(line, "\r"), "="); ok {
			m[k] = v
		}
	}
	return m
}

// importProject opens a .forge file: the open model is replaced by the project (importFile has asked first).
func (a *App) importProject(path string) {
	a.rememberDir(path)
	a.importJob(path, func() func() {
		fail := func(msg string) func() { return func() { a.showToast(msg, "", nil) } }
		st, err := os.Stat(path)
		if err != nil {
			return fail("Could not open " + filepath.Base(path) + ".")
		}
		if st.Size() > core.ProjectMaxBytes {
			return fail("That project is too large to open safely.")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return fail("Could not open " + filepath.Base(path) + ".")
		}
		files, err := core.UnpackProject(b)
		if err != nil {
			return fail(capFirst(err.Error()) + ".")
		}
		probe := core.NewModel()
		if !core.ProjectGeometry(files, probe) {
			return fail("That project's model could not be read, so nothing was changed.")
		}
		n, t := probe.Counts()
		op := &openedProject{files: files, n: n, t: t, info: parseInfo(files["project.txt"])}
		return func() { a.applyProject(path, op) }
	})
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// applyProject puts a checked project in place of what is open (on the UI thread).
func (a *App) applyProject(path string, op *openedProject) {
	if a.dataDir == "" {
		a.showToast("Forge has no folder to keep the project in.", "", nil)
		return
	}
	a.wipeSession(false) // the open model, its pictures, snapshots and saved copy go
	os.MkdirAll(a.dataDir, 0o755)
	for _, f := range sessionFiles {
		if b, ok := op.files[f]; ok && core.ProjectFileOK(f) {
			if err := core.WriteFileSafe(filepath.Join(a.dataDir, f), b); err != nil {
				a.showToast("Could not unpack "+filepath.Base(path)+" into Forge's folder.", "", nil)
				return
			}
		}
	}
	a.start.ok = true
	a.restoreSession()
	a.S.Parent, a.S.ParentIDs = op.info["parent"], op.info["parentids"]
	a.S.NodePrefix, a.S.TriPrefix = op.info["nodeprefix"], op.info["triprefix"]
	a.exp.useParent(a.S.Parent, a.S.ParentIDs)
	a.exp.useNames(a.S.NodePrefix, a.S.TriPrefix)
	if _, ok := sessionScreens[op.info["screen"]]; ok {
		a.S.LastScr = op.info["screen"]
	}
	a.saveSettings()
	n, t := a.M.Counts()
	a.rememberImported(path, n, t)
	msg := "Opened " + filepath.Base(path) + ": " + plural(n, "vertex", "vertices") + " and " + plural(t, "face", "faces")
	if a.M.HasTextures() {
		msg += ", with its textures"
	}
	a.projName = filepath.Base(path)
	a.showToast(msg+".", "", nil)
}

// ---------------------------------------------------------------- the check before an import

// How heavy a model is before it is flagged. They are rough counts taken from the file without opening it (core/scan.go).
// A model past "heavy" can still be opened, but Forge tells the user first. These follow what the preview machine's
// software renderer does: about 24,000 faces draw in about 60 ms a frame, so the editors stay comfortable up to roughly
// the first line and get noticeably slower after it.
const (
	heavyFaces    = 40000
	heavyVertices = 25000
	heavyBytes    = 40 << 20
	hugeFaces     = 200000
	hugeVertices  = 120000
	hugeBytes     = 150 << 20
	maxImportSize = 512 << 20 // a model file bigger than this is not opened at all
)

// importWeight says how heavy the file is: 0 comfortable, 1 heavy, 2 very heavy, 3 too large to open.
func importWeight(s core.Scan) int {
	switch {
	case s.Bytes > maxImportSize:
		return 3
	case s.Faces > hugeFaces || s.Vertices > hugeVertices || s.Bytes > hugeBytes:
		return 2
	case s.Faces > heavyFaces || s.Vertices > heavyVertices || s.Bytes > heavyBytes:
		return 1
	}
	return 0
}

func humanSize(n int64) string {
	switch {
	case n >= 10<<20:
		return strconv.FormatInt(n>>20, 10) + " MB"
	case n >= 1<<20:
		return strconv.FormatFloat(float64(n)/float64(1<<20), 'f', 1, 64) + " MB"
	}
	return strconv.FormatInt((n+1023)>>10, 10) + " KB"
}

// roughly writes a count the way people say it ("about 120,000").
func roughly(n int) string {
	switch {
	case n >= 100000:
		n = n / 10000 * 10000
	case n >= 10000:
		n = n / 1000 * 1000
	default:
		n = n / 100 * 100
	}
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return "about " + s
}

// guardImport runs go when the file is fine to open, or after the user has read what it may mean and chosen to carry
// on. The popup is plain and calm: the model can be opened, it may just feel slower, and nothing changes until the
// user decides.
func (a *App) guardImport(path, ext string, goOn func()) {
	s := core.ScanModelFile(path, ext, hugeFaces+1)
	if s.Bytes > maxImportSize {
		a.dlg = &Dialog{
			Icon: IconInfo, Title: "This file is too large to open here",
			Message: filepath.Base(path) + " is " + humanSize(s.Bytes) + ". To keep Forge steady, files above " + humanSize(maxImportSize) +
				" are not opened. If you can, save a lighter copy of the model from the program that made it (fewer faces) and open that one instead.",
			Primary: "OK",
		}
		return
	}
	w := importWeight(s)
	if w == 0 {
		goOn()
		return
	}
	what := ""
	switch {
	case s.Faces > 0 && s.Vertices > 0:
		what = " has " + roughly(s.Faces) + " faces and " + roughly(s.Vertices) + " vertices"
	case s.Faces > 0:
		what = " has " + roughly(s.Faces) + " faces"
	default:
		what = " is " + humanSize(s.Bytes)
	}
	title, body := "This model is on the heavy side", " Forge can open it. Opening may take a little while, and editing may feel slower than you are used to. If it does, a lighter copy of the model (fewer faces) will feel smoother."
	if w == 2 {
		title, body = "This is a very large model", " Forge can open it, but opening may take a while and the editors will feel noticeably slower. A lighter copy of the model (fewer faces) will be much smoother to work with."
	}
	a.dlg = &Dialog{
		Icon: IconInfo, Title: title,
		Message: filepath.Base(path) + what + "." + body + " Nothing changes unless you continue.",
		Primary: "Continue anyway", Secondary: "Go back",
		OnPrimary: goOn,
	}
}
