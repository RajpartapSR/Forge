package app

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"forge/core"
	"forge/gfx"
)

type Screen int

const (
	ScrHome Screen = iota
	ScrNodes
	ScrTris
	ScrUV
	ScrPaint
	ScrExport
	ScrManual
	ScrChanges
	ScrAbout
	ScrPrivacy
	ScrTerms
	ScrNotices
	ScrCrash
	ScrFormats
	ScrLicense
	ScrPlugins
)

// Settings are the few things remembered between runs.
type Settings struct {
	Accepted              bool
	Started               bool   // a model is open in this session (until then Home offers Create, Import and Continue)
	Resume                bool   // the last session saved something that Continue can bring back (session.go)
	LastScr               string // the editor the user was in, for Continue (session.go)
	LastDir               string
	Parent                string // reference-node pattern and numbers taken from an imported scene file ("" = defaults)
	ParentIDs             string
	NodePrefix, TriPrefix string              // vertex and face name prefixes taken from an imported scene file
	Theme                 string              // auto, dark, light
	Accent                string              // the accent color (accent.go)
	Mark                  core.Watermark      // the watermark written into exported files (watermark.go)
	PropsW                float32             // width of the Properties panel in dp (0 = the usual width), set by dragging its seam
	PropsRail             bool                // the Properties panel is shrunk to its column of tab icons
	NoAnim                bool                // transition animations are switched off (popups, screen changes); loading screens stay
	Keys                  map[string]KeyPress // keyboard shortcuts that were changed (shortcuts.go)
	RecentMode            string              // "on", "off" or "" (not asked yet): the Recent models list (recent.go)
	Recent                []RecentEntry       // the remembered files, newest first
	Held                  []RecentEntry       // files of the model that is open now: they join Recent once that model is discarded
	FxLine                bool                // the line along the top edge during screen changes (off until chosen)
	PluginsOff            map[string]bool     // plugins that are switched off (plugins.go); a new data plugin starts on
	PluginsApproved       map[string]string   // program plugins the user approved: plugin id -> hash of its files (pluginprog.go)
}

