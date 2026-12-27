package svg

import (
	"bytes"
	"fmt"
	"math"
	"strconv"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

type blendMode string

const (
	blendNormal     blendMode = "normal"
	blendMultiply   blendMode = "multiply"
	blendScreen     blendMode = "screen"
	blendDifference blendMode = "difference"
)

// layer is one drawing of a shape. Colors has four bytes for each color.
type layer struct {
	mode   blendMode
	colors []byte
}

// layers returns drawings that have the effect of a raster operation. Each bit
// of a result depends on the destination in one of four ways: it is 0, it is 1,
// it is kept, or it is inverted. The arguments are the results for destinations
// of all 0 and all 1.
func layers(black, white []byte) []layer {
	depends := make([]byte, len(black)) // bits that depend on the destination
	for i := range depends {
		depends[i] = black[i] ^ white[i]
		if i%4 == 3 {
			depends[i] = 255
		}
	}
	switch {
	case all(depends, 0):
		return []layer{{blendNormal, black}}
	case all(black, 0) && all(white, 255):
		return nil
	case all(black, 0):
		return []layer{{blendMultiply, white}}
	case all(white, 255):
		return []layer{{blendScreen, black}}
	case all(depends, 255):
		return []layer{{blendDifference, black}}
	}
	return []layer{{blendMultiply, depends}, {blendDifference, black}}
}

// all reports whether every color channel has a value.
func all(colors []byte, v byte) bool {
	for i, c := range colors {
		if c != v && i%4 != 3 {
			return false
		}
	}
	return true
}

func filled(n int) []byte { return bytes.Repeat([]byte{255}, n) }

// combine returns the results of an operation for a black and for a white
// destination. The operation gets the index of a channel, its value, and the
// destination.
func combine(colors []byte, op func(i int, c, dst uint8) uint8) (black, white []byte) {
	black, white = make([]byte, len(colors)), make([]byte, len(colors))
	for i, c := range colors {
		if i%4 == 3 {
			black[i], white[i] = 255, 255
			continue
		}
		black[i], white[i] = op(i, c, 0), op(i, c, 255)
	}
	return black, white
}

func hex(c []byte) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// brush returns the colors of a brush, and a function that returns the value of
// a fill attribute for changed colors.
func (d *device) brush(b *play.Brush) (colors []byte, value func(colors []byte) string) {
	if b.Pattern != nil {
		size := b.Pattern.Rect.Size()
		return pixels(b.Pattern, b.Pattern.Rect), func(colors []byte) string {
			var area, p buffer
			area.attr("width", float64(size.X)*b.Scale)
			area.attr("height", float64(size.Y)*b.Scale)
			p.printf(` patternUnits="userSpaceOnUse"%s><image style="image-rendering:pixelated"%[1]s`, area.Bytes())
			d.png(&p, colors, size)
			p.WriteString("/>")
			return "url(#" + d.define("pattern", p.Bytes()) + ")"
		}
	}
	colors = []byte{b.Color.R, b.Color.G, b.Color.B, 255}
	h, ok := hatches[b.Hatch]
	if !b.Hatched || !ok {
		return colors, hex
	}
	if b.Background.A > 0 {
		colors = append(colors, b.Background.R, b.Background.G, b.Background.B, 255)
	}
	return colors, func(colors []byte) string {
		var p buffer
		p.WriteString(` patternUnits="userSpaceOnUse" width="8" height="8" patternTransform="scale(`)
		p.number(b.Scale)
		p.WriteString(`)">`)
		if len(colors) > 4 {
			p.printf(`<rect width="8" height="8" fill="%s"/>`, hex(colors[4:]))
		}
		p.printf(`<path d="%s" stroke="%s" stroke-width="%s"/>`, h.path, hex(colors), h.width)
		return "url(#" + d.define("pattern", p.Bytes()) + ")"
	}
}

// hatches holds the lines of each hatch in a square of 8 units. Diagonal lines
// are one unit wide along the x axis.
var hatches = map[wmf.HatchStyle]struct{ path, width string }{
	wmf.HatchHorizontal: {"M0 3.5H8", "1"},
	wmf.HatchVertical:   {"M3.5 0V8", "1"},
	wmf.HatchFDiagonal:  {"M-1 -4.5L9 5.5M-1 3.5L9 13.5", "0.707"},
	wmf.HatchBDiagonal:  {"M-1 4.5L9 -5.5M-1 12.5L9 2.5", "0.707"},
	wmf.HatchCross:      {"M0 3.5H8M3.5 0V8", "1"},
	wmf.HatchDiagCross:  {"M-1 -4.5L9 5.5M-1 3.5L9 13.5M-1 4.5L9 -5.5M-1 12.5L9 2.5", "0.707"},
}

// number writes a number with up to three decimals.
func (b *buffer) number(v float64) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		v = 0
	}
	s := strconv.AppendFloat(b.AvailableBuffer(), v, 'f', 3, 64)
	s = bytes.TrimSuffix(bytes.TrimRight(s, "0"), []byte("."))
	if string(s) == "-0" {
		s = s[1:]
	}
	b.Write(s)
}

func (b *buffer) attr(name string, v float64) {
	b.printf(` %s="`, name)
	b.number(v)
	b.WriteByte('"')
}

// path writes path data, moving it by offset.
func (b *buffer) path(p *play.Path, offset float64) {
	pts := p.Points
	add := func(op byte, n int) {
		b.WriteByte(op)
		for i, pt := range pts[:n] {
			if i > 0 {
				b.WriteByte(' ')
			}
			b.number(pt.X + offset)
			b.WriteByte(' ')
			b.number(pt.Y + offset)
		}
		pts = pts[n:]
	}
	for i, op := range p.Ops {
		switch op {
		case play.PathMove:
			add('M', 1)
			if i+1 == len(p.Ops) || p.Ops[i+1] == play.PathMove {
				b.WriteString("h0") // a move alone would not draw a dot
			}
		case play.PathLine:
			add('L', 1)
		case play.PathCubic:
			add('C', 3)
		case play.PathClose:
			b.WriteByte('Z')
		}
	}
}
