package app

import (
	"image"
	"math"
	"time"

	"forge/gfx"
)

// The start-up animation, a small film in Forge's own language:
//
//	0.0 s  the viewport wakes up: grid lines and the red X / green Y axes sweep out from the origin
//	0.3 s  vertices ripple into place and join into a triangle mesh
//	0.95 s a box select sweeps over the mesh and turns it orange
//	1.3 s  the selection is scaled down and twisted into a single point
//	1.65 s the strike: flash, shock rings and sparks, the logo is forged into place
//	1.85 s the name is set letter by letter with a shine, the gizmo and tagline follow
//	3.0 s  the logo flies up to its place in the top bar while the backdrop dissolves into the app

const (
	splashTotal  = 3600 * time.Millisecond
	splashFade   = 600 * time.Millisecond
	splashStrike = 1.65 // seconds: when the logo is struck into place
)

type splashState struct {
	start time.Time
	done  bool
	files []string // files dropped or passed on the command line while the splash plays
	mesh  []meshNode
	edges [][2]int
	tris  [][3]int
	spark []spark
	span  float32 // radius of the mesh in dp

	warmed bool
	bg     *image.RGBA // the finished backdrop, kept once it stops changing
	bgKey  bgKey

	landing image.Rectangle // where the logo lands on the Welcome page (set by that page)
}

type meshNode struct {
	tx, ty float32 // resting place, in dp from the center
	delay  float32 // seconds after the mesh starts to appear
}

type spark struct {
	ang, speed, life, hue, len float32
}

// splashPhase says how the start-up animation takes part in this frame.
type splashPhase int

const (
	splashOff splashPhase = iota
	splashOnly
	splashFading
)

// rng is a tiny deterministic generator so the animation is identical every launch.
type rng uint32

func (r *rng) next() float32 {
	*r = *r*1664525 + 1013904223
	return float32(*r>>8) / float32(1<<24)
}

func (s *splashState) build() {
	r := rng(11)
	const spacing, rings = 27.0, 4
	idx := map[[2]int]int{}
	for q := -rings; q <= rings; q++ {
		for rr := -rings; rr <= rings; rr++ {
			if abs(q+rr) > rings {
				continue
			}
			ring := maxi(abs(q), maxi(abs(rr), abs(q+rr)))
			n := meshNode{
				tx:    float32(spacing * (float64(q) + float64(rr)/2)),
				ty:    float32(spacing * math.Sqrt(3) / 2 * float64(rr)),
				delay: float32(ring)*0.075 + r.next()*0.12,
			}
			if d := float32(math.Hypot(float64(n.tx), float64(n.ty))); d > s.span {
				s.span = d
			}
			s.mesh = append(s.mesh, n)
			idx[[2]int{q, rr}] = len(s.mesh) - 1
		}
	}
	for k, i := range idx {
		for _, d := range [][2]int{{1, 0}, {0, 1}, {-1, 1}} {
			if j, ok := idx[[2]int{k[0] + d[0], k[1] + d[1]}]; ok {
				s.edges = append(s.edges, [2]int{i, j})
			}
		}
		a, b, c, d := idx[k], -1, -1, -1
		if j, ok := idx[[2]int{k[0] + 1, k[1]}]; ok {
			b = j
		}
		if j, ok := idx[[2]int{k[0], k[1] + 1}]; ok {
			c = j
		}
		if j, ok := idx[[2]int{k[0] + 1, k[1] + 1}]; ok {
			d = j
		}
		if b >= 0 && c >= 0 {
			s.tris = append(s.tris, [3]int{a, b, c})
		}
		if b >= 0 && c >= 0 && d >= 0 {
			s.tris = append(s.tris, [3]int{b, c, d})
		}
	}
	for i := 0; i < 60; i++ {
		s.spark = append(s.spark, spark{ang: r.next() * 2 * math.Pi, speed: 200 + r.next()*520, life: 0.55 + r.next()*0.7, hue: r.next(), len: 10 + r.next()*22})
	}
}

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func easeOutCubic(t float32) float32 { t = 1 - clamp01(t); return 1 - t*t*t }
func easeInCubic(t float32) float32  { t = clamp01(t); return t * t * t }
func easeInOut(t float32) float32 {
	t = clamp01(t)
	return t * t * (3 - 2*t)
}
func easeOutBack(t float32) float32 {
	t = clamp01(t) - 1
	const k = 1.9
	return 1 + t*t*((k+1)*t+k)
}
func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// splashStep decides what the splash does for this frame and handles skipping.
func (a *App) splashStep(in *Input) splashPhase {
	s := &a.splash
	if s.done {
		return splashOff
	}
	if s.start.IsZero() {
		s.start = in.Now
		s.build()
	}
	if len(in.Files) > 0 {
		s.files = append(s.files, in.Files...)
	}
	t := in.Now.Sub(s.start)
	// a click or key skips ahead to the fade-out
	if t > 500*time.Millisecond && t < splashTotal-splashFade {
		inBar := in.MY >= 0 && in.MY < a.UI.dp(topBarH) // a click on the window buttons is not "skip"
		skip := ((in.Pressed[0] || in.Pressed[1]) && !inBar) || len(in.Keys) > 0 || len(in.Chars) > 0
		if skip {
			s.start = in.Now.Add(-(splashTotal - splashFade))
			t = splashTotal - splashFade
		}
	}
	switch {
	case t >= splashTotal:
		s.done = true
		return splashOff
	case t >= splashTotal-splashFade:
		return splashFading
	}
	return splashOnly
}

