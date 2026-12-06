package app

import (
	"forge/gfx"
	"image"
	"math"
)

func round(f float32) int { return int(math.Floor(float64(f) + 0.5)) }

func roundRectOf(x, y, w, h float32) image.Rectangle {
	return image.Rect(round(x), round(y), round(x+w), round(y+h))
}

// Chrome is the color set for the window's title bar.
type Chrome struct {
	Caption, Text, Border gfx.Color
	DarkGlyphs            bool // light caption buttons (for a dark caption); false = dark buttons
}

func chromeOf(th *Theme) Chrome {
	c := Chrome{Caption: th.Header, Text: th.Text, Border: th.Seam}
	c.DarkGlyphs = relLuminance(c.Caption) < 0.179 // white buttons on a dark caption, black on a light one
	return c
}

func relLuminance(c gfx.Color) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}
