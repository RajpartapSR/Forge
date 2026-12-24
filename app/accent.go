package app

import (
	"forge/gfx"
	"time"
)

// Accent colors. The accent is the color of everything that is "active": the default buttons, the selected tab,
// switches, sliders, highlights and the selection in the viewports. The user picks one of seven in Look & Feel on Home. Every token that carries text is derived with a contrast check, so text keeps a
// ratio of at least 4.5 : 1 whichever accent and whichever theme is in use.

type accentDef struct {
	ID, Name    string
	Dark, Light gfx.Color // the accent fill on the dark and on the light theme
	SelDark     gfx.Color // viewport selection color (zero: the accent itself)
	SelLight    gfx.Color
	HelpDark    gfx.Color // color of the guides drawn in the viewport (zero: keep the theme's steel blue)
	HelpLight   gfx.Color
}

const defaultAccent = "ember"

var accentDefs = []accentDef{
	{ID: "ember", Name: "Orange",
		Dark: gfx.RGB(0xf5821f), Light: gfx.RGB(0xe8680a)},
	{ID: "azure", Name: "Blue",
		Dark: gfx.RGB(0x4da3ff), Light: gfx.RGB(0x3b8cf0),
		SelDark: gfx.RGB(0x5ab0ff), SelLight: gfx.RGB(0x1f6fd6),
		HelpDark: gfx.RGB(0xffb454), HelpLight: gfx.RGB(0x8a4b00)},
	{ID: "crimson", Name: "Red",
		Dark: gfx.RGB(0xff5c5c), Light: gfx.RGB(0xee4f52),
		SelDark: gfx.RGB(0xff6b6b), SelLight: gfx.RGB(0xd92d32)},
	{ID: "ashen", Name: "Gray",
		Dark: gfx.RGB(0x9aa5b1), Light: gfx.RGB(0x7d8793),
		SelDark: gfx.RGB(0xeef1f5), SelLight: gfx.RGB(0x56626e),
		HelpLight: gfx.RGB(0x8a4b00)},
	{ID: "orchid", Name: "Pink",
		Dark: gfx.RGB(0xff6fb5), Light: gfx.RGB(0xe8509b),
		SelDark: gfx.RGB(0xff7fc0), SelLight: gfx.RGB(0xd6338a)},
	{ID: "amethyst", Name: "Purple",
		Dark: gfx.RGB(0xa985ff), Light: gfx.RGB(0x8a5cf0),
		SelDark: gfx.RGB(0xb79aff), SelLight: gfx.RGB(0x6b3fdc),
		HelpDark: gfx.RGB(0xffb454), HelpLight: gfx.RGB(0x8a4b00)},
	{ID: "emerald", Name: "Green",
		Dark: gfx.RGB(0x3fd68a), Light: gfx.RGB(0x1fa866),
		SelDark: gfx.RGB(0x4be39a), SelLight: gfx.RGB(0x148a52)},
}

// accentByID returns the accent with that id (the signature one when the id is not known).
func accentByID(id string) accentDef {
	for _, d := range accentDefs {
		if d.ID == id {
			return d
		}
	}
	for _, d := range pluginAccents {
		if d.ID == id {
			return d
		}
	}
	return accentDefs[0]
}

func validAccent(id string) bool {
	for _, d := range accentDefs {
		if d.ID == id {
			return true
		}
	}
	for _, d := range pluginAccents {
		if d.ID == id {
			return true
		}
	}
	return false
}

// contrastRatio is the WCAG contrast ratio of two colors (1 to 21).
func contrastRatio(a, b gfx.Color) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// ensureContrast moves fg towards "toward" (white or black) until it reaches the ratio on every background.
func ensureContrast(fg, toward gfx.Color, min float64, bgs ...gfx.Color) gfx.Color {
	for i := 0; i < 60; i++ {
		ok := true
		for _, bg := range bgs {
			if contrastRatio(fg, bg) < min {
				ok = false
				break
			}
		}
		if ok {
			return fg
		}
		fg = fg.Mix(toward, 0.04)
	}
	return fg
}

var (
	black = gfx.RGB(0x000000)
	white = gfx.RGB(0xffffff)
)

// buildAccentTheme returns the theme with the accent tokens of d. The signature accent is the base theme itself.
func buildAccentTheme(base *Theme, d accentDef) *Theme {
	if d.ID == defaultAccent {
		return base
	}
	t := *base
	ac := d.Light
	if base.Dark {
		ac = d.Dark
	}
	t.Accent = ac
	ink := base.OnAccent
	// the pressed shade must keep the dark ink readable too
	pressed := ac.Mix(black, 0.07)
	pressed = ensureContrast(pressed, white, 4.7, ink)
	t.AccentPressed = pressed
	t.OnAccent = ink
	if contrastRatio(ink, ac) < 4.6 {
		t.OnAccent = black
	}
	panels := []gfx.Color{base.Bg, base.Card, base.PanelHead}
	if base.Dark {
		t.AccentText = ensureContrast(ac.Mix(white, 0.2), white, 4.6, panels...)
		t.PillBg = base.Card.Mix(ac, 0.17)
		t.PillText = ensureContrast(ac.Mix(white, 0.45), white, 4.6, append([]gfx.Color{t.PillBg}, panels...)...)
	} else {
		t.AccentText = ensureContrast(ac.Mix(black, 0.4), black, 4.6, panels...)
		t.PillBg = gfx.RGB(0xf4f4f4).Mix(ac, 0.24)
		t.PillText = ensureContrast(ac.Mix(black, 0.55), black, 4.6, append([]gfx.Color{t.PillBg}, panels...)...)
	}
	t.TonalPressed = t.PillBg.Mix(ac, 0.18)
	sel, help := d.SelLight, d.HelpLight
	if base.Dark {
		sel, help = d.SelDark, d.HelpDark
	}
	if sel == (gfx.Color{}) {
		sel = ac
	}
	t.Orange = sel
	if help != (gfx.Color{}) {
		t.Helper = ensureContrast(help, map[bool]gfx.Color{true: white, false: black}[base.Dark], 4.6, base.Card, base.Bg)
	}
	return &t
}

