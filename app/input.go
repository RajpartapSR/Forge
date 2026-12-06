package app

import "time"

// Key identifies the keys the app reacts to.
type Key int

const (
	KeyNone Key = iota
	KeyBackspace
	KeyDelete
	KeyLeft
	KeyRight
	KeyUp
	KeyDown
	KeyHome
	KeyEnd
	KeyEnter
	KeyEscape
	KeyTab
	KeyA
	KeyC
	KeyV
	KeyX
	KeyPlus
	KeyMinus
	KeyZ
	KeyY
	Key1
	Key3
	Key7
	Key0
	KeyH
	KeyL
	KeyO
	KeyPageUp
	KeyPageDown
	KeyK
	KeyB
	KeyD
	KeyE
	KeyF
	KeyG
	KeyI
	KeyJ
	KeyM
	KeyN
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyW
	Key2
	Key4
	Key5
	Key6
	Key8
	Key9
)

type KeyPress struct {
	Key         Key
	Ctrl, Shift bool
}

// Input is one batch of user events (the host sends one event at a time so
// quick clicks are never lost).
type Input struct {
	MX, MY      float32
	Down        [3]bool // left, right, middle currently held
	Pressed     [3]bool
	Released    [3]bool
	Wheel       float32 // notches, positive = away from the user
	Chars       []rune
	Keys        []KeyPress
	Files       []string
	DoubleClick bool
	Shift       bool
	Ctrl        bool // Ctrl is held (while dragging vertices it flips Mesh Snap)
	Now         time.Time
}

// Cursor kinds the host maps to native cursors.
type Cursor int

const (
	CursorArrow Cursor = iota
	CursorHand
	CursorIBeam
	CursorMove
	CursorSizeWE // the seam between the viewport and the Properties panel
)

// Filter describes one file type in the native dialogs.
type Filter struct {
	Name string
	Exts []string // without dot, e.g. "xml"
}

// Host is what the app needs from the operating system.
type Host interface {
	OpenFile(title string, filters []Filter, startDir string) (string, bool)
	SaveFile(title, defaultName string, filters []Filter, startDir string) (string, bool)
	Notify(title, message, path string)
	ClipboardGet() string
	ClipboardSet(string)
	RevealFile(path string)
	OpenURL(url string)
	DataDir() string
	Wake() // ask for another frame from any goroutine
	SystemDark() bool
	Quit()
	// the window buttons of the drawn title bar (caption.go)
	Minimize()
	ToggleMaximize()
	Maximized() bool
}
