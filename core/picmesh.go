package core

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"math"
	"sort"

	xdraw "golang.org/x/image/draw"
)

// Mesh from a picture. The shape is cut out of the picture (by its transparency, or by taking away the background
// color), its outline is traced and simplified, and the inside is filled with a Delaunay triangulation: the outline
// points plus, when asked, evenly spaced points inside, so the mesh can bend where it is edited. The triangles that
// fall outside the shape are dropped. Every face gets texture coordinates that show the picture on it.

const (
	PicAlpha      = 0 // the shape is what is not transparent
	PicBackground = 1 // the shape is what differs from the background color

	picAnalysisSide = 512  // the picture is looked at in this many pixels along its longer side
	picMaxPoints    = 3000 // outline plus inner points
	picMaxFaces     = 40000
)

// PicOpts says how the shape is cut out and meshed.
type PicOpts struct {
	Mode      int     // PicAlpha or PicBackground
	Tolerance float64 // 0..100: how different from the background a pixel must be to belong to the shape
	Detail    float64 // how far, in pixels of the looked-at picture, the outline may stray: smaller follows it closer
	Inner     float64 // spacing of the inner points as a percent of the longer side; 0 has none
	Size      float64 // the model size of the longer side
	Thickness float64 // 0 makes one flat layer; more adds a back layer and side walls
	Specks    float64 // pieces and holes smaller than this many pixels are ignored
}

// DefaultPicOpts are the settings the window starts with.
func DefaultPicOpts() PicOpts {
	return PicOpts{Mode: PicAlpha, Tolerance: 20, Detail: 1.5, Inner: 0, Size: 10, Thickness: 0, Specks: 24}
}

// Picture is a picture prepared for cutting out.
type Picture struct {
	W, H         int // size of the looked-at copy
	OrigW, OrigH int // size of the picture itself
	pix          *image.NRGBA
	HasAlpha     bool // some pixel is see-through
}

var errPicture = errors.New("that picture can not be used")

// NewPicture prepares a decoded picture.
func NewPicture(im image.Image) (*Picture, error) {
	b := im.Bounds()
	ow, oh := b.Dx(), b.Dy()
	if ow <= 0 || oh <= 0 || ow*oh > maxTexturePixels {
		return nil, errPicture
	}
	w, h := ow, oh
	if mx := max(w, h); mx > picAnalysisSide {
		f := float64(picAnalysisSide) / float64(mx)
		w, h = max(1, int(math.Round(float64(w)*f))), max(1, int(math.Round(float64(h)*f)))
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if w == ow && h == oh {
		draw.Draw(dst, dst.Bounds(), im, b.Min, draw.Src)
	} else {
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), im, b, xdraw.Src, nil)
	}
	p := &Picture{W: w, H: h, OrigW: ow, OrigH: oh, pix: dst}
	for i := 3; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] < 250 {
			p.HasAlpha = true
			break
		}
	}
	return p, nil
}

// RGBA is the looked-at copy of the picture, for showing it.
func (p *Picture) RGBA() *image.NRGBA { return p.pix }

// Mask says which pixels belong to the shape.
func (p *Picture) Mask(o PicOpts) []bool {
	w, h := p.W, p.H
	mask := make([]bool, w*h)
	pix := p.pix.Pix
	if o.Mode == PicAlpha {
		for i := range mask {
			mask[i] = pix[i*4+3] >= 128
		}
		return mask
	}
	// the background is the color of the corners (the one most of them share)
	corner := func(x, y int) [3]int {
		i := (y*w + x) * 4
		return [3]int{int(pix[i]), int(pix[i+1]), int(pix[i+2])}
	}
	cs := [4][3]int{corner(0, 0), corner(w-1, 0), corner(0, h-1), corner(w-1, h-1)}
	bg, best := cs[0], -1
	for i, c := range cs {
		n := 0
		for _, d := range cs {
			if dist3(c, d) < 30*30 {
				n++
			}
		}
		if n > best {
			best, bg = n, cs[i]
		}
	}
	tol := math.Max(0, math.Min(100, o.Tolerance)) / 100 * 441.7
	t2 := tol * tol
	for i := range mask {
		if pix[i*4+3] < 128 {
			continue // see-through pixels are never part of the shape
		}
		mask[i] = float64(dist3([3]int{int(pix[i*4]), int(pix[i*4+1]), int(pix[i*4+2])}, bg)) > t2
	}
	return mask
}

