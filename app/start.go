package app

import (
	"path/filepath"
	"time"
)

// The start of Home. Forge always opens on a new session: until the user creates a model, imports one or continues the
// last session, Home shows its start options (homenew.go), the title bar keeps just Help, and the workspace tabs and
// the status bar stay away because there is nothing in them yet. Each of those three runs a short loading screen
// (below) and then opens the workspace.

// A loading screen runs for the three things that change the whole model: creating one, importing one and Delete All.
// It shows progress for a moment, ends with a check mark, then fades out while what comes next rises into place.
const (
	loadMain = 1900 * time.Millisecond // the progress part
	loadDone = 750 * time.Millisecond  // the check mark part
	loadFade = 240 * time.Millisecond  // how long the loading card fades out at the end of it
	loadRise = 560 * time.Millisecond  // how long the next page takes to rise into place
)

type loadKind int

const (
	loadCreate loadKind = iota
	loadImport
	loadClear
	loadLaunch   // Forge has just opened on the start screen: the splash hands over to it through a loading screen
	loadContinue // the last session is being brought back
)

type startState struct {
	loading  bool
	hadModel bool // a model was already open when it began (an import over an open Home keeps the tabs showing)
	kind     loadKind
	label    string    // the file being imported
	t0       time.Time // when the loading screen began
	jobDone  bool      // an import has been read from the file
	finish   func()    // what the import does once the loading screen reaches the end (adds the model, tells the user)
	ok       bool      // the import brought something in
	doneAt   time.Time // when the check mark began (zero before that)
	reveal   time.Time // when the page after the loading screen began to rise into place
	then     Screen    // where a continued session picks up once the loading screen is over
}

// mainDur and doneDur say how long the progress part and the check mark part of this loading screen last. The one that
// follows the splash is a little shorter: nothing is being made, it only hands over to the start screen.
func (st *startState) mainDur() time.Duration {
	if st.kind == loadLaunch {
		return 1400 * time.Millisecond
	}
	return loadMain
}

func (st *startState) doneDur() time.Duration {
	if st.kind == loadLaunch {
		return 600 * time.Millisecond
	}
	return loadDone
}

// beginLoad starts a loading screen.
func (a *App) beginLoad(kind loadKind, label string) {
	a.hv.home.set = false // the picture of a model that comes in starts at its best view
	now := a.now
	if now.IsZero() {
		now = time.Now()
	}
	a.start = startState{loading: true, hadModel: a.S.Started, kind: kind, label: label, t0: now}
}

// syncStarted notices that the user already has a model (an imported file, an autosaved mesh from an earlier version,
// an Undo after Delete All) and leaves the start screen for good.
func (a *App) syncStarted() {
	if a.S.Started || !a.S.Accepted || a.M == nil || a.start.loading {
		return
	}
	if n, t := a.M.Counts(); n+t > 0 {
		a.S.Started = true
		a.saveSettings()
		if a.UI != nil && a.UI.In != nil {
			a.start.reveal = a.UI.In.Now // a model that comes back (Undo) rises into place too
		}
	}
}

// revealRise says how far down (in pixels) the page below the banner still has to rise, 0 when it is in place.
func (a *App) revealRise() float32 {
	r := a.start.reveal
	if r.IsZero() || !a.animOn() {
		return 0
	}
	k := clamp01(float32(a.UI.In.Now.Sub(r)) / float32(loadRise))
	return a.UI.dp(26) * (1 - easeOutCubic(k))
}

// ready says whether the workspace (menus, tabs, status bar) is showing: there is a model and no loading screen is
// hiding it.
func (a *App) ready() bool { return a.S.Started && (!a.start.loading || a.start.hadModel) }

// Loading says whether a loading screen is showing (create, import or Delete All). The preview tests use it.
func (a *App) Loading() bool { return a.start.loading }

// StartScreen says whether Home is showing the Create / Import start options. The preview tests use it.
func (a *App) StartScreen() bool { return a.S.Accepted && !a.S.Started }

// runLoader keeps a loading screen going and paints it over the Home area. It returns true while one is showing, so
// Home does not draw itself under it.
func (a *App) runLoader(cx, cy, cw, ch float32) bool {
	u := a.UI
	now := u.In.Now
	st := &a.start
	if !st.loading {
		return false
	}
	el := now.Sub(st.t0)
	if st.doneAt.IsZero() && el >= st.mainDur() && (st.kind != loadImport || st.jobDone) {
		a.finishLoad(now)
	}
	if st.loading && !st.doneAt.IsZero() && now.Sub(st.doneAt) >= st.doneDur() {
		st.loading = false
		st.reveal = now
		if st.kind == loadContinue && st.then != ScrHome {
			a.go_(st.then) // the editor the user was in
			return false
		}
	}
	if !st.loading {
		return false
	}
	a.loaderShown, a.loaderFull = true, true // when it ends the whole window fades into what follows
	a.drawLoadingScreen(cx, cy, cw, ch, now)
	return true
}

// finishLoad does what the loading screen was for, at the moment its progress part is over.
func (a *App) finishLoad(now time.Time) {
	st := &a.start
	switch st.kind {
	case loadCreate:
		a.wipeSession(false) // a new model replaces whatever was there, saved session included
		a.S.Started = true
		a.S.LastScr = "home"
		a.saveSettings()
		a.showToast("Your model is ready. Add vertices in the Vertices tab, or import a file.", "", nil)
		st.doneAt = now
	case loadImport:
		if st.finish != nil {
			f := st.finish
			st.finish = nil
			f()
		}
		if st.ok {
			a.S.Started = true
			a.saveSettings()
			st.doneAt = now
		} else { // nothing came in: straight back to where the user was
			st.loading = false
			st.reveal = now
		}
	case loadClear:
		a.showToast("Everything was deleted.", "Undo", a.undo)
		st.doneAt = now
	case loadLaunch:
		st.doneAt = now
	case loadContinue:
		a.restoreSession()
		st.then = a.continueTarget()
		st.doneAt = now
	}
}

// importJob reads a model file off the UI thread. On Home it runs behind the loading screen (the model is added when
// the screen reaches its end); anywhere else it uses the small progress window.
func (a *App) importJob(path string, work func() func()) {
	if a.scr != ScrHome || a.start.loading || !a.S.Accepted {
		a.runJob("Reading "+filepath.Base(path)+"...", work)
		return
	}
	a.beginLoad(loadImport, filepath.Base(path))
	a.runWork(work, func(done func()) {
		a.start.jobDone = true
		a.start.finish = done
	})
}

var loadSteps = [][]string{
	loadCreate:   {"Preparing your workspace", "Setting up the canvas", "Almost ready"},
	loadImport:   {"Reading the file", "Building vertices and faces", "Almost ready"},
	loadClear:    {"Removing vertices and faces", "Clearing reference pictures", "Removing the saved copy"},
	loadLaunch:   {"Loading your settings", "Preparing the start screen", "Almost ready"},
	loadContinue: {"Finding your last session", "Restoring your model", "Almost ready"},
}

var loadTitlesBack = struct{ doing, done, after string }{"Starting Forge", "Forge is ready", "Opening your workspace"}

var loadTitles = []struct{ doing, done, after string }{
	loadCreate:   {"Creating your model", "Your model is ready", "Opening your workspace"},
	loadImport:   {"Importing your model", "Model imported", "Opening your workspace"},
	loadClear:    {"Deleting your model", "Everything deleted", "Taking you back to the start"},
	loadLaunch:   {"Starting Forge", "Forge is ready", "Opening the start screen"},
	loadContinue: {"Restoring your session", "Session restored", "Opening your workspace"},
}
