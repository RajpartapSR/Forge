package app

import "forge/gfx"

// The loading line. Forge shows progress as a thin line with no words. The start-up screen draws it under the Forge
// mark; Create a Model, Import, Delete All and Continue draw it over Home, which stays on the screen: along the top
// edge when the Transition line setting is on, otherwise in the middle of the window with Home shadowed.

// drawLoadLine draws the line at x, y with width w, filled to p (0 to 1) and faded by alpha (0 to 1).
func (a *App) drawLoadLine(x, y, w, p, alpha float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	if alpha <= 0 || c.Skip {
		return
	}
	al := func(col gfx.Color) gfx.Color {
		return col.WithAlpha(uint8(float32(col.A)*clamp01(alpha) + 0.5))
	}
	h := u.dp(3)
	c.FillRoundRect(x, y, w, h, h/2, al(th.Muted.WithAlpha(0x3c)))
	if fw := w * clamp01(p); fw > 0 {
		if fw < h {
			fw = h
		}
		c.FillRoundRect(x, y, fw, h, h/2, al(th.Accent))
	}
}