func dist3(a, b [3]int) int {
	d0, d1, d2 := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return d0*d0 + d1*d1 + d2*d2
}

// cleanMask drops pieces and fills holes smaller than min pixels.
func cleanMask(mask []bool, w, h int, minArea int) {
	if minArea <= 0 {
		return
	}
	label := func(want bool) (ids []int32, sizes []int, touches []bool) {
		ids = make([]int32, w*h)
		var stack []int
		for s := range mask {
			if mask[s] != want || ids[s] != 0 {
				continue
			}
			id := int32(len(sizes) + 1)
			sizes = append(sizes, 0)
			touches = append(touches, false)
			stack = append(stack[:0], s)
			ids[s] = id
			for len(stack) > 0 {
				c := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				sizes[id-1]++
				x, y := c%w, c/w
				if x == 0 || y == 0 || x == w-1 || y == h-1 {
					touches[id-1] = true
				}
				for _, n := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
					if n[0] < 0 || n[1] < 0 || n[0] >= w || n[1] >= h {
						continue
					}
					k := n[1]*w + n[0]
					if mask[k] == want && ids[k] == 0 {
						ids[k] = id
						stack = append(stack, k)
					}
				}
			}
		}
		return
	}
	ids, sizes, _ := label(true)
	for i := range mask {
		if mask[i] && sizes[ids[i]-1] < minArea {
			mask[i] = false
		}
	}
	ids, sizes, touches := label(false)
	for i := range mask {
		if !mask[i] && !touches[ids[i]-1] && sizes[ids[i]-1] < minArea {
			mask[i] = true
		}
	}
}

type pt2 struct{ x, y float64 }

// traceLoops walks the edges between shape and background and returns them as closed loops of pixel corners.
func traceLoops(mask []bool, w, h int) [][]pt2 {
	at := func(x, y int) bool { return x >= 0 && y >= 0 && x < w && y < h && mask[y*w+x] }
	type key [2]int
	out := map[key][]key{}
	add := func(a, b key) { out[a] = append(out[a], b) }
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !mask[y*w+x] {
				continue
			}
			if !at(x, y-1) {
				add(key{x, y}, key{x + 1, y})
			}
			if !at(x+1, y) {
				add(key{x + 1, y}, key{x + 1, y + 1})
			}
			if !at(x, y+1) {
				add(key{x + 1, y + 1}, key{x, y + 1})
			}
			if !at(x-1, y) {
				add(key{x, y + 1}, key{x, y})
			}
		}
	}
	var starts []key
	for k := range out {
		starts = append(starts, k)
	}
	sort.Slice(starts, func(i, j int) bool {
		if starts[i][1] != starts[j][1] {
			return starts[i][1] < starts[j][1]
		}
		return starts[i][0] < starts[j][0]
	})
	var loops [][]pt2
	for _, s := range starts {
		for len(out[s]) > 0 {
			var loop []pt2
			cur := s
			var dir key // direction of the edge that brought us here
			first := true
			for {
				loop = append(loop, pt2{float64(cur[0]), float64(cur[1])})
				c := out[cur]
				if len(c) == 0 {
					break // cannot happen for a closed boundary
				}
				pick := 0
				if len(c) > 1 && !first {
					// at a crossing keep to the right, so pieces that only touch at a corner stay apart
					bestTurn := 99
					for i, n := range c {
						d := key{n[0] - cur[0], n[1] - cur[1]}
						cross := dir[0]*d[1] - dir[1]*d[0] // > 0 is a turn to the right on screen
						turn := 1
						if cross > 0 {
							turn = 0
						} else if cross == 0 {
							turn = 1
						} else {
							turn = 2
						}
						if turn < bestTurn {
							bestTurn, pick = turn, i
						}
					}
				}
				n := c[pick]
				out[cur] = append(c[:pick:pick], c[pick+1:]...)
				dir = key{n[0] - cur[0], n[1] - cur[1]}
				first = false
				cur = n
				if cur == s {
					break
				}
			}
			if len(loop) >= 4 {
				loops = append(loops, loop)
			}
		}
	}
	return loops
}

