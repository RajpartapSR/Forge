package app

import (
	"strings"

	"forge/core"
	"forge/gfx"
)

// The Export Model chooser. The Export page has a single button; it opens this window, which explains the two file
// types, what each one keeps and leaves out, and lets the user pick one. Forge then opens the Save window.

type exportOption struct {
	id, title, ext, btn string
	icon                *gfx.Icon
	best                string
	notes               []string
	primary             bool
}

// openExportChooser asks which file type to write (after the checks that do not depend on the type).
func (a *App) openExportChooser() {
	if a.emptyMesh() {
		return
	}
	if f := a.exp.badNumber(); f != "" {
		a.showToast("Enter a number for "+f+" before exporting.", "", nil)
		return
	}
	a.expChoose = true
	a.expTab = 0
	a.UI.ScrollTo("exch", 0)
}

// ExportChooserOpen says whether the Export Model chooser is showing. The preview tests use it.
func (a *App) ExportChooserOpen() bool { return a.expChoose }

// picOptions are the two cards of the Picture & Turntable tab.
func (a *App) picOptions() []exportOption {
	flat := "Only the model is drawn: no grid, axes, vertex squares, selection, labels or panels."
	pic := exportOption{
		id: "ex-pic", title: "Picture", ext: ".png", btn: "Set Up Picture...", icon: IconEye, primary: true,
		best: "Showing the model to someone, or putting it in a document or a post. It is drawn on its own, from the angle you pick, as sharp as the size you choose.",
		notes: []string{
			flat,
			"Choose the angle, shape, size and background in the next window. A transparent background keeps the edges smooth on any page color.",
		},
	}
	gifc := exportOption{
		id: "ex-gif", title: "Turntable", ext: ".gif", btn: "Set Up Turntable...", icon: IconEye,
		best: "A short animation of the model turning once, which loops. Most chat tools and web pages play it without any extra software.",
		notes: []string{
			flat + " It turns about its upright axis.",
			"A GIF holds at most 256 colors, so shading and textures look a little rougher than in a picture. Longer turns and larger sizes make bigger files.",
		},
	}
	if a.M.HasTextures() {
		pic.notes[0] = flat + " Textures are shown."
	}
	return []exportOption{pic, gifc}
}

// projectOptions is the one card of the Project tab.
func (a *App) projectOptions() []exportOption {
	return []exportOption{{
		id: "ex-forge", title: "Forge Project", ext: core.ProjectExt, btn: "Save Project...", icon: IconLayers, primary: true,
		best: "Keeping your work exactly as it is: to open it in Forge later, to hand it to someone who uses Forge, or to keep a copy of everything at one moment.",
		notes: []string{
			"It keeps vertices and faces, colors, textures and UV layout, snapshots, the animation, parts, reference pictures with where each one sits, and the export names.",
			"Only Forge opens a project. To use the model in another program, export an XML or an OBJ as well. Undo steps are not kept.",
		},
	}}
}

// Tabs of the chooser, in the order they are shown.
const (
	expTabModel = iota
	expTabPicture
	expTabProject
)

// otherOptions are the mesh formats besides XML and OBJ; they follow those two on the Model Files tab.
func (a *App) otherOptions() []exportOption {
	tex := a.M.HasTextures()
	shape := "Only the shape is saved: vertices and faces. Colors, textures and UV layout are left out."
	stl := exportOption{
		id: "ex-stl", title: "STL", ext: ".stl", btn: "Save as STL...", icon: IconObj, primary: true,
		best: "3D printing and slicer programs. It is the most widely read mesh file there is.",
		notes: []string{
			shape,
			"STL has no units: most programs read one unit as a millimeter. Use Scale if the size is off.",
		},
	}
	ply := exportOption{
		id: "ex-ply", title: "PLY", ext: ".ply", btn: "Save as PLY...", icon: IconObj,
		best:  "Scanning and research tools such as MeshLab and CloudCompare.",
		notes: []string{shape, "Saved as a binary file, which keeps the numbers exact and the file small."},
	}
	off := exportOption{
		id: "ex-off", title: "OFF", ext: ".off", btn: "Save as OFF...", icon: IconObj,
		best:  "A very simple text file for teaching and research. You can read it in any text editor.",
		notes: []string{shape, "Large models make large text files. PLY or STL is smaller for those."},
	}
	gltf := exportOption{
		id: "ex-gltf", title: "glTF", ext: ".gltf", btn: "Save as glTF...", icon: IconObj,
		best: "Web viewers and modern 3D tools. The pictures are inside the one file.",
		notes: []string{
			"Keeps vertices, faces, UV coordinates and textures. It is a text file, so it is larger than a GLB.",
			"glTF points up along Y, so Forge turns the model to keep its up direction. Nothing is mirrored.",
		},
	}
	glb := exportOption{
		id: "ex-glb", title: "GLB", ext: ".glb", btn: "Save as GLB...", icon: IconObj,
		best: "The same content as glTF packed into one small binary file. A good choice for sharing and viewing.",
		notes: []string{
			"Keeps vertices, faces, UV coordinates and textures.",
			"glTF points up along Y, so Forge turns the model to keep its up direction. Nothing is mirrored.",
		},
	}
	if !tex {
		gltf.notes[0] = "Keeps vertices, faces and UV coordinates, and textures when the model has them. It is a text file, so it is larger than a GLB."
		glb.notes[0] = "Keeps vertices, faces and UV coordinates, and textures when the model has them."
	}
	return []exportOption{stl, ply, off, gltf, glb}
}

