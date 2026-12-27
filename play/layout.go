package play

import (
	"context"
	"errors"
	"fmt"
	"math"

	"samuelks.com/wmf"
)

const (
	// defaultDPI is the resolution of the reference device that records are
	// played on. The result is then scaled to the output size.
	defaultDPI = 96
	// Placeable headers with a number of units in this range give the resolution
	// of the screen that the file was made for, and their units are pixels.
	minScreenDPI, maxScreenDPI = 50, 150
	// maxDefaultSide limits the output size of files that have no physical size.
	maxDefaultSide = 1024
)

// ErrNoSize is returned for a file that has no bounds and draws nothing.
var ErrNoSize = errors.New("play: metafile has no size")

// layout is the placement of the picture on the reference device and in the
// output.
type layout struct {
	origin        Point   // of the picture, in reference pixels
	size          Point   // of the picture, in reference pixels
	dpi           float64 // of the reference device
	width, height int     // of the output
	physical      bool    // the file gives its size in inches

	// The window shown in the picture until the file sets another.
	windowOrg, windowExt Point
}

// toOutput maps reference pixels to output pixels.
func (l *layout) toOutput() Matrix {
	sx, sy := float64(l.width)/l.size.X, float64(l.height)/l.size.Y
	return Matrix{A: sx, D: sy, E: -l.origin.X * sx, F: -l.origin.Y * sy}
}

func newLayout(ctx context.Context, f *wmf.File, opts Options) (*layout, error) {
	if opts.Width < 0 || opts.Height < 0 || opts.DPI < 0 || math.IsNaN(opts.DPI) || math.IsInf(opts.DPI, 0) {
		return nil, fmt.Errorf("play: invalid output size %dx%d at %v DPI", opts.Width, opts.Height, opts.DPI)
	}
	l := placeableLayout(f)
	if l == nil {
		l = windowLayout(f)
	}
	if l == nil {
		var err error
		if l, err = measuredLayout(ctx, f, opts); err != nil {
			return nil, err
		}
	}
	if l == nil {
		if opts.Width == 0 || opts.Height == 0 {
			return nil, ErrNoSize
		}
		l = &layout{size: Point{float64(opts.Width), float64(opts.Height)}, dpi: defaultDPI}
		l.windowExt = l.size
	}

	switch {
	case opts.Width > 0 && opts.Height > 0:
		l.width, l.height = opts.Width, opts.Height
		return l, nil
	case opts.Width > 0:
		return l, l.setOutput(float64(opts.Width) / l.size.X)
	case opts.Height > 0:
		return l, l.setOutput(float64(opts.Height) / l.size.Y)
	case opts.DPI > 0:
		return l, l.setOutput(opts.DPI / l.dpi)
	}
	return l, l.setOutput(defaultDPI / l.dpi / l.screenPixel())
}

// screenPixel returns the size of a screen pixel in reference pixels, when the
// picture has its default size. It is not 1 for large files that have no
// physical size, because their units are not pixels.
func (l *layout) screenPixel() float64 {
	if l.physical {
		return 1
	}
	return max(1, max(l.size.X, l.size.Y)/maxDefaultSide)
}

// setOutput sets the output size to a multiple of the reference size.
func (l *layout) setOutput(scale float64) error {
	// The margin keeps rounding errors from adding a pixel.
	w, h := math.Ceil(l.size.X*scale-1e-6), math.Ceil(l.size.Y*scale-1e-6)
	if max(w, h) > math.MaxInt32 {
		return fmt.Errorf("play: output size %.0fx%.0f is too large", w, h)
	}
	l.width, l.height = max(int(w), 1), max(int(h), 1)
	return nil
}

func placeableLayout(f *wmf.File) *layout {
	p := f.Placeable
	if p == nil {
		return nil
	}
	b := p.Bounds
	org := toPoint(wmf.Point{X: b.Left, Y: b.Top})
	ext := Point{float64(b.Right) - org.X, float64(b.Bottom) - org.Y}
	if ext.X == 0 || ext.Y == 0 {
		return nil
	}
	dpi, scale := float64(defaultDPI), 1.0
	if p.Inch >= minScreenDPI && p.Inch <= maxScreenDPI {
		dpi = float64(p.Inch)
	} else if p.Inch != 0 {
		scale = dpi / float64(p.Inch)
	}
	return &layout{
		dpi:       dpi,
		physical:  true,
		size:      Point{math.Abs(ext.X) * scale, math.Abs(ext.Y) * scale},
		windowOrg: org,
		windowExt: ext,
	}
}