// smoothLoop rounds off the staircase of a traced loop.
func smoothLoop(l []pt2, passes int) []pt2 {
	if len(l) < 8 {
		return l
	}
	for ; passes > 0; passes-- {
		n := len(l)
		nl := make([]pt2, n)
		for i := range l {
			a, b, c := l[(i+n-1)%n], l[i], l[(i+1)%n]
			nl[i] = pt2{(a.x + 2*b.x + c.x) / 4, (a.y + 2*b.y + c.y) / 4}
		}
		l = nl
	}
	return l
}

func segDist(p, a, b pt2) float64 {
	dx, dy := b.x-a.x, b.y-a.y
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = math.Max(0, math.Min(1, ((p.x-a.x)*dx+(p.y-a.y)*dy)/l2))
	}
	return math.Hypot(p.x-(a.x+t*dx), p.y-(a.y+t*dy))
}

// simplifyOpen is Douglas-Peucker on the points between a and b (both kept).
func simplifyRange(l []pt2, a, b int, tol float64, keep []bool) {
	if b-a < 2 {
		return
	}
	far, fd := -1, tol
	for i := a + 1; i < b; i++ {
		if d := segDist(l[i], l[a], l[b%len(l)]); d > fd {
			far, fd = i, d
		}
	}
	if far < 0 {
		return
	}
	keep[far] = true
	simplifyRange(l, a, far, tol, keep)
	simplifyRange(l, far, b, tol, keep)
}

func simplifyLoop(l []pt2, tol float64) []pt2 {
	n := len(l)
	if n <= 3 {
		return l
	}
	// anchor on point 0 and the point farthest from it
	far, fd := 1, -1.0
	for i := 1; i < n; i++ {
		if d := math.Hypot(l[i].x-l[0].x, l[i].y-l[0].y); d > fd {
			far, fd = i, d
		}
	}
	keep := make([]bool, n+1)
	keep[0], keep[far] = true, true
	simplifyRange(l, 0, far, tol, keep)
	simplifyRange(l, far, n, tol, keep) // n stands for point 0 again
	var out []pt2
	for i := 0; i < n; i++ {
		if keep[i] {
			out = append(out, l[i])
		}
	}
	return out
}

func loopArea(l []pt2) float64 {
	a := 0.0
	for i := range l {
		j := (i + 1) % len(l)
		a += l[i].x*l[j].y - l[j].x*l[i].y
	}
	return a / 2
}

// insideLoops is the even-odd test: a point is inside the shape when a ray from it crosses the outlines an odd number of times.
func insideLoops(loops [][]pt2, p pt2) bool {
	in := false
	for _, l := range loops {
		n := len(l)
		for i, j := 0, n-1; i < n; j, i = i, i+1 {
			a, b := l[i], l[j]
			if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
				in = !in
			}
		}
	}
	return in
}

// ---------------------------------------------------------------- Delaunay triangulation (Bowyer-Watson)

type dtri struct {
	a, b, c int
	cx, cy  float64
	r2      float64
	dead    bool
}

type delaunay struct {
	pts  []pt2
	tris []dtri
	at   map[pt2]int // points already in, so a repeated point is not added twice
}

func newDelaunay(minX, minY, maxX, maxY float64) *delaunay {
	d := &delaunay{}
	w, h := maxX-minX, maxY-minY
	m := math.Max(w, h)*20 + 10
	cx, cy := (minX+maxX)/2, (minY+maxY)/2
	d.pts = []pt2{{cx - m, cy - m}, {cx + m, cy - m}, {cx, cy + m}} // the three corners of a triangle around everything
	d.addTri(0, 1, 2)
	return d
}

func (d *delaunay) addTri(a, b, c int) {
	t := dtri{a: a, b: b, c: c}
	pa, pb, pc := d.pts[a], d.pts[b], d.pts[c]
	dd := 2 * (pa.x*(pb.y-pc.y) + pb.x*(pc.y-pa.y) + pc.x*(pa.y-pb.y))
	if math.Abs(dd) < 1e-18 {
		t.dead = true
		d.tris = append(d.tris, t)
		return
	}
	a2, b2, c2 := pa.x*pa.x+pa.y*pa.y, pb.x*pb.x+pb.y*pb.y, pc.x*pc.x+pc.y*pc.y
	t.cx = (a2*(pb.y-pc.y) + b2*(pc.y-pa.y) + c2*(pa.y-pb.y)) / dd
	t.cy = (a2*(pc.x-pb.x) + b2*(pa.x-pc.x) + c2*(pb.x-pa.x)) / dd
	t.r2 = (pa.x-t.cx)*(pa.x-t.cx) + (pa.y-t.cy)*(pa.y-t.cy)
	d.tris = append(d.tris, t)
}