// warmUnderApp draws the screen that lies under the animation once, right at the start, where nobody can see
// it. The first drawing of a screen is slow (fonts and pictures are prepared on first use), and if that happened
// when the animation fades into the app the end of the animation would stutter.
func (a *App) warmUnderApp(c *gfx.Canvas, now time.Time) {
	s := &a.splash
	if s.warmed || now.Sub(s.start) <= 0 {
		return
	}
	s.warmed = true
	if c.Skip {
		return
	}
	W, H := float32(c.Width()), float32(c.Height())
	c.Clear(a.UI.Th.Bg)
	if a.scr == ScrWelcome {
		a.drawWelcome(W, H)
		a.welcome.start = time.Time{} // its timer starts when the animation ends, not now
	} else {
		a.drawShell(W, H)
	}
}

// drawSplash paints the animation over the whole window.
func (a *App) drawSplash(W, H float32, now time.Time) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	s := &a.splash
	t := float32(now.Sub(s.start).Seconds())
	T := float32(splashTotal.Seconds())
	F := float32(splashFade.Seconds())
	fadeT := clamp01((t - (T - F)) / F)
	g := clamp01(1 - 2.2*fadeT) // the artwork is gone early in the fade...
	al := func(col gfx.Color, f float32) gfx.Color {
		col.A = uint8(float32(col.A)*clamp01(f)*g + 0.5)
		return col
	}
	cx, cy := W/2, H/2-u.dp(40)
	orange, steel := brandOrange(th), brandSteel(th) // the film always shows the Forge colors, whatever accent is chosen

	// Once the grid and axes have finished growing, the backdrop does not change until the fade, so it is
	// painted once and copied back in every later frame.
	still := fadeT == 0 && t >= 1.3 && !c.Skip
	W0, H0 := c.Width(), c.Height()
	key := bgKey{W0, H0, th.Bg, th.Header, u.Sc}
	if still && s.bg != nil && s.bgKey == key {
		c.ResetClip()
		copy(c.Img.Pix, s.bg.Pix)
	} else if fadeT > 0 && !c.Skip && s.bg != nil && s.bgKey == key {
		// the backdrop dissolves into the app below: blend the finished picture in one pass
		c.ResetClip()
		blendOver(c.Img.Pix, s.bg.Pix, uint32(255*(1-easeInOut(fadeT))+0.5))
	} else {
		a.splashBackdrop(W, H, t, fadeT, g, al, cx, cy)
		if still {
			if s.bg == nil || s.bg.Bounds() != c.Img.Bounds() {
				s.bg = image.NewRGBA(c.Img.Bounds())
			}
			copy(s.bg.Pix, c.Img.Pix)
			s.bgKey = bgKey{W0, H0, th.Bg, th.Header, u.Sc}
		}
	}

	// ---- 2. the mesh: vertices ripple in, edges and faces follow, a box select turns it orange,
	//         then the selection is scaled down and twisted into one point
	const meshT0 = 0.3
	contract := clamp01((t - 1.28) / 0.38)
	ce := easeInCubic(contract)
	if t > meshT0 && contract < 1 && g > 0 {
		twist := ce * 2.1
		sn, cs := float32(math.Sin(float64(twist))), float32(math.Cos(float64(twist)))
		scale := 1 - 0.985*ce
		pos := func(n *meshNode) (float32, float32) {
			x, y := u.dp(n.tx), u.dp(n.ty)
			return cx + (x*cs-y*sn)*scale, cy + (x*sn+y*cs)*scale
		}
		pop := func(n *meshNode) float32 { return clamp01((t - meshT0 - n.delay) / 0.3) }
		ma := 1 - clamp01((contract-0.8)/0.2)
		// box select: a rectangle grows from the top left corner of the mesh
		bx0, by0 := cx-u.dp(s.span)-u.dp(16), cy-u.dp(s.span)-u.dp(12)
		bx1, by1 := cx+u.dp(s.span)+u.dp(16), cy+u.dp(s.span)+u.dp(12)
		sp := easeInOut((t - 0.95) / 0.4)
		rx, ry := lerp(bx0, bx1, sp), lerp(by0, by1, sp)
		selected := func(n *meshNode) float32 {
			// 0..1 how selected this vertex is: the box has passed it
			x, y := cx+u.dp(n.tx), cy+u.dp(n.ty)
			if t < 0.95 || rx < x || ry < y {
				return 0
			}
			return 1
		}
		// faces
		for _, tr := range s.tris {
			n0, n1, n2 := &s.mesh[tr[0]], &s.mesh[tr[1]], &s.mesh[tr[2]]
			f := minf(pop(n0), minf(pop(n1), pop(n2)))
			if f <= 0 {
				continue
			}
			x0, y0 := pos(n0)
			x1, y1 := pos(n1)
			x2, y2 := pos(n2)
			col := th.Bg.Mix(th.FaceFill, 0.55*f*ma)
			if selected(n0)+selected(n1)+selected(n2) >= 3 {
				col = th.Bg.Mix(th.FaceFill.Mix(orange, 0.7), 0.75*ma)
			}
			c.FillTriangle(x0, y0, x1, y1, x2, y2, col)
		}
		// edges
		for _, e := range s.edges {
			n0, n1 := &s.mesh[e[0]], &s.mesh[e[1]]
			f := minf(pop(n0), pop(n1))
			if f <= 0 {
				continue
			}
			x0, y0 := pos(n0)
			x1, y1 := pos(n1)
			col := th.FaceEdge
			w := u.dp(1.1)
			if selected(n0)+selected(n1) >= 2 {
				col, w = orange, u.dp(1.4)
			}
			c.Line(x0, y0, lerp(x0, x1, f), lerp(y0, y1, f), w, al(col, ma))
		}
		// vertices
		ring := float32(maxi(1, int(u.Sc+0.5)))
		for i := range s.mesh {
			n := &s.mesh[i]
			p := pop(n)
			if p <= 0 {
				continue
			}
			x, y := pos(n)
			half := u.dp(3.1) * easeOutBack(p) * (1 - 0.3*ce)
			if selected(n) > 0 {
				half += u.dp(0.8)
				c.FillRect(image.Rect(round(x-half-ring), round(y-half-ring), round(x+half+ring), round(y+half+ring)), al(gfx.RGB(0xffffff), ma))
				c.FillRect(image.Rect(round(x-half), round(y-half), round(x+half), round(y+half)), al(orange, ma))
			} else {
				c.FillRect(image.Rect(round(x-half-ring), round(y-half-ring), round(x+half+ring), round(y+half+ring)), al(th.VertRing, p*ma))
				c.FillRect(image.Rect(round(x-half), round(y-half), round(x+half), round(y+half)), al(th.Vert, p*ma))
			}
		}
		// the marquee and the mouse pointer that drags it
		if t > 0.95 && t < 1.5 {
			mf := clamp01((1.5-t)/0.15) * clamp01((t-0.95)/0.08)
			dash, gap := u.dp(6), u.dp(4)
			drawDashed := func(xa, ya, xb, yb float32) {
				l := float32(math.Hypot(float64(xb-xa), float64(yb-ya)))
				if l < 1 {
					return
				}
				dx, dy := (xb-xa)/l, (yb-ya)/l
				for d := float32(0); d < l; d += dash + gap {
					e := minf(d+dash, l)
					c.Line(xa+dx*d, ya+dy*d, xa+dx*e, ya+dy*e, u.dp(1.2), al(gfx.RGB(0xffffff), 0.9*mf))
				}
			}
			c.FillRectF(bx0, by0, rx-bx0, ry-by0, al(gfx.RGB(0xffffff), 0.05*mf))
			drawDashed(bx0, by0, rx, by0)
			drawDashed(rx, by0, rx, ry)
			drawDashed(rx, ry, bx0, ry)
			drawDashed(bx0, ry, bx0, by0)
			// pointer
			pw, ph := u.dp(11), u.dp(17)
			c.FillTriangle(rx+1, ry+2, rx+1, ry+2+ph, rx+1+pw, ry+2+ph*0.72, al(gfx.RGB(0x000000), 0.5*mf))
			c.FillTriangle(rx, ry, rx, ry+ph, rx+pw, ry+ph*0.72, al(gfx.RGB(0xffffff), mf))
		}
	}

	// ---- 3. the strike: flash, shock rings, sparks, and the logo forged into place
	logoSize := u.dp(120)
	if t > splashStrike {
		k := t - splashStrike
		// flash
		if k < 0.45 {
			f := (1 - k/0.45)
			radii := make([]float32, 7)
			for i := range radii { // largest first
				radii[6-i] = u.dp(34+float32(i)*26) * (0.5 + easeOutCubic(k/0.45))
			}
			discStack(c, cx, cy, radii, al(gfx.RGB(0xfff2dd).WithAlpha(uint8(34)), f*f))
		}
		// shock rings
		for i, delay := range []float32{0, 0.1, 0.22} {
			kk := (k - delay) / 0.85
			if kk > 0 && kk < 1 {
				rad := u.dp(58) + easeOutCubic(kk)*u.dp(460-110*float32(i))
				a8 := (1 - kk) * (1 - kk) * 170
				col := orange
				if i == 2 {
					col = steel
				}
				c.StrokeRoundRect(cx-rad, cy-rad, rad*2, rad*2, rad, u.dp(3.6-1.6*kk-0.7*float32(i)), al(col.WithAlpha(uint8(a8)), 1))
			}
		}
		// sparks, with a gravity pull so they feel like hot metal
		warm := gfx.RGB(0xffd27a)
		for _, sp := range s.spark {
			age := k / sp.life
			if age <= 0 || age >= 1 {
				continue
			}
			d := u.dp(50) + u.dp(sp.speed)*k*(1-0.4*k)
			dx, dy := float32(math.Cos(float64(sp.ang))), float32(math.Sin(float64(sp.ang)))
			dyy := dy*d + u.dp(120)*k*k
			ln := u.dp(sp.len) * (1 - age)
			col := orange.Mix(warm, sp.hue)
			ex, ey := cx+dx*d, cy+dyy
			c.Line(ex-dx*ln, ey-dy*ln, ex, ey, u.dp(2.3)*(1-0.5*age), al(col, 1-age*age))
			c.FillCircle(ex, ey, u.dp(1.9)*(1-age), al(warm, 1-age))
		}
	}

	// the logo: struck into place with an overshoot, then it floats up to the top bar while fading out
	if t > splashStrike {
		k := t - splashStrike
		size := logoSize * (0.4 + 0.6*easeOutBack(k/0.55))
		lx, ly := cx, cy
		alpha := clamp01(k / 0.18)
		if fadeT > 0 {
			if a.scr == ScrWelcome && !s.landing.Empty() {
				// the first run: the logo settles on the logo of the Welcome page underneath
				m := easeInOut(fadeT / 0.85)
				tx, ty := float32(s.landing.Min.X+s.landing.Max.X)/2, float32(s.landing.Min.Y+s.landing.Max.Y)/2
				ts := float32(s.landing.Dx())
				size = lerp(size, ts, m)
				lx, ly = lerp(cx, tx, m), lerp(cy, ty, m)
				alpha = 1
				if fadeT > 0.9 {
					alpha = clamp01((1 - fadeT) / 0.1)
				}
			} else {
				// otherwise the logo stays where it was struck: it opens up a little and dissolves with the rest
				m := clamp01(fadeT / 0.7)
				size *= 1 + 0.1*easeOutCubic(m)
				alpha = 1 - easeInOut(m)
			}
		}
		u.DrawLogo(lx-size/2, ly-size/2, size, uint8(255*alpha))
	}

	// ---- 4. the name, letter by letter with a shine, the tagline and the gizmo
	if t > 1.85 {
		wf := u.F(7, 42)
		const word = "FORGE"
		sp := u.dp(15)
		wd := wf.WidthSp(word, sp) - sp
		x := cx - wd/2
		y := cy + logoSize/2 + u.dp(30)
		shine := (t - 2.25) / 0.7 // a bright band travels along the word
		for i, ch := range word {
			e := easeOutCubic((t - 1.88 - float32(i)*0.075) / 0.32)
			if e > 0 {
				col := th.Text
				cw := wf.Width(string(ch))
				mid := (x - (cx - wd/2) + cw/2) / wd
				if d := 1 - clamp01(absf(mid-shine)*4.5); shine > -0.1 && shine < 1.1 && d > 0 {
					col = col.Mix(orange, d*0.9)
				}
				c.Text(wf, string(ch), x, y+wf.Ascent+(1-e)*u.dp(18), al(col, e))
			}
			x += wf.Width(string(ch)) + sp
		}
		y += wf.Ascent + wf.Descent + u.dp(10)
		bw := u.dp(88) * easeOutCubic((t-2.2)/0.45)
		c.FillRoundRect(cx-bw/2, y, bw, u.dp(4), u.dp(2), al(steel, 1))
		c.FillRoundRect(cx-bw/2, y, bw*0.34, u.dp(4), u.dp(2), al(orange, 1))
		y += u.dp(4) + u.dp(16)
		tf := u.F(5, 14.5)
		tag := "A 3D mesh editor"
		e := clamp01((t - 2.35) / 0.45)
		c.Text(tf, tag, cx-tf.Width(tag)/2, y+tf.Ascent+(1-e)*u.dp(8), al(th.Muted, e))
	}
	if t > 2.0 {
		k := easeOutBack((t - 2.0) / 0.5)
		r := u.dp(30)
		if a.scr != ScrWelcome || true {
			u.drawAxisGizmoFaded(W-r-u.dp(26), H-r-u.dp(34), r, k, g)
		}
	}
	// version, bottom left
	if t > 0.5 {
		vf := u.F(4, 12)
		e := clamp01((t - 0.5) / 0.5)
		c.Text(vf, "Forge  \u00b7  Version "+a.Version, u.dp(22), H-u.dp(26), al(th.Muted, e))
	}

	// the studio, bottom center
	if t > 0.9 {
		e := clamp01((t - 0.9) / 0.6)
		tile := u.dp(22)
		wdt := u.devByWidth(tile, false)
		u.DrawDevBy(cx-wdt/2, H-u.dp(30), tile, false, al(gfx.RGB(0xffffff), e).A)
	}

	// hairline progress along the bottom edge
	c.FillRectF(0, H-u.dp(3), W*clamp01(t/(T-F)), u.dp(3), al(orange.WithAlpha(230), 1))
	c.FillRectF(0, H-u.dp(3), W*clamp01(t/(T-F))*0.0, u.dp(3), al(orange, 1))
	u.Wake(16 * time.Millisecond)
}