// App is the whole program: model, screens and overlays.
type App struct {
	askAt          time.Time // when the Recent Models suggestion on Home began to come in
	saveWarnAt     time.Time // when the "could not save automatically" message last appeared (it is not repeated at once)
	pendingFiles   []string  // files handed to Forge that wait for a moment when they can be opened
	propsRailOn    bool      // the Properties panel is shrunk to its tab icons this frame (propswidth.go)
	propsWidthNow  float32   // the width the panel was drawn with this frame
	propsShown     float32   // the width the panel has while it glides open or shut (propswidth.go)
	propsFullW     float32   // the width of the open panel's layout while it glides
	propsAnim      bool
	propsSeq       bool       // the open/close sequence is running (propswidth.go)
	propsT0        time.Time  // when it began
	propsFrom      float32    // the width the panel had then
	propsClosing   bool       // it is going to the icons
	propsVeilWant  bool       // the contents are fading this frame
	propsVeilSet   bool       // propsRegion has said where
	propsVeilHide  bool       // the contents are leaving (else coming in)
	propsVeilK     float32    // how far the fade has come, 0 to 1
	propsVeilR     [4]float32 // the part of the panel the veil covers
	propsPrevRail  bool
	propsClip      bool              // propsRegion pushed a clip that the editor pops with propsEnd
	propsDef       float32           // the usual width of the panel in the editor that is open
	propTabSel     map[Screen]string // the tab open in each editor's Properties panel
	propSearch     string            // what is typed in the panel's search box
	propAllTabs    bool              // show every tab's sections in one list (the tests use it)
	psum           map[string]panelSum
	ptog           map[string]panelTog
	gripX          float32 // where the mouse took hold of the panel's seam, and the panel's width then
	gripW          float32
	clean          []byte // the content area without menus, toasts and tooltips (screenfx.go)
	cleanRect      image.Rectangle
	cleanOK        bool
	loaderFull     bool                 // that loader covers the whole window, bars included
	loaderShown    bool                 // a page loader was drawn this frame (screenfx.go)
	fx             screenFx             // the transition between screens (screenfx.go)
	pops           map[string]*popState // the motion of each popup (popfx.go)
	hv             homeView             // the picture of the open model on Home (homemodel.go)
	rcView         image.Rectangle      // the part of the screen the Recent Models cards scroll in (only inside it do they react to the pointer)
	rev            revealState          // the circle that opens one look out of another (reveal.go)
	expChoose      bool                 // the Export Model file-type chooser is showing (exportchoose.go)
	toastBox       [4]float32           // where the message was drawn last frame: x, y, width, height (frame.go)
	wasModal       bool                 // a window was open on the previous frame (frame.go)
	expTab         int                  // which tab of that chooser is open (expTabModel ...)
	wmOpen         bool                 // the watermark popup is showing (watermark.go)
	palOpen        bool                 // the command palette is showing (palette.go)
	pal            palette
	hlOpen         bool           // the Mesh Health popup is showing (health.go)
	lk             linkUI         // the Links panel (linksui.go)
	gd             guideUI        // the Guides panel (guidesui.go)
	kd             kindState      // the Model Kind window (kindui.go)
	cl             clothUI        // the Cloth panel (clothui.go)
	pf             preflightState // the Preflight window (preflightui.go)
	pic            picState       // the Mesh from Picture window (picmeshui.go)
	hl             core.Health    // the last check the popup made
	hlRev          uint64         // the model revision that check was made at
	start          startState     // the Create / Import start screen of Home (start.go)
	sess           sessInfo       // the session Continue would bring back (session.go)
	hpop           string         // the Home popup that is open: "look", "help", "contact" or "recent" (homenew.go)
	crash          crashState     // the crash recorder and the Crash Reports page (crash.go, crashui.go)
	tip            screenWatch    // the screen of the last frame (tips.go)
	homeHeroBottom float32        // where the hero card of Home ends, from the top of the page (shell.go draws the reveal below it)
	tin            toolInputs     // the numbers typed into the tool boxes
	sym            core.Symmetry  // live symmetry (symmetry.go)
	snap           snapState      // snapshots (snapshots.go)
	quad           bool           // Quad View: the Vertices editor shows four panes (quadview.go)
	quadMax        bool
	quadAct        int
	quadPanes      [4]*canvasView
	thumbs         map[string][][4]uint8 // recent model previews that were read (recent.go)
	ksOpen         bool                  // the Keyboard Shortcuts window is showing (shortcuts.go)
	ksListen       string                // the action waiting for its new key
	tt             ttState               // the Picture and Turntable options and recording (picture.go)
	mtRev          uint64                // the whole-mesh line of the Measure panel (edgetools.go)
	mtText         string
	parts          []*part     // named groups of vertices (parts.go)
	partName       string      // the name typed for the next part
	refs           refSet      // reference pictures of the Top, Front and Side views (refimage.go)
	texs           *texState   // display mode and pictures of textured faces (texview.go)
	exportNote     string      // extra words for the next "File saved" toast
	refsSaved      string      // what references.txt holds now
	toolMemo       toolInfoKey // the last "Applies to" and "Size" lines (tools.go)
	mb             *mbook      // the Manual Book reader (manual.go)
	plug           plugState   // the plugins that were loaded (plugins.go)
	selFrom        Screen      // the editor whose selection the tools use (Vertices or Faces)
	view           int         // 0 Top, 1 Front, 2 Side, 3 Orbit: shared by the Vertices and Faces editors
	Host           Host
	A              *Assets
	UI             *UI
	M              *core.Model
	S              Settings
	Scale          float32
	Version        string

	scr      Screen
	modelScr Screen // Vertices or Faces: the one the Modeling tab leads to
	modePend bool   // a switch between Vertices and Faces waits for the end of the frame
	modeTo   Screen
	back     []Screen // pages to return to, most recent last
	nodes    *nodesEditor
	tris     *trisEditor
	uv       *uvEditor
	p3       *paint3D       // painting on the model (paint3d.go)
	look     *viewLook      // how the viewports look: Clean View (cleanview.go)
	sideCur  map[string]int // the entry each side list last scrolled to follow
	exp      *exportScreen

	themes map[themeKey]*Theme // the themes built for each accent (accent.go)
	now    time.Time           // the time of the frame being drawn
	splash splashState

	infoUntil time.Time // an information page is "opening" (short loading animation) until then
	infoLabel string

	dlg      *Dialog
	toast    *Toast
	menuOpen bool
	menuSub  string // the item of the open menu whose list of choices is open (the UI menu)
	menu     int
	menuX    [5]float32
	menuW    [5]float32
	panels   map[string]*bool
	busy     string

	postMu sync.Mutex
	posted []func()

	dataDir           string
	savedRev, seenRev uint64
	projRev           uint64 // the model's revision when it was last saved as a project, or opened
	projName          string // the name of that project (empty until there is one)
	changedAt         time.Time

	dark            bool
	darkCheck       time.Time
	darkTh, lightTh *Theme
}

