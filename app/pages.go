package app

import (
	"forge/gfx"
)

// ---------------------------------------------------------------- block documents

type blkKind int

const (
	bSection  blkKind = iota // heading label
	bIntro                   // text under a heading, outside any card
	bText                    // paragraph inside a card
	bBullet                  // bullet inside a card
	bStep                    // numbered step inside a card
	bFeature                 // own card: title, description, why it matters
	bVersion                 // own card start: version title and badge
	bCardHead                // card start: a heading, followed by text and bullets
	bSmall                   // small print inside a card (license texts)
)

type blk struct {
	kind blkKind
	a, b string
	c    string
}

func sec(s string) blk        { return blk{kind: bSection, a: s} }
func intro(s string) blk      { return blk{kind: bIntro, a: s} }
func txt(s string) blk        { return blk{kind: bText, a: s} }
func bul(s string) blk        { return blk{kind: bBullet, a: s} }
func step(n, s string) blk    { return blk{kind: bStep, a: n, b: s} }
func feat(t, d, w string) blk { return blk{kind: bFeature, a: t, b: d, c: w} }
func ver(v, badge string) blk { return blk{kind: bVersion, a: v, b: badge} }

// cardPad is the inner padding of a document card.
const cardPad = 18

// blockHeight returns the height of one block inside a card of inner width w.
func (a *App) blockHeight(b blk, w float32) float32 {
	u := a.UI
	switch b.kind {
	case bText:
		return u.ParaHeight(u.F(4, 14), b.a, w, 1.45) + u.dp(10)
	case bBullet:
		return u.ParaHeight(u.F(4, 14), b.a, w-u.dp(18), 1.45) + u.dp(8)
	case bStep:
		return u.ParaHeight(u.F(4, 14), b.b, w-u.dp(40), 1.45) + u.dp(12)
	case bFeature:
		tf := u.F(6, 15.5)
		h := tf.Ascent + tf.Descent + u.dp(6)
		h += u.ParaHeight(u.F(4, 14), b.b, w, 1.45)
		if b.c != "" {
			h += u.dp(10) + u.ParaHeight(u.F(4, 13.5), "Why it matters: "+b.c, w, 1.45)
		}
		return h
	case bVersion:
		tf := u.F(7, 17)
		return tf.Ascent + tf.Descent + u.dp(10)
	case bCardHead:
		tf := u.F(7, 17)
		return tf.Ascent + tf.Descent + u.dp(10)
	case bSmall:
		return u.ParaHeight(u.F(4, 12.5), b.a, w, 1.4) + u.dp(8)
	}
	return 0
}

func (a *App) drawBlock(b blk, x, y, w float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	body := u.F(4, 14)
	switch b.kind {
	case bText:
		u.Para(body, b.a, x, y, w, th.Body, 1.45)
	case bBullet:
		c.FillCircle(x+u.dp(4), y+(body.Ascent+body.Descent)*1.45/2, u.dp(2.5), th.Accent)
		u.Para(body, b.a, x+u.dp(18), y, w-u.dp(18), th.Body, 1.45)
	case bStep:
		d := u.dp(24)
		c.FillCircle(x+d/2, y+d/2+u.dp(1), d/2, th.PillBg)
		nf := u.F(7, 13)
		c.Text(nf, b.a, x+(d-nf.Width(b.a))/2, y+u.dp(1)+d/2+(nf.Ascent-nf.Descent)/2, th.PillText)
		u.Para(body, b.b, x+u.dp(40), y, w-u.dp(40), th.Body, 1.45)
	case bFeature:
		tf := u.F(6, 15.5)
		u.Text(tf, b.a, x, y+tf.Ascent, th.Text)
		y += tf.Ascent + tf.Descent + u.dp(6)
		y += u.Para(body, b.b, x, y, w, th.Body, 1.45)
		if b.c != "" {
			y += u.dp(10)
			wf := u.F(4, 13.5)
			lines := u.Lines(wf, "Why it matters: "+b.c, w)
			lh := (wf.Ascent + wf.Descent) * 1.45
			for i, ln := range lines {
				bx := y + float32(i)*lh + wf.Ascent + (lh-(wf.Ascent+wf.Descent))/2
				if i == 0 {
					lead := "Why it matters:"
					c.Text(u.F(6, 13.5), lead, x, bx, th.PillText)
					c.Text(wf, ln[len(lead):], x+u.F(6, 13.5).Width(lead), bx, th.Muted)
				} else {
					c.Text(wf, ln, x, bx, th.Muted)
				}
			}
		}
	case bCardHead:
		tf := u.F(7, 17)
		c.Text(tf, b.a, x, y+tf.Ascent, th.Text)
	case bSmall:
		u.Para(u.F(4, 12.5), b.a, x, y, w, th.Muted, 1.4)
	case bVersion:
		tf := u.F(7, 17)
		c.Text(tf, b.a, x, y+tf.Ascent, th.Text)
		if b.b != "" {
			bf := u.F(7, 11)
			bw := bf.Width(b.b) + u.dp(16)
			bx := x + tf.Width(b.a) + u.dp(12)
			c.FillRoundRect(bx, y+u.dp(1), bw, tf.Ascent+tf.Descent-u.dp(2), (tf.Ascent+tf.Descent-u.dp(2))/2, th.Accent)
			c.Text(bf, b.b, bx+u.dp(8), y+u.dp(1)+(tf.Ascent+tf.Descent-u.dp(2))/2+(bf.Ascent-bf.Descent)/2, th.OnAccent)
		}
	}
}

// docHead is a heading of a document page and where it sits in the scrolled content.
type docHead struct {
	label string
	y     float32
}

