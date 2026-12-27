package play

import (
	"image"
	"image/color"
	"math"
	"slices"

	"samuelks.com/wmf"
)

// pattern is the bitmap of a brush. It is decoded when it is used, because a
// small record can hold a compressed bitmap that needs a lot of memory.
type pattern struct {
	function wmf.Function // the record that created the brush
	decode   func() (*image.RGBA, error)
	// A monochrome pattern is black and white. It is drawn in the text and
	// background colors.
	mono bool

	failed bool        // decode returned an error
	img    *image.RGBA // nil if it is not decoded
	// The last result for a monochrome pattern.
	colored  *image.RGBA
	text, bk color.RGBA
}

// patternImage returns the bitmap of a brush, or nil if it is not usable. Only
// the last pattern used is kept in memory.
func (p *player) patternImage(b *pattern) *image.RGBA {
	if last := p.lastPattern; last != b {
		if last != nil {
			last.img, last.colored = nil, nil
		}
		p.lastPattern = b
	}
	if b.failed {
		return nil
	}
	if b.img == nil {
		img, err := b.decode()
		if err != nil {
			b.failed = true
			p.failed(b.function, err)
			return nil
		}
		b.img = img
	}
	if !b.mono {
		return b.img
	}
	text, bk := p.state.palette.color(p.state.textColor), p.state.palette.color(p.state.bkColor)
	if b.colored == nil || b.text != text || b.bk != bk {
		b.colored, b.text, b.bk = recolor(b.img, text, bk), text, bk
	}
	return b.colored
}

// recolor replaces black with text and white with bk.
func recolor(img *image.RGBA, text, bk color.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Rect)
	for i := 0; i < len(out.Pix); i += 4 {
		c := bk
		if img.Pix[i] < 128 {
			c = text
		}
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return out
}

func (p *player) bitmapBrush(rec wmf.CreatePatternBrush) brush {
	b := rec.Bitmap
	var palette []wmf.PaletteEntry
	if b.BitsPixel == 8 {
		palette = slices.Clone(p.state.palette.entries)
	}
	return brush{style: wmf.BrushPattern, pattern: &pattern{
		function: rec.Function(),
		decode:   func() (*image.RGBA, error) { return b.Decode(palette) },
		mono:     b.BitsPixel == 1,
	}}
}

func (p *player) dibBrush(rec wmf.DIBCreatePatternBrush) brush {
	// The brush keeps the colors that the palette has now.
	var palette []wmf.PaletteEntry
	if rec.Usage != wmf.DIBRGBColors {
		palette = slices.Clone(p.state.palette.entries)
	}
	// This style stands for a brush made from a device bitmap, which has no
	// colors of its own when it is monochrome.
	h, err := rec.DIB.Header()
	mono := err == nil && rec.Style == wmf.BrushPattern && h.BitCount == 1
	return brush{style: wmf.BrushPattern, pattern: &pattern{
		function: rec.Function(),
		decode:   func() (*image.RGBA, error) { return rec.DIB.Decode(rec.Usage, palette) },
		mono:     mono,
	}}
}

// area is a rectangle given by a corner and a size, which may be negative.
type area struct {
	x, y, width, height float64
}

func newArea(x, y, width, height int16) area {
	return area{float64(x), float64(y), float64(width), float64(height)}
}

