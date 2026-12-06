package core

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strconv"

	xdraw "golang.org/x/image/draw"
)

// Changing the pictures of materials: color adjustments, flipping, turning, resizing, making a picture tile,
// filling, and storing a painted picture. Every method makes the material's new picture as one undo step. Faces
// keep their material and their coordinates; only the picture changes.

// PictureImage decodes a material's picture.
func PictureImage(mt *Material) (*image.NRGBA, error) {
	if mt == nil || mt.Missing {
		return nil, errTexture
	}
	im, err := png.Decode(bytes.NewReader(mt.PNG))
	if err != nil {
		return nil, errTexture
	}
	b := im.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return nil, errTexture
	}
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), im, b.Min, draw.Src)
	return dst, nil
}

func encodePicture(im *image.NRGBA) ([]byte, bool) {
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&out, im); err != nil || out.Len() > 96<<20 {
		return nil, false
	}
	return out.Bytes(), true
}

func (m *Model) pictureOf(i int) *Material {
	m.mu.Lock()
	defer m.mu.Unlock()
	if i < 1 || i > len(m.Mats) {
		return nil
	}
	return m.Mats[i-1]
}

// store gives material i its new picture, if material i is still the one the picture was made from.
func (m *Model) store(i int, from *Material, im *image.NRGBA) *Material {
	data, ok := encodePicture(im)
	if !ok {
		return nil
	}
	nm := &Material{Name: from.Name, File: from.File, PNG: data, W: im.Rect.Dx(), H: im.Rect.Dy()}
	m.mu.Lock()
	defer m.mu.Unlock()
	if i < 1 || i > len(m.Mats) || m.Mats[i-1] != from {
		return nil
	}
	m.pushLocked()
	m.Mats[i-1] = nm
	m.rev++
	return nm
}

// EditPicture changes a material's picture with f (which may return a picture of another size). It returns the
// new material, or nil when the picture was not changed (missing, unreadable, or f gave nothing).
func (m *Model) EditPicture(i int, f func(*image.NRGBA) *image.NRGBA) *Material {
	from := m.pictureOf(i)
	im, err := PictureImage(from)
	if err != nil {
		return nil
	}
	out := f(im)
	if out == nil || out.Rect.Dx() < 1 || out.Rect.Dy() < 1 || out.Rect.Dx() > MaxTextureSide || out.Rect.Dy() > MaxTextureSide {
		return nil
	}
	return m.store(i, from, out)
}

// SetPicture stores a painted picture as the picture of material i (one undo step).
func (m *Model) SetPicture(i int, im *image.NRGBA) *Material {
	from := m.pictureOf(i)
	if from == nil || from.Missing || im == nil {
		return nil
	}
	return m.store(i, from, im)
}

// Adjust describes color changes: each from -100 to 100 (Hue is in degrees, -180 to 180).
type Adjust struct {
	Brightness, Contrast, Saturation, Hue float32
}

func (a Adjust) none() bool {
	return a.Brightness == 0 && a.Contrast == 0 && a.Saturation == 0 && a.Hue == 0
}

func clamp01(v float64) float64 { return math.Max(0, math.Min(1, v)) }

func rgbToHSV(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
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
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return
}

func hsvToRGB(h, s, v float64) (r, g, b float64) {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	mm := v - c
	switch int(h / 60) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return r + mm, g + mm, b + mm
}

func adjustImage(im *image.NRGBA, a Adjust) *image.NRGBA {
	out := image.NewNRGBA(im.Rect)
	copy(out.Pix, im.Pix)
	bright := float64(a.Brightness) / 100
	cf := 1.0
	if a.Contrast != 0 {
		c := float64(a.Contrast) * 2.55
		cf = (259 * (c + 255)) / (255 * (259 - c))
	}
	sat := 1 + float64(a.Saturation)/100
	for i := 0; i+3 < len(out.Pix); i += 4 {
		r, g, b := float64(out.Pix[i])/255, float64(out.Pix[i+1])/255, float64(out.Pix[i+2])/255
		if a.Hue != 0 || a.Saturation != 0 {
			h, s, v := rgbToHSV(r, g, b)
			r, g, b = hsvToRGB(h+float64(a.Hue), clamp01(s*sat), v)
		}
		if a.Contrast != 0 {
			r, g, b = (r-0.5)*cf+0.5, (g-0.5)*cf+0.5, (b-0.5)*cf+0.5
		}
		r, g, b = r+bright, g+bright, b+bright
		out.Pix[i] = uint8(math.Round(clamp01(r) * 255))
		out.Pix[i+1] = uint8(math.Round(clamp01(g) * 255))
		out.Pix[i+2] = uint8(math.Round(clamp01(b) * 255))
	}
	return out
}

// AdjustPicture changes brightness, contrast, saturation and hue of a picture.
func (m *Model) AdjustPicture(i int, a Adjust) *Material {
	if a.none() || a.Brightness != a.Brightness || a.Contrast != a.Contrast || a.Saturation != a.Saturation || a.Hue != a.Hue {
		return nil
	}
	clampTo := func(v, lim float32) float32 {
		return float32(math.Max(-float64(lim), math.Min(float64(lim), float64(v))))
	}
	a = Adjust{clampTo(a.Brightness, 100), clampTo(a.Contrast, 100), clampTo(a.Saturation, 100), clampTo(a.Hue, 180)}
	return m.EditPicture(i, func(im *image.NRGBA) *image.NRGBA { return adjustImage(im, a) })
}

