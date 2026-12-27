package svg

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"math"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// device is a [play.Device] that writes SVG elements.
type device struct {
	limit    int
	cancel   context.CancelCauseFunc // stops playback when the output is too large
	tooLarge bool
	log      *slog.Logger
	logged   map[string]bool

	opaque bool // the background covers everything
	defs   buffer
	ids    map[[sha256.Size]byte]string // of defs, by content
	// under has a white copy of the shapes that are blended. Raster operations
	// treat the empty parts of a picture as white paper.
	under buffer
	body  buffer

	clip     *play.Clip
	clipAttr string // for the current clip; empty until it is used
}

func newDevice(limit int, cancel context.CancelCauseFunc, log *slog.Logger) *device {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &device{
		limit: limit, cancel: cancel, log: log,
		logged: make(map[string]bool), ids: make(map[[sha256.Size]byte]string),
	}
}

func (d *device) unsupported(feature string) {
	if !d.logged[feature] {
		d.logged[feature] = true
		d.log.Warn("metafile feature not supported in SVG", "feature", feature)
	}
}

// checkSize stops playback when there is too much output.
func (d *device) checkSize() {
	if size := d.defs.Len() + d.under.Len() + d.body.Len(); size > d.limit && !d.tooLarge {
		d.tooLarge = true
		d.cancel(fmt.Errorf("svg: output is over the limit of %d bytes", d.limit))
	}
}

// define adds a definition and returns its ID. The same definition is only added
// once. The content starts with attributes.
func (d *device) define(tag string, content []byte) string {
	key := sha256.Sum256(append([]byte(tag), content...))
	id := d.ids[key]
	if id == "" {
		id = fmt.Sprintf("d%d", len(d.ids)+1)
		d.ids[key] = id
		d.defs.printf(`<%s id="%s"`, tag, id)
		d.defs.Write(content)
		d.defs.printf("</%s>\n", tag)
	}
	return id
}

// SetClip implements [play.Device].
func (d *device) SetClip(c *play.Clip) { d.clip, d.clipAttr = c, "" }

// clipped returns the attribute for the clip. It returns false if nothing can be
// drawn.
func (d *device) clipped() (string, bool) {
	if d.clip == nil {
		return "", true
	}
	if len(d.clip.Rects) == 0 {
		return "", false
	}
	if d.clipAttr == "" {
		var p play.Path
		for _, r := range d.clip.Rects {
			addRect(&p, r)
		}
		var b buffer
		b.WriteString(`><path d="`)
		b.path(&p, 0)
		b.WriteString(`"/>`)
		d.clipAttr = fmt.Sprintf(` clip-path="url(#%s)"`, d.define("clipPath", b.Bytes()))
	}
	return d.clipAttr, true
}

func addRect(p *play.Path, r play.Rect) {
	p.MoveTo(r.Min)
	p.LineTo(play.Point{X: r.Max.X, Y: r.Min.Y})
	p.LineTo(r.Max)
	p.LineTo(play.Point{X: r.Min.X, Y: r.Max.Y})
	p.Close()
}

// draw writes the layers that make up an operation. The arguments are its
// results where the destination is black and where it is white. For each layer,
// element writes the shape with the given colors and extra attributes.
func (d *device) draw(black, white []byte, element func(b *buffer, colors []byte, attrs string)) {
	clip, ok := d.clipped()
	if !ok || d.tooLarge {
		return
	}
	underlaid := d.opaque
	for _, l := range layers(black, white) {
		attrs := clip
		if l.mode != blendNormal {
			if !underlaid {
				underlaid = true
				element(&d.under, filled(len(black)), clip)
			}
			attrs += fmt.Sprintf(` style="mix-blend-mode:%s"`, l.mode)
		}
		element(&d.body, l.colors, attrs)
	}
	d.checkSize()
}

// FillPath implements [play.Device].
func (d *device) FillPath(p *play.Path, rule play.FillRule, b play.Brush, op wmf.ROP2) {
	var data buffer
	data.path(p, 0)
	if rule == play.FillEvenOdd {
		d.fill(data.Bytes(), ` fill-rule="evenodd"`, &b, op.Apply)
		return
	}
	d.fill(data.Bytes(), "", &b, op.Apply)
}

// fill draws a shape with a brush. The operation gets a color of the brush and
// the destination.
func (d *device) fill(path []byte, attrs string, b *play.Brush, op func(c, dst uint8) uint8) {
	if len(path) == 0 {
		return
	}
	paint, value := d.brush(b)
	black, white := combine(paint, func(_ int, c, dst uint8) uint8 { return op(c, dst) })
	d.draw(black, white, func(b *buffer, colors []byte, more string) {
		b.printf(`<path d="%s" fill="%s"%s%s/>`+"\n", path, value(colors), attrs, more)
	})
}

