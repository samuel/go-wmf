// Package raster renders metafiles to images.
//
// Importing it registers the WMF format with the [image] package. See package
// play for the records that are supported.
package raster

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

const defaultMaxPixels = 1 << 26

// Options controls rendering.
type Options struct {
	play.Options
	Background  color.Color // nil means transparent
	NoAntialias bool
	MaxPixels   int // largest image to create; zero means 2^26 pixels
}

func init() {
	for _, magic := range []string{"\xd7\xcd\xc6\x9a", "\x01\x00\x09\x00", "\x02\x00\x09\x00"} {
		image.RegisterFormat("wmf", magic, Decode, DecodeConfig)
	}
}

// Decode reads a metafile and renders it with the default options. It has no time
// limit. Use [Render] with a context for files that are not trusted.
func Decode(r io.Reader) (image.Image, error) {
	f, err := wmf.Parse(r)
	if err != nil {
		return nil, err
	}
	img, err := Render(context.Background(), f, nil)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeConfig returns the size of the image that [Decode] creates.
func DecodeConfig(r io.Reader) (image.Config, error) {
	f, err := wmf.Parse(r)
	if err != nil {
		return image.Config{}, err
	}
	w, h, err := play.Size(context.Background(), f, nil)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.RGBAModel, Width: w, Height: h}, nil
}