// ---------------------------------------------------------------- the app's use of it

type themeKey struct {
	base *Theme
	id   string
}

// themed returns base with the current accent. A new accent takes over at once: blending the old color into the new
// one passes through gray, which looked like a flicker.
func (a *App) themed(base *Theme) *Theme {
	if a.themes == nil {
		a.themes = map[themeKey]*Theme{}
	}
	k := themeKey{base, a.S.Accent}
	if t := a.themes[k]; t != nil {
		return t
	}
	t := buildAccentTheme(base, accentByID(a.S.Accent))
	a.themes[k] = t
	return t
}

// SetAccent switches to the accent with that id and remembers the choice.
func (a *App) SetAccent(id string) {
	x, y := float32(-1), float32(-1)
	if a.UI != nil && a.UI.In != nil {
		x, y = a.UI.In.MX, a.UI.In.MY
	}
	a.SetAccentAt(id, x, y)
}

// SetAccentAt is SetAccent with the point the change spreads from: the window repaints in a circle that grows from
// there (from the middle when the point is outside the window, for example after a key press).
func (a *App) SetAccentAt(id string, x, y float32) {
	if !validAccent(id) || id == a.S.Accent {
		return
	}
	if r := a.UI.C.Img.Bounds(); x < 0 || y < 0 || x > float32(r.Dx()) || y > float32(r.Dy()) {
		x, y = float32(r.Dx())/2, float32(r.Dy())/2
	}
	a.revStart(x, y, 700*time.Millisecond)
	a.S.Accent = id
	a.saveSettings()
}

// Accent returns the id of the accent in use.
func (a *App) Accent() string { return a.S.Accent }

// ---------------------------------------------------------------- the picker

// accentPickerColors are the colors the picker needs from the page it sits on.
type accentPickerColors struct {
	text, muted, ring gfx.Color
	fade              float32 // opacity of the swatches (0 means fully visible)
	inert             bool    // draw only: no clicks while the picker is still opening
}

// accentSwatchSize is the diameter of one swatch in dp.
const accentSwatchSize = 30

// accentSwatches draws the swatches in a row starting at x (the row is as wide as accentRowWidth says), with
// their centers on cy. It changes the accent when one is clicked and shows the name and the tagline in a tooltip.
func (a *App) accentSwatches(idPrefix string, x, cy float32, pc accentPickerColors) {
	u, c := a.UI, a.UI.C
	d := u.dp(accentSwatchSize)
	gap := u.dp(12)
	ink := gfx.RGB(0x14100c)
	al := pc.fade
	if al <= 0 {
		al = 1
	}
	fa := func(col gfx.Color) gfx.Color { return col.WithAlpha(uint8(float32(col.A) * al)) }
	for i, def := range accentDefs {
		sx := x + float32(i)*(d+gap)
		hover, down, clicked := u.behave(idPrefix+def.ID, sx-u.dp(3), cy-d/2-u.dp(3), d+u.dp(6), d+u.dp(6), !pc.inert)
		col := def.Light
		if u.Th.Dark {
			col = def.Dark
		}
		r := d / 2
		if hover {
			r += u.dp(1.5)
		}
		if down {
			r -= u.dp(1)
		}
		cx := sx + d/2
		c.FillCircle(cx, cy, r, fa(col))
		if def.ID == a.S.Accent {
			c.StrokeRoundRect(cx-r-u.dp(4), cy-r-u.dp(4), 2*(r+u.dp(4)), 2*(r+u.dp(4)), r+u.dp(4), u.dp(2), fa(pc.ring))
			is := d * 0.56
			c.DrawIcon(IconCheck, cx-is/2, cy-is/2, is, fa(ink))
		}
		if hover {
			u.Tooltip(def.Name)
		}
		if clicked {
			a.SetAccent(def.ID)
		}
	}
}

// accentRowWidth is the width of the swatches together.
func (a *App) accentRowWidth() float32 {
	d, gap := a.UI.dp(accentSwatchSize), a.UI.dp(12)
	n := float32(len(accentDefs))
	return n*d + (n-1)*gap
}

// brandOrange is the color of the opening film and of the glow behind the logo: the accent the user chose (the Forge
// orange, unless they picked another). brandSteel is the cool counterpart that does not change.
func brandOrange(th *Theme) gfx.Color { return th.Accent }

func brandSteel(th *Theme) gfx.Color {
	if th.Dark {
		return gfx.RGB(0x6ea3f0)
	}
	return gfx.RGB(0x1f4f9e)
}
