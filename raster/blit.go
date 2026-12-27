package raster

import (
	"image"
	"image/color"
	"math"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// Blit implements [play.Device].
func (d *device) Blit(b *play.Blit) {
	const nop = 0xAA // keeps the destination
	if b.ROP.Index() == nop {
		return
	}
	// Bitmaps cover whole pixels. Pictures are often cut into strips, which would
	// have visible seams otherwise.
	x0, x1 := wholePixels(b.Dest.Min.X, b.Dest.Max.X)
	y0, y1 := wholePixels(b.Dest.Min.Y, b.Dest.Max.Y)
	c := d.currentClip()
	box := image.Rect(
		int(max(x0, float64(c.box.Min.X))), int(max(y0, float64(c.box.Min.Y))),
		int(min(x1, float64(c.box.Max.X))), int(min(y1, float64(c.box.Max.Y))),
	)
	// image.Rect swaps edges that are out of order.
	if x0 >= float64(c.box.Max.X) || x1 <= float64(c.box.Min.X) || y0 >= float64(c.box.Max.Y) || y1 <= float64(c.box.Min.Y) {
		return
	}

	var cols, rows []samples
	if b.Source != nil {
		// Averaged colors are only right for a plain copy. Other operations treat
		// colors as bits, and often combine a picture with a mask.
		average := d.scan.antialias && b.ROP.Index() == wmf.ROP3SrcCopy.Index()
		cols = resample(x0, x1, box.Min.X, box.Max.X, b.SourceRect.Min.X, b.SourceRect.Max.X, b.FlipX, average)
		rows = resample(y0, y1, box.Min.Y, box.Max.Y, b.SourceRect.Min.Y, b.SourceRect.Max.Y, b.FlipY, average)
	}
	usesBrush := b.ROP.UsesBrush()
	for y := box.Min.Y; y < box.Max.Y && d.ctx.Err() == nil; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if !c.visible(x, y) {
				continue
			}
			var src, brush color.RGBA
			coverage := 1.0
			if b.Source != nil {
				src = sample(b.Source, &cols[x-box.Min.X], &rows[y-box.Min.Y])
			}
			if usesBrush {
				brush, coverage = d.brushAt(&b.Brush, x, y)
			}
			dst := d.opaqueAt(x, y)
			d.blend(x, y, color.RGBA{
				R: b.ROP.Apply(brush.R, src.R, dst.R),
				G: b.ROP.Apply(brush.G, src.G, dst.G),
				B: b.ROP.Apply(brush.B, src.B, dst.B),
				A: 255,
			}, coverage, wmf.ROP2CopyPen)
		}
	}
}

// opaqueAt returns a pixel of the image drawn over white.
func (d *device) opaqueAt(x, y int) color.RGBA {
	c := d.img.RGBAAt(x, y)
	white := 255 - c.A
	return color.RGBA{c.R + white, c.G + white, c.B + white, 255}
}

// wholePixels rounds a range to pixels, keeping at least one.
func wholePixels(lo, hi float64) (float64, float64) {
	lo = math.Round(lo)
	return lo, max(math.Round(hi), lo+1)
}

// samples is the range of source positions under one output pixel.
type samples struct {
	first, last         int     // inclusive
	firstPart, lastPart float64 // how much of the ends to use
}

// resample maps output pixels from to to, in a range that covers d0 to d1, to
// source positions from s0 to s1.
func resample(d0, d1 float64, from, to, s0, s1 int, flip, average bool) []samples {
	scale := float64(s1-s0) / (d1 - d0)
	out := make([]samples, to-from)
	for i := range out {
		a := (float64(from+i) - d0) * scale
		b := a + scale
		if flip {
			a, b = float64(s1-s0)-b, float64(s1-s0)-a
		}
		if !average {
			n := s0 + min(max(int((a+b)/2), 0), s1-s0-1)
			out[i] = samples{first: n, last: n, firstPart: 1, lastPart: 1}
			continue
		}
		// Rounding errors must not reach into the next source pixel.
		const tiny = 1e-9
		first := min(max(int(math.Floor(a+tiny)), 0), s1-s0-1)
		last := min(max(int(math.Ceil(b-tiny))-1, first), s1-s0-1)
		s := samples{first: s0 + first, last: s0 + last, firstPart: 1, lastPart: 1}
		if first != last {
			s.firstPart = float64(first+1) - a
			s.lastPart = b - float64(last)
		}
		out[i] = s
	}
	return out
}

