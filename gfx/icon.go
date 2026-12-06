package gfx

import (
	"strconv"
	"strings"
)

// Icon is a vector icon described by SVG style path data on a 24 unit grid.
type Icon struct {
	Parts []IconPart
}

type IconPart struct {
	Data   string
	Stroke float32 // 0 = fill
	Accent bool    // drawn in the accent tone by DrawIconDuo (plain DrawIcon uses one color)
}

// DrawIcon renders the icon into the square (x,y,size) in the given color.
func (c *Canvas) DrawIcon(ic *Icon, x, y, size float32, col Color) {
	c.DrawIconDuo(ic, x, y, size, col, col)
}

// DrawIconDuo renders a two-tone icon: parts marked Accent use accent, the rest use ink.
func (c *Canvas) DrawIconDuo(ic *Icon, x, y, size float32, ink, accent Color) {
	if c.Skip {
		return
	}
	if ic.needsMask() {
		c.drawIconMasks(ic, x, y, size, ink, accent)
		return
	}
	s := size / 24
	for _, part := range ic.Parts {
		col := ink
		if part.Accent {
			col = accent
		}
		var p Path
		subs := parsePathData(part.Data, &p, x, y, s)
		if part.Stroke == 0 {
			c.FillPath(&p, col)
			continue
		}
		var sp Path
		hw := part.Stroke * s / 2
		for _, poly := range subs {
			for i := 0; i+1 < len(poly.pts); i++ {
				addSegment(&sp, poly.pts[i][0], poly.pts[i][1], poly.pts[i+1][0], poly.pts[i+1][1], hw, true)
			}
			if poly.closed && len(poly.pts) > 1 {
				a, b := poly.pts[len(poly.pts)-1], poly.pts[0]
				addSegment(&sp, a[0], a[1], b[0], b[1], hw, true)
			}
		}
		c.FillPath(&sp, col)
	}
}

type subpath struct {
	pts    [][2]float32
	closed bool
}

type pathParser struct {
	s   string
	pos int
}

func (pp *pathParser) skipSep() {
	for pp.pos < len(pp.s) {
		c := pp.s[pp.pos]
		if c == ' ' || c == ',' || c == '\n' || c == '\t' || c == '\r' {
			pp.pos++
		} else {
			break
		}
	}
}

func (pp *pathParser) hasNumber() bool {
	pp.skipSep()
	if pp.pos >= len(pp.s) {
		return false
	}
	c := pp.s[pp.pos]
	return c == '-' || c == '+' || c == '.' || (c >= '0' && c <= '9')
}

func (pp *pathParser) num() float32 {
	pp.skipSep()
	st := pp.pos
	if pp.pos < len(pp.s) && (pp.s[pp.pos] == '-' || pp.s[pp.pos] == '+') {
		pp.pos++
	}
	dot := false
	for pp.pos < len(pp.s) {
		c := pp.s[pp.pos]
		if c >= '0' && c <= '9' {
			pp.pos++
		} else if c == '.' && !dot {
			dot = true
			pp.pos++
		} else {
			break
		}
	}
	v, _ := strconv.ParseFloat(pp.s[st:pp.pos], 32)
	return float32(v)
}

func (pp *pathParser) flag() bool {
	pp.skipSep()
	if pp.pos < len(pp.s) {
		c := pp.s[pp.pos]
		pp.pos++
		return c == '1'
	}
	return false
}

