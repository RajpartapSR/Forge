package app

import (
	"image"

	"forge/gfx"
)

// The Forge mark is drawn as vectors, so it is sharp at every size and takes its colors from the theme: a brighter
// orange on the dark theme, a deeper one on the light theme, so it stands out against either page.

type logoColors struct{ top, bottom, spark gfx.Color }

// logoPalette is the three colors the mark uses on the current theme and accent: the accent itself, a little warmer
// and brighter at the top of the mark, a little deeper at its foot, with a lighter spark. With the Ember accent this
// is the Forge orange; every other accent gives the same mark in its own color.
func (u *UI) logoPalette() logoColors {
	th := u.Th
	h, s, v := rgbToHSV(th.Accent)
	if th.Dark {
		return logoColors{
			top:    hsvToRGB(h+9, minf(s, 0.9), 1),
			bottom: hsvToRGB(h-15, minf(s*1.05, 0.95), 1),
			spark:  hsvToRGB(h+14, s*0.62, 1),
		}
	}
	_ = v
	return logoColors{
		top:    hsvToRGB(h+3, minf(s, 1), 0.96),
		bottom: hsvToRGB(h-14, minf(s*1.0, 0.97), 0.85),
		spark:  hsvToRGB(h+12, minf(s, 1), 0.94),
	}
}

// rgbToHSV returns hue in degrees, saturation and value (0 to 1).
func rgbToHSV(c gfx.Color) (h, s, v float32) {
	r, g, b := float32(c.R)/255, float32(c.G)/255, float32(c.B)/255
	mx, mn := maxf(r, maxf(g, b)), minf(r, minf(g, b))
	v = mx
	d := mx - mn
	if mx > 0 {
		s = d / mx
	}
	if d == 0 {
		return 0, s, v
	}
	switch mx {
	case r:
		h = (g - b) / d
		if h < 0 {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, v
}

func hsvToRGB(h, s, v float32) gfx.Color {
	for h < 0 {
		h += 360
	}
	for h >= 360 {
		h -= 360
	}
	hh := h / 60
	i := int(hh)
	f := hh - float32(i)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	var r, g, b float32
	switch i {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return gfx.RGB(uint32(r*255+0.5)<<16 | uint32(g*255+0.5)<<8 | uint32(b*255+0.5))
}

// logoPath puts one polygon of the mark, which lives on a 100 x 100 grid, into p for the square at (x, y).
func logoPath(p *gfx.Path, pts []float32, x, y, s float32) {
	k := s / 100
	for i := 0; i+1 < len(pts); i += 2 {
		px, py := x+pts[i]*k, y+pts[i+1]*k
		if i == 0 {
			p.Move(px, py)
		} else {
			p.Line(px, py)
		}
	}
	p.Close()
}

var logoScratch gfx.Path

// DrawLogo draws the Forge mark in the square whose top left corner is (x, y), with the given alpha (0-255).
func (u *UI) DrawLogo(x, y, size float32, alpha uint8) {
	if alpha == 0 || size < 2 {
		return
	}
	c := u.C
	pal := u.logoPalette()
	// the mark sits a little inside its square, so it has the same breathing room as a rounded app tile
	inset := size * 0.04
	x, y, s := x+inset, y+inset, size-2*inset
	// the color changes from top to bottom: paint it in thin bands, each clipped to whole pixels
	bands := int(s / 2.5)
	if bands < 3 {
		bands = 3
	}
	if bands > 40 {
		bands = 40
	}
	top, bot := int(y), int(y+s)+1
	x0, x1 := int(x)-1, int(x+s)+2
	for i := 0; i < bands; i++ {
		y0 := top + (bot-top)*i/bands
		y1 := top + (bot-top)*(i+1)/bands
		if y1 <= y0 {
			continue
		}
		t := (float32(y0+y1)/2 - y) / s
		col := pal.top.Mix(pal.bottom, clamp01(t)).WithAlpha(alpha)
		c.PushClip(image.Rect(x0, y0, x1, y1))
		logoScratch.Reset()
		logoPath(&logoScratch, logoF, x, y, s)
		logoPath(&logoScratch, logoAnvil, x, y, s)
		c.FillPath(&logoScratch, col)
		c.PopClip()
	}
	if s >= u.dp(26) { // the spark would only be a smudge on a small mark
		logoScratch.Reset()
		logoPath(&logoScratch, logoSpark, x, y, s)
		c.FillPath(&logoScratch, pal.spark.WithAlpha(alpha))
	}
}
