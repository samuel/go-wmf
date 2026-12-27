// Package svg converts metafiles to SVG images.
//
// Text becomes outlines, so it looks the same everywhere but cannot be selected.
// Raster operations become blend modes. They are exact for black, white, and
// colors made of full and empty channels, and approximate for others. Flood
// fills are left out, because they depend on the pixels of the picture.
package svg

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"io"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

const defaultMaxSize = 1 << 28

// Options controls the conversion.
type Options struct {
	play.Options
	Background color.Color // nil means transparent
	MaxSize    int         // about the largest output in bytes; zero means 2^28
}

// Write converts a metafile. Nil options use the defaults. The output is written
// after the conversion, so nothing is written if that fails or ctx is done.
func Write(ctx context.Context, w io.Writer, f *wmf.File, opts *Options) error {
	var o Options
	if opts != nil {
		o = *opts
	}
	width, height, err := play.Size(ctx, f, &o.Options)
	if err != nil {
		return err
	}
	limit := o.MaxSize
	if limit == 0 {
		limit = defaultMaxSize
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	d := newDevice(limit, cancel, o.Logger)

	var head buffer
	head.printf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %[1]d %[2]d">`+"\n", width, height)
	if o.Background != nil {
		c, _ := color.NRGBAModel.Convert(o.Background).(color.NRGBA)
		d.opaque = c.A == 255
		if c.A > 0 {
			head.printf(`<rect width="%d" height="%d" fill="%s"`, width, height, hex([]byte{c.R, c.G, c.B}))
			if c.A < 255 {
				head.attr("fill-opacity", float64(c.A)/255)
			}
			head.WriteString("/>\n")
		}
	}

	if err := play.Play(ctx, f, d, &o.Options); err != nil {
		if d.tooLarge {
			return context.Cause(ctx)
		}
		return err
	}
	for _, b := range []*buffer{&head, &d.defs, &d.under, &d.body} {
		if _, err := b.WriteTo(w); err != nil {
			return err
		}
	}
	_, err = io.WriteString(w, "</svg>\n")
	return err
}

// buffer has methods to write parts of an element.
type buffer struct {
	bytes.Buffer
}

// printf writes formatted text. Writing to a buffer does not fail.
func (b *buffer) printf(format string, args ...any) { _, _ = fmt.Fprintf(&b.Buffer, format, args...) }
