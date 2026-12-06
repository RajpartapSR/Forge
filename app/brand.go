package app

import (
	"math"

	"forge/gfx"
)

// The EmberForge Labs mark: two rounded right triangles, one larger than the other, set apart by a narrow gap. It is
// drawn as vectors (so it is sharp at every size) from geometry fitted to the supplied artwork, and it follows the
// interface: on a tile of the accent color it is dark ink on the theme's accent (exactly the artwork's orange and black
// in the default theme), and on its own it takes whatever color the surrounding text needs. It is the mark of the
// studio, not of the app: Forge's own icon is drawn by DrawLogo and stays as it is.

// brandCorner is one corner of a triangle on a 100 x 100 grid: where the straight edges would meet, and the radius
// of the rounding.
type brandCorner struct{ x, y, r float32 }

var brandTris = [2][3]brandCorner{
	{{55.9, 8.9, 5.27}, {-1.4, 27.15, 5.27}, {16.9, 84.5, 5.27}},   // the small one, to the left
	{{21.4, 102.0, 7.55}, {102.1, 72.4, 7.55}, {72.5, -8.3, 7.55}}, // the large one, to the right
}

// brandPath adds both triangles to p for the square at (x, y) with side s.
func brandPath(p *gfx.Path, x, y, s float32) {
	k := s / 100
	for _, tri := range brandTris {
		var pt [3][2]float32
		for i, c := range tri {
			pt[i] = [2]float32{c.x, c.y}
		}
		for i := 0; i < 3; i++ {
			v, a, b := pt[i], pt[(i+1)%3], pt[(i+2)%3]
			r := tri[i].r
			e1x, e1y := unit(a[0]-v[0], a[1]-v[1]) // toward the next corner
			e2x, e2y := unit(b[0]-v[0], b[1]-v[1]) // toward the one before
			cosA := e1x*e2x + e1y*e2y
			ang := float32(math.Acos(float64(clampf(cosA, -1, 1))))
			t := r / float32(math.Tan(float64(ang)/2))
			p1x, p1y := v[0]+e1x*t, v[1]+e1y*t
			p2x, p2y := v[0]+e2x*t, v[1]+e2y*t
			h := 4 / 3 * float32(math.Tan(float64(math.Pi-ang)/4)) * r // the handle of the cubic that draws the arc
			sx, sy := x+p2x*k, y+p2y*k
			if i == 0 {
				p.Move(sx, sy)
			} else {
				p.Line(sx, sy)
			}
			p.Cubic(x+(p2x-e2x*h)*k, y+(p2y-e2y*h)*k, x+(p1x-e1x*h)*k, y+(p1y-e1y*h)*k, x+p1x*k, y+p1y*k)
		}
		p.Close()
	}
}

func unit(x, y float32) (float32, float32) {
	l := float32(math.Hypot(float64(x), float64(y)))
	if l == 0 {
		return 0, 0
	}
	return x / l, y / l
}

var brandScratch gfx.Path

// DrawBrandMark draws the two triangles alone, in col, in the square at (x, y) with side size.
func (u *UI) DrawBrandMark(x, y, size float32, col gfx.Color) {
	if size < 2 {
		return
	}
	brandScratch.Reset()
	brandPath(&brandScratch, x, y, size)
	u.C.FillPath(&brandScratch, col)
}

// DrawBrandTile draws the mark on a rounded tile of the accent color, the way the artwork has it: dark ink on the
// accent. The two follow the theme and the accent the user chose.
func (u *UI) DrawBrandTile(x, y, size float32, alpha uint8) {
	th := u.Th
	u.C.FillRoundRect(x, y, size, size, size*0.24, th.Accent.WithAlpha(mulA(th.Accent.A, alpha)))
	in := size * 0.64
	u.DrawBrandMark(x+(size-in)/2, y+(size-in)/2, in, th.OnAccent.WithAlpha(mulA(th.OnAccent.A, alpha)))
}

// Studio is the name of the studio behind Forge.
const (
	studioName = "EmberForge Labs"
	devByLine  = "Developed By " + studioName
	// soloLine says in a plain, professional way who is behind Forge.
	soloLine = "Forge is designed, built and supported by one independent developer, working under the EmberForge Labs name."
)

// devByWidth is how wide the "Developed By EmberForge Labs" line is at the given tile size.
func (u *UI) devByWidth(tile float32, small bool) float32 {
	f1, f2 := u.devByFonts(small)
	return tile + u.dp(8) + f1.Width("Developed By ") + f2.Width(studioName)
}

func (u *UI) devByFonts(small bool) (*gfx.Face, *gfx.Face) {
	if small {
		return u.F(4, 12), u.F(6, 12.5)
	}
	return u.F(4, 13), u.F(6, 13.5)
}

// DrawDevBy draws the mark on its tile followed by "Developed By EmberForge Labs", starting at x with the line's
// vertical middle at cy, and returns its width. dim lowers the strength of the words for places where the line should
// be quiet (the opening film); alpha 255 is full strength.
func (u *UI) DrawDevBy(x, cy, tile float32, small bool, alpha uint8) float32 {
	return u.DrawDevByColors(x, cy, tile, small, alpha, u.Th.Muted, u.Th.Text)
}

// DrawDevByColors is DrawDevBy with the colors of the words given (the Welcome pages have a palette of their own).
func (u *UI) DrawDevByColors(x, cy, tile float32, small bool, alpha uint8, muted, strong gfx.Color) float32 {
	f1, f2 := u.devByFonts(small)
	u.DrawBrandTile(x, cy-tile/2, tile, alpha)
	tx := x + tile + u.dp(8)
	u.C.Text(f1, "Developed By ", tx, cy+(f1.Ascent-f1.Descent)/2, muted.WithAlpha(mulA(muted.A, alpha)))
	tx += f1.Width("Developed By ")
	u.C.Text(f2, studioName, tx, cy+(f2.Ascent-f2.Descent)/2, strong.WithAlpha(mulA(strong.A, alpha)))
	return u.devByWidth(tile, small)
}

func mulA(a, b uint8) uint8 { return uint8(int(a) * int(b) / 255) }