// parsePathData converts SVG path data into out (transformed) and also returns
// flattened polylines (used for strokes).
func parsePathData(d string, out *Path, ox, oy, sc float32) []subpath {
	pp := &pathParser{s: d}
	var subs []subpath
	var cx, cy, sx, sy, lcx, lcy float32 // current, start, last control
	var prev byte
	tx := func(x float32) float32 { return ox + x*sc }
	ty := func(y float32) float32 { return oy + y*sc }
	cur := func() *subpath {
		if len(subs) == 0 {
			subs = append(subs, subpath{pts: [][2]float32{{tx(cx), ty(cy)}}})
		}
		return &subs[len(subs)-1]
	}
	cubic := func(x1, y1, x2, y2, x, y float32) {
		out.Cubic(tx(x1), ty(y1), tx(x2), ty(y2), tx(x), ty(y))
		sp := cur()
		x0, y0 := cx, cy
		for i := 1; i <= 8; i++ {
			t := float32(i) / 8
			u := 1 - t
			px := u*u*u*x0 + 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t*x
			py := u*u*u*y0 + 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t*y
			sp.pts = append(sp.pts, [2]float32{tx(px), ty(py)})
		}
		lcx, lcy = x2, y2
		cx, cy = x, y
	}
	for {
		pp.skipSep()
		if pp.pos >= len(pp.s) {
			break
		}
		cmd := pp.s[pp.pos]
		isLetter := (cmd >= 'a' && cmd <= 'z') || (cmd >= 'A' && cmd <= 'Z')
		if isLetter {
			pp.pos++
		} else {
			// implicit repeat of the previous command
			cmd = prev
			if cmd == 'M' {
				cmd = 'L'
			} else if cmd == 'm' {
				cmd = 'l'
			}
		}
		rel := cmd >= 'a' && cmd <= 'z'
		up := cmd
		if rel {
			up = cmd - 32
		}
		adj := func(x, y float32) (float32, float32) {
			if rel {
				return cx + x, cy + y
			}
			return x, y
		}
		switch up {
		case 'M':
			x, y := adj(pp.num(), pp.num())
			cx, cy, sx, sy = x, y, x, y
			out.Move(tx(x), ty(y))
			subs = append(subs, subpath{pts: [][2]float32{{tx(x), ty(y)}}})
			lcx, lcy = x, y
		case 'L':
			x, y := adj(pp.num(), pp.num())
			out.Line(tx(x), ty(y))
			sp := cur()
			sp.pts = append(sp.pts, [2]float32{tx(x), ty(y)})
			cx, cy = x, y
			lcx, lcy = x, y
		case 'H':
			x := pp.num()
			if rel {
				x += cx
			}
			out.Line(tx(x), ty(cy))
			sp := cur()
			sp.pts = append(sp.pts, [2]float32{tx(x), ty(cy)})
			cx = x
			lcx, lcy = cx, cy
		case 'V':
			y := pp.num()
			if rel {
				y += cy
			}
			out.Line(tx(cx), ty(y))
			sp := cur()
			sp.pts = append(sp.pts, [2]float32{tx(cx), ty(y)})
			cy = y
			lcx, lcy = cx, cy
		case 'C':
			x1, y1 := adj(pp.num(), pp.num())
			x2, y2 := adj(pp.num(), pp.num())
			x, y := adj(pp.num(), pp.num())
			cubic(x1, y1, x2, y2, x, y)
		case 'S':
			x2, y2 := adj(pp.num(), pp.num())
			x, y := adj(pp.num(), pp.num())
			x1, y1 := cx, cy
			if strings.IndexByte("CcSs", prev) >= 0 {
				x1, y1 = 2*cx-lcx, 2*cy-lcy
			}
			cubic(x1, y1, x2, y2, x, y)
		case 'Q':
			qx, qy := adj(pp.num(), pp.num())
			x, y := adj(pp.num(), pp.num())
			cubic(cx+2.0/3*(qx-cx), cy+2.0/3*(qy-cy), x+2.0/3*(qx-x), y+2.0/3*(qy-y), x, y)
		case 'A':
			rx, ry, rot := pp.num(), pp.num(), pp.num()
			large, sweep := pp.flag(), pp.flag()
			x, y := adj(pp.num(), pp.num())
			arcTo(cx, cy, rx, ry, rot, large, sweep, x, y, cubic)
			cx, cy = x, y
			lcx, lcy = x, y
		case 'Z':
			out.Close()
			if len(subs) > 0 {
				subs[len(subs)-1].closed = true
			}
			cx, cy = sx, sy
			lcx, lcy = cx, cy
			subs = append(subs, subpath{pts: [][2]float32{{tx(cx), ty(cy)}}})
		default:
			return subs
		}
		prev = cmd
		_ = pp.hasNumber
	}
	// drop trailing single point subpaths
	res := subs[:0]
	for _, s := range subs {
		if len(s.pts) > 1 {
			res = append(res, s)
		}
	}
	return res
}
