package app

import (
	"forge/core"
)

// The watermark popup: a small window over the app (File > Watermark) where the user sets the line of text that is
// written at the top (and, if asked, the bottom) of every exported XML and OBJ file, adds or drops the Forge branding,
// or leaves the watermark off. Nothing is written until the user has switched it on.

// OpenWatermark shows the watermark popup.
func (a *App) OpenWatermark() { a.wmOpen = true }

// WatermarkOpen says whether the watermark popup is showing. The preview tests use it.
func (a *App) WatermarkOpen() bool { return a.wmOpen }

// WatermarkOn says whether a watermark is switched on. The preview tests use it.
func (a *App) WatermarkOn() bool { return a.S.Mark.On }

// markText is the watermark sentence for the current settings ("" when it is off).
func (a *App) markText() string { return a.S.Mark.Text() }

func (a *App) closeWatermark() {
	a.wmOpen = false
	a.S.Mark.Name = core.CleanMarkName(a.S.Mark.Name)
	a.saveSettings()
}

func (a *App) drawWatermark(W, H float32) {
	if !a.wmOpen {
		return
	}
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("wm"))

	dw := u.dp(520)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(28)
	iw := dw - 2*pad
	tf, mf, hf := u.F(6, 18.5), u.F(4, 14), u.F(4, 12.5)
	mk := &a.S.Mark

	sub := "Add a line of text to every model file you export."
	subH := u.ParaHeight(mf, sub, iw-u.dp(50+16), 1.3)
	headH := u.dp(50)
	if h := tf.Ascent + tf.Descent + u.dp(4) + subH; h > headH {
		headH = h
	}
	rowH := u.dp(34)
	fieldH := u.dp(40)
	boxH := u.dp(78)
	if mk.On && mk.Bottom {
		boxH = u.dp(100)
	}
	btnH := u.dp(38)
	dh := pad + headH + u.dp(20) + rowH + u.dp(8) + (hf.Ascent + hf.Descent) + u.dp(6) + fieldH + u.dp(10) + 2*rowH + u.dp(16) + boxH + u.dp(22) + btnH + pad
	if dh > H-u.dp(24) {
		dh = H - u.dp(24)
	}
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("wm", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(50), IconDoc, false)
	tx := dx + pad + u.dp(50) + u.dp(16)
	c.Text(tf, "Watermark", tx, y+tf.Ascent, th.Text)
	u.Para(mf, sub, tx, y+tf.Ascent+tf.Descent+u.dp(4), iw-u.dp(50+16), th.Muted, 1.3)
	y += headH + u.dp(20)

	u.Checkbox("wm-on", dx+pad, y, iw, "Add a watermark to exported files", &mk.On)
	y += rowH + u.dp(8)

	lab := "Your name or studio"
	c.Text(hf, lab, dx+pad, y+hf.Ascent, th.Muted)
	y += hf.Ascent + hf.Descent + u.dp(6)
	u.note("field:wm-name", dx+pad, y, iw, fieldH)
	u.TextField("wm-name", dx+pad, y, iw, fieldH, &mk.Name, TextOpts{Hint: "For example your name", Disabled: !mk.On, MaxLen: 60})
	y += fieldH + u.dp(10)

	u.Checkbox("wm-forge", dx+pad, y, iw, "Include Forge branding (adds \"using Forge.\")", &mk.Forge)
	y += rowH
	u.Checkbox("wm-bottom", dx+pad, y, iw, "Also add it at the bottom of the file", &mk.Bottom)
	y += rowH + u.dp(16)

	// what the files will say
	c.FillRoundRect(dx+pad, y, iw, boxH, u.dp(4), th.Stroke)
	c.FillRoundRect(dx+pad+1, y+1, iw-2, boxH-2, u.dp(4)-1, th.Row)
	text := a.markText()
	lf := u.F(5, 13.5)
	ty := y + u.dp(12)
	if text == "" {
		c.Text(lf, "No watermark will be written. Tick the box above to add one.", dx+pad+u.dp(12), y+boxH/2+(lf.Ascent-lf.Descent)/2, th.Muted)
	} else {
		c.Text(hf, "XML", dx+pad+u.dp(14), ty+lf.Ascent, th.Muted)
		c.Text(lf, lf.Fit("<!--"+text+"-->", iw-u.dp(76)), dx+pad+u.dp(58), ty+lf.Ascent, th.Text)
		ty += lf.Ascent + lf.Descent + u.dp(8)
		c.Text(hf, "OBJ", dx+pad+u.dp(14), ty+lf.Ascent, th.Muted)
		c.Text(lf, lf.Fit("# "+text, iw-u.dp(76)), dx+pad+u.dp(58), ty+lf.Ascent, th.Text)
		if mk.Bottom {
			ty += lf.Ascent + lf.Descent + u.dp(8)
			c.Text(hf, hf.Fit("The same line is added again at the very end of each file.", iw-u.dp(24)), dx+pad+u.dp(12), ty+hf.Ascent, th.Muted)
		}
	}
	y += boxH + u.dp(22)

	// buttons
	bf := u.F(5, 14)
	doneW := bf.Width("Done") + u.dp(40)
	done := u.Button("wm-done", dx+dw-pad-doneW, y, doneW, btnH, "Done", BtnFilled, nil, true)
	resetW := bf.Width("Reset") + u.dp(32)
	if u.Button("wm-reset", dx+dw-pad-doneW-u.dp(8)-resetW, y, resetW, btnH, "Reset", BtnText, nil, true) {
		*mk = core.DefaultWatermark()
	}
	if u.focus == "" || u.focus == "wm-name" {
		for _, k := range in.Keys {
			if k.Key == KeyEscape || (k.Key == KeyEnter && u.focus == "") {
				done = true
			}
		}
	}
	c.PopClip()
	a.popEnd(fx)
	if done {
		u.focus = ""
		a.closeWatermark()
	}
}