// Render draws a metafile. Nil options use the defaults. It stops and returns an
// error when ctx is done.
func Render(ctx context.Context, f *wmf.File, opts *Options) (*image.RGBA, error) {
	var o Options
	if opts != nil {
		o = *opts
	}
	w, h, err := play.Size(ctx, f, &o.Options)
	if err != nil {
		return nil, err
	}
	limit := o.MaxPixels
	if limit == 0 {
		limit = defaultMaxPixels
	}
	if w > limit/h {
		return nil, fmt.Errorf("raster: image size %dx%d is over the limit of %d pixels", w, h, limit)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if o.Background != nil {
		draw.Draw(img, img.Rect, image.NewUniform(o.Background), image.Point{}, draw.Src)
	}
	dev := newDevice(ctx, img, !o.NoAntialias)
	if err := play.Play(ctx, f, dev, &o.Options); err != nil {
		return nil, err
	}
	return img, nil
}

// device is a [play.Device] that draws on an image. When ctx is done, it leaves
// shapes unfinished.
type device struct {
	ctx  context.Context
	img  *image.RGBA
	scan *scanner

	clip     clip
	nextClip *play.Clip // used when clipSet is false
	clipSet  bool
}

func newDevice(ctx context.Context, img *image.RGBA, antialias bool) *device {
	return &device{ctx: ctx, img: img, scan: newScanner(ctx, img.Rect.Dx(), img.Rect.Dy(), antialias)}
}

// SetClip implements [play.Device].
func (d *device) SetClip(c *play.Clip) {
	// Files often change the clip without drawing, so it is prepared on use.
	d.nextClip, d.clipSet = c, false
}

// FillPath implements [play.Device].
func (d *device) FillPath(p *play.Path, rule play.FillRule, b play.Brush, op wmf.ROP2) {
	lines := flatten(d.ctx, p, 0)
	polys := make([]polygon, len(lines))
	for i, l := range lines {
		polys[i] = l.points
	}
	if !b.Hatched && b.Pattern == nil {
		d.paint(polys, rule, b.Color, op)
		return
	}
	d.scan.fill(polys, rule, d.currentClip(), func(x, y int, coverage float64) {
		c, part := d.brushAt(&b, x, y)
		d.blend(x, y, c, coverage*part, op)
	})
}

// brushAt returns the color of a brush at a pixel, and how much of the pixel it
// covers.
func (d *device) brushAt(b *play.Brush, x, y int) (color.RGBA, float64) {
	if b.Pattern != nil {
		size := b.Pattern.Rect.Size()
		px := int((float64(x)+0.5)/b.Scale) % size.X
		py := int((float64(y)+0.5)/b.Scale) % size.Y
		return b.Pattern.RGBAAt(px, py), 1
	}
	if !b.Hatched {
		return b.Color, 1
	}
	hatch := hatchCoverage(b, x, y)
	if !d.scan.antialias {
		hatch = math.Round(hatch)
	}
	if b.Background.A == 0 {
		return b.Color, hatch
	}
	a := uint32(hatch*255 + 0.5)
	return color.RGBA{
		R: blend(b.Background.R, b.Color.R, a),
		G: blend(b.Background.G, b.Color.G, a),
		B: blend(b.Background.B, b.Color.B, a),
		A: 255,
	}, 1
}

// StrokePath implements [play.Device].
func (d *device) StrokePath(p *play.Path, pen play.Pen, op wmf.ROP2) {
	// A line runs through the centers of the pixels at its coordinates. A thin
	// horizontal or vertical line then covers one row of pixels, not two halves.
	lines := flatten(d.ctx, p, 0.5)
	// A large stroke is drawn in parts. They overlap, so they are combined before
	// they are painted.
	var m *mask
	s := newStroker(d.ctx, pen, func(polys []polygon) {
		if m == nil {
			m = newMask(d.currentClip().box)
		}
		d.scan.fill(polys, play.FillNonZero, d.currentClip(), m.add)
	})
	if len(pen.Dashes) > 0 {
		b := d.img.Rect
		dash(d.ctx, lines, pen.Dashes, pen.Offset, play.Rect{
			Min: play.Point{X: -pen.Width, Y: -pen.Width},
			Max: play.Point{X: float64(b.Max.X) + pen.Width, Y: float64(b.Max.Y) + pen.Width},
		}, s.line)
	} else {
		for _, l := range lines {
			s.line(l)
		}
	}
	if m == nil {
		d.paint(s.polys, play.FillNonZero, pen.Color, op)
		return
	}
	s.flush(s.polys)
	for y := m.box.Min.Y; y < m.box.Max.Y && d.ctx.Err() == nil; y++ {
		for x := m.box.Min.X; x < m.box.Max.X; x++ {
			if a := m.pix[m.index(x, y)]; a > 0 {
				d.blend(x, y, pen.Color, float64(a)/255, op)
			}
		}
	}
}

// mask holds the coverage of the pixels in box, from 0 to 255.
type mask struct {
	box image.Rectangle
	pix []uint8
}

func newMask(box image.Rectangle) *mask {
	return &mask{box: box, pix: make([]uint8, box.Dx()*box.Dy())}
}

func (m *mask) index(x, y int) int { return (y-m.box.Min.Y)*m.box.Dx() + x - m.box.Min.X }

// add combines the coverage of a pixel with what is there.
func (m *mask) add(x, y int, coverage float64) {
	i := m.index(x, y)
	m.pix[i] = blend(m.pix[i], 255, uint32(coverage*255+0.5))
}

func (d *device) paint(polys []polygon, rule play.FillRule, c color.RGBA, op wmf.ROP2) {
	d.scan.fill(polys, rule, d.currentClip(), func(x, y int, coverage float64) {
		d.blend(x, y, c, coverage, op)
	})
}

func (d *device) currentClip() *clip {
	if !d.clipSet {
		d.clip, d.clipSet = newClip(d.ctx, d.nextClip, d.img.Rect), true
	}
	return &d.clip
}

// blend draws one pixel.
func (d *device) blend(x, y int, c color.RGBA, coverage float64, op wmf.ROP2) {
	if op == wmf.ROP2Nop {
		return
	}
	i := d.img.PixOffset(x, y)
	pix := d.img.Pix[i : i+4 : i+4]
	if op != wmf.ROP2CopyPen {
		// Transparent parts of the image count as white.
		white := 255 - pix[3]
		c.R = op.Apply(c.R, pix[0]+white)
		c.G = op.Apply(c.G, pix[1]+white)
		c.B = op.Apply(c.B, pix[2]+white)
	}
	a := uint32(coverage*255 + 0.5)
	pix[0] = blend(pix[0], c.R, a)
	pix[1] = blend(pix[1], c.G, a)
	pix[2] = blend(pix[2], c.B, a)
	pix[3] = blend(pix[3], 255, a)
}

// blend mixes src into dst, with a from 0 to 255.
func blend(dst, src uint8, a uint32) uint8 {
	return uint8((uint32(src)*a + uint32(dst)*(255-a) + 127) / 255)
}
