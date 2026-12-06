package app

import (
	"image"
	"math"

	"forge/gfx"
)

// hueColor returns the fully lit color with the given hue (degrees).
func hueColor(h, sat, val float32) gfx.Color {
	h = float32(math.Mod(float64(h), 360))
	if h < 0 {
		h += 360
	}
	hh := h / 60
	i := int(hh)
	f := hh - float32(i)
	p, q, t := val*(1-sat), val*(1-sat*f), val*(1-sat*(1-f))
	var r, g, b float32
	switch i {
	case 0:
		r, g, b = val, t, p
	case 1:
		r, g, b = q, val, p
	case 2:
		r, g, b = p, val, t
	case 3:
		r, g, b = p, q, val
	case 4:
		r, g, b = t, p, val
	default:
		r, g, b = val, p, q
	}
	return gfx.Color{R: uint8(r*255 + 0.5), G: uint8(g*255 + 0.5), B: uint8(b*255 + 0.5), A: 255}
}

// imageRect is the pixel rectangle of x, y, w, h (rounded to whole pixels).
func imageRect(x, y, w, h float32) image.Rectangle {
	return image.Rect(round(x), round(y), round(x+w), round(y+h))
}
