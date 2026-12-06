package gfx

// Color is a non-premultiplied RGBA color.
type Color struct{ R, G, B, A uint8 }

func RGB(hex uint32) Color {
	return Color{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}

func RGBA(hex uint32, a uint8) Color {
	c := RGB(hex)
	c.A = a
	return c
}

func (c Color) WithAlpha(a uint8) Color { c.A = a; return c }

// Mix returns c blended towards d by t (0..1).
func (c Color) Mix(d Color, t float32) Color {
	m := func(a, b uint8) uint8 { return uint8(float32(a)*(1-t) + float32(b)*t + 0.5) }
	return Color{m(c.R, d.R), m(c.G, d.G), m(c.B, d.B), m(c.A, d.A)}
}