// StrokePath implements [play.Device].
func (d *device) StrokePath(p *play.Path, pen play.Pen, op wmf.ROP2) {
	var data buffer
	// A line runs through the centers of the pixels at its coordinates.
	data.path(p, 0.5)
	if data.Len() == 0 {
		return
	}
	paint := []byte{pen.Color.R, pen.Color.G, pen.Color.B, 255}
	black, white := combine(paint, func(_ int, c, dst uint8) uint8 { return op.Apply(c, dst) })
	d.draw(black, white, func(b *buffer, colors []byte, attrs string) {
		b.printf(`<path d="%s" fill="none" stroke="%s"`, data.Bytes(), hex(colors))
		b.attr("stroke-width", pen.Width)
		switch pen.Cap {
		case play.CapRound:
			b.WriteString(` stroke-linecap="round"`)
		case play.CapSquare:
			b.WriteString(` stroke-linecap="square"`)
		case play.CapFlat:
		}
		switch pen.Join {
		case play.JoinRound:
			b.WriteString(` stroke-linejoin="round"`)
		case play.JoinBevel:
			b.WriteString(` stroke-linejoin="bevel"`)
		case play.JoinMiter:
			b.attr("stroke-miterlimit", pen.MiterLimit)
		}
		if len(pen.Dashes) > 0 {
			b.WriteString(` stroke-dasharray="`)
			for i, n := range pen.Dashes {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.number(n)
			}
			b.WriteByte('"')
			b.attr("stroke-dashoffset", pen.Offset)
		}
		b.WriteString(attrs + "/>\n")
	})
}

// Blit implements [play.Device].
func (d *device) Blit(b *play.Blit) {
	// Bitmaps cover whole pixels. Pictures are often cut into strips, which would
	// have visible seams otherwise.
	r := play.Rect{Min: play.Point{X: math.Round(b.Dest.Min.X), Y: math.Round(b.Dest.Min.Y)}}
	r.Max.X = max(math.Round(b.Dest.Max.X), r.Min.X+1)
	r.Max.Y = max(math.Round(b.Dest.Max.Y), r.Min.Y+1)

	if b.Source == nil {
		var rect play.Path
		addRect(&rect, r)
		var data buffer
		data.path(&rect, 0)
		d.fill(data.Bytes(), "", &b.Brush, func(c, dst uint8) uint8 { return b.ROP.Apply(c, 0, dst) })
		return
	}
	if b.ROP.UsesBrush() && (b.Brush.Hatched || b.Brush.Pattern != nil) {
		d.unsupported("bitmap combined with a pattern")
		return
	}

	paint := [4]uint8{b.Brush.Color.R, b.Brush.Color.G, b.Brush.Color.B, 255}
	black, white := combine(pixels(b.Source, b.SourceRect), func(i int, c, dst uint8) uint8 {
		return b.ROP.Apply(paint[i%4], c, dst)
	})
	d.draw(black, white, func(out *buffer, colors []byte, attrs string) {
		// The group has the clip and the blend mode. The image may be flipped, which
		// would also flip a clip on it.
		out.printf("<g%s><image", attrs)
		out.attr("x", r.Min.X)
		out.attr("y", r.Min.Y)
		out.attr("width", r.Max.X-r.Min.X)
		out.attr("height", r.Max.Y-r.Min.Y)
		if b.FlipX || b.FlipY {
			sx, sy, tx, ty := 1, 1, 0.0, 0.0
			if b.FlipX {
				sx, tx = -1, r.Min.X+r.Max.X
			}
			if b.FlipY {
				sy, ty = -1, r.Min.Y+r.Max.Y
			}
			out.printf(` transform="matrix(%d 0 0 %d `, sx, sy)
			out.number(tx)
			out.WriteByte(' ')
			out.number(ty)
			out.WriteString(`)"`)
		}
		size := b.SourceRect.Size()
		enlarged := r.Max.X-r.Min.X >= 2*float64(size.X) && r.Max.Y-r.Min.Y >= 2*float64(size.Y)
		if enlarged || b.ROP.Index() != wmf.ROP3SrcCopy.Index() {
			// GDI repeats the pixels of enlarged bitmaps. Other operations often use
			// masks, which must stay sharp.
			out.WriteString(` style="image-rendering:pixelated"`)
		}
		d.png(out, colors, size)
		out.WriteString("/></g>\n")
	})
}

// FloodFill implements [play.Device].
func (d *device) FloodFill(play.Point, play.Flood) { d.unsupported("flood fill") }

// png writes the attributes of an image element that contains its pixels.
func (d *device) png(b *buffer, pix []byte, size image.Point) {
	b.WriteString(` preserveAspectRatio="none" href="data:image/png;base64,`)
	enc := base64.NewEncoder(base64.StdEncoding, b)
	err := png.Encode(enc, &image.RGBA{Pix: pix, Stride: 4 * size.X, Rect: image.Rectangle{Max: size}})
	if err != nil {
		d.log.Warn("metafile bitmap skipped", "error", err)
	}
	_ = enc.Close() // writing to a buffer does not fail
	b.WriteByte('"')
}

// pixels returns a copy of a part of an image.
func pixels(img *image.RGBA, r image.Rectangle) []byte {
	out := make([]byte, 0, 4*r.Dx()*r.Dy())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := img.PixOffset(r.Min.X, y)
		out = append(out, img.Pix[i:i+4*r.Dx()]...)
	}
	return out
}
