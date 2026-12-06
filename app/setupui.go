package app

import (
	"image"
	"image/color"
	"image/draw"
	"time"

	"forge/gfx"
)

// The look of the first-run screens (Welcome, Your files, Notifications): a warm page, white (or warm charcoal)
// cards with soft shadows, a rounded orange button, and curved shapes in two corners that start to move when the
// opening film ends and keep moving until the user reaches Home.

// setupPal is the palette of those screens. It has one set of colors for each theme, so the page reads the same
// way in light and dark.
type setupPal struct {
	bgTop, bgBot     gfx.Color
	card, cardEdge   gfx.Color
	shadow           gfx.Color
	text, body, mute gfx.Color
	eyebrow          gfx.Color
	tileBg, tileFg   gfx.Color
	field            gfx.Color
	btnTop, btnBot   gfx.Color
	btnInk           gfx.Color
	deco             gfx.Color // the corner shapes
	ember            gfx.Color // the embers
	dotOff           gfx.Color
	hoverEdge        gfx.Color
	dark             bool
	fade             float32 // opacity of a section that is fading in (0 = not fading)
}

// opacity returns how visible a faded palette is (1 for a normal one).
func (p setupPal) opacity() float32 {
	if p.fade <= 0 {
		return 1
	}
	return p.fade
}

// faded returns the palette with every color at the given opacity (the page backdrop is left alone).
func (p setupPal) faded(k float32) setupPal {
	if k >= 0.999 {
		return p
	}
	if k < 0.001 {
		k = 0.001
	}
	f := func(c gfx.Color) gfx.Color { return c.WithAlpha(uint8(float32(c.A) * k)) }
	p.card, p.cardEdge, p.shadow = f(p.card), f(p.cardEdge), f(p.shadow)
	p.text, p.body, p.mute, p.eyebrow = f(p.text), f(p.body), f(p.mute), f(p.eyebrow)
	p.tileBg, p.tileFg, p.field = f(p.tileBg), f(p.tileFg), f(p.field)
	p.btnTop, p.btnBot, p.btnInk = f(p.btnTop), f(p.btnBot), f(p.btnInk)
	p.deco, p.dotOff, p.hoverEdge = f(p.deco), f(p.dotOff), f(p.hoverEdge)
	p.fade = k
	return p
}

// brighten scales the channels of c (a livelier shade of the same color than mixing with white).
func brighten(c gfx.Color, k float32) gfx.Color {
	m := func(v uint8) uint8 {
		x := float32(v) * k
		if x > 255 {
			x = 255
		}
		return uint8(x)
	}
	return gfx.Color{R: m(c.R), G: m(c.G), B: m(c.B), A: c.A}
}

func setupPalette(th *Theme) setupPal {
	ac := th.Accent
	ink := th.OnAccent
	if th.Dark {
		bgTop, bgBot := gfx.RGB(0x181818).Mix(ac, 0.045), gfx.RGB(0x0f0f0f).Mix(ac, 0.035)
		card := gfx.RGB(0x262626).Mix(ac, 0.04)
		cardEdge := gfx.RGB(0x363636).Mix(ac, 0.10)
		tileBg := card.Mix(ac, 0.22)
		p := setupPal{
			bgTop: bgTop, bgBot: bgBot, card: card, cardEdge: cardEdge,
			shadow: gfx.RGBA(0x000000, 0x0d),
			text:   white.Mix(ac, 0.04), body: gfx.RGB(0xd8d8d8).Mix(ac, 0.04), mute: gfx.RGB(0xb0b0b0).Mix(ac, 0.05),
			tileBg: tileBg,
			field:  bgTop,
			btnTop: ac.Mix(white, 0.14), btnBot: ac.Mix(black, 0.04), btnInk: ink,
			deco: ac, ember: ac.Mix(white, 0.08), dotOff: card.Mix(ac, 0.12), hoverEdge: cardEdge.Mix(ac, 0.5),
			dark: true,
		}
		p.eyebrow = ensureContrast(ac.Mix(white, 0.1), white, 4.6, bgTop, bgBot, card, tileBg)
		p.mute = ensureContrast(p.mute, white, 4.6, bgTop, bgBot, card, tileBg)
		p.tileFg = ensureContrast(ac.Mix(white, 0.38), white, 4.6, tileBg)
		return p
	}
	bgTop, bgBot := white.Mix(ac, 0.035), white.Mix(ac, 0.11)
	cardEdge := white.Mix(ac, 0.10)
	tileBg := white.Mix(ac, 0.16)
	p := setupPal{
		bgTop: bgTop, bgBot: bgBot, card: white, cardEdge: cardEdge,
		shadow: ac.Mix(black, 0.2).WithAlpha(0x06),
		text:   gfx.RGB(0x1b2030), body: gfx.RGB(0x39404f), mute: gfx.RGB(0x5b6272),
		tileBg: tileBg,
		field:  white.Mix(ac, 0.05),
		btnTop: brighten(ac, 1.2), btnBot: brighten(ac, 1.06), btnInk: ink,
		deco: brighten(ac, 1.15), ember: ac, dotOff: white.Mix(ac, 0.15), hoverEdge: cardEdge.Mix(ac, 0.5),
	}
	p.eyebrow = ensureContrast(ac.Mix(black, 0.28), black, 4.6, bgTop, bgBot, white, tileBg)
	p.mute = ensureContrast(p.mute, black, 4.6, bgTop, bgBot, white, tileBg)
	p.tileFg = ensureContrast(ac.Mix(black, 0.25), black, 4.6, tileBg)
	return p
}