// blendOver mixes the picture src over dst: alpha 255 shows only src, 0 leaves dst as it is.
func blendOver(dst, src []uint8, alpha uint32) {
	if alpha == 0 {
		return
	}
	n := len(dst)
	if len(src) < n {
		n = len(src)
	}
	for i := 0; i+3 < n; i += 4 {
		for k := 0; k < 3; k++ {
			d, s := int32(dst[i+k]), int32(src[i+k])
			dst[i+k] = uint8(d + (s-d)*int32(alpha)/255)
		}
	}
}

type bgKey struct {
	w, h   int
	bg, hd gfx.Color
	sc     float32
}

// splashBackdrop paints the plain backdrop of the animation: the app's background, the spotlight, the grid and
// the two axes.
func (a *App) splashBackdrop(W, H, t, fadeT, g float32, al func(gfx.Color, float32) gfx.Color, cx, cy float32) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	if fadeT > 0 { // ...while the backdrop dissolves into the app underneath
		c.FillRectF(0, 0, W, H, th.Bg.WithAlpha(uint8(255*(1-easeInOut(fadeT)))))
	} else {
		c.Clear(th.Bg)
	}
	// ---- backdrop: a soft spotlight that warms up when the logo is struck
	if g > 0 {
		radii := make([]float32, 7)
		for i := range radii {
			radii[i] = maxf(W, H) * (0.62 - 0.07*float32(i))
		}
		discStack(c, cx, cy, radii, al(th.Header.WithAlpha(22), clamp01(t/0.5)))
	}

	// ---- 1. the viewport grid and axes, sweeping out from the origin
	reveal := easeOutCubic(t/0.9) * maxf(W, H) * 0.75
	if g > 0 && t > 0 {
		step := u.dp(36)
		n := int(maxf(W, H)/step/2) + 2
		for i := -n; i <= n; i++ {
			d := float32(abs(i)) * step
			f := clamp01((reveal-d)/u.dp(160)) * clamp01(1-d/(maxf(W, H)*0.62))
			if f <= 0 {
				continue
			}
			col := th.GridMinor
			if i%5 == 0 {
				col = th.GridMajor
			}
			x, y := cx+float32(i)*step, cy+float32(i)*step
			c.VLine(round(x), 0, round(H), al(col, f*0.9))
			c.HLine(0, round(W), round(y), al(col, f*0.9))
		}
		// the axes grow from the origin in both directions and fade towards their ends
		ax := easeOutCubic((t - 0.1) / 0.75)
		th2 := maxi(1, int(u.Sc+0.5))
		const segs = 28
		for _, side := range []float32{-1, 1} {
			for k := 0; k < segs; k++ {
				p0, p1 := float32(k)/segs, float32(k+1)/segs
				if p0 > ax {
					break
				}
				f := (1 - p0) * 0.95
				l0, l1 := p0*W/2, minf(p1, ax)*W/2
				x0, x1 := cx+side*l0, cx+side*l1
				if x1 < x0 {
					x0, x1 = x1, x0
				}
				c.FillRect(image.Rect(round(x0), round(cy), round(x1)+1, round(cy)+th2), al(th.AxisX, f))
				v0, v1 := p0*H/2, minf(p1, ax)*H/2
				y0, y1 := cy+side*v0, cy+side*v1
				if y1 < y0 {
					y0, y1 = y1, y0
				}
				c.FillRect(image.Rect(round(cx), round(y0), round(cx)+th2, round(y1)+1), al(th.AxisY, f))
			}
		}
	}
}

