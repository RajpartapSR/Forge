package app

import (
	"os"
	"path/filepath"
	"time"

	"forge/core"
)

// Continue where you left off.
//
// Forge always opens on a new session: the start screen, with nothing loaded. Work is still saved all the time, so the
// last session waits on disk (the mesh, its pictures, snapshots, parts and reference pictures). Home offers it as
// "Continue where you left off". Choosing that loads it again and returns to the editor the user was in. Choosing
// Create a Model or Import a Model instead replaces it, and from then on Continue means the new work.

// sessInfo describes the session that Continue would bring back.
type sessInfo struct {
	has   bool
	nodes int
	tris  int
	at    time.Time
	seg   [][4]uint8 // a small line drawing of the shape
}

// peekSession looks at what was saved last time, without opening it.
func (a *App) peekSession() {
	a.sess = sessInfo{}
	if !a.S.Resume || a.dataDir == "" {
		return
	}
	m := core.NewModel()
	if !core.LoadStateGeometry(a.dataDir, m) {
		a.S.Resume = false // nothing usable was saved
		return
	}
	n, t := m.Counts()
	a.sess = sessInfo{has: true, nodes: n, tris: t}
	if st, err := os.Stat(filepath.Join(a.dataDir, "state.bin")); err == nil {
		a.sess.at = st.ModTime()
	}
	if n+t > 0 {
		a.sess.seg = thumbSegments(m)
	}
}

// SessionPending says whether Home offers "Continue where you left off". The preview tests use it.
func (a *App) SessionPending() bool { return a.sess.has && !a.S.Started }

// SessionCounts are the vertices and faces of that session. The preview tests use it.
func (a *App) SessionCounts() (int, int) { return a.sess.nodes, a.sess.tris }

// sessionWorth says whether replacing the waiting session would lose any work.
func (a *App) sessionWorth() bool { return a.SessionPending() && a.sess.nodes+a.sess.tris > 0 }

// dropSavedSession forgets the session that Continue would bring back: its files on disk, its parts and reference
// pictures, the names taken from its scene file and the offer on Home. What is open in the editors is left alone.
func (a *App) dropSavedSession() {
	a.releaseHeld() // the model that went was the one these files belong to: they show in Recent Models from now on
	core.DeleteState(a.dataDir)
	a.partsClear()
	a.refsClearAll()
	a.S.Parent, a.S.ParentIDs, a.S.NodePrefix, a.S.TriPrefix = "", "", "", ""
	a.exp.useParent("", "")
	a.exp.useNames("", "")
	a.S.Resume = false
	a.sess = sessInfo{}
}

// wipeSession removes the model, everything that belongs to it and the saved session. keepUndo leaves the undo list
// alone (Delete All offers Undo).
func (a *App) wipeSession(keepUndo bool) {
	a.M.ClearAll()
	a.M.ClearSnapshots()
	if !keepUndo {
		a.M.SetKind("")
		a.M.ClearGuides() // a new model starts with no guides; Delete All keeps the frame you were building in
		a.gd = guideUI{selID: -1}
		a.M.SetClip(nil) // and no recorded animation or pins
		a.drapeDrop()
	}
	a.stopCompare()
	if !keepUndo {
		a.M.ClearHistory()
	}
	a.savedRev, a.seenRev = a.M.Rev(), a.M.Rev()
	a.projRev, a.projName = a.M.Rev(), ""
	a.nodes.reset()
	a.tris.reset()
	a.p3.fit = true
	a.nodes.hide.clear()
	a.exp.refreshOffsets(a.M)
	a.dropSavedSession()
	if keepUndo {
		core.SaveGuides(a.dataDir, a.M)
		core.SaveKind(a.dataDir, a.M)
		core.SaveModelAnim(a.dataDir, a.M)
	}
}

// restoreSession brings the saved session back into the editors.
func (a *App) restoreSession() {
	core.LoadState(a.dataDir, a.M)
	a.drapeDrop()
	a.partsLoad()
	a.refsLoad()
	a.savedRev, a.seenRev = a.M.Rev(), a.M.Rev()
	a.projRev, a.projName = a.M.Rev(), ""
	a.texs.sel = 0
	a.nodes.reset()
	a.tris.reset()
	a.p3.fit = true
	a.nodes.hide.clear()
	a.exp.refreshOffsets(a.M)
	a.exp.fitOnOpen = true
	a.S.Started = true
	a.sess.has = false
	a.saveSettings()
}

// startContinue begins the loading screen that brings the last session back.
func (a *App) startContinue() {
	if !a.SessionPending() || a.start.loading {
		return
	}
	a.beginLoad(loadContinue, "")
}

// replaceSessionThen runs f at once, or after the user agrees to replace the session that Continue would bring back.
func (a *App) replaceSessionThen(what string, f func()) {
	if !a.sessionWorth() {
		f()
		return
	}
	a.dlg = &Dialog{
		Icon: IconHistory, Title: "Replace your last session?", Danger: true,
		Message: what + " replaces the session you can continue from (" + plural(a.sess.nodes, "vertex", "vertices") + " and " + plural(a.sess.tris, "face", "faces") +
			"). It cannot be brought back. To keep it, choose Continue where you left off instead.",
		Primary: "Replace it", Secondary: "Cancel",
		OnPrimary: f,
	}
}

// screens that a session can be picked up in
var sessionScreens = map[string]Screen{"home": ScrHome, "nodes": ScrNodes, "tris": ScrTris, "uv": ScrUV, "paint": ScrPaint, "export": ScrExport}

// noteScreen remembers the editor the user is in, for Continue.
func (a *App) noteScreen() {
	if !a.S.Started {
		return
	}
	name := a.ScreenName()
	if _, ok := sessionScreens[name]; ok && name != a.S.LastScr {
		a.S.LastScr = name
		a.saveSettings()
	}
}

// continueTarget is the screen Continue ends on.
func (a *App) continueTarget() Screen {
	if s, ok := sessionScreens[a.S.LastScr]; ok {
		return s
	}
	return ScrHome
}

// Started says whether a model is open in this run (false on the start screen). The preview tests use it.
func (a *App) Started() bool { return a.S.Started }