// ---------------------------------------------------------------- state

// decoState keeps the time of the corner animation. It starts when the opening film is over, and it ends when the
// user arrives on Home (the shapes then shrink back into the corners).
type decoState struct {
	start time.Time // 0 until the film is over
	leave time.Time // when the user reached Home
}

const (
	decoIn       = 1400 * time.Millisecond // the corner shapes grow in
	decoOut      = 850 * time.Millisecond  // and shrink away on Home
	setupExitDur = 750 * time.Millisecond  // the last setup scene dissolves into the start page
)

// decoClock returns how far the animation is: seconds since it started and how visible it is (0 to 1).
func (a *App) decoClock(now time.Time) (t, vis float32, active bool) {
	d := &a.deco
	if d.start.IsZero() {
		if !a.splash.done {
			return 0, 0, false // the opening film is still on
		}
		d.start = now
	}
	t = float32(now.Sub(d.start).Seconds())
	vis = easeOutCubic(clamp01(t / float32(decoIn.Seconds())))
	if !d.leave.IsZero() {
		out := clamp01(float32(now.Sub(d.leave)) / float32(decoOut))
		if out >= 1 {
			return t, 0, false
		}
		vis *= 1 - easeInCubic(out)
	}
	return t, vis, true
}

// ---------------------------------------------------------------- page

// setupBackdrop paints the page: one flat color.
func (a *App) setupBackdrop(W, H float32, p setupPal) {
	u, c := a.UI, a.UI.C
	a.decoClock(u.In.Now) // the clock runs even when nothing is drawn
	if c.Skip {
		return
	}
	a.setupGradient(W, H, p, 255)
}

// setupGradient paints the page color with the given opacity. The page is one flat color.
func (a *App) setupGradient(W, H float32, p setupPal, alpha uint8) {
	c := a.UI.C
	r := image.Rect(0, 0, round(W), round(H)).Intersect(c.Clip())
	if r.Empty() {
		return
	}
	col := p.bgTop.Mix(p.bgBot, 0.5)
	if alpha == 255 {
		draw.Draw(c.Img, r, &image.Uniform{color.RGBA{col.R, col.G, col.B, 255}}, image.Point{}, draw.Src)
		return
	}
	draw.DrawMask(c.Img, r, &image.Uniform{color.RGBA{col.R, col.G, col.B, 255}}, image.Point{}, &image.Uniform{color.Alpha{alpha}}, image.Point{}, draw.Over)
}

// drawDecoExit fades the setup page into Home.
func (a *App) drawDecoExit(W, H float32) {
	d := &a.deco
	if d.start.IsZero() || d.leave.IsZero() {
		return
	}
	u := a.UI
	_, _, on := a.decoClock(u.In.Now)
	if !on || u.C.Skip {
		return
	}
	p := setupPalette(u.Th)
	// Home fades in out of the color of the setup page,
	out := clamp01(float32(u.In.Now.Sub(d.leave)) / float32(decoOut))
	dissolving := a.rev.on || (a.fx.active && a.fx.kind == fxFade && a.fx.full) // the last page (or scene) is already dissolving
	if veil := 1 - easeOutCubic(clamp01(out*1.6)); veil > 0 && !dissolving {
		a.setupGradient(W, H, p, uint8(255*veil))
	}
	u.Wake(33 * time.Millisecond)
}

// ---------------------------------------------------------------- pieces

// shadowKey identifies one rendered card shadow.
type shadowKey struct {
	w, h                             int
	lift                             bool
	sc                               float32
	card, edge, hoverEdge, shadowCol gfx.Color
}

// shadowCache keeps each card, with its shadow, as a small picture: drawing them as a stack of translucent shapes on every frame
// would take most of the time of the page, and a shadow never changes.
var shadowCache = map[shadowKey]*image.RGBA{}

// shadowSprite returns the picture of a w x h card with its shadow, and the margin the shadow adds on every side.
func (u *UI) shadowSprite(p setupPal, w, h float32, lift bool) (*image.RGBA, int) {
	margin := 2
	k := shadowKey{round(w), round(h), lift, u.Sc, p.card, p.cardEdge, p.hoverEdge, p.shadow}
	if im := shadowCache[k]; im != nil {
		return im, margin
	}
	if len(shadowCache) > 24 {
		shadowCache = map[shadowKey]*image.RGBA{}
	}
	cv := gfx.NewCanvas(k.w+2*margin, k.h+2*margin)
	r := u.dp(12)
	// the card itself goes into the same picture, so a card costs one copy per frame
	edge := p.cardEdge
	if lift {
		edge = p.hoverEdge
	}
	m := float32(margin)
	cv.FillRoundRect(m, m, float32(k.w), float32(k.h), r, edge)
	cv.FillRoundRect(m+1, m+1, float32(k.w)-2, float32(k.h)-2, r-1, p.card)
	shadowCache[k] = cv.Img
	return cv.Img, margin
}

