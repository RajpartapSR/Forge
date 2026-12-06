package gfx

import "math"

// arcTo converts an SVG endpoint arc into cubic béziers.
func arcTo(x0, y0, rx, ry, rotDeg float32, large, sweep bool, x, y float32, cubic func(x1, y1, x2, y2, x, y float32)) {
	if rx == 0 || ry == 0 || (x0 == x && y0 == y) {
		cubic(x0, y0, x, y, x, y)
		return
	}
	rx64, ry64 := math.Abs(float64(rx)), math.Abs(float64(ry))
	phi := float64(rotDeg) * math.Pi / 180
	cp, sp := math.Cos(phi), math.Sin(phi)
	dx, dy := float64(x0-x)/2, float64(y0-y)/2
	x1p := cp*dx + sp*dy
	y1p := -sp*dx + cp*dy
	lam := x1p*x1p/(rx64*rx64) + y1p*y1p/(ry64*ry64)
	if lam > 1 {
		s := math.Sqrt(lam)
		rx64 *= s
		ry64 *= s
	}
	num := rx64*rx64*ry64*ry64 - rx64*rx64*y1p*y1p - ry64*ry64*x1p*x1p
	den := rx64*rx64*y1p*y1p + ry64*ry64*x1p*x1p
	co := 0.0
	if den != 0 && num > 0 {
		co = math.Sqrt(num / den)
	}
	if large == sweep {
		co = -co
	}
	cxp := co * rx64 * y1p / ry64
	cyp := -co * ry64 * x1p / rx64
	cx := cp*cxp - sp*cyp + float64(x0+x)/2
	cy := sp*cxp + cp*cyp + float64(y0+y)/2
	ang := func(ux, uy, vx, vy float64) float64 {
		a := math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
		return a
	}
	th1 := ang(1, 0, (x1p-cxp)/rx64, (y1p-cyp)/ry64)
	dth := ang((x1p-cxp)/rx64, (y1p-cyp)/ry64, (-x1p-cxp)/rx64, (-y1p-cyp)/ry64)
	if !sweep && dth > 0 {
		dth -= 2 * math.Pi
	} else if sweep && dth < 0 {
		dth += 2 * math.Pi
	}
	n := int(math.Ceil(math.Abs(dth) / (math.Pi / 2)))
	if n < 1 {
		n = 1
	}
	step := dth / float64(n)
	t := 4.0 / 3.0 * math.Tan(step/4)
	pt := func(a float64) (float64, float64, float64, float64) {
		ca, sa := math.Cos(a), math.Sin(a)
		px := cx + rx64*ca*cp - ry64*sa*sp
		py := cy + rx64*ca*sp + ry64*sa*cp
		dxx := -rx64*sa*cp - ry64*ca*sp
		dyy := -rx64*sa*sp + ry64*ca*cp
		return px, py, dxx, dyy
	}
	a := th1
	for i := 0; i < n; i++ {
		px, py, dx1, dy1 := pt(a)
		qx, qy, dx2, dy2 := pt(a + step)
		cubic(float32(px+t*dx1), float32(py+t*dy1), float32(qx-t*dx2), float32(qy-t*dy2), float32(qx), float32(qy))
		a += step
	}
}
