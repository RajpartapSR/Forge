package app

import (
	"image"
	"image/gif"
	"os"
	"path/filepath"

	"forge/core"
)

// The turntable's recording lives in picture.go; this file keeps the GIF writing.

const (
	ttFps       = 20       // frames per second asked for
	ttMaxPixels = 48 << 20 // all frames together stay under this many pixels, so memory stays reasonable
	ttMinFrames = 24
)

var (
	ttLengths = []int{3, 5, 8}
	ttSizes   = []int{480, 720, 1024}
)

// ttView is the middle of the model and how far its farthest vertex is from it. A turntable fits that sphere, so
// nothing swings out of the frame while the model turns.
type ttView struct {
	on         bool // the viewport draws with a depth buffer (orbit.go)
	cx, cy, cz float32
	r          float32
	z          []float32 // the depth buffer (orbit.go)
}

func mbText(n int64) string {
	if n < 1<<20 {
		return itoa(int((n+512)/1024)) + " KB"
	}
	return itoa(int(n>>20)) + "." + itoa(int(((n&(1<<20-1))*10)>>20)) + " MB"
}

// writeTurntable makes the palette, turns every frame into palette indexes and writes the GIF. It runs off the
// window's thread.
func writeTurntable(path string, frames [][]uint16, hist *colorHist, w, h, delay int) (int64, error) {
	pal, lut := hist.palette(256)
	g := &gif.GIF{LoopCount: 0}
	rect := image.Rect(0, 0, w, h)
	for _, f := range frames {
		im := image.NewPaletted(rect, pal)
		for i, k := range f {
			im.Pix[i] = lut[k]
		}
		g.Image = append(g.Image, im)
		g.Delay = append(g.Delay, delay)
		g.Disposal = append(g.Disposal, gif.DisposalNone)
	}
	var buf countBuf
	if err := gif.EncodeAll(&buf, g); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	if err := core.WriteFileSafe(path, buf.b); err != nil {
		return 0, err
	}
	return int64(len(buf.b)), nil
}

type countBuf struct{ b []byte }

func (c *countBuf) Write(p []byte) (int, error) { c.b = append(c.b, p...); return len(p), nil }