// setupCard draws a rounded card with a soft shadow. A lifted card (under the pointer) gets a warm edge.
func (u *UI) setupCard(p setupPal, x, y, w, h float32, lift bool) {
	c := u.C
	if c.Skip {
		return
	}
	sp, m := u.shadowSprite(p, w, h, lift)
	dst := image.Rect(round(x)-m, round(y)-m, round(x)-m+sp.Bounds().Dx(), round(y)-m+sp.Bounds().Dy())
	if d2 := dst.Intersect(c.Clip()); !d2.Empty() {
		draw.Draw(c.Img, d2, sp, image.Point{d2.Min.X - dst.Min.X, d2.Min.Y - dst.Min.Y}, draw.Over)
	}
}

// setupCardFaded is setupCard for a card that is fading in: base is the page's normal palette (the card picture is
// made from it once) and k the opacity.
func (u *UI) setupCardFaded(base setupPal, x, y, w, h float32, lift bool, k float32) {
	if k >= 0.999 {
		u.setupCard(base, x, y, w, h, lift)
		return
	}
	c := u.C
	if c.Skip || k <= 0.004 {
		return
	}
	sp, m := u.shadowSprite(base, w, h, lift)
	dst := image.Rect(round(x)-m, round(y)-m, round(x)-m+sp.Bounds().Dx(), round(y)-m+sp.Bounds().Dy())
	if d2 := dst.Intersect(c.Clip()); !d2.Empty() {
		mask := &image.Uniform{color.Alpha{uint8(255*k + 0.5)}}
		draw.DrawMask(c.Img, d2, sp, image.Point{d2.Min.X - dst.Min.X, d2.Min.Y - dst.Min.Y}, mask, image.Point{}, draw.Over)
	}
}

// setupTile draws the icon of a card or a page header: the icon alone, in the accent color, centered in a square of
// the given size.
func (u *UI) setupTile(p setupPal, x, y, size float32, ic *gfx.Icon) {
	is := size * 0.62
	if duo := duoOf(ic); duo != nil {
		toward := gfx.RGB(0x000000)
		if p.dark {
			toward = gfx.RGB(0xffffff)
		}
		ink := ensureContrast(p.body, toward, 4.5, p.card)
		ds := size * 0.66
		u.C.DrawIconDuo(duo, x+(size-ds)/2, y+(size-ds)/2, ds, ink, p.tileFg)
		return
	}
	u.C.DrawIcon(ic, x+(size-is)/2, y+(size-is)/2, is, p.tileFg)
}

// setupButton is the large rounded button: a flat accent fill. primary=false draws the quieter outlined version.
func (a *App) setupButton(id string, p setupPal, x, y, w, h float32, label string, icon *gfx.Icon, primary bool) bool {
	u, c := a.UI, a.UI.C
	hover, down, clicked := u.behave(id, x, y, w, h, true)
	r := u.dp(10)
	var fg gfx.Color
	if primary {
		col := p.btnTop.Mix(p.btnBot, 0.5)
		if down {
			col = col.Mix(gfx.RGB(0x000000), 0.12)
		} else if hover {
			col = col.Mix(gfx.RGB(0xffffff), 0.14)
		}
		c.FillRoundRect(x, y, w, h, r, col)
		fg = p.btnInk
	} else {
		bg := p.card
		edge := p.cardEdge.Mix(p.mute, 0.4)
		if down {
			bg = p.tileBg
		} else if hover {
			bg = p.tileBg.Mix(p.card, 0.5)
		}
		c.FillRoundRect(x, y, w, h, r, edge)
		c.FillRoundRect(x+u.dp(1.5), y+u.dp(1.5), w-u.dp(3), h-u.dp(3), r-u.dp(1.5), bg)
		fg = p.eyebrow
	}
	f := u.F(7, 15.5)
	tw := f.Width(label)
	iw := float32(0)
	isz := u.dp(19)
	if icon != nil {
		iw = isz + u.dp(8)
	}
	sx := x + (w-tw-iw)/2
	if icon != nil {
		c.DrawIcon(icon, sx, y+(h-isz)/2, isz, fg)
	}
	c.Text(f, label, sx+iw, y+h/2+(f.Ascent-f.Descent)/2, fg)
	return clicked
}

// DecoPhase says where the corner animation is: "waiting" (the opening film is on), "running" (setup pages),
// "leaving" (shrinking away over Home) or "off". The preview tests use it.
func (a *App) DecoPhase() string {
	d := &a.deco
	switch {
	case d.start.IsZero() && !a.splash.done:
		return "waiting"
	case d.start.IsZero():
		return "off"
	case !d.leave.IsZero() && a.UI.In != nil && a.UI.In.Now.Sub(d.leave) >= decoOut:
		return "off"
	case !d.leave.IsZero():
		return "leaving"
	}
	return "running"
}

// b2i is 1 for true and 0 for false (the bands of a gradient overlap nowhere except at the two outer edges).
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