// discStack paints concentric discs of one translucent color, largest first (radii must be descending).
// It is what a stack of FillCircle calls looks like, but built from one horizontal span per ring and row, so a
// window-sized spotlight costs about one pass over the pixels instead of one anti-aliased path fill per disc.
func discStack(c *gfx.Canvas, cx, cy float32, radii []float32, col gfx.Color) {
	alphas := make([]uint8, len(radii))
	for i := range alphas {
		alphas[i] = col.A
	}
	discStackA(c, cx, cy, radii, alphas, col)
}

// discStackA is discStack with an alpha of its own for every disc (col.A is ignored).
func discStackA(c *gfx.Canvas, cx, cy float32, radii []float32, alphas []uint8, col gfx.Color) {
	n := len(radii)
	if n == 0 || len(alphas) < n {
		return
	}
	layer := make([]uint8, n+1) // alpha of a pixel that lies inside the first k discs
	keep := 1.0
	for k := 1; k <= n; k++ {
		keep *= 1 - float64(alphas[k-1])/255
		layer[k] = uint8(255*(1-keep) + 0.5)
	}
	half := func(r, dy float32) float32 { // half the width of a disc of radius r on the row at distance dy
		if dy >= r {
			return 0
		}
		return float32(math.Sqrt(float64(r*r - dy*dy)))
	}
	y0, y1 := int(cy-radii[0])-1, int(cy+radii[0])+2
	if y0 < 0 {
		y0 = 0
	}
	if y1 > c.Height() {
		y1 = c.Height()
	}
	for y := y0; y < y1; y++ {
		dy := absf(float32(y) + 0.5 - cy)
		for k := 1; k <= n; k++ {
			outer := half(radii[k-1], dy)
			if outer <= 0 {
				break
			}
			inner := float32(0)
			if k < n {
				inner = half(radii[k], dy)
			}
			if layer[k] == 0 {
				continue
			}
			cc := col.WithAlpha(layer[k])
			if inner <= 0 {
				c.FillRectF(cx-outer, float32(y), 2*outer, 1, cc)
			} else {
				c.FillRectF(cx-outer, float32(y), outer-inner, 1, cc)
				c.FillRectF(cx+inner, float32(y), outer-inner, 1, cc)
			}
		}
	}
}

