package app

// Undo and redo for the mesh. The history itself lives in core.Model.

func (a *App) undo() {
	if !a.M.Undo() {
		a.showToast("Nothing to undo.", "", nil)
		return
	}
	a.afterHistory()
}

func (a *App) redo() {
	if !a.M.Redo() {
		a.showToast("Nothing to redo.", "", nil)
		return
	}
	a.afterHistory()
}

// afterHistory drops anything the editors were holding on to that may no longer exist.
func (a *App) afterHistory() {
	a.tris.build, a.tris.nPicked = false, 0
}

// historyKeys handles Ctrl+Z (undo) and Ctrl+Y or Ctrl+Shift+Z (redo).
func (a *App) historyKeys(in *Input) {
	for _, k := range in.Keys {
		if !k.Ctrl {
			continue
		}
		switch {
		case k.Key == KeyZ && k.Shift, k.Key == KeyY:
			a.redo()
		case k.Key == KeyZ:
			a.undo()
		case k.Key == KeyS && !k.Shift && a.ready():
			a.exportProject()
		}
	}
}
