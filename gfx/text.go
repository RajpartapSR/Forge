package gfx

import (
	"image"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type glyph struct {
	mask   *image.Alpha
	ox, oy int
	adv    float32
}

// Face is one font at one pixel size, with a glyph cache.
type Face struct {
	face    font.Face
	glyphs  map[rune]*glyph
	Ascent  float32
	Descent float32
	Height  float32 // natural line height
	Size    float32
}

// Family holds a font file and its sized faces.
type Family struct {
	f     *opentype.Font
	faces map[int]*Face
}

func NewFamily(data []byte) (*Family, error) {
	f, err := opentype.Parse(data)
	if err != nil {
		return nil, err
	}
	return &Family{f: f, faces: map[int]*Face{}}, nil
}

// At returns the face for a pixel size.
func (fam *Family) At(px float32) *Face {
	key := int(px*4 + 0.5)
	if fc, ok := fam.faces[key]; ok {
		return fc
	}
	face, err := opentype.NewFace(fam.f, &opentype.FaceOptions{Size: float64(key) / 4, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err)
	}
	m := face.Metrics()
	fc := &Face{face: face, glyphs: map[rune]*glyph{}, Size: float32(key) / 4,
		Ascent: fx(m.Ascent), Descent: fx(m.Descent), Height: fx(m.Height)}
	fam.faces[key] = fc
	return fc
}

func fx(v fixed.Int26_6) float32 { return float32(v) / 64 }

func (f *Face) glyph(r rune) *glyph {
	if g, ok := f.glyphs[r]; ok {
		return g
	}
	dr, mask, mp, adv, ok := f.face.Glyph(fixed.Point26_6{}, r)
	g := &glyph{adv: fx(adv)}
	if ok && mask != nil && !dr.Empty() {
		a := image.NewAlpha(image.Rect(0, 0, dr.Dx(), dr.Dy()))
		if src, isA := mask.(*image.Alpha); isA {
			for y := 0; y < dr.Dy(); y++ {
				copy(a.Pix[y*a.Stride:y*a.Stride+dr.Dx()], src.Pix[(mp.Y+y)*src.Stride+mp.X:(mp.Y+y)*src.Stride+mp.X+dr.Dx()])
			}
		} else {
			for y := 0; y < dr.Dy(); y++ {
				for x := 0; x < dr.Dx(); x++ {
					_, _, _, al := mask.At(mp.X+x, mp.Y+y).RGBA()
					a.Pix[y*a.Stride+x] = uint8(al >> 8)
				}
			}
		}
		g.mask, g.ox, g.oy = a, dr.Min.X, dr.Min.Y
	}
	f.glyphs[r] = g
	return g
}

// Width measures a single line of text, with optional extra letter spacing.
func (f *Face) Width(s string) float32 { return f.WidthSp(s, 0) }

func (f *Face) WidthSp(s string, sp float32) float32 {
	var w float32
	for _, r := range s {
		w += f.glyph(r).adv + sp
	}
	return w
}

// Text draws one line with its baseline at y.
func (c *Canvas) Text(f *Face, s string, x, y float32, col Color) { c.TextSp(f, s, x, y, 0, col) }

func (c *Canvas) TextSp(f *Face, s string, x, y, sp float32, col Color) {
	cl := c.clip
	if c.Skip || cl.Empty() || col.A == 0 {
		return
	}
	by := round(y)
	if by-int(f.Ascent)-4 > cl.Max.Y || by+int(f.Descent)+4 < cl.Min.Y {
		return
	}
	pen := x
	pix, stride := c.Img.Pix, c.Img.Stride
	for _, r := range s {
		g := f.glyph(r)
		if g.mask != nil {
			gx, gy := round(pen)+g.ox, by+g.oy
			bw, bh := g.mask.Rect.Dx(), g.mask.Rect.Dy()
			x0, y0, x1, y1 := gx, gy, gx+bw, gy+bh
			if x1 > cl.Min.X && x0 < cl.Max.X && y1 > cl.Min.Y && y0 < cl.Max.Y {
				sx0, sy0 := 0, 0
				if x0 < cl.Min.X {
					sx0 = cl.Min.X - x0
					x0 = cl.Min.X
				}
				if y0 < cl.Min.Y {
					sy0 = cl.Min.Y - y0
					y0 = cl.Min.Y
				}
				if x1 > cl.Max.X {
					x1 = cl.Max.X
				}
				if y1 > cl.Max.Y {
					y1 = cl.Max.Y
				}
				for yy := y0; yy < y1; yy++ {
					mrow := g.mask.Pix[(sy0+yy-y0)*g.mask.Stride+sx0:]
					o := yy*stride + x0*4
					for xx := 0; xx < x1-x0; xx++ {
						a := uint32(mrow[xx])
						if a != 0 {
							a = a * uint32(col.A) / 255
							ia := 255 - a
							pix[o] = uint8((uint32(col.R)*a + uint32(pix[o])*ia + 127) / 255)
							pix[o+1] = uint8((uint32(col.G)*a + uint32(pix[o+1])*ia + 127) / 255)
							pix[o+2] = uint8((uint32(col.B)*a + uint32(pix[o+2])*ia + 127) / 255)
							pix[o+3] = 255
						}
						o += 4
					}
				}
			}
		}
		pen += g.adv + sp
	}
}

// Wrap breaks text into lines that fit maxW (hard newlines are kept).
func (f *Face) Wrap(s string, maxW float32) []string {
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		if para == "" {
			lines = append(lines, "")
			continue
		}
		words := strings.Fields(para)
		cur := ""
		curW := float32(0)
		space := f.glyph(' ').adv
		for _, w := range words {
			ww := f.Width(w)
			if cur == "" {
				cur, curW = w, ww
			} else if curW+space+ww <= maxW {
				cur += " " + w
				curW += space + ww
			} else {
				lines = append(lines, cur)
				cur, curW = w, ww
			}
			// very long single word: hard split
			for curW > maxW && utf8.RuneCountInString(cur) > 1 {
				rs := []rune(cur)
				k := len(rs) - 1
				for k > 1 && f.Width(string(rs[:k])) > maxW {
					k--
				}
				lines = append(lines, string(rs[:k]))
				cur = string(rs[k:])
				curW = f.Width(cur)
			}
		}
		lines = append(lines, cur)
	}
	return lines
}

// Fit shortens s with an ellipsis so that it fits maxW.
func (f *Face) Fit(s string, maxW float32) string {
	if f.Width(s) <= maxW {
		return s
	}
	rs := []rune(s)
	for len(rs) > 0 && f.Width(string(rs)+"…") > maxW {
		rs = rs[:len(rs)-1]
	}
	return string(rs) + "…"
}