func (s *samples) weight(i int) float64 {
	switch i {
	case s.first:
		return s.firstPart
	case s.last:
		return s.lastPart
	}
	return 1
}

// sample returns the average color under an output pixel.
func sample(img *image.RGBA, col, row *samples) color.RGBA {
	if col.first == col.last && row.first == row.last {
		return img.RGBAAt(col.first, row.first)
	}
	var r, g, b, total float64
	for y := row.first; y <= row.last; y++ {
		wy := row.weight(y)
		pix := img.Pix[img.PixOffset(col.first, y):]
		for x := col.first; x <= col.last; x++ {
			w := wy * col.weight(x)
			r += w * float64(pix[0])
			g += w * float64(pix[1])
			b += w * float64(pix[2])
			total += w
			pix = pix[4:]
		}
	}
	return color.RGBA{uint8(r/total + 0.5), uint8(g/total + 0.5), uint8(b/total + 0.5), 255}
}

// FloodFill implements [play.Device].
func (d *device) FloodFill(p play.Point, f play.Flood) {
	c := d.currentClip()
	if p.X < float64(c.box.Min.X) || p.Y < float64(c.box.Min.Y) || p.X >= float64(c.box.Max.X) || p.Y >= float64(c.box.Max.Y) {
		return
	}
	start := image.Pt(int(p.X), int(p.Y))
	seed := d.opaqueAt(start.X, start.Y)
	if f.Surface == (seed != f.Color) {
		return
	}
	inside := func(x, y int) bool {
		at := d.opaqueAt(x, y)
		if f.Surface {
			return at == f.Color
		}
		if !d.scan.antialias {
			return at != f.Color
		}
		// The edges of an antialiased border are mixed with the colors next to
		// it. A pixel is part of the border if it is at least half covered.
		return distance(at, f.Color)*4 > distance(seed, f.Color)
	}

	box := c.box
	seen := make([]bool, box.Dx()*box.Dy())
	index := func(x, y int) int { return (y-box.Min.Y)*box.Dx() + x - box.Min.X }
	open := func(x, y int) bool { return !seen[index(x, y)] && c.visible(x, y) && inside(x, y) }
	// The area is found before it is painted, because painting changes colors.
	stack := []image.Point{start}
	var spans []image.Rectangle
	for len(stack) > 0 && d.ctx.Err() == nil {
		pt := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !open(pt.X, pt.Y) {
			continue
		}
		x0, x1 := pt.X, pt.X+1
		for x0 > box.Min.X && open(x0-1, pt.Y) {
			x0--
		}
		for x1 < box.Max.X && open(x1, pt.Y) {
			x1++
		}
		for x := x0; x < x1; x++ {
			seen[index(x, pt.Y)] = true
		}
		spans = append(spans, image.Rect(x0, pt.Y, x1, pt.Y+1))
		for _, y := range []int{pt.Y - 1, pt.Y + 1} {
			if y < box.Min.Y || y >= box.Max.Y {
				continue
			}
			for x := x0; x < x1; x++ {
				// One entry is enough for each run of open pixels.
				if open(x, y) && (x == x0 || !open(x-1, y)) {
					stack = append(stack, image.Pt(x, y))
				}
			}
		}
	}
	for _, s := range spans {
		if d.ctx.Err() != nil {
			return
		}
		for x := s.Min.X; x < s.Max.X; x++ {
			c, part := d.brushAt(&f.Brush, x, s.Min.Y)
			d.blend(x, s.Min.Y, c, part, wmf.ROP2CopyPen)
		}
	}
}

// distance returns the square of the difference between two colors.
func distance(a, b color.RGBA) int {
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return dr*dr + dg*dg + db*db
}