// insert adds a point and returns its index.
func (d *delaunay) insert(p pt2) int {
	if i, ok := d.at[p]; ok {
		return i
	}
	if d.at == nil {
		d.at = map[pt2]int{}
	}
	idx := len(d.pts)
	d.at[p] = idx
	d.pts = append(d.pts, p)
	type e2 struct{ a, b int }
	count := map[e2]int{}
	var bad []int
	for i := range d.tris {
		t := &d.tris[i]
		if t.dead {
			continue
		}
		dx, dy := p.x-t.cx, p.y-t.cy
		if dx*dx+dy*dy < t.r2*(1-1e-12) {
			bad = append(bad, i)
			for _, e := range [3]e2{{t.a, t.b}, {t.b, t.c}, {t.c, t.a}} {
				if e.a > e.b {
					e.a, e.b = e.b, e.a
				}
				count[e]++
			}
		}
	}
	for _, i := range bad {
		t := d.tris[i]
		d.tris[i].dead = true
		for _, e := range [3]e2{{t.a, t.b}, {t.b, t.c}, {t.c, t.a}} {
			k := e
			if k.a > k.b {
				k.a, k.b = k.b, k.a
			}
			if count[k] == 1 {
				d.addTri(e.a, e.b, idx)
			}
		}
	}
	// reuse dead slots now and then so the list does not grow without end
	if len(d.tris) > 64 && len(d.tris) > 3*len(d.pts) {
		live := d.tris[:0]
		for _, t := range d.tris {
			if !t.dead {
				live = append(live, t)
			}
		}
		d.tris = live
	}
	return idx
}

func (d *delaunay) edges() map[[2]int]bool {
	es := map[[2]int]bool{}
	for _, t := range d.tris {
		if t.dead {
			continue
		}
		for _, e := range [3][2]int{{t.a, t.b}, {t.b, t.c}, {t.c, t.a}} {
			if e[0] > e[1] {
				e[0], e[1] = e[1], e[0]
			}
			es[e] = true
		}
	}
	return es
}

// ---------------------------------------------------------------- the mesh

// PicMesh is the result: points on the model's axes (x right, y up, z toward the viewer) centered on the origin.
type PicMesh struct {
	Pts       [][3]float64
	Tris      [][3]int
	UV        [][3][2]float32 // per face
	Front     int             // the first Front points are the front layer
	FrontTris int             // the first FrontTris faces are the front layer
	Flat      [][2]float32    // the front layer in picture coordinates (0..1, y down), for drawing it over the picture
	Mask      []bool          // what was cut out, MW x MH
	MW, MH    int
	Pieces    int // separate pieces found
	Holes     int
}

