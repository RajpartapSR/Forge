package app

import (
	"time"

	"forge/gfx"
)

// The start-up screen: nothing but the Forge mark in the middle of the window with a loading line just below it. The
// mark fades in, the line fills up, then the whole screen fades into the app. A click or a key skips ahead.

const (
	splashTotal = 1700 * time.Millisecond
	splashFade  = 380 * time.Millisecond
	splashFill  = 1100 * time.Millisecond // how long the line takes to fill
)

type splashState struct {
	start  time.Time
	done   bool
	files  []string // files dropped or passed on the command line while the start-up screen shows
	warmed bool
}

// splashPhase says how the start-up screen takes part in this frame.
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
	a.drawShell(W, H)
}

// drawSplash paints the start-up screen over the whole window: the mark in the middle, the line under it.
func (a *App) drawSplash(W, H float32, now time.Time) {
	u, c, th := a.UI, a.UI.C, a.UI.Th
	s := &a.splash
	el := now.Sub(s.start)
	fadeT := clamp01(float32(el-(splashTotal-splashFade)) / float32(splashFade))
	g := 1 - easeInOut(fadeT) // everything fades together into the app below
	c.FillRectF(0, 0, W, H, th.Bg.WithAlpha(uint8(255*g+0.5)))

	in := clamp01(float32(el) / float32(300*time.Millisecond))
	size := u.dp(96) * (0.92 + 0.08*easeOutCubic(in))
	cx, cy := W/2, H/2
	u.DrawLogo(cx-size/2, cy-size/2, size, uint8(255*easeOutCubic(in)*g+0.5))

	p := easeInOut(clamp01(float32(el-150*time.Millisecond) / float32(splashFill)))
	lw := u.dp(220)
	a.drawLoadLine(cx-lw/2, cy+u.dp(48)+u.dp(30), lw, p, g*easeOutCubic(in))
	if el < splashTotal {
		u.Wake(16 * time.Millisecond)
	}
}

func absf(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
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

// SplashRunning says whether the start-up screen is still on. The preview tests use it.
func (a *App) SplashRunning() bool { return !a.splash.done }

// SkipIntro turns the start-up animation off (used by the preview and tests).
func (a *App) SkipIntro() { a.splash.done = true }
