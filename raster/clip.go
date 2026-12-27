package raster

import (
	"context"
	"image"
	"math"

	"samuelks.com/wmf/play"
)

// clip is an area of whole pixels.
type clip struct {
	box  image.Rectangle
	mask []bool // for each pixel in box; nil if they are all visible
}

// newClip rounds the edges to pixels. Areas that share an edge then meet
// without a seam.
func newClip(ctx context.Context, c *play.Clip, bounds image.Rectangle) clip {
	if c == nil {
		return clip{box: bounds}
	}
	var rects []image.Rectangle
	var box image.Rectangle
	for _, r := range c.Rects {
		if p := pixelRect(r, bounds); !p.Empty() {
			rects = append(rects, p)
			box = box.Union(p)
		}
	}
	out := clip{box: box}
	if len(rects) > 1 {
		out.mask = make([]bool, box.Dx()*box.Dy())
		for _, r := range rects {
			for y := r.Min.Y; y < r.Max.Y && ctx.Err() == nil; y++ {
				row := out.mask[(y-box.Min.Y)*box.Dx():]
				for x := r.Min.X; x < r.Max.X; x++ {
					row[x-box.Min.X] = true
				}
			}
		}
	}
	return out
}

func pixelRect(r play.Rect, bounds image.Rectangle) image.Rectangle {
	round := func(v float64, lo, hi int) int {
		return int(math.Round(min(max(v, float64(lo)), float64(hi))))
	}
	return image.Rectangle{
		Min: image.Pt(round(r.Min.X, bounds.Min.X, bounds.Max.X), round(r.Min.Y, bounds.Min.Y, bounds.Max.Y)),
		Max: image.Pt(round(r.Max.X, bounds.Min.X, bounds.Max.X), round(r.Max.Y, bounds.Min.Y, bounds.Max.Y)),
	}
}

// visible reports whether a pixel in box can be drawn.
func (c *clip) visible(x, y int) bool {
	return c.mask == nil || c.mask[(y-c.box.Min.Y)*c.box.Dx()+x-c.box.Min.X]
}