// PropsAllTabsDefault is how new apps list the Properties panel: every tab's sections in one list. The preview tests
// turn it on so a control can be reached without switching tabs; the real program leaves it off.
var PropsAllTabsDefault bool

func New(h Host, assets *Assets) *App {
	a := &App{Host: h, A: assets, M: core.NewModel(), Scale: 1, Version: "1.0", propAllTabs: PropsAllTabsDefault}
	a.darkTh, a.lightTh = DarkTheme(), LightTheme()
	a.UI = NewUI(assets, a.darkTh)
	a.UI.Host = h
	a.dataDir = h.DataDir()
	a.loadPlugins()
	a.loadSettings()
	a.pluginSettle()
	a.crashStart()
	a.peekSession() // Forge opens on a new session; the last one waits for "Continue where you left off"
	a.savedRev = a.M.Rev()
	a.seenRev = a.savedRev
	a.nodes = newNodesEditor()
	a.tris = newTrisEditor()
	a.uv = newUVEditor()
	a.p3 = newPaint3D()
	a.tris.cam = a.nodes.cam   // one camera for the editors
	a.tris.hide = a.nodes.hide // and one set of hidden parts
	a.p3.cam, a.p3.hide = a.nodes.cam, a.nodes.hide
	a.refs = refSet{}
	a.nodes.refs, a.tris.refs = &a.refs, &a.refs
	a.texs = newTexState()
	a.nodes.tex, a.tris.tex, a.p3.tex = a.texs, a.texs, a.texs
	a.look = &viewLook{}
	a.resetPicOptions() // a 5 second turn, 720 wide, model only
	a.nodes.look, a.tris.look, a.p3.look = a.look, a.look, a.look
	a.p3.refs = &a.refs
	a.exp = newExportScreen()
	a.exp.useParent(a.S.Parent, a.S.ParentIDs)
	a.exp.useNames(a.S.NodePrefix, a.S.TriPrefix)
	a.scr = ScrHome
	return a
}

// ---------------------------------------------------------------- settings

func (a *App) settingsPath() string { return filepath.Join(a.dataDir, "settings.txt") }

