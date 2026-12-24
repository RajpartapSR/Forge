package app

import (
	"path/filepath"
	"time"

	"forge/gfx"
)

// The start of Home. Forge always opens on a new session: until the user creates a model, imports one or continues the
// last session, Home shows its start options (homenew.go), the title bar keeps just Help, and the workspace tabs and
// the status bar stay away because there is nothing in them yet. Each of those three runs a short load, shown as a
// thin line over Home (loadscreen.go) while Home itself stays on the screen, and then opens the workspace.
// Delete All uses the same line.
const (
	loadMain = 850 * time.Millisecond // the progress part
	loadDone = 340 * time.Millisecond // the line finishes and fades
	loadRise = 560 * time.Millisecond // how long the next page takes to rise into place
)

type loadKind int

const (
	loadCreate loadKind = iota
	loadImport
	loadClear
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

func (st *startState) mainDur() time.Duration { return loadMain }
func (st *startState) doneDur() time.Duration { return loadDone }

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
	}
}

// ready says whether the workspace (menus, tabs, status bar) is showing: there is a model and no loading screen is
// hiding it.
func (a *App) ready() bool { return a.S.Started && (!a.start.loading || a.start.hadModel) }

// Loading says whether a loading screen is showing (create, import or Delete All). The preview tests use it.
func (a *App) Loading() bool { return a.start.loading }

// StartScreen says whether Home is showing the Create / Import start options. The preview tests use it.
func (a *App) StartScreen() bool { return !a.S.Started }

// runLoader keeps a load going. It only moves the load along: Home draws itself as usual, and drawLoadOverlay paints
// the line over it afterwards.
func (a *App) runLoader() {
	u := a.UI
	now := u.In.Now
	st := &a.start
	if !st.loading {
		return
	}
	el := now.Sub(st.t0)
	if st.doneAt.IsZero() && el >= st.mainDur() && (st.kind != loadImport || st.jobDone) {
		a.finishLoad(now)
	}
	if st.loading && !st.doneAt.IsZero() && now.Sub(st.doneAt) >= st.doneDur() {
		st.loading = false
		if st.kind == loadContinue && st.then != ScrHome {
			a.go_(st.then) // the editor the user was in
		}
	}
}

// drawLoadOverlay paints the loading line over Home. With the Transition line setting on it runs along the top edge
// of the page. Otherwise Home is shadowed and a short line runs in the middle of the window; when the load is done
// the shadow lifts and the page below it, already refreshed, shows again.
func (a *App) drawLoadOverlay(cx, cy, cw, ch float32) {
	u := a.UI
	st := &a.start
	if !st.loading {
		return
	}
	now := u.In.Now
	el := now.Sub(st.t0)
	p := 0.92 * easeInOut(clamp01(float32(el)/float32(st.mainDur())))
	alpha, shade := float32(1), clamp01(float32(el)/float32(160*time.Millisecond))
	if !st.doneAt.IsZero() {
		d := now.Sub(st.doneAt)
		p = lerp(p, 1, easeOutCubic(clamp01(float32(d)/float32(120*time.Millisecond))))
		alpha = 1 - clamp01(float32(d-(st.doneDur()-180*time.Millisecond))/float32(180*time.Millisecond))
		shade = 1 - easeInOut(clamp01(float32(d-120*time.Millisecond)/float32(st.doneDur()-120*time.Millisecond)))
		if alpha > shade {
			alpha = shade
		}
	}
	if a.S.FxLine {
		a.drawLoadLine(cx, cy, cw, p, alpha)
	} else {
		u.C.FillRectF(cx, cy, cw, ch, u.Th.Bg.WithAlpha(uint8(170*easeOutCubic(shade)+0.5)))
		// the line sits on a solid block in the colors of the theme, so nothing of the shadowed page shows around it
		lw, padX, padY := u.dp(220), u.dp(28), u.dp(22)
		bw, bh := lw+2*padX, u.dp(3)+2*padY
		bx, by := cx+(cw-bw)/2, cy+(ch-bh)/2
		ba := clamp01(min(alpha, easeOutCubic(shade)))
		fade := func(col gfx.Color) gfx.Color { return col.WithAlpha(uint8(float32(col.A)*ba + 0.5)) }
		u.C.FillRoundRect(bx, by, bw, bh, u.dp(10), fade(u.Th.Dialog))
		u.C.StrokeRoundRect(bx, by, bw, bh, u.dp(10), 1, fade(u.Th.Stroke))
		a.drawLoadLine(bx+padX, by+padY, lw, p, ba)
	}
	u.Wake(16 * time.Millisecond)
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
		}
	case loadClear:
		a.showToast("Everything was deleted.", "Undo", a.undo)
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
	if a.scr != ScrHome || a.start.loading {
		a.runJob("Reading "+filepath.Base(path)+"...", work)
		return
	}
	a.beginLoad(loadImport, filepath.Base(path))
	a.runWork(work, func(done func()) {
		a.start.jobDone = true
		a.start.finish = done
	})
}
