package app

import (
	"strings"

	"forge/core"
)

// The model kind: a short label for what the model is, set in a small window (Mesh > Model Kind, or the chip beside the
// model's name on Home). It is kept with the project and shown on Home and in Recent Models.

// kindState is the Model Kind window.
type kindState struct {
	open bool
	text string // what is in the box
}

// OpenKind opens the Model Kind window on the current label.
func (a *App) OpenKind() {
	a.kd = kindState{open: true, text: a.M.Kind()}
	a.UI.focus = ""
	a.popBegin("kind", 0, 0, 0, 0)
}

// KindWindowOpen reports whether the window is up (the preview tests use it).
func (a *App) KindWindowOpen() bool { return a.kd.open }

// setKind sets the label, tells the recent list about it and says so.
func (a *App) setKind(s string) {
	s = core.CleanKind(s)
	if !a.M.SetKind(s) {
		return
	}
	a.noteKindForRecent(s)
	if s == "" {
		a.showToast("Cleared the model kind.", "", nil)
	} else {
		a.showToast("Model kind set to “"+s+"”.", "", nil)
	}
}

// noteKindForRecent keeps the label of the open model on its entries in the recent list.
func (a *App) noteKindForRecent(kind string) {
	changed := false
	if len(a.S.Held) > 0 {
		a.S.Held[0].Kind, changed = kind, true
		for i := range a.S.Recent {
			if strings.EqualFold(a.S.Recent[i].Path, a.S.Held[0].Path) {
				a.S.Recent[i].Kind = kind
			}
		}
	}
	if changed {
		a.saveSettings()
	}
}

func (a *App) drawKindWindow(W, H float32) {
	k := &a.kd
	if !k.open {
		return
	}
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("kind"))

	dw := minf(u.dp(480), W-u.dp(24))
	pad := u.dp(26)
	iw := dw - 2*pad
	tf, mf, sf, bf := u.F(6, 18.5), u.F(4, 14), u.F(4, 12.5), u.F(5, 13.5)
	btnH := u.dp(38)
	sub := "A label for what this model is. It is saved with your project and shown on Home and in Recent Models."
	subH := u.ParaHeight(mf, sub, iw, 1.3)
	const cols = 4
	chipH, gap := u.dp(34), u.dp(8)
	rows := (len(core.KindPresets) + cols - 1) / cols
	chipsH := float32(rows)*chipH + float32(rows-1)*gap
	fieldH := u.dp(propFieldH)
	dh := pad + tf.Ascent + tf.Descent + u.dp(8) + subH + u.dp(18) + chipsH + u.dp(16) + fieldH + u.dp(22) + btnH + pad
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("kind", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	c.Text(tf, "Model Kind", dx+pad, y+tf.Ascent, th.Text)
	y += tf.Ascent + tf.Descent + u.dp(8)
	u.Para(mf, sub, dx+pad, y, iw, th.Muted, 1.3)
	y += subH + u.dp(18)

	chipW := (iw - float32(cols-1)*gap) / cols
	cur := core.CleanKind(k.text)
	for i, p := range core.KindPresets {
		cx := dx + pad + float32(i%cols)*(chipW+gap)
		cy := y + float32(i/cols)*(chipH+gap)
		kind := BtnTonal
		if strings.EqualFold(cur, p) {
			kind = BtnFilled
		}
		if u.Button("kind-p"+itoa(i), cx, cy, chipW, chipH, bf.Fit(p, chipW-u.dp(12)), kind, nil, true) {
			k.text = p
			u.focus = ""
		}
	}
	y += chipsH + u.dp(16)
	a.propField(dx+pad, y, iw, "Your own", "kind-text", &k.text, TextOpts{MaxLen: 24, Hint: "Type a label"})
	y += fieldH + u.dp(22)

	c.FillRectF(dx+pad, y-u.dp(11), iw, 1, th.Stroke)
	setW := bf.Width("Set Kind") + u.dp(48)
	cancelW := bf.Width("Cancel") + u.dp(40)
	clearW := bf.Width("Clear") + u.dp(32)
	set := u.Button("kind-set", dx+dw-pad-setW, y, setW, btnH, "Set Kind", BtnFilled, nil, core.CleanKind(k.text) != a.M.Kind())
	cancel := u.Button("kind-cancel", dx+dw-pad-setW-u.dp(8)-cancelW, y, cancelW, btnH, "Cancel", BtnTonal, nil, true)
	clear := u.Button("kind-clear", dx+pad, y, clearW, btnH, "Clear", BtnText, nil, a.M.Kind() != "" || cur != "")
	_ = sf
	for _, ky := range in.Keys {
		switch {
		case ky.Key == KeyEscape && u.focus == "":
			cancel = true
		case ky.Key == KeyEnter && u.focus == "kind-text" && core.CleanKind(k.text) != a.M.Kind():
			set = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	switch {
	case set:
		a.setKind(k.text)
		k.open = false
	case clear:
		a.setKind("")
		k.open = false
	case cancel:
		k.open = false
	}
}

// kindTail is how a recent entry's label follows its path in the settings file ("" when there is none).
func kindTail(k string) string {
	if k = core.CleanKind(k); k == "" {
		return ""
	}
	return "|" + k
}

// SetKindForTest sets the kind the way the window does (the preview tests use it).
func (a *App) SetKindForTest(s string) { a.setKind(s) }
