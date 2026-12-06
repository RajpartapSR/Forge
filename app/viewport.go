package app

import "math"

// GridSteps are the anchor grid spacings, coarse to fine as you zoom in.
var GridSteps = [7]float32{160, 80, 40, 20, 10, 5, 2.5}

// Viewport maps model coordinates to screen pixels (Y points up in the model).
type Viewport struct {
	OffX, OffY    float32
	Scale         float32
	Width, Height float32
	MinScale      float32
	MaxScale      float32
}

func NewViewport() *Viewport {
	return &Viewport{Scale: 1, Width: 1, Height: 1, MinScale: 0.2, MaxScale: 400}
}

func (v *Viewport) SX(x float32) float32 { return (x - v.OffX) * v.Scale }
func (v *Viewport) SY(y float32) float32 { return v.Height - (y-v.OffY)*v.Scale }
func (v *Viewport) WX(x float32) float32 { return x/v.Scale + v.OffX }
func (v *Viewport) WY(y float32) float32 { return (v.Height-y)/v.Scale + v.OffY }

func (v *Viewport) Clamp(s float32) float32 {
	return float32(math.Max(float64(v.MinScale), math.Min(float64(v.MaxScale), float64(s))))
}

func (v *Viewport) Pan(dx, dy float32) {
	v.OffX += dx / v.Scale
	v.OffY -= dy / v.Scale
}

// ZoomAt scales around the screen point (fx, fy), keeping it fixed.
func (v *Viewport) ZoomAt(factor, fx, fy float32) {
	ns := v.Clamp(v.Scale * factor)
	if ns == v.Scale {
		return
	}
	wx, wy := v.WX(fx), v.WY(fy)
	v.Scale = ns
	v.OffX = wx - fx/ns
	v.OffY = wy - (v.Height-fy)/ns
}

func (v *Viewport) CenterOrigin() {
	v.Scale = v.Clamp(v.Height / 200)
	v.OffX = -(v.Width / v.Scale) * 0.5
	v.OffY = -(v.Height / v.Scale) * 0.5
}

// Fit zooms so the box (x0..x1, y0..y1) fills the view.
func (v *Viewport) Fit(x0, x1, y0, y1 float32) {
	w, h := x1-x0, y1-y0
	// leave a margin on every side and make sure both the width and the height fit
	padX := float32(math.Max(20, float64(v.Width)*0.1))
	padY := float32(math.Max(20, float64(v.Height)*0.1))
	s := float32(math.Inf(1))
	if w > 0 {
		s = float32(math.Min(float64(s), float64((v.Width-padX)/w)))
	}
	if h > 0 {
		s = float32(math.Min(float64(s), float64((v.Height-padY)/h)))
	}
	if s != s {
		s = v.MaxScale
	}
	if math.IsInf(float64(s), 0) {
		s = v.MaxScale
	}
	v.Scale = v.Clamp(s)
	v.OffX = (x1+x0)*0.5 - (v.Width/v.Scale)*0.5
	v.OffY = (y1+y0)*0.5 - (v.Height/v.Scale)*0.5
}

// lowEdge is the zoom below which the grid step grows: the table's coarsest step stays a sensible distance apart down to here.
const lowEdge = 0.2

// gridUnit is the zoom that one step of the coarse grid table covers: the table runs from Scale 0 up to about 6.7.
const gridUnit = 6.7 / float32(len(GridSteps))

// GridIndex is the place in GridSteps for the zoom (the last one once the table has run out).
func (v *Viewport) GridIndex() int {
	i := int(v.Scale / gridUnit)
	if i < 0 {
		i = 0
	}
	if i > len(GridSteps)-1 {
		i = len(GridSteps) - 1
	}
	return i
}

// GridStep is the grid spacing for the zoom. Zooming in past the table keeps halving it each time the scale
// doubles, so the lines stay a sensible distance apart all the way to the closest zoom.
func (v *Viewport) GridStep() float32 {
	const edge = 6.7
	if v.Scale < lowEdge && v.Scale > 0 { // a very wide view (a huge model): the step doubles each time the scale halves
		k := int(math.Floor(math.Log2(float64(lowEdge / v.Scale))))
		if k > 24 {
			k = 24
		}
		return GridSteps[0] * float32(int(1)<<uint(k))
	}
	if v.Scale < edge {
		return GridSteps[v.GridIndex()]
	}
	k := int(math.Floor(math.Log2(float64(v.Scale / edge))))
	if k > 24 {
		k = 24
	}
	return GridSteps[len(GridSteps)-1] / float32(int(1)<<uint(k))
}

func FirstLine(from, step float32) float32 {
	return float32(math.Ceil(float64(from/step))) * step
}

func Snap(v, step float32) float32 { return float32(math.RoundToEven(float64(v/step))) * step }
