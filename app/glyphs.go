package app

import "forge/gfx"

// Two-tone glyphs for the tiles on Home, the setup screens and the dialogs. Each is drawn from
// scratch on the 24 unit grid: the outline takes the ink of the surface it sits on and the
// marked detail takes the current accent, so they follow the theme and the accent color.

func gi(d string, w float32) gfx.IconPart   { return gfx.IconPart{Data: d, Stroke: w} }
func ga(d string, w float32) gfx.IconPart   { return gfx.IconPart{Data: d, Stroke: w, Accent: true} }
func gaf(d string) gfx.IconPart             { return gfx.IconPart{Data: d, Accent: true} }
func gfl(d string) gfx.IconPart             { return gfx.IconPart{Data: d} }
func glyph(parts ...gfx.IconPart) *gfx.Icon { return &gfx.Icon{Parts: parts} }

var (
	// a model: a cube with a lit top face
	GlyModel = glyph(
		gaf("M12,2.8L20,7.4L12,12L4,7.4Z"),
		gi("M12,2.8L20,7.4V16.6L12,21.2L4,16.6V7.4Z", 1.6),
		gi("M12,12V21.2M4,7.4L12,12L20,7.4", 1.6),
	)
	// vertices: a triangle held by three points
	GlyVertices = glyph(
		gi("M6.5,17.5L12,6.5L17.5,17.5Z", 1.5),
		gaf("M12,3.6a2.7,2.7 0 1,0 0.01,0z"),
		gaf("M5.6,15.1a2.7,2.7 0 1,0 0.01,0z"),
		gaf("M18.4,15.1a2.7,2.7 0 1,0 0.01,0z"),
	)
	// faces: a triangle with a filled core
	GlyFaces = glyph(
		gi("M12,3.5L21,19.5H3Z", 1.7),
		gaf("M12,9.6L16.4,17.4H7.6Z"),
	)
	// UV: a square sheet cut in thirds with the middle cell lit
	GlyUV = glyph(
		gaf("M9.2,9.2h5.6v5.6H9.2z"),
		gi("M4,4h16v16H4Z", 1.6),
		gi("M9.2,4V20M14.8,4V20M4,9.2H20M4,14.8H20", 1.1),
	)
	// paint: a brush with a drop of color
	GlyPaint = glyph(
		gi("M20.2,3.8L11.4,12.6", 3.1),
		gaf("M9.4,12.4c-2.1,0 -3.6,1.6 -3.6,3.6c0,1.3 -0.8,2.4 -2.1,2.9c1,1 2.4,1.5 3.9,1.5c2.5,0 4.4,-2 4.4,-4.4c0,-2 -1.3,-3.6 -2.6,-3.6z"),
	)
	// start / document with a plus
	GlyStart = glyph(
		gi("M6,3h8l4.5,4.5V21H6Z", 1.6),
		ga("M12.2,11.2V17.2M9.2,14.2H15.2", 1.8),
	)
	// plain document with two lines of text
	GlyDoc = glyph(
		gi("M6,3h8l4.5,4.5V21H6Z", 1.6),
		gi("M13.6,3.4V8H18.2", 1.3),
		ga("M9.2,13H15.4M9.2,16.6H15.4", 1.7),
	)
	// import: a tray with an arrow coming in
	GlyImport = glyph(
		gi("M4,14.5V19.5H20V14.5", 1.7),
		ga("M12,3.8V14", 2),
		ga("M7.8,10.2L12,14.4L16.2,10.2", 2),
	)
	// export: a tray with an arrow going out
	GlyExport = glyph(
		gi("M4,14.5V19.5H20V14.5", 1.7),
		ga("M12,14.4V4.2", 2),
		ga("M7.8,8.2L12,4L16.2,8.2", 2),
	)
	// history: a clock
	GlyClock = glyph(
		gi("M12,3a9,9 0 1,0 0.01,0z", 1.6),
		ga("M12,7.4V12.2L15.2,14.2", 1.8),
	)
	// look and feel: sliders with lit knobs
	GlySliders = glyph(
		gi("M4,6.5H20M4,12H20M4,17.5H20", 1.5),
		gaf("M15,6.5m-2.7,0a2.7,2.7 0 1,0 5.4,0a2.7,2.7 0 1,0 -5.4,0z"),
		gaf("M8.2,12m-2.7,0a2.7,2.7 0 1,0 5.4,0a2.7,2.7 0 1,0 -5.4,0z"),
		gaf("M13.4,17.5m-2.7,0a2.7,2.7 0 1,0 5.4,0a2.7,2.7 0 1,0 -5.4,0z"),
	)
	// help: a ring with a question mark
	GlyHelp = glyph(
		gi("M12,2.8a9.2,9.2 0 1,0 0.01,0z", 1.6),
		ga("M9.2,9.6C9.5,7.6 10.8,6.8 12.2,6.8C13.9,6.8 15,7.9 15,9.3C15,11.5 12,11.5 12,14", 1.8),
		gaf("M12,16.2m-1.2,0a1.2,1.2 0 1,0 2.4,0a1.2,1.2 0 1,0 -2.4,0z"),
	)
	// manual book: an open book
	GlyBook = glyph(
		gi("M12,6.6C10.2,5.3 7.6,4.8 4.4,5.1V18C7.6,17.7 10.2,18.2 12,19.5C13.8,18.2 16.4,17.7 19.6,18V5.1C16.4,4.8 13.8,5.3 12,6.6Z", 1.6),
		ga("M12,6.8V19.3", 1.5),
		ga("M14.6,9.4H17M14.6,12.4H17", 1.5),
	)
	// what's new / tip: a big and a small spark
	GlySpark = glyph(
		gaf("M10,3L11.7,8.3L17,10L11.7,11.7L10,17L8.3,11.7L3,10L8.3,8.3Z"),
		gfl("M18,13.4L18.9,16.1L21.6,17L18.9,17.9L18,20.6L17.1,17.9L14.4,17L17.1,16.1Z"),
	)
	// report: a speech bubble with a mark
	GlyReport = glyph(
		gi("M4.5,4.8H19.5V16H11.2L7.4,19.6V16H4.5Z", 1.6),
		ga("M12,8V11.6", 1.9),
		gaf("M12,13.7m-1.05,0a1.05,1.05 0 1,0 2.1,0a1.05,1.05 0 1,0 -2.1,0z"),
	)
	// privacy: a shield with a check
	GlyShield = glyph(
		gi("M12,2.6L4.6,5.6V11.4C4.6,16 7.8,19.7 12,21.4C16.2,19.7 19.4,16 19.4,11.4V5.6Z", 1.6),
		ga("M8.6,12L11.1,14.5L15.5,9.6", 1.9),
	)
	// folder with a lit front
	GlyFolder = glyph(
		gaf("M3.6,11.4H20.4V18.6a1.6,1.6 0 0,1 -1.6,1.6H5.2a1.6,1.6 0 0,1 -1.6,-1.6Z"),
		gi("M3.6,18.6V6.4a1.6,1.6 0 0,1 1.6,-1.6H9.6L11.8,7H18.8a1.6,1.6 0 0,1 1.6,1.6V18.6a1.6,1.6 0 0,1 -1.6,1.6H5.2a1.6,1.6 0 0,1 -1.6,-1.6", 1.5),
	)
	// notifications: a bell with its clapper
	GlyBell = glyph(
		gi("M6.2,16.8V11a5.8,5.8 0 0,1 11.6,0V16.8L19.2,18.2H4.8Z", 1.6),
		ga("M12,3.4V5", 1.6),
		gaf("M12,21.1m-1.7,0a1.7,1.7 0 1,0 3.4,0a1.7,1.7 0 1,0 -3.4,0z"),
	)
	// done: a ring with a check
	GlyCheck = glyph(
		gi("M12,3a9,9 0 1,0 0.01,0z", 1.6),
		ga("M7.9,12.3L10.6,15L16.2,9.2", 2),
	)
	// information: a ring with an i
	GlyInfo = glyph(
		gi("M12,3a9,9 0 1,0 0.01,0z", 1.6),
		ga("M12,11V16.6", 1.9),
		gaf("M12,7.6m-1.15,0a1.15,1.15 0 1,0 2.3,0a1.15,1.15 0 1,0 -2.3,0z"),
	)
	// settings of a page: gentle sliders for the setup header
	GlyWork = GlySliders
	// files: a sheet with angle brackets
	GlyFiles = glyph(
		gi("M6,3h8l4.5,4.5V21H6Z", 1.6),
		ga("M10.4,12L8.6,14L10.4,16M13.8,12L15.6,14L13.8,16", 1.6),
	)
	// open outside: a window with an arrow leaving it
	GlyOpen = glyph(
		gi("M10.5,5H6a1.6,1.6 0 0,0 -1.6,1.6V18a1.6,1.6 0 0,0 1.6,1.6H17.4A1.6,1.6 0 0,0 19,18V13.5", 1.6),
		ga("M13.5,4.4H19.6V10.5M19.4,4.6L11.4,12.6", 1.8),
	)
	// the app's own mark for a search
	GlySearch = glyph(
		gi("M10.4,3.8a6.6,6.6 0 1,0 0.01,0z", 1.6),
		ga("M15.4,15.4L20.4,20.4", 2.2),
	)
	// view
	GlyEye = glyph(
		gi("M2.8,12C4.8,7.8 8.2,5.8 12,5.8C15.8,5.8 19.2,7.8 21.2,12C19.2,16.2 15.8,18.2 12,18.2C8.2,18.2 4.8,16.2 2.8,12Z", 1.5),
		gaf("M12,12m-3.1,0a3.1,3.1 0 1,0 6.2,0a3.1,3.1 0 1,0 -6.2,0z"),
	)
	// warning keeps one tone on the danger tile
)

// duoOf is the two-tone glyph that replaces a plain icon on a tile, or nil.
func duoOf(ic *gfx.Icon) *gfx.Icon {
	switch ic {
	case IconBox:
		return GlyModel
	case IconNodes:
		return GlyVertices
	case IconTri:
		return GlyFaces
	case IconGrid:
		return GlyUV
	case IconBrush:
		return GlyPaint
	case IconAdd:
		return GlyStart
	case IconDoc:
		return GlyDoc
	case IconXml:
		return GlyFiles
	case IconExport:
		return GlyExport
	case IconHistory:
		return GlyClock
	case IconSliders:
		return GlySliders
	case IconHelp:
		return GlyHelp
	case IconSparkle:
		return GlySpark
	case IconShield:
		return GlyShield
	case IconFolder:
		return GlyFolder
	case IconBook:
		return GlyBook
	case IconReport:
		return GlyReport
	case IconBell:
		return GlyBell
	case IconCheck:
		return GlyCheck
	case IconInfo:
		return GlyInfo
	case IconOpen:
		return GlyOpen
	case IconSearch:
		return GlySearch
	case IconEye:
		return GlyEye
	}
	return nil
}
