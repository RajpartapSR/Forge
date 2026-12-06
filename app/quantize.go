package app

import (
	"image/color"
	"sort"
)

// A shared palette for an animated picture. Every recorded frame adds its colors to one histogram (five bits per
// channel, so 32768 bins, with the exact color sums kept for the average); the median-cut split below then makes up to
// 256 colors for the whole film, so the background and the shading do not flicker from one frame to the next.

type colorHist struct {
	n       [32768]uint32
	r, g, b [32768]uint64
}

// bin is the histogram slot of a color.
func colorBin(r, g, b uint8) uint16 { return uint16(r>>3)<<10 | uint16(g>>3)<<5 | uint16(b>>3) }

// add counts one pixel and returns its slot.
func (h *colorHist) add(r, g, b uint8) uint16 {
	k := colorBin(r, g, b)
	h.n[k]++
	h.r[k] += uint64(r)
	h.g[k] += uint64(g)
	h.b[k] += uint64(b)
	return k
}

type cutBox struct {
	idx   []uint16
	cnt   uint64
	rng   int // the longest channel range, in five-bit steps
	chan_ int // 0 red, 1 green, 2 blue
}

func binChan(k uint16, ch int) int {
	switch ch {
	case 0:
		return int(k >> 10)
	case 1:
		return int(k>>5) & 31
	}
	return int(k) & 31
}

func (b *cutBox) measure(h *colorHist) {
	var lo, hi [3]int
	for c := 0; c < 3; c++ {
		lo[c], hi[c] = 31, 0
	}
	b.cnt = 0
	for _, k := range b.idx {
		b.cnt += uint64(h.n[k])
		for c := 0; c < 3; c++ {
			v := binChan(k, c)
			if v < lo[c] {
				lo[c] = v
			}
			if v > hi[c] {
				hi[c] = v
			}
		}
	}
	b.rng, b.chan_ = 0, 0
	for c := 0; c < 3; c++ {
		if r := hi[c] - lo[c]; r > b.rng {
			b.rng, b.chan_ = r, c
		}
	}
}

// palette makes up to max colors and a table from histogram slot to palette index.
func (h *colorHist) palette(max int) (color.Palette, *[32768]uint8) {
	if max < 1 {
		max = 1
	}
	if max > 256 {
		max = 256
	}
	var all []uint16
	for k := range h.n {
		if h.n[k] > 0 {
			all = append(all, uint16(k))
		}
	}
	lut := new([32768]uint8)
	if len(all) == 0 {
		return color.Palette{color.RGBA{A: 0xff}}, lut
	}
	first := cutBox{idx: all}
	first.measure(h)
	boxes := []cutBox{first}
	for len(boxes) < max {
		best, bestScore := -1, uint64(0)
		for i := range boxes {
			b := &boxes[i]
			if len(b.idx) < 2 || b.rng == 0 {
				continue
			}
			if s := b.cnt * uint64(b.rng); best < 0 || s > bestScore {
				best, bestScore = i, s
			}
		}
		if best < 0 {
			break
		}
		b := boxes[best]
		ch := b.chan_
		sort.Slice(b.idx, func(i, j int) bool { return binChan(b.idx[i], ch) < binChan(b.idx[j], ch) })
		var run uint64
		cut := len(b.idx) / 2
		for i, k := range b.idx {
			run += uint64(h.n[k])
			if run*2 >= b.cnt {
				cut = i + 1
				break
			}
		}
		if cut < 1 {
			cut = 1
		}
		if cut > len(b.idx)-1 {
			cut = len(b.idx) - 1
		}
		a := cutBox{idx: b.idx[:cut:cut]}
		z := cutBox{idx: b.idx[cut:]}
		a.measure(h)
		z.measure(h)
		boxes[best] = a
		boxes = append(boxes, z)
	}
	pal := make(color.Palette, len(boxes))
	for i, b := range boxes {
		var n, sr, sg, sb uint64
		for _, k := range b.idx {
			n += uint64(h.n[k])
			sr += h.r[k]
			sg += h.g[k]
			sb += h.b[k]
			lut[k] = uint8(i)
		}
		if n == 0 {
			n = 1
		}
		pal[i] = color.RGBA{uint8(sr / n), uint8(sg / n), uint8(sb / n), 0xff}
	}
	return pal, lut
}