func (a *App) exportOptions() []exportOption {
	if a.expTab == expTabPicture {
		return a.picOptions()
	}
	if a.expTab == expTabProject {
		return a.projectOptions()
	}
	tex, dbl := a.M.HasTextures(), a.exp.doubled
	xml := exportOption{
		id: "ex-xml", title: "Scene XML", ext: ".xml", btn: "Save as XML...", icon: IconXml, primary: true,
		best: "Carrying your model on to tools that read this scene format. Your vertex and face names and the reference nodes are written into the file.",
		notes: []string{
			"Only vertices and faces are saved. Textures, UV layout and colors are left out.",
			"The names and reference nodes under Names & Reference Nodes go into the file, so check them first.",
		},
	}
	if tex {
		xml.notes[0] = "Only vertices and faces are saved. This model has textures, and they will not be in the file."
	}
	if dbl {
		xml.notes = append(xml.notes, "Doubled mesh is on, so every vertex and face is written twice.")
	}
	obj := exportOption{
		id: "ex-obj", title: "Mesh OBJ", ext: ".obj", btn: "Save as OBJ...", icon: IconObj,
		best: "Sharing with other 3D programs. UV coordinates and textures are included.",
		notes: []string{
			"Vertex and face names, reference nodes and Doubled mesh are not part of an OBJ file.",
			"With textures, Forge also saves a .mtl file and the pictures next to the OBJ. Keep them together in one folder.",
		},
	}
	if tex {
		obj.notes[1] = "This model has textures: Forge also saves a .mtl file and the pictures next to the OBJ. Keep them together in one folder."
	}
	if dbl {
		obj.notes[0] = "Vertex and face names and reference nodes are not part of an OBJ file, and Doubled mesh is ignored."
	}
	return append(append([]exportOption{xml, obj}, a.otherOptions()...), a.pluginExportOptions()...)
}