// drawDoc lays out a titled page made of cards inside a scroll area. A wide page (the legal documents) uses most of
// the window: a contents column on the left in a wide window, and a wide reading column next to it.
func (a *App) drawDoc(cx, cy, cw, ch float32, title, subtitle string, blocks []blk, wide bool) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	margin, colMax, top := u.dp(28), u.dp(760), u.dp(28)
	railW := float32(0)
	if wide {
		margin, colMax, top = u.dp(24), u.dp(1120), u.dp(20)
		if cw >= u.dp(900) {
			railW = cw * 0.23
			if railW < u.dp(200) {
				railW = u.dp(200)
			}
			if railW > u.dp(300) {
				railW = u.dp(300)
			}
		}
	}
	rx, rw := cx+railW, cw-railW
	colW := rw - 2*margin
	if colW > colMax {
		colW = colMax
	}
	x := rx + (rw-colW)/2
	iw := colW - 2*u.dp(cardPad)
	off := u.BeginScroll("info", rx, cy, rw, ch)
	y := cy + top - off
	start := y
	var heads []docHead
	hf := u.F(7, 26)
	u.Text(hf, title, x, y+hf.Ascent, th.Text) // the page's own heading
	y += hf.Ascent + hf.Descent + u.dp(4)
	sf := u.F(4, 14.5)
	u.Text(sf, subtitle, x, y+sf.Ascent, th.Muted)
	y += sf.Ascent + sf.Descent + u.dp(14)

	i := 0
	for i < len(blocks) {
		b := blocks[i]
		switch b.kind {
		case bSection:
			y += u.dp(10)
			open := a.panelState("doc-"+title+"-"+b.a, true)
			y += u.PanelHeader("dh-"+title+"-"+b.a, x, y, colW, b.a, open) + u.dp(8)
			i++
			if !*open { // a collapsed section hides everything up to the next heading
				for i < len(blocks) && blocks[i].kind != bSection {
					i++
				}
			}
		case bIntro:
			y += u.Para(u.F(4, 14), b.a, x, y, colW, th.Muted, 1.45) + u.dp(10)
			i++
		default:
			// a card made of this block and the following ones of the same family
			j := i + 1
			if b.kind != bFeature && b.kind != bVersion {
				for j < len(blocks) && (blocks[j].kind == bText || blocks[j].kind == bBullet || blocks[j].kind == bStep || blocks[j].kind == bSmall) {
					j++
				}
			} else if b.kind == bVersion {
				for j < len(blocks) && blocks[j].kind == bBullet {
					j++
				}
			}
			h := u.dp(2 * cardPad)
			for k := i; k < j; k++ {
				h += a.blockHeight(blocks[k], iw)
			}
			if wide && b.kind != bFeature && b.kind != bVersion {
				h -= u.dp(8) // the last paragraph's own spacing would make the bottom gap larger than the top
			}
			if b.kind == bCardHead {
				heads = append(heads, docHead{b.a, y - start})
			}
			u.Card(x, y, colW, h)
			yy := y + u.dp(cardPad)
			for k := i; k < j; k++ {
				a.drawBlock(blocks[k], x+u.dp(cardPad), yy, iw)
				yy += a.blockHeight(blocks[k], iw)
			}
			y += h + u.dp(12)
			i = j
		}
	}
	if title == "Privacy Policy" || title == "Terms of Use" || title == "Open-Source Notices" || title == "License & Branding" {
		y += a.drawDevByFooter(x, y, colW)
	}
	total := y - start + top + u.dp(30)
	u.EndScroll("info", rx, cy, rw, ch, total)

	if railW > 0 && len(heads) > 1 {
		a.drawDocRail(cx, cy, railW, ch, heads, top, off, off >= total-ch-u.dp(4))
	} else if railW > 0 {
		c.FillRectF(cx+railW-1, cy, 1, ch, th.Seam)
	}
}

// drawDevByFooter closes a legal page with who made Forge: the studio's line and one sentence saying it is the work of
// one developer. It returns its height.
func (a *App) drawDevByFooter(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	y0 := y
	y += u.dp(14)
	u.C.FillRectF(x, y, w, 1, th.Stroke)
	y += u.dp(16)
	tile := u.dp(22)
	u.DrawDevBy(x+u.dp(6), y+tile/2, tile, false, 255)
	y += tile + u.dp(8)
	f := u.F(4, 12.5)
	y += u.Para(f, soloLine, x+u.dp(6), y, w-u.dp(12), th.Muted, 1.45)
	return y - y0 + u.dp(6)
}

// drawDocRail is the contents column of a wide document page: every heading, the one being read marked, and a click
// takes you to it.
func (a *App) drawDocRail(cx, cy, w, ch float32, heads []docHead, top, off float32, atEnd bool) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	c.FillRectF(cx, cy, w, ch, th.Bg)
	c.FillRectF(cx+w-1, cy, 1, ch, th.Seam)
	pad := u.dp(14)
	u.SectionLabel("Contents", cx+pad+u.dp(4), cy+u.dp(18))
	ty := cy + u.dp(44)
	cur := 0
	for i, h := range heads {
		if h.y+top-u.dp(60) <= off {
			cur = i
		}
	}
	if atEnd { // the last sections are too short to reach the top of the window: the end of the page is the last heading
		cur = len(heads) - 1
	}
	roff := u.BeginScroll("info-toc", cx, ty, w-1, cy+ch-ty)
	y := ty - roff
	f := u.F(5, 13)
	fb := u.F(6, 13)
	tw := w - u.dp(44)
	for i, h := range heads {
		face := f
		if i == cur {
			face = fb
		}
		rowH := u.dp(30)
		if face.Width(h.label) > tw { // a long heading takes a second line
			rowH = u.dp(14) + u.ParaHeight(face, h.label, tw, 1.25)
		}
		hover, down, clicked := u.behave("toc-"+itoa(i), cx+u.dp(8), y, w-u.dp(16)-1, rowH, true)
		col := th.Muted
		if i == cur {
			col = th.Text
			c.FillRoundRect(cx+u.dp(8), y, w-u.dp(16)-1, rowH, u.dp(4), th.Row)
		} else if hover || down {
			c.FillRoundRect(cx+u.dp(8), y, w-u.dp(16)-1, rowH, u.dp(4), th.Row.WithAlpha(0xa0))
			col = th.Text
		}
		if rowH > u.dp(30) {
			u.Para(face, h.label, cx+u.dp(20), y+(rowH-u.ParaHeight(face, h.label, tw, 1.25))/2, tw, col, 1.25)
		} else {
			c.Text(face, h.label, cx+u.dp(20), y+rowH/2+(face.Ascent-face.Descent)/2, col)
		}
		if clicked {
			u.ScrollTo("info", h.y+top-u.dp(12))
		}
		y += rowH
	}
	u.EndScroll("info-toc", cx, ty, w-1, cy+ch-ty, y+roff-ty+u.dp(10))
}

// ---------------------------------------------------------------- Change Logs

func (a *App) drawChanges(cx, cy, cw, ch float32) {
	a.drawChangeLog(cx, cy, cw, ch)
}