func absf(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// drawAxisGizmoFaded is the orientation gizmo with an extra overall fade g.
func (u *UI) drawAxisGizmoFaded(gx, gy, r, k, g float32) {
	if g <= 0 {
		return
	}
	u.drawAxisGizmo(gx, gy, r, clamp01(k)*g)
}

// drawPageLoader is the short animation shown while an information page opens.
func (a *App) drawPageLoader(cx, cy, cw, ch float32) {
	u, th := a.UI, a.UI.Th
	now := u.In.Now
	mx, my := cx+cw/2, cy+ch/2-u.dp(26)
	r := u.dp(38)
	size := u.dp(46)
	u.DrawLogo(mx-size/2, my-size/2, size, 255)
	u.Spinner(mx, my, r, u.dp(4))
	f := u.F(6, 16)
	label := "Opening " + a.infoLabel
	u.Text(f, label, mx-f.Width(label)/2, my+r+u.dp(34)+f.Ascent, th.Text)
	sf := u.F(4, 13)
	hint := "Just a moment..."
	u.Text(sf, hint, mx-sf.Width(hint)/2, my+r+u.dp(34)+f.Ascent+f.Descent+u.dp(8)+sf.Ascent, th.Muted)
	if rem := a.infoUntil.Sub(now); rem > 0 {
		u.Wake(minDur(rem, 16*time.Millisecond))
	}
}

func minDur(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}

// SkipIntro turns the start-up animation off (used by the preview and tests).
func (a *App) SkipIntro() { a.splash.done = true }