func (a *App) loadSettings() {
	a.S = Settings{Theme: "auto", Accent: defaultAccent, Mark: core.DefaultWatermark()}
	b, err := os.ReadFile(a.settingsPath())
	if err != nil {
		return
	}
	for _, ln := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(ln), "=")
		if !ok {
			continue
		}
		switch k {
		case "accepted":
			a.S.Accepted = v == "1"
		case "started":
			a.S.Resume = v == "1"
		case "lastscr":
			if _, ok := sessionScreens[v]; ok {
				a.S.LastScr = v
			}
		case "lastdir":
			a.S.LastDir = v
		case "parent":
			a.S.Parent = v
		case "parentids":
			a.S.ParentIDs = v
		case "nodeprefix":
			a.S.NodePrefix = v
		case "triprefix":
			a.S.TriPrefix = v
		case "wmon": // (an older "wm=1" line meant the default, not a choice, and is ignored)
			a.S.Mark.On = v == "1"
		case "wmname":
			a.S.Mark.Name = core.CleanMarkName(v)
		case "wmforge":
			a.S.Mark.Forge = v != "0"
		case "wmbottom":
			a.S.Mark.Bottom = v == "1"
		case "anim":
			a.S.NoAnim = v == "0"
		case "key":
			if id, txt, ok := strings.Cut(v, ":"); ok && shortcutDefFor(id) != nil {
				if p, ok := parseKeyText(txt); ok {
					if a.S.Keys == nil {
						a.S.Keys = map[string]KeyPress{}
					}
					a.S.Keys[id] = p
				}
			}
		case "propsrail":
			a.S.PropsRail = v == "1"
		case "propsw":
			if f, err := strconv.ParseFloat(v, 32); err == nil && f >= propsMinW && f <= propsMaxW {
				a.S.PropsW = float32(f)
			}
		case "recentmode":
			if v == "on" || v == "off" {
				a.S.RecentMode = v
			}
		case "recent", "recentheld": // seconds|vertices|faces|preview file|path (an older line is just the path)
			held := k == "recentheld"
			if v == "" || (!held && len(a.S.Recent) >= maxRecent) || (held && len(a.S.Held) >= maxRecent) {
				break
			}
			e := RecentEntry{Path: v}
			if f := strings.SplitN(v, "|", 5); len(f) == 5 {
				sec, _ := strconv.ParseInt(f[0], 10, 64)
				e.Nodes, _ = strconv.Atoi(f[1])
				e.Tris, _ = strconv.Atoi(f[2])
				e.Thumb, e.Path = f[3], f[4]
				if i := strings.LastIndex(e.Path, "|"); i >= 0 { // a label after the path
					e.Path, e.Kind = e.Path[:i], core.CleanKind(e.Path[i+1:])
				}
				if sec > 0 {
					e.At = time.Unix(sec, 0)
				}
				if strings.ContainsAny(e.Thumb, `/\`) || e.Thumb == ".." || e.Thumb == "." {
					e.Thumb = ""
				}
			}
			if e.Path != "" {
				if held {
					a.S.Held = append(a.S.Held, e)
				} else {
					a.S.Recent = append(a.S.Recent, e)
				}
			}
		case "fxline":
			a.S.FxLine = v == "1"
		case "pluginok":
			a.parsePluginApproved(v)
		case "pluginoff":
			if v != "" && len(v) <= 48 {
				if a.S.PluginsOff == nil {
					a.S.PluginsOff = map[string]bool{}
				}
				a.S.PluginsOff[v] = true
			}
		case "accent":
			if validAccent(v) {
				a.S.Accent = v
			}
		case "theme":
			if v == "dark" || v == "light" || v == "auto" || a.pluginThemeKnown(v) {
				a.S.Theme = v
			}
		}
	}
	if a.S.RecentMode == "off" { // the list was turned off: nothing of it is kept
		a.S.Recent, a.S.Held = nil, nil
		os.RemoveAll(a.recentDir())
	}
}

func (a *App) saveSettings() {
	os.MkdirAll(a.dataDir, 0o755)
	one := oneLine // every value is one line: a line break inside a name or folder would be read back as another setting
	acc := "0"
	if a.S.Accepted {
		acc = "1"
	}
	st := b01(a.S.Started || a.S.Resume)
	rec := ""
	for _, d := range shortcutDefs {
		if p, ok := a.S.Keys[d.id]; ok {
			rec += "key=" + d.id + ":" + KeyText(p) + "\n"
		}
	}
	rec += "recentmode=" + a.S.RecentMode + "\n"
	rec += a.pluginPluginsOffLines() + a.pluginApprovedLines()
	if a.S.PropsRail {
		rec += "propsrail=1\n"
	}
	if a.S.PropsW > 0 {
		rec += "propsw=" + strconv.FormatFloat(float64(a.S.PropsW), 'f', 0, 32) + "\n"
	}
	for _, e := range a.S.Recent {
		rec += "recent=" + strconv.FormatInt(e.At.Unix(), 10) + "|" + itoa(e.Nodes) + "|" + itoa(e.Tris) + "|" + one(e.Thumb) + "|" + one(e.Path) + kindTail(e.Kind) + "\n"
	}
	for _, e := range a.S.Held {
		rec += "recentheld=" + strconv.FormatInt(e.At.Unix(), 10) + "|" + itoa(e.Nodes) + "|" + itoa(e.Tris) + "|" + one(e.Thumb) + "|" + one(e.Path) + kindTail(e.Kind) + "\n"
	}
	core.WriteFileSafe(a.settingsPath(), []byte(rec+"accepted="+acc+"\nstarted="+st+"\nlastscr="+one(a.S.LastScr)+"\nlastdir="+one(a.S.LastDir)+"\ntheme="+one(a.S.Theme)+"\naccent="+one(a.S.Accent)+"\nparent="+one(a.S.Parent)+"\nparentids="+one(a.S.ParentIDs)+"\nnodeprefix="+one(a.S.NodePrefix)+"\ntriprefix="+one(a.S.TriPrefix)+"\nwmon="+b01(a.S.Mark.On)+"\nwmname="+core.CleanMarkName(a.S.Mark.Name)+"\nwmforge="+b01(a.S.Mark.Forge)+"\nwmbottom="+b01(a.S.Mark.Bottom)+"\nanim="+b01(!a.S.NoAnim)+"\nfxline="+b01(a.S.FxLine)+"\n"))
}

func (a *App) rememberDir(path string) {
	d := filepath.Dir(path)
	if d != "" && d != a.S.LastDir {
		a.S.LastDir = d
		a.saveSettings()
	}
}

// ---------------------------------------------------------------- jobs

// post runs f on the UI thread at the next frame.
func (a *App) post(f func()) {
	a.postMu.Lock()
	a.posted = append(a.posted, f)
	a.postMu.Unlock()
	a.Host.Wake()
}

// runWork does slow work off the UI thread. deliver runs on the UI thread with what the work returned.
func (a *App) runWork(work func() func(), deliver func(done func())) {
	go func() {
		var done func()
		func() {
			defer func() {
				if r := recover(); r != nil {
					a.RecordCrash(r, "work")
					done = func() { a.showToast("Something went wrong with this file.", "", nil) }
				}
			}()
			done = work()
		}()
		a.post(func() { deliver(done) })
	}()
}

// runJob does slow work off the UI thread while a progress dialog is shown.
func (a *App) runJob(title string, work func() func()) {
	a.busy = title
	a.runWork(work, func(done func()) {
		a.busy = ""
		if done != nil {
			done()
		}
	})
}

func (a *App) drain() {
	a.postMu.Lock()
	fs := a.posted
	a.posted = nil
	a.postMu.Unlock()
	for _, f := range fs {
		f()
	}
}

// ---------------------------------------------------------------- autosave

func (a *App) autosave(now time.Time) {
	if !a.S.Started { // the start screen holds nothing of its own: the saved session must not be overwritten
		return
	}
	rev := a.M.Rev()
	if rev != a.seenRev {
		a.seenRev, a.changedAt = rev, now
	}
	if a.seenRev != a.savedRev {
		const quiet = 450 * time.Millisecond
		if wait := quiet - now.Sub(a.changedAt); wait > 0 {
			a.UI.Wake(wait)
			return
		}
		a.savedRev = a.seenRev
		go func() {
			if err := core.SaveState(a.dataDir, a.M); err != nil {
				a.post(func() { a.autosaveFailed(err) })
			}
		}()
	}
}

// autosaveFailed tells the user, at most once every five minutes, that the automatic copy could not be written (a full
// disk, a locked folder). Without it the work would look safe while nothing was being kept.
func (a *App) autosaveFailed(err error) {
	now := time.Now()
	if !a.saveWarnAt.IsZero() && now.Sub(a.saveWarnAt) < 5*time.Minute {
		return
	}
	a.saveWarnAt = now
	// the next change tries again; nothing is lost from the model that is open
	a.showToast("Forge could not save your work automatically ("+friendlyFileError(err)+"). Export a copy to keep your work.", "", nil)
}

// friendlyFileError turns a file-system error into a short plain phrase.
func friendlyFileError(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "Access was denied"
	case errors.Is(err, syscall.Errno(112)), errors.Is(err, syscall.ENOSPC):
		return "the drive is full"
	}
	return "the folder could not be written"
}

// Shutdown saves the project before the window closes.
func (a *App) Shutdown() {
	a.crashEnd()
	if a.S.Started {
		core.SaveState(a.dataDir, a.M)
		a.noteScreen()
	}
	a.saveSettings()
}

// ---------------------------------------------------------------- overlays

type Dialog struct {
	Icon        *gfx.Icon
	Image       *image.RGBA // a picture shown in place of the icon (the site a link goes to)
	Title       string
	Message     string
	Danger      bool
	Primary     string
	Secondary   string
	OnPrimary   func()
	OnSecondary func()
}

type Toast struct {
	Text   string
	Action string
	OnAct  func()
	Until  time.Time
	first  time.Time // when it was first drawn (its slide-in starts then)
}

const (
	toastIn  = 200 * time.Millisecond // a message slides up from under the status bar
	toastOut = 220 * time.Millisecond // and slides back down when its time is up
)

func (a *App) showToast(text, action string, fn func()) {
	a.toastBox = [4]float32{}
	a.toast = &Toast{Text: text, Action: action, OnAct: fn, Until: time.Now().Add(7 * time.Second)}
}

func (a *App) confirmClear() {
	a.dlg = &Dialog{
		Icon: IconTrash, Title: "Delete everything?", Danger: true,
		Message: "This removes every vertex and face, the snapshots, the reference pictures, and the saved copy on this computer. Undo brings the mesh back until you close Forge, but not the reference pictures.",
		Primary: "Delete all", Secondary: "Cancel",
		OnPrimary: func() {
			a.wipeSession(true)
			// nothing is left, so Forge goes back to the start: Create a Model or Import an Existing Model. A short
			// loading screen runs first, and the start screen then comes back with a transition.
			a.S.Started = false
			a.saveSettings()
			a.go_(ScrHome)
			a.beginLoad(loadClear, "")
		},
	}
}

func b01(v bool) string {
	if v {
		return "1"
	}
	return "0"
}