// BuildPicMesh cuts the shape out of the picture and meshes it.
func BuildPicMesh(p *Picture, o PicOpts) (*PicMesh, error) {
	if p == nil || p.W < 2 || p.H < 2 {
		return nil, errPicture
	}
	if o.Size <= 0 || o.Size > 1e5 || math.IsNaN(o.Size) {
		return nil, errors.New("the size must be more than 0")
	}
	if o.Thickness < 0 || o.Thickness > 1e5 || math.IsNaN(o.Thickness) {
		return nil, errors.New("the thickness can not be negative")
	}
	detail := math.Max(0.3, math.Min(20, o.Detail))
	mask := p.Mask(o)
	cleanMask(mask, p.W, p.H, int(math.Max(0, math.Min(10000, o.Specks))))
	res := &PicMesh{Mask: mask, MW: p.W, MH: p.H}
	any := false
	for _, v := range mask {
		if v {
			any = true
			break
		}
	}
	if !any {
		return res, errors.New("nothing was cut out of the picture")
	}
	raw := traceLoops(mask, p.W, p.H)
	var loops [][]pt2
	for _, l := range raw {
		l = simplifyLoop(smoothLoop(l, 2), detail)
		if len(l) >= 3 && math.Abs(loopArea(l)) >= 2 {
			loops = append(loops, l)
		}
	}
	if len(loops) == 0 {
		return res, errors.New("the outline is too small to use")
	}
	// the outline can not use up all the points
	total := 0
	for _, l := range loops {
		total += len(l)
	}
	if total > picMaxPoints*2/3 {
		return res, errors.New("the outline is too detailed; raise Simplify")
	}
	for _, l := range loops {
		if loopArea(l) > 0 {
			res.Pieces++
		} else {
			res.Holes++
		}
	}
	W, H := float64(p.W), float64(p.H)
	d := newDelaunay(0, 0, W, H)
	var ids [][]int // point index of each loop vertex
	for _, l := range loops {
		var row []int
		for _, q := range l {
			row = append(row, d.insert(q))
		}
		ids = append(ids, row)
	}
	// inner points
	if o.Inner > 0 {
		s := math.Max(o.Inner, 1) / 100 * math.Max(W, H)
		for (W*H)/(s*s*0.866) > float64(picMaxPoints-total) {
			s *= 1.15
		}
		var segs [][2]pt2
		for _, l := range loops {
			for i := range l {
				segs = append(segs, [2]pt2{l[i], l[(i+1)%len(l)]})
			}
		}
		row := 0
		for y := s * 0.5; y < H; y += s * 0.866 {
			off := 0.0
			if row%2 == 1 {
				off = s / 2
			}
			row++
			for x := s*0.5 + off; x < W; x += s {
				q := pt2{x, y}
				if !insideLoops(loops, q) {
					continue
				}
				near := math.MaxFloat64
				for _, sg := range segs {
					if dd := segDist(q, sg[0], sg[1]); dd < near {
						near = dd
						if near < s*0.55 {
							break
						}
					}
				}
				if near >= s*0.55 {
					d.insert(q)
				}
			}
		}
	}
	// make the outline edges part of the triangulation: split any that are missing and try again
	for round := 0; round < 12 && len(d.pts) < picMaxPoints; round++ {
		have := d.edges()
		changed := false
		for li := range loops {
			var nl []pt2
			var nids []int
			for i := range loops[li] {
				j := (i + 1) % len(loops[li])
				a, b := ids[li][i], ids[li][j]
				nl = append(nl, loops[li][i])
				nids = append(nids, a)
				e := [2]int{a, b}
				if e[0] > e[1] {
					e[0], e[1] = e[1], e[0]
				}
				if !have[e] && len(d.pts) < picMaxPoints {
					mid := pt2{(loops[li][i].x + loops[li][j].x) / 2, (loops[li][i].y + loops[li][j].y) / 2}
					nl = append(nl, mid)
					nids = append(nids, d.insert(mid))
					changed = true
				}
			}
			loops[li], ids[li] = nl, nids
		}
		if !changed {
			break
		}
	}
	// keep the triangles whose middle lies inside the shape
	type tri3 struct{ a, b, c int }
	var keep []tri3
	for _, t := range d.tris {
		if t.dead || t.a < 3 || t.b < 3 || t.c < 3 {
			continue
		}
		pa, pb, pc := d.pts[t.a], d.pts[t.b], d.pts[t.c]
		ar := (pb.x-pa.x)*(pc.y-pa.y) - (pc.x-pa.x)*(pb.y-pa.y)
		if math.Abs(ar) < 1e-9 {
			continue
		}
		if !insideLoops(loops, pt2{(pa.x + pb.x + pc.x) / 3, (pa.y + pb.y + pc.y) / 3}) {
			continue
		}
		keep = append(keep, tri3{t.a, t.b, t.c})
	}
	if len(keep) == 0 {
		return res, errors.New("the shape is too thin to make faces from")
	}
	// renumber the points that are used
	renum := map[int]int{}
	var used []int
	for _, t := range keep {
		for _, v := range [3]int{t.a, t.b, t.c} {
			if _, ok := renum[v]; !ok {
				renum[v] = len(used)
				used = append(used, v)
			}
		}
	}
	n := len(used)
	k := o.Size / math.Max(W, H)
	z := o.Thickness / 2
	front := make([][3]float64, n)
	uvs := make([][2]float32, n)
	res.Flat = make([][2]float32, n)
	for i, v := range used {
		q := d.pts[v]
		front[i] = [3]float64{(q.x - W/2) * k, (H/2 - q.y) * k, z}
		uvs[i] = [2]float32{float32(q.x / W), float32(1 - q.y/H)}
		res.Flat[i] = [2]float32{float32(q.x / W), float32(q.y / H)}
	}
	for i := range front {
		front[i] = [3]float64{float64(tidy(front[i][0])), float64(tidy(front[i][1])), z}
	}
	res.Pts = append(res.Pts, front...)
	res.Front = n
	var ftris [][3]int
	for _, t := range keep {
		a, b, c := renum[t.a], renum[t.b], renum[t.c]
		// the picture runs downward, the model upward: turn the face so it looks toward the viewer
		pa, pb, pc := front[a], front[b], front[c]
		if (pb[0]-pa[0])*(pc[1]-pa[1])-(pc[0]-pa[0])*(pb[1]-pa[1]) < 0 {
			b, c = c, b
		}
		ftris = append(ftris, [3]int{a, b, c})
	}
	addTri := func(a, b, c int, ua, ub, uc int) {
		res.Tris = append(res.Tris, [3]int{a, b, c})
		res.UV = append(res.UV, [3][2]float32{uvs[ua], uvs[ub], uvs[uc]})
	}
	for _, t := range ftris {
		addTri(t[0], t[1], t[2], t[0], t[1], t[2])
	}
	res.FrontTris = len(res.Tris)
	if o.Thickness > 0 {
		for i := 0; i < n; i++ {
			res.Pts = append(res.Pts, [3]float64{front[i][0], front[i][1], -z})
		}
		for _, t := range ftris { // the back looks the other way
			addTri(n+t[0], n+t[2], n+t[1], t[0], t[2], t[1])
		}
		uses := map[[2]int]int{}
		for _, t := range ftris {
			for _, e := range [3][2]int{{t[0], t[1]}, {t[1], t[2]}, {t[2], t[0]}} {
				uses[e]++
			}
		}
		var walls [][2]int
		for e := range uses {
			if uses[[2]int{e[1], e[0]}] == 0 { // an edge no other face shares, with the face on its left
				walls = append(walls, e)
			}
		}
		sort.Slice(walls, func(i, j int) bool {
			if walls[i][0] != walls[j][0] {
				return walls[i][0] < walls[j][0]
			}
			return walls[i][1] < walls[j][1]
		})
		for _, e := range walls {
			a, b := e[0], e[1]
			addTri(a, n+a, n+b, a, a, b)
			addTri(a, n+b, b, a, b, b)
		}
	}
	if len(res.Tris) > picMaxFaces {
		return res, errors.New("that would make too many faces; raise Simplify or lower Inner points")
	}
	return res, nil
}

