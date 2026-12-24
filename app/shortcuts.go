package app

import (
	"strings"
)

// Keyboard shortcuts you can change (Edit > Keyboard Shortcuts). Only the single-key actions are listed; the
// editing keys (Ctrl+Z, Ctrl+A, Delete, the arrows and so on) stay as they are. A changed key is kept in the settings.

type shortcutDef struct {
	id, label string
	def       KeyPress
}

var shortcutDefs = []shortcutDef{
	{"view-top", "Top view", KeyPress{Key: Key7}},
	{"view-front", "Front view", KeyPress{Key: Key1}},
	{"view-side", "Side view", KeyPress{Key: Key3}},
	{"view-orbit", "Orbit view", KeyPress{Key: Key0}},
	{"clean", "Clean View", KeyPress{Key: KeyC}},
	{"hide", "Hide Selected", KeyPress{Key: KeyH}},
	{"hide-others", "Hide Unselected", KeyPress{Key: KeyH, Shift: true}},
	{"reveal", "Reveal Hidden", KeyPress{Key: KeyH, Ctrl: true}},
	{"linked", "Select Linked", KeyPress{Key: KeyL}},
	{"prop", "Proportional Editing", KeyPress{Key: KeyO}},
	{"place", "Place Vertices", KeyPress{Key: KeyP}},
	{"hide-verts", "Hide Vertices", KeyPress{Key: KeyV}},
	{"maximize", "Enlarge Quad View pane", KeyPress{Key: KeyTab}},
	{"palette", "Command Palette", KeyPress{Key: KeyK, Ctrl: true}},
}

var letterKeys = [26]Key{KeyA, KeyB, KeyC, KeyD, KeyE, KeyF, KeyG, KeyH, KeyI, KeyJ, KeyK, KeyL, KeyM, KeyN, KeyO, KeyP, KeyQ, KeyR, KeyS, KeyT, KeyU, KeyV, KeyW, KeyX, KeyY, KeyZ}
var digitKeys = [10]Key{Key0, Key1, Key2, Key3, Key4, Key5, Key6, Key7, Key8, Key9}

// KeyForVK turns a Windows virtual-key code of a letter or digit (main row or keypad) into a Key.
func KeyForVK(vk uintptr) Key {
	switch {
	case vk >= 0x41 && vk <= 0x5A:
		return letterKeys[vk-0x41]
	case vk >= 0x30 && vk <= 0x39:
		return digitKeys[vk-0x30]
	case vk >= 0x60 && vk <= 0x69:
		return digitKeys[vk-0x60]
	}
	return KeyNone
}

// KeyName is how a key is shown: A to Z, 0 to 9 or Tab ("" for any other key).
func KeyName(k Key) string {
	for i, l := range letterKeys {
		if l == k {
			return string(rune('A' + i))
		}
	}
	for i, d := range digitKeys {
		if d == k {
			return string(rune('0' + i))
		}
	}
	if k == KeyTab {
		return "Tab"
	}
	return ""
}

func keyFromName(s string) Key {
	for i, l := range letterKeys {
		if s == string(rune('A'+i)) {
			return l
		}
	}
	for i, d := range digitKeys {
		if s == string(rune('0'+i)) {
			return d
		}
	}
	if s == "Tab" {
		return KeyTab
	}
	return KeyNone
}

// KeyText is a key press written out, such as Ctrl+Shift+H.
func KeyText(p KeyPress) string {
	n := KeyName(p.Key)
	if n == "" {
		return ""
	}
	s := ""
	if p.Ctrl {
		s += "Ctrl+"
	}
	if p.Shift {
		s += "Shift+"
	}
	return s + n
}

func parseKeyText(s string) (KeyPress, bool) {
	var p KeyPress
	for {
		switch {
		case strings.HasPrefix(s, "Ctrl+"):
			p.Ctrl, s = true, s[5:]
		case strings.HasPrefix(s, "Shift+"):
			p.Shift, s = true, s[6:]
		default:
			p.Key = keyFromName(s)
			return p, p.Key != KeyNone
		}
	}
}

func shortcutDefFor(id string) *shortcutDef {
	for i := range shortcutDefs {
		if shortcutDefs[i].id == id {
			return &shortcutDefs[i]
		}
	}
	return nil
}

// shortcut is the key press in use for an action.
func (a *App) shortcut(id string) KeyPress {
	if p, ok := a.S.Keys[id]; ok {
		return p
	}
	if d := shortcutDefFor(id); d != nil {
		return d.def
	}
	return KeyPress{}
}

// keyIs says whether a key press is the shortcut of the action.
func (a *App) keyIs(k KeyPress, id string) bool {
	p := a.shortcut(id)
	return k.Key == p.Key && k.Ctrl == p.Ctrl && k.Shift == p.Shift
}

// keyHint is the key written after a menu label ("" when none), with the usual three spaces.
func (a *App) keyHint(id string) string {
	if t := KeyText(a.shortcut(id)); t != "" {
		return "   " + t
	}
	return ""
}

// ShortcutText is the key in use for an action. The preview tests use it.
func (a *App) ShortcutText(id string) string { return KeyText(a.shortcut(id)) }

// reservedKeys are combinations the editors use themselves.
func reservedKey(p KeyPress) string {
	if p.Ctrl {
		switch p.Key {
		case KeyA, KeyZ, KeyY, KeyC, KeyV, KeyX, KeyS:
			return "editing"
		}
	}
	return ""
}