// FlipPicture mirrors a picture left to right, or top to bottom when vertical is set.
func (m *Model) FlipPicture(i int, vertical bool) *Material {
	return m.EditPicture(i, func(im *image.NRGBA) *image.NRGBA {
		w, h := im.Rect.Dx(), im.Rect.Dy()
		out := image.NewNRGBA(im.Rect)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				sx, sy := x, y
				if vertical {
					sy = h - 1 - y
				} else {
					sx = w - 1 - x
				}
				copy(out.Pix[y*out.Stride+x*4:y*out.Stride+x*4+4], im.Pix[sy*im.Stride+sx*4:sy*im.Stride+sx*4+4])
			}
		}
		return out
	})
}

// RotatePicture turns a picture a quarter turn (clockwise or counter-clockwise); its width and height swap.
func (m *Model) RotatePicture(i int, clockwise bool) *Material {
	return m.EditPicture(i, func(im *image.NRGBA) *image.NRGBA {
		w, h := im.Rect.Dx(), im.Rect.Dy()
		out := image.NewNRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dx, dy := h-1-y, x // clockwise
				if !clockwise {
					dx, dy = y, w-1-x
				}
				copy(out.Pix[dy*out.Stride+dx*4:dy*out.Stride+dx*4+4], im.Pix[y*im.Stride+x*4:y*im.Stride+x*4+4])
			}
		}
		return out
	})
}

// ResizePicture scales a picture to a new size (1 to MaxTextureSide on each side).
func (m *Model) ResizePicture(i, w, h int) *Material {
	if w < 1 || h < 1 || w > MaxTextureSide || h > MaxTextureSide {
		return nil
	}
	return m.EditPicture(i, func(im *image.NRGBA) *image.NRGBA {
		if im.Rect.Dx() == w && im.Rect.Dy() == h {
			return nil
		}
		out := image.NewNRGBA(image.Rect(0, 0, w, h))
		xdraw.CatmullRom.Scale(out, out.Bounds(), im, im.Bounds(), xdraw.Src, nil)
		return out
	})
}

func smooth(t float64) float64 { return t * t * (3 - 2*t) }

// MakeTileable blends the edges of a picture so that copies placed side by side show no seam: near the edges
// the picture is mixed with a copy of itself shifted by half its size, which is continuous across the edge.
func (m *Model) MakeTileable(i int) *Material {
	return m.EditPicture(i, func(im *image.NRGBA) *image.NRGBA {
		w, h := im.Rect.Dx(), im.Rect.Dy()
		out := image.NewNRGBA(im.Rect)
		wx := make([]float64, w)
		for x := range wx {
			wx[x] = smooth(1 - math.Abs(2*(float64(x)+0.5)/float64(w)-1))
		}
		for y := 0; y < h; y++ {
			wy := smooth(1 - math.Abs(2*(float64(y)+0.5)/float64(h)-1))
			sy := (y + h/2) % h
			for x := 0; x < w; x++ {
				sx := (x + w/2) % w
				k := wx[x] * wy
				o, so, d := y*im.Stride+x*4, sy*im.Stride+sx*4, y*out.Stride+x*4
				// mix with the opacity as weight, so see-through parts do not turn dark
				a1, a2 := float64(im.Pix[o+3])*k, float64(im.Pix[so+3])*(1-k)
				tot := a1 + a2
				if tot > 0 {
					for c := 0; c < 3; c++ {
						out.Pix[d+c] = uint8(math.Round((float64(im.Pix[o+c])*a1 + float64(im.Pix[so+c])*a2) / tot))
					}
				}
				out.Pix[d+3] = uint8(math.Round(float64(im.Pix[o+3])*k + float64(im.Pix[so+3])*(1-k)))
			}
		}
		return out
	})
}

// FillPicture paints the whole picture in one color.
func (m *Model) FillPicture(i int, c color.NRGBA) *Material {
	return m.EditPicture(i, func(im *image.NRGBA) *image.NRGBA {
		out := image.NewNRGBA(im.Rect)
		draw.Draw(out, out.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		return out
	})
}

// uniqueMatNameLocked makes a material name that no other material has.
func (m *Model) uniqueMatNameLocked(base string) string {
	used := map[string]bool{}
	for _, x := range m.Mats {
		if x != nil {
			used[x.Name] = true
		}
	}
	if !used[base] {
		return base
	}
	for n := 2; ; n++ {
		if s := base + "-" + strconv.Itoa(n); !used[s] {
			return s
		}
	}
}

// NewBlankMaterial adds a new picture of one color (one undo step) and returns its number, or 0 when it
// cannot be made.
func (m *Model) NewBlankMaterial(name string, w, h int, c color.NRGBA) int {
	if w < 1 || h < 1 || w > MaxTextureSide || h > MaxTextureSide {
		return 0
	}
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(im, im.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	data, ok := encodePicture(im)
	if !ok {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.liveMats() >= MaxMaterials {
		return 0
	}
	m.pushLocked()
	nm := &Material{Name: m.uniqueMatNameLocked(cleanMatName(name, "")), File: "", PNG: data, W: w, H: h}
	nm.File = nm.Name + ".png"
	return m.addMaterialLocked(nm)
}