func (p *player) bitmapRecord(rec wmf.Record) {
	switch rec := rec.(type) {
	case wmf.PatBlt:
		p.blit(newArea(rec.X, rec.Y, rec.Width, rec.Height), nil, area{}, rec.ROP)
	case wmf.BitBlt:
		dest := newArea(rec.X, rec.Y, rec.Width, rec.Height)
		if img, ok := p.bitmap(rec.Function(), rec.Bitmap, rec.ROP); ok {
			p.blit(dest, img, newArea(rec.SrcX, rec.SrcY, rec.Width, rec.Height), rec.ROP)
		}
	case wmf.StretchBlt:
		dest := newArea(rec.X, rec.Y, rec.Width, rec.Height)
		if img, ok := p.bitmap(rec.Function(), rec.Bitmap, rec.ROP); ok {
			p.blit(dest, img, newArea(rec.SrcX, rec.SrcY, rec.SrcWidth, rec.SrcHeight), rec.ROP)
		}
	case wmf.DIBBitBlt:
		dest := newArea(rec.X, rec.Y, rec.Width, rec.Height)
		if img, ok := p.dib(rec.Function(), rec.DIB, wmf.DIBRGBColors, rec.ROP); ok {
			p.blit(dest, img, newArea(rec.SrcX, rec.SrcY, rec.Width, rec.Height), rec.ROP)
		}
	case wmf.DIBStretchBlt:
		dest := newArea(rec.X, rec.Y, rec.Width, rec.Height)
		if img, ok := p.dib(rec.Function(), rec.DIB, wmf.DIBRGBColors, rec.ROP); ok {
			p.blit(dest, img, newArea(rec.SrcX, rec.SrcY, rec.SrcWidth, rec.SrcHeight), rec.ROP)
		}
	case wmf.StretchDIB:
		p.stretchDIB(rec)
	case wmf.SetDIBToDev:
		p.setDIBToDev(rec)
	}
}

// bitmap decodes the source of a blit. It returns nil if the operation does not
// use a source, and false if the record cannot be drawn.
func (p *player) bitmap(f wmf.Function, b *wmf.Bitmap16, rop wmf.ROP3) (*image.RGBA, bool) {
	if !rop.UsesSource() {
		return nil, true
	}
	if b == nil {
		return nil, false
	}
	s := &p.state
	img, err := b.Decode(s.palette.entries)
	if err != nil {
		p.failed(f, err)
		return nil, false
	}
	if b.BitsPixel == 1 {
		img = recolor(img, s.palette.color(s.textColor), s.palette.color(s.bkColor))
	}
	return img, true
}

// dib does the same as bitmap for a DIB.
func (p *player) dib(f wmf.Function, d wmf.DIB, usage wmf.ColorUsage, rop wmf.ROP3) (*image.RGBA, bool) {
	if !rop.UsesSource() {
		return nil, true
	}
	if d == nil {
		return nil, false
	}
	img, err := d.Decode(usage, p.state.palette.entries)
	if err != nil {
		p.failed(f, err)
		return nil, false
	}
	return img, true
}

func (p *player) stretchDIB(rec wmf.StretchDIB) {
	img, ok := p.dib(rec.Function(), rec.DIB, rec.Usage, rec.ROP)
	if !ok {
		return
	}
	src := newArea(rec.SrcX, rec.SrcY, rec.SrcWidth, rec.SrcHeight)
	if h, err := rec.DIB.Header(); err == nil && h.Height > 0 && img != nil {
		// The source position is measured from the first row in the file, which is
		// the bottom one.
		src.y = float64(img.Rect.Dy()) - src.y - src.height
	}
	p.blit(newArea(rec.X, rec.Y, rec.Width, rec.Height), img, src, rec.ROP)
}