func (a *App) drawExportChooser(W, H float32) {
	if !a.expChoose {
		return
	}
	u, c, th, in := a.UI, a.UI.C, a.UI.Th, a.UI.In
	u.inModal = true
	defer func() { u.inModal = false }()
	a.popScrim(W, H, a.popK("choose"))

	dw := u.dp(800)
	if dw > W-u.dp(24) {
		dw = W - u.dp(24)
	}
	pad := u.dp(22)
	iw := dw - 2*pad
	wide := iw >= u.dp(600)
	gap := u.dp(14)
	cpad := u.dp(16)
	var cardW, tw float32
	tf, mf, nf := u.F(6, 17), u.F(4, 13), u.F(4, 12.5)
	cf := u.F(7, 15.5)
	opts := a.exportOptions()
	btnH := u.dp(36)
	bullet := u.dp(14)

	cardH := func(o exportOption) float32 {
		h := cpad + u.dp(34) + u.dp(10)
		sl := u.F(6, 11.5)
		lh := sl.Ascent + sl.Descent
		h += lh + u.dp(4) + u.ParaHeight(mf, o.best, tw, 1.35) + u.dp(12)
		h += lh + u.dp(4)
		for _, n := range o.notes {
			h += u.ParaHeight(nf, n, tw-bullet, 1.35) + u.dp(6)
		}
		return h + u.dp(8) + btnH + cpad
	}
	cols := 1
	if wide {
		cols = 2
	}
	rows := (len(opts) + cols - 1) / cols
	var ch, bodyH float32
	// layout sizes the cards for a body bw wide (the cards are narrower when a scroll bar needs its own strip)
	layout := func(bw float32) {
		cardW = bw
		if wide {
			cardW = (bw - gap) / 2
		}
		tw = cardW - 2*cpad
		ch = 0
		for _, o := range opts {
			if h := cardH(o); h > ch {
				ch = h
			}
		}
		bodyH = float32(rows)*ch + float32(rows-1)*gap
	}
	layout(iw)

	sub := "Choose the file type to save. Forge then opens the Save window, where you pick the name and the folder."
	switch a.expTab {
	case expTabPicture:
		sub = "A picture or a turning animation of the model alone. You set it up first, then pick the name and the folder."
	case expTabProject:
		sub = "The whole model in one file that only Forge opens. Forge then opens the Save window, where you pick the name and the folder."
	}
	subH := u.ParaHeight(mf, sub, iw-u.dp(44+14), 1.3)
	headH := u.dp(44)
	if h := tf.Ascent + tf.Descent + u.dp(4) + subH; h > headH {
		headH = h
	}
	note := "Location, Scale and the flip buttons apply to every file type."
	if a.expTab == expTabPicture {
		note = "Pictures show the model as it is now, without the Location, Scale and flip settings. No watermark is added."
	} else if a.expTab == expTabProject {
		note = "A project holds the model as it is now. Location, Scale, the flip buttons and the watermark are export settings, so they are not part of it."
	} else if t := a.markText(); t != "" {
		where := "at the top"
		if a.S.Mark.Bottom {
			where = "at the top and the bottom"
		}
		note += " Watermark " + where + ": \"" + t + "\" (change it in File > Watermark)."
	} else {
		note += " No watermark will be written (File > Watermark)."
	}
	note += " Nothing is sent anywhere: Export only writes the file you choose."
	noteH := u.ParaHeight(nf, note, iw, 1.35)
	footH := noteH + u.dp(12) + u.dp(34)

	avail := H - u.dp(24)
	tabH := u.dp(36)
	fixed := pad + headH + u.dp(14) + tabH + u.dp(14) + u.dp(12) + footH + pad
	dh := fixed + bodyH
	scroll := false
	if dh > avail {
		dh = avail
		scroll = true
		layout(iw - u.dp(14)) // the scroll bar gets a strip of its own, so it never sits on a card
	}
	bodyVis := dh - fixed
	dx, dy := (W-dw)/2, (H-dh)/2
	fx := a.popBegin("choose", dx, dy, dw, dh)
	c.FillRoundRect(dx-2, dy, dw+4, dh+6, u.dp(8), th.Shadow)
	c.FillRoundRect(dx, dy, dw, dh, u.dp(6), th.Seam)
	c.FillRoundRect(dx+1, dy+1, dw-2, dh-2, u.dp(5), th.Dialog)
	c.PushClip(imageRect(dx, dy, dw, dh))

	y := dy + pad
	u.Tile(dx+pad, y, u.dp(44), IconExport, false)
	tx := dx + pad + u.dp(44) + u.dp(14)
	c.Text(tf, "Export Model", tx, y+tf.Ascent, th.Text)
	u.Para(mf, sub, tx, y+tf.Ascent+tf.Descent+u.dp(4), iw-u.dp(44+14), th.Muted, 1.3)
	y += headH + u.dp(14)
	if i := a.ttChoices("ex-tab", dx+pad, y, iw, []string{"Model Files", "Picture & Turntable", "Forge Project"}, a.expTab, nil); i >= 0 && i != a.expTab {
		a.expTab = i
		u.ScrollTo("exch", 0)
	}
	y += tabH + u.dp(14)

	// the two file types
	var off float32
	by := y
	if scroll {
		// the wheel scrolls the list from anywhere in the window, not only from over the cards
		if st := u.scrolls["exch"]; st != nil && u.In.Wheel != 0 && u.Over(dx, dy, dw, dh) {
			st.y -= u.In.Wheel * u.dp(64)
			u.In.Wheel = 0
		}
		off = u.BeginScroll("exch", dx+pad, by, iw, bodyVis)
	}
	pick := -1
	card := func(i int, o exportOption, x, y float32) {
		hover, down, clicked := u.behave(o.id, x, y, cardW, ch, true)
		edge, fill := th.Stroke, th.Card
		if hover || down {
			edge, fill = th.Accent, th.Card.Mix(th.Row, 0.4)
		}
		c.FillRoundRect(x, y, cardW, ch, u.dp(4), edge)
		c.FillRoundRect(x+1.5, y+1.5, cardW-3, ch-3, u.dp(3), fill)
		cx, yy := x+cpad, y+cpad
		u.Tile(cx, yy, u.dp(34), o.icon, false)
		c.Text(cf, o.title, cx+u.dp(34)+u.dp(12), yy+u.dp(17)+(cf.Ascent-cf.Descent)/2, th.Text)
		chip := u.F(5, 12)
		cw := chip.Width(o.ext) + u.dp(16)
		chh := u.dp(22)
		u.tagFill(chip, o.ext, x+cardW-cpad-cw, yy+u.dp(6), cw, chh)
		yy += u.dp(34) + u.dp(10)
		yy += u.SectionLabel("Best for", cx, yy) + u.dp(4)
		yy += u.Para(mf, o.best, cx, yy, tw, th.Body, 1.35) + u.dp(12)
		yy += u.SectionLabel("Keep in mind", cx, yy) + u.dp(4)
		for _, n := range o.notes {
			c.FillCircle(cx+u.dp(4), yy+nf.Ascent*0.55, u.dp(2), th.Muted)
			yy += u.Para(nf, n, cx+bullet, yy, tw-bullet, th.Muted, 1.35) + u.dp(6)
		}
		// the button is drawn here and clicked through the whole card
		bx, bw, bby := cx, tw, y+ch-cpad-btnH
		bg, fg := th.Row, th.Text
		if o.primary {
			bg, fg = th.Accent, th.OnAccent
			if down {
				bg = th.AccentPressed
			} else if hover {
				bg = th.Accent.Mix(white, 0.12)
			}
			c.FillRoundRect(bx, bby, bw, btnH, u.dp(4), bg)
		} else {
			if down {
				bg, fg = th.Accent, th.OnAccent
			} else if hover {
				bg = th.RowPressed
			}
			c.FillRoundRect(bx, bby, bw, btnH, u.dp(4), th.Stroke)
			c.FillRoundRect(bx+1, bby+1, bw-2, btnH-2, u.dp(3), bg)
		}
		bf := u.F(5, 14)
		is := u.dp(18)
		lw := bf.Width(o.btn) + is + u.dp(8)
		sx := bx + (bw-lw)/2
		c.DrawIcon(o.icon, sx, bby+(btnH-is)/2, is, fg)
		c.Text(bf, o.btn, sx+is+u.dp(8), bby+btnH/2+(bf.Ascent-bf.Descent)/2, fg)
		if clicked {
			pick = i
		}
	}
	for i, o := range opts {
		x := dx + pad + float32(i%cols)*(cardW+gap)
		yy := by - off + float32(i/cols)*(ch+gap)
		card(i, o, x, yy)
	}
	if scroll {
		u.EndScroll("exch", dx+pad, by, iw, bodyVis, bodyH+u.dp(6)) // a little room under the last card
	}
	y = by + bodyVis + u.dp(12)

	u.Para(nf, note, dx+pad, y, iw, th.Muted, 1.35)
	y += noteH + u.dp(12)
	bf := u.F(5, 13.5)
	cw := bf.Width("Cancel") + u.dp(32)
	cancel := u.Button("ex-cancel", dx+dw-pad-cw, y, cw, u.dp(34), "Cancel", BtnText, nil, true)
	for _, k := range in.Keys {
		if k.Key == KeyEscape {
			cancel = true
		}
	}
	c.PopClip()
	a.popEnd(fx)
	switch {
	case pick >= 0:
		a.expChoose = false
		switch {
		case a.expTab == expTabPicture:
			a.openPictureOptions(pick)
		case a.expTab == expTabProject:
			a.exportProject()
		case opts[pick].id == "ex-xml":
			a.exportXML()
		case opts[pick].id == "ex-obj":
			a.exportOBJ()
		case strings.HasPrefix(opts[pick].id, "ex-pl-"):
			a.exportPluginFormat(opts[pick].id)
		default:
			a.exportMesh(opts[pick].ext)
		}
	case cancel:
		a.expChoose = false
	}
}