// SetShortcut gives an action a new key. It says why it did not when it is refused (a key another action
// uses, or one the editors need).
func (a *App) SetShortcut(id string, p KeyPress) (ok bool, why string) {
	d := shortcutDefFor(id)
	if d == nil {
		return false, "Unknown shortcut."
	}
	if KeyName(p.Key) == "" {
		return false, "Use a letter, a digit or Tab."
	}
	if p.Key == KeyTab && (p.Ctrl || p.Shift) {
		return false, "Tab cannot be combined with Ctrl or Shift."
	}
	if reservedKey(p) != "" {
		return false, KeyText(p) + " is used for editing (select all, undo, redo, copy and paste)."
	}
	for _, o := range shortcutDefs {
		if o.id != id && a.keyIs(p, o.id) {
			return false, KeyText(p) + " is already used for " + o.label + "."
		}
	}
	if a.S.Keys == nil {
		a.S.Keys = map[string]KeyPress{}
	}
	if p == d.def {
		delete(a.S.Keys, id)
	} else {
		a.S.Keys[id] = p
	}
	a.saveSettings()
	return true, ""
}

func (a *App) resetShortcut(id string) {
	if _, ok := a.S.Keys[id]; ok {
		delete(a.S.Keys, id)
		a.saveSettings()
	}
}

func (a *App) resetShortcuts() {
	if len(a.S.Keys) > 0 {
		a.S.Keys = nil
		a.saveSettings()
	}
}

// ---- the window

// OpenShortcuts shows the Keyboard Shortcuts window.
func (a *App) OpenShortcuts() { a.ksOpen, a.ksListen = true, "" }

// ShortcutsOpen says whether the window is showing. The preview tests use it.
func (a *App) ShortcutsOpen() bool { return a.ksOpen }

func (a *App) drawShortcuts(W, H float32) {
	if !a.ksOpen {
		return
	}
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("shortcuts"))

	dw := u.dp(540)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(26)
	iw := dw - 2*pad
	tf, mf, sf, bf := u.F(6, 18.5), u.F(4, 14), u.F(4, 12.5), u.F(5, 13.5)
	rowH := u.dp(42)
	btnH := u.dp(38)
	headH := u.dp(50)
	listH := rowH * float32(len(shortcutDefs))
	dh := pad + headH + u.dp(12) + listH + u.dp(14) + btnH + pad
	if dh > H-u.dp(24) {
		dh = H - u.dp(24)
	}
	listH = dh - (pad + headH + u.dp(12) + u.dp(14) + btnH + pad)
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("shortcuts", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(50), IconSearch, false)
	tx := dx + pad + u.dp(50) + u.dp(16)
	c.Text(tf, "Keyboard Shortcuts", tx, y+tf.Ascent, th.Text)
	c.Text(sf, "Click Change, then press a letter, digit or Tab.", tx, y+tf.Ascent+tf.Descent+u.dp(6)+sf.Ascent, th.Muted)
	y += headH + u.dp(12)

	// the actions (listening: the next key press becomes the shortcut)
	off := u.BeginScroll("shortcuts", dx+pad, y, iw, listH)
	ry := y - off
	for i, d := range shortcutDefs {
		if i > 0 {
			c.FillRectF(dx+pad, ry, iw, 1, th.Stroke)
		}
		c.Text(mf, d.label, dx+pad+u.dp(4), ry+rowH/2+(mf.Ascent-mf.Descent)/2, th.Text)
		cur := a.shortcut(d.id)
		changed := cur != d.def
		listening := a.ksListen == d.id
		label := KeyText(cur)
		if listening {
			label = "Press a key..."
		}
		chW := mf.Width("Press a key...") + u.dp(24)
		rstW := bf.Width("Reset") + u.dp(22)
		chgW := bf.Width("Change") + u.dp(22)
		bx := dx + pad + iw - chgW - u.dp(4)
		if u.Button("ks-chg"+itoa(i), bx, ry+(rowH-u.dp(30))/2, chgW, u.dp(30), "Change", BtnTonal, nil, true) {
			a.ksListen = d.id
		}
		bx -= u.dp(6) + rstW
		if u.Button("ks-rst"+itoa(i), bx, ry+(rowH-u.dp(30))/2, rstW, u.dp(30), "Reset", BtnText, nil, changed) {
			a.resetShortcut(d.id)
		}
		px := bx - u.dp(10) - chW
		bg, fg := th.Field, th.Text
		if listening {
			bg, fg = th.PillBg, th.AccentText
		} else if changed {
			fg = th.AccentText
		}
		c.FillRoundRect(px, ry+(rowH-u.dp(28))/2, chW, u.dp(28), u.dp(6), bg)
		c.Text(mf, label, px+(chW-mf.Width(label))/2, ry+rowH/2+(mf.Ascent-mf.Descent)/2, fg)
		ry += rowH
	}
	u.EndScroll("shortcuts", dx+pad, y, iw, listH, rowH*float32(len(shortcutDefs)))
	y += listH + u.dp(14)

	doneW := bf.Width("Close") + u.dp(40)
	done := u.Button("ks-done", dx+dw-pad-doneW, y, doneW, btnH, "Close", BtnFilled, nil, true)
	rw := bf.Width("Reset All") + u.dp(32)
	if u.Button("ks-all", dx+pad, y, rw, btnH, "Reset All", BtnText, nil, len(a.S.Keys) > 0) {
		a.resetShortcuts()
	}
	// keys
	for _, k := range in.Keys {
		if a.ksListen != "" {
			if k.Key == KeyEscape {
				a.ksListen = ""
				continue
			}
			if KeyName(k.Key) == "" {
				continue
			}
			if ok, why := a.SetShortcut(a.ksListen, k); ok {
				a.ksListen = ""
			} else {
				a.showToast(why, "", nil)
			}
			continue
		}
		if k.Key == KeyEscape || k.Key == KeyEnter {
			done = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	if done {
		a.ksOpen, a.ksListen = false, ""
	}
}
