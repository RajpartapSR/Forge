package app

import "forge/core"

// proportionalPanel is the Proportional Editing section of the Vertices Properties panel.
func (a *App) proportionalPanel(x, y, w float32) float32 {
	u, th := a.UI, a.UI.Th
	e := a.nodes
	row := u.dp(propFieldH) + u.dp(6)
	btn := u.dp(toolBtnH) + u.dp(6)
	cf := u.F(4, 12)
	hint := "Nearby vertices follow with a falloff."
	h := row + btn + cf.Ascent + cf.Descent // the radius row, the falloff row, the line under them: nothing more
	a.panelTogFor("proportional", "prop-toggle", &e.prop, "O")
	return a.panel("proportional", "Proportional Editing", x, y, w, h, false, func(px, py, pw float32) {
		_, ok := e.propRadiusValue(a.M)
		a.propField(px, py, pw, "Radius", "prop-radius", &e.propRadius, TextOpts{Filter: NumberRune, Invalid: !ok, Hint: "Auto", Right: true})
		py += row
		if i := u.Segments("prop-fo", px, py, pw, u.dp(toolBtnH), core.FalloffNames[:], int(e.propFalloff), true); i >= 0 {
			e.propFalloff = core.Falloff(i)
		}
		py += btn
		u.Text(cf, cf.Fit(hint, pw), px, py+cf.Ascent, th.Muted)
	})
}