// setDIBToDev draws a bitmap that keeps its size in pixels, and is not flipped
// by the mapping. The file may hold only some of its rows.
func (p *player) setDIBToDev(rec wmf.SetDIBToDev) {
	h, err := rec.DIB.Header()
	if err != nil {
		p.failed(rec.Function(), err)
		return
	}
	topDown := h.Height < 0
	rows := int32(rec.ScanCount)
	if topDown {
		rows = -rows
	}
	img, err := rec.DIB.WithHeight(rows).Decode(rec.Usage, p.state.palette.entries)
	if err != nil {
		p.failed(rec.Function(), err)
		return
	}
	// Find where the top of the image is in the source rectangle. Rows are
	// counted from the bottom, unless the bitmap starts with the top one.
	top := float64(rec.SrcY) + float64(rec.Height) - float64(rec.StartScan) - float64(rec.ScanCount)
	if topDown {
		top = float64(rec.StartScan) - float64(rec.SrcY)
	}
	at := p.mapping().Apply(toPoint(wmf.Point{X: rec.X, Y: rec.Y}))
	if p.state.layout&wmf.LayoutRTL != 0 {
		at = p.mirror().Apply(at)
		at.X -= float64(rec.Width)
	}
	size := Point{float64(rec.Width), float64(rec.Height)}
	dest := Rect{at, Point{at.X + size.X, at.Y + size.Y}}
	p.draw(&Blit{Dest: p.toOutput.applyRect(dest), ROP: wmf.ROP3SrcCopy}, img, Rect{Point{float64(rec.SrcX), -top}, Point{float64(rec.SrcX) + size.X, size.Y - top}})
}

// blit draws a source area over a destination area in logical units.
func (p *player) blit(dest area, img *image.RGBA, src area, rop wmf.ROP3) {
	m := p.transform()
	a, b := m.Apply(Point{dest.x, dest.y}), m.Apply(Point{dest.x + dest.width, dest.y + dest.height})
	out := &Blit{
		Dest:  rectFrom(a, b),
		FlipX: (b.X < a.X) != (src.width < 0),
		FlipY: (b.Y < a.Y) != (src.height < 0),
		ROP:   rop,
	}
	const preserved = wmf.LayoutRTL | wmf.LayoutBitmapOrientationPreserved
	if p.state.layout&preserved == preserved {
		out.FlipX = !out.FlipX
	}
	p.draw(out, img, rectFrom(Point{src.x, src.y}, Point{src.x + src.width, src.y + src.height}))
}

// draw sends a blit to the device. It removes the parts of the source area that
// are outside the image, and the matching parts of the destination.
func (p *player) draw(b *Blit, img *image.RGBA, src Rect) {
	if b.ROP.UsesBrush() {
		var ok bool
		if b.Brush, ok = p.brush(p.state.brush); !ok {
			return
		}
	}
	if b.ROP.UsesSource() {
		if img == nil {
			return // PatBlt has no source
		}
		inside := src.intersect(Rect{Max: Point{float64(img.Rect.Dx()), float64(img.Rect.Dy())}})
		if inside.empty() {
			return
		}
		b.Source = img
		b.SourceRect = image.Rect(int(inside.Min.X), int(inside.Min.Y), int(inside.Max.X), int(inside.Max.Y))
		b.Dest.Min.X, b.Dest.Max.X = part(b.Dest.Min.X, b.Dest.Max.X, src.Min.X, src.Max.X, inside.Min.X, inside.Max.X, b.FlipX)
		b.Dest.Min.Y, b.Dest.Max.Y = part(b.Dest.Min.Y, b.Dest.Max.Y, src.Min.Y, src.Max.Y, inside.Min.Y, inside.Max.Y, b.FlipY)
	}
	if !b.Dest.empty() {
		p.dev.Blit(b)
	}
}

// part returns the part of the range from d0 to d1 that matches the range from
// p0 to p1 within s0 to s1.
func part(d0, d1, s0, s1, p0, p1 float64, flip bool) (lo, hi float64) {
	t0, t1 := (p0-s0)/(s1-s0), (p1-s0)/(s1-s0)
	if flip {
		t0, t1 = 1-t1, 1-t0
	}
	return d0 + (d1-d0)*t0, d0 + (d1-d0)*t1
}

func (p *player) floodFill(at wmf.Point, c wmf.ColorRef, surface bool) {
	b, ok := p.brush(p.state.brush)
	if !ok {
		return
	}
	pt := p.transform().Apply(toPoint(at))
	p.dev.FloodFill(Point{math.Floor(pt.X), math.Floor(pt.Y)}, Flood{Brush: b, Color: p.state.palette.color(c), Surface: surface})
}
