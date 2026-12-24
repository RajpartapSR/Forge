package app

import (
	"time"

	"forge/gfx"
)

// Theme holds the palette. The tokens of the dark workspace theme:
// dark editor regions separated by thin seams, gray tool buttons and an ember-orange "active" color taken from
// the Forge logo: heat means active. A cool steel blue (Helper) is its counterpart for guides drawn in the viewport.
type Theme struct {
	Dark                                  bool
	Bg, Card, Row, RowPressed, Dialog     gfx.Color // region, panel body, button, button hover, popup
	Stroke                                gfx.Color // outlines and dividers
	Accent, AccentPressed, OnAccent       gfx.Color // ember orange: active items, default buttons (OnAccent is dark ink)
	AccentText                            gfx.Color // the accent as small text on the panels (a deeper shade on the light theme)
	Helper                                gfx.Color // cool steel blue for viewport helpers: selection box, snap and falloff rings, notes
	PillBg, PillText, TonalPressed, Scrim gfx.Color
	Text, Body, Muted                     gfx.Color
	Danger, DangerBg, DangerPressed       gfx.Color
	Canvas                                gfx.Color // viewport background
	Shadow                                gfx.Color

	Header    gfx.Color // menu bar, editor headers, status bar
	Seam      gfx.Color // the dark gaps between editors
	PanelHead gfx.Color // panel header bars
	Field     gfx.Color // text input background
	Orange    gfx.Color // viewport selection
	GridMinor gfx.Color
	GridMajor gfx.Color
	AxisX     gfx.Color
	AxisY     gfx.Color
	AxisZ     gfx.Color
	FaceFill  gfx.Color
	FaceEdge  gfx.Color
	Vert      gfx.Color
	VertRing  gfx.Color
	TabActive gfx.Color
	TabHover  gfx.Color
	KeyCap    gfx.Color // key hint chips in the status bar
}

func DarkTheme() *Theme {
	return &Theme{
		Dark: true,
		Bg:   gfx.RGB(0x282828), Card: gfx.RGB(0x303030), Row: gfx.RGB(0x4d4d4d), RowPressed: gfx.RGB(0x5e5e5e),
		Dialog: gfx.RGB(0x303030), Stroke: gfx.RGB(0x1d1d1d),
		Accent: gfx.RGB(0xf5821f), AccentPressed: gfx.RGB(0xd66f12), OnAccent: gfx.RGB(0x17100a),
		AccentText: gfx.RGB(0xff9a3d), Helper: gfx.RGB(0x6ea3f0),
		PillBg: gfx.RGB(0x4a3322), PillText: gfx.RGB(0xffb878), TonalPressed: gfx.RGB(0x5e422c), Scrim: gfx.RGBA(0xffffff, 0x14),
		Text: gfx.RGB(0xeeeeee), Body: gfx.RGB(0xcfcfcf), Muted: gfx.RGB(0x9b9b9b),
		Danger: gfx.RGB(0xf0756b), DangerBg: gfx.RGB(0x432b2c), DangerPressed: gfx.RGB(0xc9554c),
		Canvas: gfx.RGB(0x3d3d3d), Shadow: gfx.RGBA(0x000000, 0x70),

		Header: gfx.RGB(0x323232), Seam: gfx.RGB(0x151515), PanelHead: gfx.RGB(0x3f3f3f), Field: gfx.RGB(0x1d1d1d),
		Orange:    gfx.RGB(0xff8c1a),
		GridMinor: gfx.RGB(0x444444), GridMajor: gfx.RGB(0x555555),
		AxisX: gfx.RGB(0xc24848), AxisY: gfx.RGB(0x7fae3c), AxisZ: gfx.RGB(0x4b83d6),
		FaceFill: gfx.RGB(0x6c6c6c), FaceEdge: gfx.RGB(0x151515), Vert: gfx.RGB(0x0c0c0c), VertRing: gfx.RGBA(0xe0e0e0, 0xc0),
		TabActive: gfx.RGB(0x4d4d4d), TabHover: gfx.RGB(0x3d3d3d), KeyCap: gfx.RGB(0x454545),
	}
}

func LightTheme() *Theme {
	return &Theme{
		Dark: false,
		Bg:   gfx.RGB(0xd0d0d0), Card: gfx.RGB(0xdadada), Row: gfx.RGB(0xe9e9e9), RowPressed: gfx.RGB(0xf6f6f6),
		Dialog: gfx.RGB(0xdadada), Stroke: gfx.RGB(0x9d9d9d),
		Accent: gfx.RGB(0xe8680a), AccentPressed: gfx.RGB(0xd8620a), OnAccent: gfx.RGB(0x1a0f05),
		AccentText: gfx.RGB(0x853500), Helper: gfx.RGB(0x1f4f9e),
		PillBg: gfx.RGB(0xf0d2b6), PillText: gfx.RGB(0x7a3600), TonalPressed: gfx.RGB(0xe3bf9d), Scrim: gfx.RGBA(0x000000, 0x14),
		Text: gfx.RGB(0x1a1a1a), Body: gfx.RGB(0x2d2d2d), Muted: gfx.RGB(0x5a5a5a),
		Danger: gfx.RGB(0xb3261e), DangerBg: gfx.RGB(0xf1cfcc), DangerPressed: gfx.RGB(0x8f1e17),
		Canvas: gfx.RGB(0xa6a6a6), Shadow: gfx.RGBA(0x000000, 0x40),

		Header: gfx.RGB(0xbcbcbc), Seam: gfx.RGB(0x808080), PanelHead: gfx.RGB(0xc6c6c6), Field: gfx.RGB(0xf4f4f4),
		Orange:    gfx.RGB(0xe56f00),
		GridMinor: gfx.RGB(0x9a9a9a), GridMajor: gfx.RGB(0x8c8c8c),
		AxisX: gfx.RGB(0xb23c3c), AxisY: gfx.RGB(0x5f8f22), AxisZ: gfx.RGB(0x3a6fc4),
		FaceFill: gfx.RGB(0xcdcdcd), FaceEdge: gfx.RGB(0x202020), Vert: gfx.RGB(0x101010), VertRing: gfx.RGBA(0xffffff, 0xc0),
		TabActive: gfx.RGB(0xe0e0e0), TabHover: gfx.RGB(0xc9c9c9), KeyCap: gfx.RGB(0xcacaca),
	}
}

// UseTheme makes the app use one theme whatever the system setting is (a preview of the themes feature).
func (a *App) UseTheme(t *Theme) {
	a.darkTh, a.lightTh = t, t
	a.S.Theme = "dark"
}

// SetThemeMode chooses Light, Dark or the Windows setting ("light", "dark", "auto") and remembers it.
func (a *App) SetThemeMode(mode string) {
	if mode != "light" && mode != "dark" && mode != "auto" && !a.pluginThemeKnown(mode) || mode == a.S.Theme {
		return
	}
	was := a.theme().Dark
	a.S.Theme = mode
	a.saveSettings()
	if a.theme().Dark != was {
		a.revFade(320 * time.Millisecond) // light and dark change places with a quiet cross-fade
	}
	a.UI.Wake(16 * time.Millisecond)
}

// themeLabel is the name of the theme choice in use.
func (a *App) themeLabel() string {
	switch a.S.Theme {
	case "light":
		return "Light"
	case "dark":
		return "Dark"
	}
	if n := a.pluginThemeName(a.S.Theme); n != "" {
		return n
	}
	return "System Settings"
}

// UITheme returns the theme choice in use: "light", "dark" or "auto".
func (a *App) UITheme() string { return a.S.Theme }
