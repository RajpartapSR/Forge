package app

import (
	"image"

	"forge/gfx"
)

// The turntable's options window and its progress card.

// ttChoices draws a row of equal choice buttons and returns the one clicked (-1 for none).
func (a *App) ttChoices(id string, x, y, w float32, labels []string, sel int, enabled []bool) int {
	u := a.UI
	gap := u.dp(8)
	n := float32(len(labels))
	bw := (w - gap*(n-1)) / n
	bh := u.dp(36)
	got := -1
	for i, l := range labels {
		kind := BtnOutlined
		if i == sel {
			kind = BtnTonal
		}
		on := enabled == nil || enabled[i]
		bx := x + float32(i)*(bw+gap)
		if u.Button(id+itoa(i), bx, y, bw, bh, l, kind, nil, on) {
			got = i
		}
		if i == sel {
			u.C.StrokeRoundRect(bx, y, bw, bh, u.dp(4), maxf(1.5, u.dp(1.5)), u.Th.Accent)
		}
	}
	return got
}

func (a *App) drawTurntable(W, H float32) {
	if a.tt.rec {
		a.drawTurntableCard(W, H)
	}
	if !a.tt.open {
		return
	}
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	t := &a.tt
	gif := t.kind == picGIF
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("tt"))

	dw := u.dp(560)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(26)
	iw := dw - 2*pad
	tf, mf, hf := u.F(6, 18.5), u.F(4, 14), u.F(4, 12.5)
	title, sub := "Picture", "Saves the model on its own as a PNG picture. Nothing from the editor is drawn."
	if gif {
		title, sub = "Turntable", "Records the model on its own as it turns once, as an animated GIF that loops."
	}
	subH := u.ParaHeight(mf, sub, iw-u.dp(50+16), 1.3)
	headH := u.dp(50)
	if h := tf.Ascent + tf.Descent + u.dp(4) + subH; h > headH {
		headH = h
	}
	lab := hf.Ascent + hf.Descent + u.dp(8)
	rowH := u.dp(36)
	_, tris := a.M.Counts()
	note := "The model is drawn alone, with the tools of the editor left out."
	if tris == 0 {
		note = "This model has no faces yet, so only its vertices are drawn."
	}
	noteH := u.ParaHeight(hf, note, iw, 1.3)
	rows := 4
	if gif {
		rows = 5
	}
	btnH := u.dp(38)
	fixed := pad + headH + u.dp(18) + u.dp(16) + btnH + pad
	rest := u.dp(16) + float32(rows)*(lab+rowH+u.dp(14)) + noteH
	prevH := u.dp(190) // the preview gives way when the window is short, down to a small one
	if room := H - u.dp(24) - fixed - rest; room < prevH {
		prevH = maxf(u.dp(96), room)
	}
	bodyH := prevH + rest
	dh := fixed + bodyH
	scroll := false
	if avail := H - u.dp(24); dh > avail {
		dh, scroll = avail, true
	}
	bodyVis := dh - fixed
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("tt", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(50), IconEye, false)
	tx := dx + pad + u.dp(50) + u.dp(16)
	c.Text(tf, title, tx, y+tf.Ascent, th.Text)
	u.Para(mf, sub, tx, y+tf.Ascent+tf.Descent+u.dp(4), iw-u.dp(50+16), th.Muted, 1.3)
	y += headH + u.dp(18)

	by := y
	var off float32
	if scroll {
		off = u.BeginScroll("ttbody", dx+pad, by, iw, bodyVis)
	}
	y = by - off

	// the live preview, in the shape that will be saved
	a.drawPicPreview(dx+pad, y, iw, prevH)
	y += prevH + u.dp(16)

	row := func(label string, id string, labels []string, sel int, enabled []bool) int {
		c.Text(hf, label, dx+pad, y+hf.Ascent, th.Muted)
		y += lab
		got := a.ttChoices(id, dx+pad, y, iw, labels, sel, enabled)
		y += rowH + u.dp(14)
		return got
	}
	if gif {
		if i := row("Length of one turn", "tt-len", []string{"3 seconds", "5 seconds", "8 seconds"}, t.len, nil); i >= 0 {
			t.len = i
		}
		if i := row("Tilt", "tt-tilt", []string{"Level", "Slightly above", "From above"}, t.tilt, nil); i >= 0 {
			t.tilt = i
		}
	} else {
		if i := row("Angle", "pic-angle", []string{"Angled", "Front", "Back", "Left", "Right", "Top"}, t.angle, nil); i >= 0 {
			t.angle = i
		}
	}
	if i := row("Shape", "pic-shape", []string{"Wide 16:9", "Square", "Tall 3:4"}, t.shape, nil); i >= 0 {
		t.shape = i
	}
	sizes := []string{"Small  720", "Medium  1080", "Large  1920"}
	if gif {
		sizes = []string{"Small  480", "Medium  720", "Large  1024"}
	}
	if i := row("Size (longest side)", "pic-size", sizes, t.size, nil); i >= 0 {
		t.size = i
	}
	if t.bg == bgAlpha && gif {
		t.bg = bgTheme
	}
	if i := row("Background", "pic-bg", picBGs, t.bg, []bool{true, true, !gif}); i >= 0 {
		t.bg = i
	}
	u.Para(hf, note, dx+pad, y, iw, th.Muted, 1.3)
	y += noteH
	if scroll {
		u.EndScroll("ttbody", dx+pad, by, iw, bodyVis, bodyH)
	}
	y = by + bodyVis + u.dp(16)

	bf := u.F(5, 14)
	label := "Save Picture"
	if gif {
		label = "Record"
	}
	recW := bf.Width(label) + u.dp(44)
	rec := u.Button("tt-record", dx+dw-pad-recW, y, recW, btnH, label, BtnFilled, nil, true)
	cancelW := bf.Width("Cancel") + u.dp(32)
	cancel := u.Button("tt-cancel-opt", dx+dw-pad-recW-u.dp(8)-cancelW, y, cancelW, btnH, "Cancel", BtnText, nil, true)
	for _, k := range in.Keys {
		if k.Key == KeyEscape {
			cancel = true
		}
		if k.Key == KeyEnter {
			rec = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	if cancel {
		t.open = false
		t.prev = nil
	} else if rec {
		t.prev = nil
		if gif {
			a.ttStart()
		} else {
			a.picSave()
		}
	}
}

// drawPicPreview shows what the picture or the first turntable frame will look like.
func (a *App) drawPicPreview(x, y, w, h float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	t := &a.tt
	c.FillRoundRect(x, y, w, h, u.dp(5), th.Seam)
	c.FillRoundRect(x+1, y+1, w-2, h-2, u.dp(4), th.Canvas.Mix(th.Dialog, 0.5))
	_, tris := a.M.Counts()
	if tris > previewFaces {
		f := u.F(4, 12.5)
		msg := "No preview for a model this large"
		c.Text(f, msg, x+(w-f.Width(msg))/2, y+h/2+f.Ascent/2, th.Muted)
		return
	}
	key := itoa(t.kind) + "|" + itoa(t.shape) + "|" + itoa(t.angle) + "|" + itoa(t.tilt) + "|" + itoa(t.bg) + "|" + itoa(int(a.M.Rev()))
	if t.prev == nil || t.prevKey != key {
		sw, sh := picDims(300, t.shape)
		sc := a.newScene()
		var yaw, pitch float32 = camDefaultYaw, picTilts[t.tilt]
		tight := false
		if t.kind == picImage {
			yaw, pitch, tight = picAngles[t.angle].yaw, picAngles[t.angle].pitch, true
		}
		img := a.shotRender(sc, sw, sh, 2, yaw, pitch, tight, t.bg)
		if t.bg == bgAlpha {
			t.prev = onChecker(img)
		} else {
			t.prev = shrinkOpaque(img)
		}
		t.prevKey = key
	}
	b := t.prev.Bounds()
	pw, ph := float32(b.Dx()), float32(b.Dy())
	k := minf((w-u.dp(16))/pw, (h-u.dp(16))/ph)
	rw, rh := pw*k, ph*k
	rx, ry := x+(w-rw)/2, y+(h-rh)/2
	c.DrawImage(t.prev, imageRect(rx, ry, rw, rh))
	c.StrokeRoundRect(rx, ry, rw, rh, 0, 1, th.Stroke)
}

func shrinkOpaque(src *image.NRGBA) *image.RGBA {
	out := image.NewRGBA(src.Bounds())
	copy(out.Pix, src.Pix)
	return out
}

// drawTurntableCard is the small progress card at the bottom of the window while recording.
func (a *App) drawTurntableCard(W, H float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	t := &a.tt
	prev := u.inModal
	u.inModal = true
	defer func() { u.inModal = prev }()
	w := u.dp(380)
	if w > W-u.dp(24) {
		w = W - u.dp(24)
	}
	h := u.dp(70)
	x, y := (W-w)/2, H-h-u.dp(statusBar)-u.dp(14)
	c.FillRoundRect(x-1, y+u.dp(2), w+2, h+2, u.dp(7), th.Shadow)
	c.FillRoundRect(x-1, y-1, w+2, h+2, u.dp(5), th.Seam)
	c.FillRoundRect(x, y, w, h, u.dp(4), th.Dialog)
	pad := u.dp(16)
	f, sf := u.F(6, 14), u.F(4, 12.5)
	done := 0
	if t.prog != nil {
		done = int(t.prog.Load())
	}
	k := float32(done) / float32(maxInt(t.n, 1))
	if k > 1 {
		k = 1
	}
	c.Text(f, "Recording the turntable", x+pad, y+pad+f.Ascent, th.Text)
	pct := itoa(int(k*100)) + "%"
	cancelW := u.dp(78)
	c.Text(sf, pct, x+w-pad-cancelW-u.dp(12)-sf.Width(pct), y+pad+f.Ascent, th.Muted)
	if u.Button("tt-cancel", x+w-pad-cancelW, y+u.dp(10), cancelW, u.dp(30), "Cancel", BtnOutlined, nil, true) {
		if t.stop != nil {
			t.stop.Store(true)
		}
		return
	}
	by := y + h - pad - u.dp(6)
	bw := w - 2*pad
	c.FillRoundRect(x+pad, by, bw, u.dp(6), u.dp(3), th.Stroke)
	if k > 0 {
		c.FillRoundRect(x+pad, by, bw*k, u.dp(6), u.dp(3), th.Accent)
	}
	u.Wake(0)
}

var _ *gfx.Face