// windowLayout uses the window that is set when drawing starts as the picture,
// with one pixel for each logical unit. It returns nil if there is no window, or
// the file maps it to pixels itself.
func windowLayout(f *wmf.File) *layout {
	var org, ext Point
	for _, rec := range f.Records {
		if draws(rec) {
			break
		}
		switch rec := rec.(type) {
		case wmf.SetMapMode:
			if rec.Mode != wmf.MapAnisotropic && rec.Mode != wmf.MapIsotropic {
				return nil
			}
		case wmf.SetViewportExt, wmf.SetViewportOrg:
			return nil
		case wmf.SetWindowOrg:
			org = toPoint(rec.Point)
		case wmf.SetWindowExt:
			setExtent(&ext, float64(rec.Width), float64(rec.Height))
		}
	}
	if ext == (Point{}) {
		return nil
	}
	return &layout{size: Point{math.Abs(ext.X), math.Abs(ext.Y)}, windowOrg: org, windowExt: ext, dpi: defaultDPI}
}

// draws reports whether a record draws on the picture.
func draws(rec wmf.Record) bool {
	switch rec.(type) {
	case wmf.Arc, wmf.Chord, wmf.Pie, wmf.Ellipse, wmf.Rectangle, wmf.RoundRect, wmf.LineTo, wmf.Polyline,
		wmf.Polygon, wmf.PolyPolygon, wmf.SetPixel, wmf.FloodFill, wmf.ExtFloodFill, wmf.FillRegion,
		wmf.FrameRegion, wmf.InvertRegion, wmf.PaintRegion, wmf.TextOut, wmf.ExtTextOut, wmf.PatBlt,
		wmf.BitBlt, wmf.StretchBlt, wmf.DIBBitBlt, wmf.DIBStretchBlt, wmf.StretchDIB, wmf.SetDIBToDev:
		return true
	}
	return false
}

// measuredLayout plays the file to find the area it draws on. It returns nil if
// nothing is drawn.
func measuredLayout(ctx context.Context, f *wmf.File, opts Options) (*layout, error) {
	l, err := measure(ctx, f, opts, 1)
	if l != nil && l.screenPixel() > 1 {
		// Text in the default font has a size in screen pixels, which is only
		// known now.
		l, err = measure(ctx, f, opts, l.screenPixel())
	}
	return l, err
}

func measure(ctx context.Context, f *wmf.File, opts Options, screenPixel float64) (*layout, error) {
	var b bounds
	unit := &layout{dpi: defaultDPI, size: Point{1, 1}, width: 1, height: 1, windowExt: Point{1, 1}}
	p := newPlayer(&b, unit, Options{Fonts: opts.Fonts})
	p.screenPixel = screenPixel
	if err := p.play(ctx, f.Records); err != nil {
		return nil, err
	}
	size := Point{b.max.X - b.min.X, b.max.Y - b.min.Y}
	if !b.set || size.X <= 0 || size.Y <= 0 {
		return nil, nil
	}
	// Until the file sets a window, one logical unit is one reference pixel.
	return &layout{origin: b.min, size: size, windowOrg: b.min, windowExt: size, dpi: defaultDPI}, nil
}

// bounds is a [Device] that finds the area drawn on.
type bounds struct {
	set      bool
	min, max Point
	clip     *Rect // around the clip, or nil if there is none
}

// SetClip implements [Device].
func (b *bounds) SetClip(c *Clip) {
	if c == nil {
		b.clip = nil
		return
	}
	var box bounds
	for _, r := range c.Rects {
		box.include(r)
	}
	b.clip = &Rect{box.min, box.max}
}

func (b *bounds) FillPath(p *Path, _ FillRule, _ Brush, _ wmf.ROP2) { b.add(p, 0) }

func (b *bounds) StrokePath(p *Path, pen Pen, _ wmf.ROP2) { b.add(p, pen.Width/2) }

// Blit implements [Device].
func (b *bounds) Blit(blit *Blit) { b.addRect(blit.Dest) }

// FloodFill implements [Device]. A fill does not extend the picture.
func (b *bounds) FloodFill(Point, Flood) {}

func (b *bounds) add(p *Path, margin float64) {
	if len(p.Points) == 0 {
		return
	}
	r := Rect{p.Points[0], p.Points[0]}
	for _, pt := range p.Points {
		r.Min = Point{min(r.Min.X, pt.X), min(r.Min.Y, pt.Y)}
		r.Max = Point{max(r.Max.X, pt.X), max(r.Max.Y, pt.Y)}
	}
	b.addRect(r.expand(margin, margin))
}

func (b *bounds) addRect(r Rect) {
	if b.clip != nil {
		if r = r.intersect(*b.clip); r.empty() {
			return
		}
	}
	b.include(r)
}

func (b *bounds) include(r Rect) {
	if !b.set {
		b.set, b.min, b.max = true, r.Min, r.Max
		return
	}
	b.min = Point{min(b.min.X, r.Min.X), min(b.min.Y, r.Min.Y)}
	b.max = Point{max(b.max.X, r.Max.X), max(b.max.Y, r.Max.Y)}
}