var changeBlocks = []blk{
	ver("Version 1.0", "Latest"),
	bul("Forge is now publicly available, with native support for Windows."),
	ver("Version 0.51", ""),
	bul("Home: the open model now has its own card, Current model, with a picture of it, its name, counts and size, and Continue editing, Export, Watermark and Delete All. The picture is a live view that starts in the front: drag to turn the model, scroll to zoom, drag with the right button to move it, double-click to come back to the front. It follows your edits. Recent Models sits in its own column beside it."),
	bul("Home: before a model is open there is a drop zone for .obj, .xml and .forge files."),
	bul("Recent Models now remembers the fifteen latest models. Its cards are smaller, so four show at a time and you scroll for the rest. The suggestion to turn it on sits in the Recent Models column whether or not a model is open, and if you decline it the column shows your keyboard shortcuts, with a button to turn Recent models on later."),
	bul("Home: New Model and Import Model now live in the drop zone in the middle, so the Start card on the left only appears when there is a session to Continue."),
	ver("Version 0.50", ""),
	bul("The viewport tabs at the top (Vertices, Faces, UV, Paint and Export) now show only on the viewport screens. They no longer stay on Change Logs, the Manual Book and the other pages when a model is open."),
	bul("Switching between light and dark now fades quietly over the whole window, in the setup and everywhere else, instead of a circle growing from the click. Accent colors keep the circle, and it now also grows on Home when you pick one in Look & Feel."),
	ver("Version 0.49", ""),
	bul("The first-time setup is new and has five pages: Welcome, Make it yours, Your files, Notifications and All set. A list of the steps stands at the left (dots on small windows), every page after the first has a Back button, and you can click a step you have already passed to return to it."),
	bul("Make it yours is a new page: pick the theme (System, Light or Dark), the accent color from a row of swatches, and whether to use Recent models and transition animations. A small live picture of Home next to them shows your choices as you make them. This replaces the accent ball on the Welcome page."),
	bul("Changing the theme or the accent in the setup now repaints the window in a circle that grows from what you clicked, so the colors never pass through gray."),
	bul("Moving between setup pages no longer goes through a loading screen: the page you leave fades and slides away, and the next one arrives piece by piece. Going back does the same in the other direction."),
	bul("The last page shows a check mark that pops in and draws itself, with rings and sparks, and has two cards: New Model and Import Model. They, or Go to Home, open Home in a growing circle, and the model or the file window starts once Home is in place."),
	bul("Your files can open Forge's data folder, and Notifications shows what an export message looks like next to the test button."),
	bul("Every setup page fits the window at any size or display scale, from a small window up to a large screen, and stays below the title bar."),
	ver("Version 0.48", ""),
	bul("Accent color: choosing a new one now changes everything straight to that color. The old fade passed through gray on the way and looked like a flicker."),
	ver("Version 0.47", ""),
	bul("Home with little space now follows one order: Create a Model, Import a Model, Edit Modes, Statistics, Recent Models, Look & Feel, then Help & Community. On a roomy window Look & Feel and Help & Community show their contents right on the page; they fold into a button only when space is really short."),
	bul("Home: once a model is open, Create and Import are hidden and Look & Feel takes their place, with its options in view instead of behind a click. Delete All brings Create and Import back. Import Model stays in the File menu."),
	bul("The UI menu in the top bar is gone from Home, where Look & Feel already sits, and stays on the viewport and every other screen."),
	bul("Hover text now appears only after the pointer has rested on a button for 0.7 seconds, and it always shows in front of windows such as Look & Feel (it used to hide behind them)."),
	bul("Export: the Transform panel reminds you to double-check offset values, since a wrong number is easy to enter by accident."),
	bul("Fixed: releasing Shift a moment before the mouse button turned a Shift + click into a plain click and dropped the selection. It now counts as Shift + click."),
	ver("Version 0.46", ""),
	bul("Every link to another website now asks first. Send to Dev through Email, Reddit, Discord and the mail link now show an Open an external website? window, and the window carries the icon of the site the link goes to (Reddit, Discord or Gmail)."),
	bul("Home: Help & Community is always in view, with the Manual Book, What's new, Report a problem and the Discord Server one click away. Home no longer has a title bar of its own, so the cards get that room, and every card was fitted again from 560 by 420 up to the largest screens."),
	bul("Home: Export now opens the Export Model window right away instead of taking you to the Export tab."),
	bul("Explorer: Import with Forge imports the file as soon as Forge is ready. Forge also appears in Open with for .xml, .obj and .forge files, and on Windows 11 the classic Import with Forge entry is under Show more options."),
	bul("Recent Models: a model you imported or exported is listed only after you are done with it (Delete All, or replacing it with a new model), not while it is still open. The suggestion to turn Recent Models on now slides into place instead of appearing at once."),
	bul("Properties panel: it now opens and closes in sequence. Closing folds the sections away from the bottom up, narrows the panel and then fades the icons in; opening widens the panel and then brings the sections in from the top down."),
	ver("Version 0.45", ""),
	bul("New: the .forge project format. Save Forge Project (File menu) keeps everything about a model in one file: vertices, faces, colors, materials, texture maps, snapshots, animation, parts and reference pictures. Open it from Import Model, by dropping it on Forge or by double-clicking it in Explorer, and the model comes back exactly as you left it. .xml and .obj work as before."),
	bul("New: Help > File Formats lists every format Forge reads and writes, what each one keeps and which features use it. The same chapter is in the Manual Book."),
	bul("Explorer: right-click an .xml or .obj file and choose Import with Forge. Forge opens and imports the model at once. Installing adds the entry and uninstalling removes it."),
	bul("New safety check: before a very large model is imported, Forge estimates how heavy it is and, if it is likely to make Forge slow, tells you in a short notice. Choose Continue anyway or Go back. The check runs on your computer only and never stops the import from working."),
	bul("Home: every card is now only as tall as its content, with no empty space; items that are greyed out show no hover text and no tip repeats text that is already on screen."),
	bul("Home: Discord Server has its own entry in Help & Community with the Discord icon, apart from Report a problem. Opening it first tells you that it opens an external website and lets you Continue or Cancel. About Us shows the same link."),
	bul("The Properties panel now opens and closes smoothly instead of jumping."),
	bul("The thin line under the top bar is gone: with Transition Line off (the default) the top bar and the page below are seamless; the line only shows when the setting is on."),
	bul("Crash Reports: the button now reads Send to Dev through Email and fits its space."),
	ver("Version 0.44", ""),
	bul("New: Crash Reports, in the Help menu. If Forge runs into a problem it can recover from, it carries on and writes a short report on your computer. The page lists every report with the date and time down to the second; open one and it explains in plain words what happened, what it means for your work and what to do, never showing program code. Save report writes it to a text file, Send to Dev through Email opens a ready draft in your browser, and Delete, Delete all and Close tidy up. A report is also added if Forge was closed unexpectedly the time before."),
	bul("Crash reports never leave your computer by themselves: Forge does not connect to the internet. They hold no model data and no file names."),
	bul("Home: Recent Models takes only the room it needs. At first there is just the suggestion; as you import and export models the section grows to fit them, up to the ten latest. The Edit Mode and This Model cards use the room that is saved."),
	bul("Every window now opens and closes with its transition: the Health Check, Command Palette, Keyboard Shortcuts and Turntable windows gained their closing motion, the drop-down menus fade in, and messages slide up from the status bar and back down."),
	ver("Version 0.43", ""),
	bul("A new start screen, the Studio layout: Start (New Model, Import Model and, after a restart, Continue where you left off) on the left, Edit Mode with live vertex and face counts and This Model with statistics, Export, Watermark and Delete in the middle, and Recent Models below them. The tabs for Vertices, Faces, UV, Paint and Export and the UI menu no longer clutter Home; they appear in the editors, where you need them."),
	bul("Look & Feel on Home now holds every customization: Theme, Accent color, Recent models, Transition animations, Transition line, Keyboard shortcuts and the Properties panel width. Help & Community keeps Manual Book and What's new, and Report a problem shows the contacts: email, Reddit and Discord."),
	bul("Home fits every window size, down to about 560 by 420 points, with no scrolling. When space is short a card becomes a single button that opens the same options in a small window, and the strip at the top no longer mentions dragging files in."),
	bul("Continue where you left off has its own logic. Forge always opens on a new, empty start screen; your last session waits safely on disk. Continue brings it back on the editor you were in, with a loading screen made for it. New Model and Import Model replace the waiting session after a confirmation, and only then."),
	bul("The Properties panel opens and closes again: drag it narrower, or use the arrow in its header, and it shrinks to a thin column of icons; click an icon or the arrow to open it on that tab. Works in Vertices, Faces, UV, Paint and Export, and Forge remembers it."),
	ver("Version 0.42", ""),
	bul("The Properties panel is redesigned in Vertices, Faces, UV, Paint and Export. A rail of tab icons on its left edge groups the sections (for example Item, Tools, Parts, Material and Reference), a Search box at the top finds any section by name, and a hint bar at the bottom reminds you that Ctrl + click on a header folds the others."),
	bul("Section headers now work as small cards: a folded section still shows a summary (the id of the active vertex, how many parts, the reference picture) and Symmetry and Proportional Editing have a switch right in the header."),
	bul("Number boxes were redone: X, Y and Z sit in one joined block with a color bar for each axis, the brush Size, Hardness and Opacity are sliders you can drag or click to type in, and choices such as Flip axes, falloff and the symmetry axis are joined button rows. Active Vertex and Active Face gained a Frame button."),
	bul("The Properties panel opens a little wider to make room for the tab rail. Narrow it all the way and you still get only the header bars, as before."),
	ver("Version 0.41", ""),
	bul("Fixed the Orbit view drawing models wrongly while you turn them: the top or side of a cube could be covered by a face behind it, and notches or thin wedges appeared that came and went as you turned. Faces are now compared pixel by pixel, the same way Turntable GIFs were already drawn, so what is nearer always covers what is behind, at every angle and in every editor"),
	ver("Version 0.40", ""),
	bul("The Properties panel can be resized: drag its left edge to make it wider or narrower (double-click the edge to bring back the usual width). Make it narrow enough and only the section header bars stay, with everything else closed. Click a header to bring the panel back to its usual width with that section open. Forge remembers the width. Every editor uses it, and the labels and fields adapt to the width"),
	bul("On the Home screen with Recent models on, the Create and Import buttons now use the same icon tiles as the screen with Recent models off"),
	bul("Fixed the Orbit view sometimes misbehaving after a lot of fast turning: Forge now lets go of a held mouse button when Windows takes the mouse away from the window (another window, a dialog or the title bar) or when a button release gets lost, and a half-finished turn to an axis can no longer jump the camera later"),
	ver("Version 0.39", ""),
	bul("The Orbit camera now turns around the middle of the window instead of the center of the world, so a model you panned or zoomed to stays where you are looking while you turn it"),
	bul("The orientation widget in Orbit is clickable: click the end of an arm to look straight along that axis, with a short glide (it jumps when Transition Animations are off). Clicks on the widget no longer turn or pan the view by accident"),
	bul("New Mesh > Frame Selected zooms in on the selected vertices or faces, also in Orbit and Quad View"),
	bul("Clicking where two vertices overlap on screen, as in a cube seen from the front, now picks the vertex nearer to you. Faces work the same way in Top, Front and Side: the nearer face is picked, and between faces at the same depth the smaller one"),
	bul("You can zoom much further out, so very large models fit in the view, and the Orbit camera can look straight down or up"),
	ver("Version 0.38", ""),
	bul("Opening Forge with a model already in it now plays the same start-up animation: after the opening film a loading screen restores your work and hands over to Home with the same smooth transition"),
	bul("Fixed Show in folder doing nothing after a save: the button in the message could not be clicked whenever something was under it. It now works after every export (XML, OBJ, picture and turntable GIF), and if the file was moved Forge opens the folder it was in"),
	bul("Menu items that just open a window no longer show \"...\" (Mesh Health, Export, Watermark and Keyboard Shortcuts). It stays on the ones that ask you to pick a file"),
	bul("The panels on Home (Edit Mode, File, Statistics and Delete) are always open and no longer fold, so Home stays as designed"),
	ver("Version 0.37", ""),
	bul("Fill Holes is smarter: a rim is now closed with faces between its own vertices instead of a fan from a new vertex in the middle, so notched, curved and L-shaped holes are filled without spilling over the edges and without extra vertices. A rim that crosses itself still gets the center fan"),
	bul("Mesh Health now finds a closed shape that is entirely inside out, not only faces that disagree with their neighbors, and Fix turns it outward. When most faces of a closed shape point inward, the side the shape encloses decides, not a head count"),
	bul("Make Symmetric no longer leaves a gap at the seam: faces that cross the plane are cut along it, and the part on the kept side stays and is mirrored"),
	bul("Extrude no longer leaves a stray loose vertex behind in the middle of a patch of several faces"),
	bul("Subdivide and Split Edge cut a face that has two split edges along the shorter diagonal, so thin faces do not turn into slivers"),
	bul("Auto Unwrap no longer folds a few faces over their neighbors when the angle limit is set very wide: faces that turn away from their island are grouped into islands of their own"),
	bul("Merge by Distance is much faster on large models"),
	ver("Version 0.36", ""),
	bul("Pictures and the turntable moved into Export: choose Export Model, then the Picture & Turntable tab. They are gone from the File menu"),
	bul("Pictures and turntable GIFs now show the model alone. The grid, axes, vertex squares, selection, labels and panels are never drawn into them, whatever the editors show, and your view, zoom and selection are left untouched while they are made"),
	bul("New options for pictures: angle (Angled, Front, Back, Left, Right, Top), shape (Wide, Square, Tall), size (up to 1920 pixels) and background (theme color, white or transparent), with a live preview and smooth edges. The turntable gains tilt, shape and background choices and keeps working while it records"),
	bul("Fixed the whole window freezing after taking a model off the Recent Models list or using its show-in-folder button"),
	bul("A new transition dissolves the last setup scene into the start page, whose cards rise into place"),
	bul("The opening animation now ends cleanly: the logo opens up and dissolves where it was struck, instead of flying up to the title bar"),
	bul("A message from earlier no longer sits over the buttons of a window that opens"),
	ver("Version 0.35", ""),
	bul("New File > Export Turntable GIF...: records your model making one full turn and saves it as a looping animated GIF. Choose how long the turn takes (3, 5 or 8 seconds), the picture width (480, 720 or 1024) and the look (Clean, or As shown). The model stays centered and fully in frame during the whole turn, faces are depth-tested so nothing is drawn in the wrong order, and Esc or Cancel stops it and puts your view back as it was"),
	ver("Version 0.34", ""),
	bul("Redesigned start screen: Create a Model and Import an Existing Model are now two equal, roomy cards. When you turn on Recent Models, a section below them shows a card for each model you opened, with a small line-drawing preview, its name, its vertex and face counts and when you last opened it. Click a card to open it again, use the folder button to show the file, or the X to take it off the list"),
	bul("Recent Models is your choice: until you decide, a quiet suggestion under the two cards asks whether you want it (Turn on or No thanks), and with No thanks the start screen stays exactly as it was. Change your mind any time in UI > Recent Models. Turning it off forgets the list and its previews.. Delete All empties your mesh but keeps the list, so you can reopen your files from the start screen"),
	bul("New loading screens for Create, Import and Delete All: a larger, calmer layout with a progress ring around a drawing model, three checked steps, a progress bar and a tip. The version panel is hidden while a loading screen is showing"),
	ver("Version 0.33", ""),
	bul("New Keyboard Shortcuts window (Edit > Keyboard Shortcuts...): change the keys for the views (Top, Front, Side, Orbit), Clean View, Hide Selected, Hide Unselected, Reveal Hidden, Select Linked, Proportional Editing, enlarging a Quad View pane and the Command Palette. Use any letter or digit, with Ctrl or Shift if you like, or Tab. Forge refuses a key that is already taken, Reset puts one back and Reset All puts them all back. The menus show the keys you chose, and Forge remembers them"),
	ver("Version 0.32", ""),
	bul("New Measure panel in Vertices and Faces: pick two vertices for their distance (with a measuring line and the number drawn in the view while the panel is open), three for the angle at the active one, or faces for their area. It also shows the area of the whole mesh and, when the mesh is closed, its volume"),
	bul("New Edge Tools: Subdivide cuts faces into four (neighboring faces are cut to match, so no gaps open, and texture coordinates carry over), Split Edge puts a vertex in the middle of the edge between two selected vertices, and Fill Holes closes open rims, either the ones you select or every hole in the mesh. They are in the Edge Tools panel and the Mesh menu"),
	bul("New selection tools: Grow and Shrink add or remove a ring of neighbors, and Boundary selects the vertices on open edges. They are in the Selection panel and the Edit menu"),
	bul("New File > Export Image...: saves a picture of the Vertices or Faces viewport as a PNG. Turn on Clean View first for a picture of just the model"),
	ver("Version 0.31", ""),
	bul("New Snapshots (Edit > Save Snapshot, and a Snapshots panel in Vertices and Faces): save named checkpoints of your mesh that stay with the project. Compare shows a snapshot as a grey ghost behind the model with a count of what moved, was added or was removed, and Restore brings it back as one undo step. Forge also saves an automatic checkpoint every ten minutes while you work, keeping the last five"),
	bul("New Recent models list on the start screen and in File > Open Recent: reopen the last few files you imported in one click. Clear List removes it"),
	bul("New Quad View (the Quad View button in Vertices and Faces): see the Top, Front, Side and Orbit views together, each with its own zoom, all sharing one selection. Click a pane to work in it, press Tab to enlarge it and Tab again to go back"),
	ver("Version 0.30", ""),
	bul("New Mesh Health window (Mesh > Mesh Health): finds loose vertices, flat faces, repeated faces, vertices that sit on top of each other and, new, flipped faces that point the opposite way to their neighbors. Each kind has a Select button to show where the problems are and a Fix button, plus Fix All, and every fix can be undone in one step"),
	bul("New Symmetry mode (Mesh > Symmetry, and a Symmetry panel in Vertices and Faces): edit one side of the model and the other side follows, vertices on the mirror plane stay on it, and Delete takes both sides along. A dashed line shows the plane in the Top, Front and Side views. Keep low side / Keep high side rebuilds one half as the mirror image of the other"),
	bul("New Command Palette (Ctrl+K, or Edit > Command Palette): type a few letters to find any menu command, workspace or modelling tool and run it with Enter"),
	bul("Finding vertices that overlap is now much faster on large models"),
	ver("Version 0.29", ""),
	bul("Going between Home and any other section or page now plays a transition: Home zooms into the Help pages as well as the editor tabs, and zooms back out when you return"),
	bul("New in the UI menu: Transition Animations (On by default) switches off every popup and screen transition for slower computers or if you prefer less motion. Loading screens are not affected. Transition Line adds a thin accent-colored line along the top edge during a screen change; it is Off by default"),
	bul("The loading screens now end smoothly: the \"Opening ...\" page loader fades into its page, and after Create, Import and Delete All the menus, tabs and status bar fade in with the page instead of appearing all at once"),
	bul("A menu, toast or tooltip that was open when you changed screen no longer ghosts into the transition"),
	ver("Version 0.28", ""),
	bul("Every popup now opens and closes with a motion: the screen behind it dims smoothly while the window fades in and grows into place, and closing plays it backwards. It applies to the confirmation windows, the Watermark window and the Export Model window"),
	bul("When the opening film ends, Forge now passes to the start screen through a loading screen with progress and a check mark, and the Create and Import options then rise into place"),
	bul("Moving between Home and the sections has a transition: Vertices, Faces, UV, Paint and Export zoom in from Home, Home zooms back out, and moving from one section to another slides the new one in from the side of its tab, with a thin line of the accent color running along the top"),
	ver("Version 0.27", ""),
	bul("Exports carry no watermark unless you choose one. The watermark is off until you tick Add a watermark to exported files in File > Watermark"),
	bul("The Watermark window has a new option, Also add it at the bottom of the file, which writes the same line at the end of an XML or OBJ file as well as at the top"),
	bul("The Privacy Policy and Terms of Use pages use much more of the window: a wide reading column, and in a large window a Contents list on the left that jumps to each section and follows your reading"),
	bul("The Watermark window is larger, with bigger text, fields and buttons"),
	ver("Version 0.26", ""),
	bul("Importing a model now has its own loading screen: choose the file and Forge shows the progress while it reads it. Delete All also shows a few seconds of loading before the start screen returns"),
	bul("Creating a model, importing one and Delete All all end the same way: the spinner turns into a check mark, the loading card fades out and the next page rises smoothly into place"),
	bul("Export has a single Export Model button. It opens a window that explains the XML and OBJ file types, what each one keeps and what it leaves out, and lets you choose one; the Save window opens after that"),
	bul("New File > Watermark (also on Home): set the line written at the top of exported XML and OBJ files. Type your name for \"Made by your name\", tick Include Forge branding for \"Made by your name using Forge.\", or leave the watermark off"),
	bul("On the Welcome page the accent ball opens as soon as the pointer is on it and closes as soon as the pointer leaves; the waiting time is gone"),
	ver("Version 0.25", ""),
	bul("The accent ball on the Welcome page now opens and closes like a drop of water in liquid glass. Click it and the drop stretches out into the pill, with two small drops running ahead of it that join back into the body, and it settles with a little bounce; when it closes, the drops trail behind and are drawn back into the ball"),
	bul("The glass is drawn pixel by pixel: it frosts and gently bends what is behind it, has a bright rim and a soft gloss on the lit side, and a resting ball trembles slightly like a bead of water. It works in light and dark, and with any window size or display scale"),
	bul("You can click the drop again while it is still pulling back and it opens straight away; the swatches answer clicks as soon as the pill has nearly settled"),
	ver("Version 0.24", ""),
	bul("A proper start for Home: until you have a model, Home shows just two choices below the app information, Create a Model and Import an Existing Model. Create a Model runs a short loading screen and then opens the full Home; Import opens the file window, and a dropped file works too"),
	bul("Until then the title bar shows only UI and Help, and the File, Edit and Mesh menus, the Vertices, Faces, UV, Paint and Export tabs and the status bar stay out of the way, so the window is used for what matters. They all appear as soon as the model exists, and Forge remembers that you have started"),
	bul("Delete All now takes you back to that start screen, from any page, because there is nothing left to work on; Undo (Ctrl+Z, or the Undo button on the message) brings the model and the full Home back"),
	bul("The start screen follows the layout of the window: two cards side by side, or stacked in a narrow window, and it works in light and dark with every accent"),
	ver("Version 0.23", ""),
	bul("The accent choice on the Welcome page is now a small glowing rainbow ball. Click it and it grows into a pill with the accent swatches and the name of the one in use; when the pointer stays away from the pill for about two and a half seconds, it shrinks back into the ball"),
	bul("New purple accent: Amethyst Eclipse, deep and regal. It joins Emberforge, Azure Tempest, Crimson Cinder, Ashen Steel, Orchid Flare and Emerald Pulse, with text that stays readable on both themes"),
	bul("Moving from one setup step to the next is smoother: the loading screen fades in and out, and then the page arrives piece by piece, with the icon popping in, a soft ripple and the cards rising into place one after another"),
	bul("Every setup page now fits in the window without scrolling. Forge picks the roomiest layout that fits your display, tightening spacing and sizes on small windows and low screens, and it follows the window as you resize it"),
	ver("Version 0.22", ""),
	bul("One title bar: the Forge mark and name, the menus, the workspace tabs and the window's Minimize, Maximize and Close buttons now share the same strip at the top, painted in the colors of the page below it on both themes. Drag its free part to move the window, double-click it to maximize or restore. The installer has the same bar"),
	bul("The Welcome pages and the opening film keep the mark, the name and the window buttons, so the window can be moved, minimized or closed at any moment"),
	bul("Fixed: in the Top, Front and Side views, the Color and Textured display modes could show the far side of a model instead of the side facing you. They now always show the nearest face, with the picture's true colors"),
	ver("Version 0.21", ""),
	bul("New UI menu between Mesh and Help, with Theme and Accent Color. Click Theme to choose Light, Dark or System Settings, or Accent Color to choose one of the accents. Each item shows the choice in use (for example Dark, or Emberforge), and its list opens only when you click it, so the menu stays short"),
	bul("The menu stays open while you choose, so you can try several accents and compare; the colors still blend smoothly and your choices are remembered"),
	bul("The Accent Color panel is gone from Home: the Welcome page and the UI menu now hold the choice, and Home is back to its simple layout"),
	ver("Version 0.20", ""),
	bul("Choose your accent color: Emberforge (the Forge signature), Azure Tempest, Crimson Cinder, Ashen Steel, Orchid Flare or Emerald Pulse. Pick it on the Welcome page, and change it any time from the UI menu"),
	bul("The whole app follows the accent: buttons, tabs, switches, sliders, highlights and the selection in the viewports, as well as the Welcome pages, their corner shapes and embers. The colors blend smoothly when you switch, and your choice is remembered"),
	bul("The logo and the start-up film keep the signature orange"),
	ver("Version 0.19", ""),
	bul("New look for the Welcome, Your files and Notifications pages: a warm page with rounded cards and soft shadows, a large title, an orange gradient button and the logo in a soft glow. The dark theme gets the same layout in warm charcoal"),
	bul("Curved orange shapes in the top left and bottom right corners, with a few embers rising between them. They grow in as soon as the opening film ends, keep moving through every setup page and the loading screens, and shrink away when you arrive on Home"),
	bul("The main button has a sheen that sweeps across it now and then; the logo glow breathes slowly"),
	ver("Version 0.18", ""),
	bul("Delete All now also clears your reference pictures"),
	ver("Version 0.17", ""),
	bul("New ember-orange accent: active buttons, tabs, switches, sliders and highlights are now orange, with dark text on top of it so they stay easy to read"),
	bul("Guides drawn in the viewport (the selection box, snap points and the proportional-editing ring) stay a cool steel blue, so they never blend with orange selections; Manual Book notes are blue and cautions are red"),
	bul("The Manual Book explains what the colors mean and how the icon follows Windows (chapter 2)"),
	ver("Version 0.16", ""),
	bul("The program and installer icons follow the Windows settings: they change with the dark or light mode and switch to single-color versions in High Contrast themes"),
	ver("Version 0.15", ""),
	bul("New Clean View, on the Vertices, Faces and Paint tabs: press C, click Clean in the header, or use Mesh > Clean View to hide vertices, triangle lines, the grid, axes, orientation gizmo and side panel, so only the shaded or painted model is shown"),
	bul("Editing is paused while Clean View is on, so nothing can be moved or deleted by accident; you can still zoom, pan, turn the camera and, on the Paint tab, paint"),
	bul("The Clean button always shows its name in the Vertices, Faces and Paint headers, even when the other tools are reduced to icons"),
	bul("Tooltips now appear above every panel instead of hiding behind the Properties panel"),
	bul("The chapter list beside the Manual Book and the version list beside the Change Logs scroll freely; they no longer jump back to the page being read"),
	ver("Version 0.14", ""),
	bul("The Change Logs and the Manual Book now use the whole window: wider pages, larger text and more space between sections"),
	bul("A list of versions sits beside the Change Logs, and a list of chapters beside the Manual Book; click one to jump there, and the one you are reading stays highlighted"),
	bul("Screenshots in the Manual Book are larger and easier to read, while paragraphs keep a comfortable line length"),
	ver("Version 0.13", ""),
	bul("One Import Model option, in the File menu and on Home, now opens both .xml scene files and .obj meshes; Forge tells them apart by their ending"),
	ver("Version 0.12", ""),
	bul("Vertices, Faces and Paint now zoom in as far as the Export preview (scale 400, up from 14), and the grid lines follow the zoom"),
	bul("Delete All can now be undone when the model held only pictures"),
	bul("Long slanting lines are drawn much faster, which makes the UV tab smooth on meshes with thousands of faces"),
	bul("Mesh > Frame All now also frames the UV and Paint tabs, and the Paint tab no longer changes the display mode of the other tabs"),
	ver("Version 0.11", ""),
	bul("New Paint tab: paint straight on the model in any view. The brush is a circle on the screen and strokes run on across the edges between faces, without leaking through to the far side"),
	bul("Brush, Eraser, Pick and Fill, the Paint panel and the Picture panel are shared with the UV page, and every stroke is one undo step"),
	bul("Soft edges of a picture, and faded eraser strokes, now blend smoothly in the views instead of showing hard edges"),
	bul("The UV page shows a checker behind the picture so see-through parts can be told from dark ones"),
	bul("The Manual Book has a section on painting on the model"),
	ver("Version 0.10", ""),
	bul("Paint straight onto a picture in the UV page, with Brush, Eraser, Pick and Fill, a color code and swatches, and size, hardness and opacity; each stroke is one undo step"),
	bul("A Picture panel changes the whole picture: brightness, contrast, saturation and hue, flips and quarter turns, resize, Make Tileable, New Blank, Fill All and Save Picture as PNG"),
	bul("A part's faces can be chosen on the UV page and given a picture of their own"),
	bul("The Manual Book describes painting and the Picture panel"),
	ver("Version 0.9", ""),
	bul("New UV page: see the picture with every face's coordinates drawn over it, select corners or whole faces and drag them, nudge them with the arrow keys, and select a whole island with L"),
	bul("Project from the shape: Planar (Top, Front or Side), Box, Cylinder and Sphere, with a choice to keep proportions or fill the picture"),
	bul("Auto Unwrap cuts the faces into islands and packs them into the picture without overlapping"),
	bul("Move, Scale, Rotate, Flip U, Flip V and Fit to Picture for the coordinates"),
	bul("Add Picture and Use on Faces in the Material panel put any PNG, JPG or GIF on a mesh that had none"),
	bul("A new chapter in the Manual Book describes the whole flow"),
	ver("Version 0.8", ""),
	bul("Textured models: OBJ files that come with texture coordinates, a .mtl file and pictures (PNG, JPG or GIF) now keep them"),
	bul("Solid, Color and Textured display modes in the Vertices and Faces editors, in every view"),
	bul("A Material panel shows each picture, and lets you replace or remove it; a picture that was not found shows a checker pattern until you replace it"),
	bul("Texture coordinates follow every edit: flips, mirrors, duplicates, extrudes, merges and Undo"),
	bul("Export OBJ writes the .mtl file and the pictures next to the OBJ"),
	ver("Version 0.7", ""),
	bul("New Orbit view: turn the mesh to any angle with the middle or right mouse button"),
	bul("Hide / Reveal and Select Linked, in the Edit menu and on the H, Shift+H, Ctrl+H and L keys"),
	bul("Parts: name groups of vertices, then select, hide or show each one with a click"),
	bul("Mesh Snap: drag a vertex onto another vertex or along an edge (Ctrl flips snapping while you drag)"),
	bul("Proportional editing: nearby vertices follow a dragged vertex with a smooth, linear or sharp falloff (key O)"),
	bul("Reference image: show a picture behind the Top, Front or Side view for tracing"),
	bul("The guide is now the Manual Book: a fifteen-chapter illustrated book with screenshots, a clickable contents page and a slider that jumps to any chapter"),
	bul("Polish and fixes: the header continues on a second row in narrow windows, Frame All now fits the whole mesh with a margin, faces let a reference picture show through, and damaged files or extreme numbers can no longer hang or break the mesh"),
	bul("Added custom naming when exporting"),
	bul("Fixed various bugs and crashes"),
	bul("New naming: Vertices, Faces, File and Transform, with a Manual Book that shows where everything lives"),
	bul("New interface: menu bar, workspace tabs, editor headers, collapsible Properties panels, an orientation gizmo, mesh edges and a status bar with key hints"),
	ver("Version 0.6", ""),
	bul("Notification Support – You’ll now receive a notification when an export finishes successfully or unexpectedly fails."),
	bul("UI Improvements – Various improvements to the user interface for a smoother experience."),
	bul("Bug Fixes & Stability Improvements – Fixed various bugs and crashes to improve overall stability."),
	ver("Version 0.5", ""),
	bul("Added Color Palette support."),
	bul("Improved overall user experience and usability."),
	bul("Fixed various bugs, crashes, and stability issues."),
	ver("Version 0.4", ""),
	bul("Improved the Export system with automatic offset information filling."),
	bul("Improved the overall user interface and navigation."),
	ver("Version 0.3", ""),
	bul("Added a dedicated About Us section."),
	bul("Added a manual for new users."),
	bul("Added a Changelog section to keep track of updates."),
	ver("Version 0.2", ""),
	bul("Added OBJ Import support."),
	bul("Added Kill Z functionality."),
	ver("Version 0.1", ""),
	bul("Added Node Modification support."),
	bul("Added Triangle Modification support."),
	bul("Added Export functionality."),
	bul("Added Clear All option."),
}