// AddPicMesh puts a mesh from a picture into the model as one undo step, centered on c and laid out on the axes of
// the current view like any shape. tex, when given, becomes a material the new faces are dressed in.
func (m *Model) AddPicMesh(p *PicMesh, c [3]float32, h, v, d int, tex *Material) Made {
	if p == nil || len(p.Tris) == 0 {
		return Made{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if tex != nil && m.liveMats() >= MaxMaterials {
		tex = nil
	}
	m.pushLocked()
	odd := permutationOdd(h, v, d)
	mat := 0
	if tex != nil {
		mat = m.addMaterialLocked(tex)
	}
	var out Made
	for _, q := range p.Pts {
		var w [3]float32
		w[h], w[v], w[d] = c[h]+tidy(q[0]), c[v]+tidy(q[1]), c[d]+tidy(q[2])
		out.Nodes = append(out.Nodes, m.addNodeLocked(w[0], w[1], w[2], "def"))
	}
	for i, t := range p.Tris {
		a, b, cc := out.Nodes[t[0]], out.Nodes[t[1]], out.Nodes[t[2]]
		uv := p.UV[i]
		if odd {
			b, cc = cc, b
			uv[1], uv[2] = uv[2], uv[1]
		}
		id := m.addTriLocked(a, b, cc)
		tr := m.Triangles[id]
		tr.UV, tr.HasUV = cleanUV(uv), true
		tr.Mat = mat
		out.Tris = append(out.Tris, id)
	}
	return out
}

// DecodePicture reads a PNG, JPEG or GIF file and prepares it for cutting out.
func DecodePicture(data []byte) (*Picture, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxTexturePixels {
		return nil, errPicture
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errPicture
	}
	return NewPicture(im)
}
