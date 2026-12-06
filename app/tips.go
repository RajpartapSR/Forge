package app

// screenWatch remembers the screen shown on the last frame, so that a change of screen can be noticed.
type screenWatch struct {
	scr  Screen
	seen bool
}

// tipNote runs every frame: when the screen has changed, the crash report is told which screen is showing.
func (a *App) tipNote() {
	if !a.tip.seen {
		a.tip.seen, a.tip.scr = true, a.scr
		a.setCrashScreen()
		return
	}
	if a.scr != a.tip.scr {
		a.tip.scr = a.scr
		a.setCrashScreen()
	}
}