// ---------------------------------------------------------------- About Us

const redditURL = "https://www.reddit.com/u/RajpartapWorks/s/np2OIsWffZ"

func (a *App) drawAbout(cx, cy, cw, ch float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	wide := cw >= u.dp(900)
	pad := u.dp(28)
	off := u.BeginScroll("info", cx, cy, cw, ch)
	start := cy + pad - off

	// hero
	hero := func(x, y, w float32, center bool) float32 {
		logo := u.dp(112)
		lx := x
		if center {
			lx = x + (w-logo)/2
		}
		u.DrawLogo(lx, y, logo, 255)
		y += logo + u.dp(22)
		hf := u.F(7, 40)
		tx := x
		if center {
			tx = x + (w-hf.Width("Forge"))/2
		}
		u.Text(hf, "Forge", tx, y+hf.Ascent, th.Text)
		y += hf.Ascent + hf.Descent + u.dp(10)
		y += u.dp(8)
		vf := u.F(5, 15)
		vs := "Version " + a.Version
		vx := x
		if center {
			vx = x + (w-vf.Width(vs))/2
		}
		u.Text(vf, vs, vx, y+vf.Ascent, th.Muted)
		return y + vf.Ascent + vf.Descent
	}

	cards := func(x, y, w float32) float32 {
		iw := w - 2*u.dp(cardPad)
		heading := func(s string, y float32) float32 {
			return u.SectionLabel(s, x+u.dp(cardPad), y) + u.dp(10)
		}
		sub := u.F(6, 16)
		body := u.F(4, 14)
		para := func(s string) float32 { return u.ParaHeight(body, s, iw, 1.5) }
		lab := u.F(6, 12).Ascent + u.F(6, 12).Descent + u.dp(10)

		// card 1: about
		t1 := "Forge is a lightweight 3D model editor for Windows. Place vertices, join them into faces, give the mesh a picture in the UV and Paint editors, and export it as .xml or .obj. It works fully offline and runs on ordinary hardware."
		h := u.dp(2*cardPad) + lab + para(t1)
		u.Card(x, y, w, h)
		yy := y + u.dp(cardPad)
		yy += heading("About Forge", yy)
		u.Para(body, t1, x+u.dp(cardPad), yy, iw, th.Body, 1.5)
		y += h + u.dp(14)

		// card 2: motivation and influences
		m1 := "Working with models should not need a high-end PC or specialized hardware. We built Forge so that anyone in the community can make and change models."
		m2 := "That is why performance and a small footprint were a priority throughout development: more people can take part when the tool stays light."
		sh := sub.Ascent + sub.Descent + u.dp(8)
		h = u.dp(2*cardPad) + sh + para(m1) + u.dp(10) + para(m2)
		u.Card(x, y, w, h)
		yy = y + u.dp(cardPad)
		u.Text(sub, "Why we built Forge", x+u.dp(cardPad), yy+sub.Ascent, th.Text)
		yy += sh
		yy += u.Para(body, m1, x+u.dp(cardPad), yy, iw, th.Body, 1.5) + u.dp(10)
		u.Para(body, m2, x+u.dp(cardPad), yy, iw, th.Body, 1.5)
		y += h + u.dp(14)

		// card 3: contact
		c1 := "If you run into a bug, a crash or any other problem, contact us through one of these channels:"
		rowH := u.dp(64)
		h = u.dp(2*cardPad) + lab + para(c1) + u.dp(8) + float32(len(a.contactRows("c-", true)))*rowH
		u.Card(x, y, w, h)
		yy = y + u.dp(cardPad)
		yy += heading("Contact", yy)
		yy += u.Para(body, c1, x+u.dp(cardPad), yy, iw, th.Body, 1.5) + u.dp(8)
		a.drawContactRows("c-", x+u.dp(cardPad), yy, iw, rowH, true)
		y += h + u.dp(14)

		// developed by
		{
			tile := u.dp(48)
			f1, f2 := u.F(4, 13), u.F(7, 20)
			soloH := u.ParaHeight(body, soloLine, iw, 1.5)
			h = u.dp(2*cardPad) + tile + u.dp(12) + soloH
			u.Card(x, y, w, h)
			yy = y + u.dp(cardPad)
			u.DrawBrandTile(x+u.dp(cardPad), yy, tile, 255)
			tx := x + u.dp(cardPad) + tile + u.dp(14)
			u.Text(f1, "Developed By", tx, yy+tile/2-u.dp(2)-f1.Descent, th.Muted)
			u.Text(f2, studioName, tx, yy+tile/2+u.dp(1)+f2.Ascent*0.82, th.Text)
			yy += tile + u.dp(12)
			u.Para(body, soloLine, x+u.dp(cardPad), yy, iw, th.Body, 1.5)
			y += h + u.dp(14)
		}

		// legal
		lh2 := u.dp(72)
		u.Card(x, y, w, lab+u.dp(cardPad)+4*lh2+u.dp(4))
		u.SectionLabel("Legal", x+u.dp(cardPad), y+u.dp(cardPad))
		ly := y + u.dp(cardPad) + lab
		for i, it := range []struct {
			id, title, sub string
			icon           *gfx.Icon
			scr            Screen
		}{
			{"l-priv", "Privacy Policy", "How Forge handles your files and information", IconShield, ScrPrivacy},
			{"l-terms", "Terms of Use", "The agreement for using Forge", IconDoc, ScrTerms},
			{"l-license", "License & Branding", "How you may use Forge, and its name and logo", IconDoc, ScrLicense},
			{"l-oss", "Open-Source Notices", "Software and fonts Forge is built with", IconXml, ScrNotices},
		} {
			if u.Row(it.id, x+1, ly+float32(i)*lh2, w-2, it.title, it.sub, it.icon, false) {
				a.openInfo(it.scr)
			}
		}
		y += lab + u.dp(cardPad) + 4*lh2 + u.dp(4) + u.dp(14)

		// disclaimer
		df := u.F(4, 12.5)
		dh := u.ParaHeight(df, standaloneText, w-u.dp(12), 1.5)
		u.Para(df, standaloneText, x+u.dp(6), y+u.dp(4), w-u.dp(12), th.Muted, 1.5)
		return y + dh + u.dp(8)
	}

	// Left column (or top, in a narrow window): the logo, a short summary and quick links.
	lab := u.F(6, 12).Ascent + u.F(6, 12).Descent + u.dp(10)
	linkRows := 4
	linksH := lab + u.dp(cardPad) + float32(linkRows)*u.dp(72) + u.dp(4)
	sideTop := func(x, y, w float32) float32 {
		y = hero(x, y, w, true) + u.dp(16)
		tf := u.F(4, 13.5)
		for _, ln := range u.Lines(tf, "A lightweight 3D model editor", w-u.dp(24)) {
			u.Text(tf, ln, x+(w-tf.Width(ln))/2, y+tf.Ascent, th.Muted)
			y += (tf.Ascent + tf.Descent) * 1.4
		}
		y += u.dp(22)

		// at a glance
		facts := [][2]string{
			{"Version", a.Version},
			{"Platform", "Windows 10/11, 64-bit"},
			{"Network", "Works fully offline"},
			{"Auto-save", "Always on"},
			{"File types", ".xml  .obj  .forge"},
		}
		rowH := u.dp(42)
		h := u.dp(cardPad) + lab + float32(len(facts))*rowH + u.dp(cardPad)/2
		u.Card(x, y, w, h)
		u.SectionLabel("At a glance", x+u.dp(cardPad), y+u.dp(cardPad))
		ry := y + u.dp(cardPad) + lab
		lf, vf := u.F(5, 13), u.F(6, 13)
		for i, f := range facts {
			if i > 0 {
				c.FillRectF(x+u.dp(cardPad), ry+float32(i)*rowH, w-2*u.dp(cardPad), 1, th.Stroke)
			}
			base := ry + float32(i)*rowH + rowH/2 + (lf.Ascent-lf.Descent)/2
			u.Text(lf, f[0], x+u.dp(cardPad), base, th.Muted)
			v := vf.Fit(f[1], w-2*u.dp(cardPad)-lf.Width(f[0])-u.dp(12))
			u.Text(vf, v, x+w-u.dp(cardPad)-vf.Width(v), base, th.Text)
		}
		return y + h
	}
	sideLinks := func(x, y, w float32) float32 {
		u.Card(x, y, w, linksH)
		u.SectionLabel("Quick links", x+u.dp(cardPad), y+u.dp(cardPad))
		ly := y + u.dp(cardPad) + lab
		for i, it := range []struct {
			id, title, sub string
			icon           *gfx.Icon
			do             func()
		}{
			{"q-how", "Manual Book", "An illustrated guide to Forge", IconHelp, func() { a.openInfo(ScrManual) }},
			{"q-log", "Change Logs", "What is new in each version", IconHistory, func() { a.openInfo(ScrChanges) }},
			{"q-data", "Open data folder", "Where your work is saved", IconFolder, func() { a.Host.OpenURL(a.Host.DataDir()) }},
			{"q-copy", "Copy app info", "Handy when reporting a bug", IconCopy, func() {
				a.Host.ClipboardSet("Forge " + a.Version + " (Windows, 64-bit)")
				a.showToast("App info copied.", "", nil)
			}},
		} {
			if u.Row(it.id, x+1, ly+float32(i)*u.dp(72), w-2, it.title, it.sub, it.icon, false) {
				it.do()
			}
		}
		return y + linksH
	}
	measure := func(w float32) float32 { // height of the static part, without drawing
		prev := c.Skip
		c.Skip = true
		h := sideTop(0, 0, w)
		c.Skip = prev
		return h
	}

	var end float32
	if wide {
		leftW := u.dp(300)
		rightW := cw - leftW - 3*pad
		if rightW > u.dp(760) {
			rightW = u.dp(760)
		}
		total := leftW + pad + rightW
		x0 := cx + (cw-total)/2
		leftH := measure(leftW) + u.dp(14) + linksH
		// the left column scrolls with the page, then stays in view instead of leaving a gap
		top := start + u.dp(40)
		if lim := minf(cy+pad, cy+ch-pad-leftH); top < lim {
			top = lim
		}
		y := sideTop(x0, top, leftW) + u.dp(14)
		sideLinks(x0, y, leftW)
		end = cards(x0+leftW+pad, start, rightW)
		if nat := start + u.dp(40) + leftH; nat > end {
			end = nat
		}
	} else {
		colW := cw - 2*pad
		if colW > u.dp(640) {
			colW = u.dp(640)
		}
		x0 := cx + (cw-colW)/2
		y := sideTop(x0, start, colW) + u.dp(14)
		y = sideLinks(x0, y, colW) + u.dp(28)
		end = cards(x0, y, colW)
	}
	u.EndScroll("info", cx, cy, cw, ch, end-start+2*pad)
}

func head(t string) blk  { return blk{kind: bCardHead, a: t} }
func small(s string) blk { return blk{kind: bSmall, a: s} }
