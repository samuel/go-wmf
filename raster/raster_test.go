package raster

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"log/slog"
	"math"
	"testing"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// coverage draws on a device of 20 by 20 pixels and returns the alpha values.
func coverage(antialias bool, draw func(play.Device)) func(x, y int) uint8 {
	img := image.NewRGBA(image.Rect(0, 0, 20, 20))
	draw(newDevice(context.Background(), img, antialias))
	return func(x, y int) uint8 { return img.RGBAAt(x, y).A }
}

func total(at func(x, y int) uint8) float64 {
	var sum float64
	for y := range 20 {
		for x := range 20 {
			sum += float64(at(x, y))
		}
	}
	return sum / 255
}

func path(closed bool, pts ...play.Point) *play.Path {
	var p play.Path
	p.MoveTo(pts[0])
	for _, pt := range pts[1:] {
		p.LineTo(pt)
	}
	if closed {
		p.Close()
	}
	return &p
}

func square(p *play.Path, x0, y0, x1, y1 float64) {
	p.MoveTo(play.Point{X: x0, Y: y0})
	p.LineTo(play.Point{X: x1, Y: y0})
	p.LineTo(play.Point{X: x1, Y: y1})
	p.LineTo(play.Point{X: x0, Y: y1})
	p.Close()
}

var black = play.Brush{Color: color.RGBA{A: 255}}

func TestFillCoverage(t *testing.T) {
	var p play.Path
	square(&p, 2.25, 3.5, 5.5, 6)
	fill := func(d play.Device) { d.FillPath(&p, play.FillEvenOdd, black, wmf.ROP2CopyPen) }
	at := coverage(true, fill)
	for _, tt := range []struct {
		x, y int
		want uint8
	}{{2, 3, 96}, {3, 3, 128}, {2, 4, 191}, {4, 5, 255}, {5, 5, 128}, {1, 4, 0}, {6, 4, 0}, {3, 6, 0}} {
		if got := at(tt.x, tt.y); got != tt.want {
			t.Errorf("(%d,%d): got %d, want %d", tt.x, tt.y, got, tt.want)
		}
	}
	at = coverage(false, fill)
	if n := total(at); n != 9 || at(2, 3) != 255 || at(4, 5) != 255 {
		t.Errorf("without antialiasing: %v pixels", n)
	}
}

func TestFillRules(t *testing.T) {
	var p play.Path
	square(&p, 0, 0, 10, 10)
	square(&p, 5, 5, 15, 15)
	for rule, want := range map[play.FillRule]float64{play.FillEvenOdd: 150, play.FillNonZero: 175} {
		at := coverage(true, func(d play.Device) { d.FillPath(&p, rule, black, wmf.ROP2CopyPen) })
		if got := total(at); got != want {
			t.Errorf("rule %d: area is %v, want %v", rule, got, want)
		}
	}
}

func TestFillOutsideImage(t *testing.T) {
	var p play.Path
	square(&p, -1e12, -1e12, 1e12, 1e12)
	at := coverage(true, func(d play.Device) { d.FillPath(&p, play.FillNonZero, black, wmf.ROP2CopyPen) })
	if got := total(at); got != 400 {
		t.Errorf("area is %v", got)
	}
}

func TestStroke(t *testing.T) {
	const circle = 4 * math.Pi // of a pen with width 4
	// Strokes are drawn half a pixel down and to the right.
	horizontal := path(false, play.Point{X: 5.5, Y: 9.5}, play.Point{X: 13.5, Y: 9.5})
	corner := path(false, play.Point{X: 5.5, Y: 9.5}, play.Point{X: 13.5, Y: 9.5}, play.Point{X: 13.5, Y: 15.5})
	back := path(true, play.Point{X: 5.5, Y: 9.5}, play.Point{X: 13.5, Y: 9.5})
	dot := path(false, play.Point{X: 9.5, Y: 9.5}, play.Point{X: 9.5, Y: 9.5})
	box := path(true, play.Point{X: 5.5, Y: 5.5}, play.Point{X: 13.5, Y: 5.5}, play.Point{X: 13.5, Y: 13.5}, play.Point{X: 5.5, Y: 13.5})
	for _, tt := range []struct {
		name string
		path *play.Path
		cap  play.Cap
		join play.Join
		want float64
	}{
		{"flat", horizontal, play.CapFlat, play.JoinRound, 32},
		{"square", horizontal, play.CapSquare, play.JoinRound, 48},
		{"round", horizontal, play.CapRound, play.JoinRound, 32 + circle},
		{"dot", dot, play.CapRound, play.JoinRound, circle},
		{"square dot", dot, play.CapSquare, play.JoinRound, 16},
		{"flat dot", dot, play.CapFlat, play.JoinRound, 0},
		{"bevel", corner, play.CapFlat, play.JoinBevel, 32 + 24 - 4 + 2},
		{"miter", corner, play.CapFlat, play.JoinMiter, 32 + 24 - 4 + 4},
		{"round corner", corner, play.CapFlat, play.JoinRound, 32 + 24 - 4 + circle/4},
		{"there and back", back, play.CapFlat, play.JoinRound, 32 + circle},
		{"sharp miter", back, play.CapFlat, play.JoinMiter, 32},
		{"box", box, play.CapFlat, play.JoinMiter, 12*12 - 4*4},
	} {
		pen := play.Pen{Width: 4, Cap: tt.cap, Join: tt.join, MiterLimit: 10}
		at := coverage(true, func(d play.Device) { d.StrokePath(tt.path, pen, wmf.ROP2CopyPen) })
		if got := total(at); math.Abs(got-tt.want) > 0.7 {
			t.Errorf("%s: area is %.2f, want %.2f", tt.name, got, tt.want)
		}
	}

	// A thin line at whole coordinates covers whole pixels.
	at := coverage(true, func(d play.Device) {
		d.StrokePath(path(false, play.Point{X: 3, Y: 4}, play.Point{X: 8, Y: 4}), play.Pen{Width: 1, Cap: play.CapFlat}, wmf.ROP2CopyPen)
	})
	if at(5, 4) != 255 || at(5, 3) != 0 || at(5, 5) != 0 {
		t.Errorf("thin line: got %d %d %d", at(5, 3), at(5, 4), at(5, 5))
	}
}

// TestLargeStroke draws the same area with a few points and with too many to hold
// at a time.
func TestLargeStroke(t *testing.T) {
	short := path(false, play.Point{X: 20.3, Y: 20}, play.Point{X: 70, Y: 60})
	var long play.Path
	long.MoveTo(short.Points[0])
	for i := range 4000 {
		long.LineTo(short.Points[(i+1)%2])
	}
	for _, antialias := range []bool{true, false} {
		for _, op := range []wmf.ROP2{wmf.ROP2CopyPen, wmf.ROP2XorPen} {
			draw := func(p *play.Path) *image.RGBA {
				img := image.NewRGBA(image.Rect(0, 0, 100, 100))
				d := newDevice(t.Context(), img, antialias)
				d.SetClip(&play.Clip{Rects: []play.Rect{rect(5, 5, 60, 90)}})
				d.StrokePath(p, play.Pen{Width: 25, Color: color.RGBA{200, 100, 50, 255}}, op)
				return img
			}
			want, got := draw(short), draw(&long)
			for y := range 100 {
				for x := range 100 {
					a, b := want.RGBAAt(x, y), got.RGBAAt(x, y)
					// Edges that are drawn many times become more solid.
					edge := a.A > 0 && a.A < 255
					if a != b && !edge || a.A == 0 && b.A > 0 {
						t.Fatalf("antialias %v, %v: pixel %d,%d is %v, want %v", antialias, op, x, y, b, a)
					}
				}
			}
		}
	}
}

// TestStrokeMemory checks that the points held do not grow with the stroke.
func TestStrokeMemory(t *testing.T) {
	var flushes, most int
	s := newStroker(t.Context(), play.Pen{Width: 4000}, func(polys []polygon) {
		var n int
		for _, p := range polys {
			n += len(p)
		}
		flushes, most = flushes+1, max(most, n)
	})
	var l line
	for i := range 5000 {
		l.points = append(l.points, play.Point{X: float64(i), Y: float64(i % 2 * 1000)})
	}
	s.line(l)
	if flushes < 2 || most > maxStrokePoints+2*maxArcSteps {
		t.Errorf("got %d flushes of up to %d points", flushes, most)
	}
}

func TestCubic(t *testing.T) {
	const r, k = 8.0, 8 * 0.5522847498
	c := func(x, y float64) play.Point { return play.Point{X: 10 + x, Y: 10 + y} }
	var p play.Path
	p.MoveTo(c(r, 0))
	p.CubicTo(c(r, k), c(k, r), c(0, r))
	p.CubicTo(c(-k, r), c(-r, k), c(-r, 0))
	p.CubicTo(c(-r, -k), c(-k, -r), c(0, -r))
	p.CubicTo(c(k, -r), c(r, -k), c(r, 0))
	p.Close()
	at := coverage(true, func(d play.Device) { d.FillPath(&p, play.FillEvenOdd, black, wmf.ROP2CopyPen) })
	if got, want := total(at), math.Pi*r*r; math.Abs(got-want) > 3 {
		t.Errorf("area is %.2f, want %.2f", got, want)
	}
}

// metafile is a red square of 10 by 10 units, on 20 by 20 pixels, using the
// given operation.
func metafile(op uint16) []byte {
	words := []uint16{
		0xCDD7, 0x9AC6, 0, 0, 0, 20, 20, 96, 0, 0, 0xCDD7 ^ 0x9AC6 ^ 20 ^ 20 ^ 96,
		1, 9, 0x0300, 39, 0, 1, 7, 0, 0,
		4, 0, uint16(wmf.FuncSetROP2), op,
		7, 0, uint16(wmf.FuncCreateBrushIndirect), 0, 0x00FF, 0, 0,
		4, 0, uint16(wmf.FuncSelectObject), 0,
		7, 0, uint16(wmf.FuncRectangle), 10, 10, 0, 0,
		3, 0, 0,
	}
	var b []byte
	for _, w := range words {
		b = binary.LittleEndian.AppendUint16(b, w)
	}
	return b
}

func TestDecode(t *testing.T) {
	data := metafile(uint16(wmf.ROP2CopyPen))
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "wmf" || cfg.Width != 20 || cfg.Height != 20 {
		t.Fatalf("got %+v, %q, %v", cfg, format, err)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(5, 5); got != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("inside: got %v", got)
	}
	if got := img.At(15, 15); got != (color.RGBA{}) {
		t.Errorf("outside: got %v", got)
	}
	if _, err := Decode(bytes.NewReader(data[:60])); err == nil {
		t.Error("no error for a truncated file")
	}
}

func TestShapesRender(t *testing.T) {
	f, err := wmf.Parse(bytes.NewReader(shapes()))
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	opts := &Options{}
	opts.Logger = slog.New(slog.NewTextHandler(&log, nil))
	if _, err := Render(t.Context(), f, opts); err != nil || log.Len() > 0 {
		t.Errorf("got %v, %s", err, log.String())
	}
	for _, rec := range f.Records {
		if raw, ok := rec.(wmf.RawRecord); ok {
			t.Errorf("not decoded: %v", raw.Func)
		}
	}
}

func TestRenderOptions(t *testing.T) {
	f, err := wmf.Parse(bytes.NewReader(metafile(uint16(wmf.ROP2XorPen))))
	if err != nil {
		t.Fatal(err)
	}
	// Transparent and white destinations give the same result.
	for _, bg := range []color.Color{nil, color.White} {
		img, err := Render(t.Context(), f, &Options{Background: bg})
		if err != nil {
			t.Fatal(err)
		}
		if got := img.RGBAAt(5, 5); got != (color.RGBA{0, 255, 255, 255}) {
			t.Errorf("background %v: got %v", bg, got)
		}
	}
	if _, err := Render(t.Context(), f, &Options{MaxPixels: 399}); err == nil {
		t.Error("no error for an image over the limit")
	}
	if _, err := Render(t.Context(), f, &Options{MaxPixels: 400}); err != nil {
		t.Error(err)
	}
}

// shapes returns records that use curves, dashes, hatches, clips, regions,
// bitmaps, and text.
func shapes() []byte {
	b := metafile(uint16(wmf.ROP2CopyPen))
	b = b[:len(b)-6]
	record := func(f wmf.Function, params ...uint16) {
		b = binary.LittleEndian.AppendUint32(b, uint32(3+len(params)))
		b = binary.LittleEndian.AppendUint16(b, uint16(f))
		for _, p := range params {
			b = binary.LittleEndian.AppendUint16(b, p)
		}
	}
	record(wmf.FuncCreatePenIndirect, uint16(wmf.PenDashDot), 0, 0, 0x33, 0)
	record(wmf.FuncSelectObject, 1)
	record(wmf.FuncCreateBrushIndirect, uint16(wmf.BrushHatched), 0xFF, 0, uint16(wmf.HatchDiagCross))
	record(wmf.FuncSelectObject, 2)
	record(wmf.FuncCreateRegion, 0, 6, 0, 0, 0, 1, 2, 1, 1, 15, 15, 2, 1, 15, 1, 15, 2)
	record(wmf.FuncSaveDC)
	record(wmf.FuncSelectClipRegion, 3)
	record(wmf.FuncExcludeClipRect, 9, 9, 6, 6)
	record(wmf.FuncOffsetClipRgn, 1, 1)
	record(wmf.FuncPie, 0, 5, 5, 0, 18, 18, 2, 2)
	record(wmf.FuncChord, 0, 5, 5, 0, 18, 18, 2, 2)
	record(wmf.FuncRestoreDC, 0xFFFF)
	record(wmf.FuncArc, 0, 5, 5, 0, 18, 18, 2, 2)
	record(wmf.FuncRoundRect, 5, 5, 18, 18, 2, 2)
	record(wmf.FuncEllipse, 18, 18, 2, 2)
	record(wmf.FuncFrameRegion, 3, 2, 2, 2)
	record(wmf.FuncInvertRegion, 3)
	record(wmf.FuncSetPixel, 1, 0x0100, 3, 3)
	// An RLE8 bitmap of 2 by 1 pixels with two colors.
	bitmap := []uint16{40, 0, 2, 0, 1, 0, 1, 8, 1, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0xFFFF, 0xFF, 0x0101, 0x0001, 0x0100}
	record(wmf.FuncStretchDIB, append([]uint16{0x20, 0xCC, 0, 1, 2, 0, 0, 6, 9, 1, 1}, bitmap...)...)
	record(wmf.FuncDIBCreatePatternBrush, append([]uint16{uint16(wmf.BrushDIBPattern), 0}, bitmap...)...)
	record(wmf.FuncSelectObject, 4)
	record(wmf.FuncPatBlt, 0x49, 0x5A, 5, 5, 12, 12)
	record(wmf.FuncSetDIBToDev, append([]uint16{0, 1, 0, 0, 0, 1, 2, 3, 3}, bitmap...)...)
	record(wmf.FuncExtFloodFill, 1, 0xFFFF, 0xFF, 19, 19)
	// Underlined text at an angle, in a character set with two bytes for some
	// characters, and then symbols with a distance for each.
	record(wmf.FuncCreateFontIndirect, 0xFFF8, 3, 450, 450, 400, 0x0100, 0x8001, 0, 0, 0)
	record(wmf.FuncSelectObject, 5)
	record(wmf.FuncSetTextAlign, uint16(wmf.TextAlignUpdateCP|wmf.TextAlignCenter))
	record(wmf.FuncTextOut, 4, 0xBF83, 0x2041, 9, 9)
	record(wmf.FuncCreateFontIndirect, 9, 0, 0, 0, 700, 0, 0x0200, 0, 0, 0x7953, 0x626D, 0x6C6F, 0)
	record(wmf.FuncSelectObject, 6)
	record(wmf.FuncSetTextJustification, 2, 1)
	record(wmf.FuncExtTextOut, 9, 2, 2, uint16(wmf.TextOpaque|wmf.TextClipped|wmf.TextPDY), 1, 1, 12, 12, 0x6261, 5, 1, 5, 0xFFFF)
	record(wmf.FuncEOF)
	return b
}

func FuzzRender(f *testing.F) {
	f.Add(metafile(uint16(wmf.ROP2CopyPen)))
	f.Add(metafile(uint16(wmf.ROP2XorPen))[22:])
	f.Add(shapes())
	f.Fuzz(func(t *testing.T, data []byte) {
		m, _ := wmf.Parse(bytes.NewReader(data))
		if m == nil {
			return
		}
		_, _ = Render(t.Context(), m, &Options{Width: 64, Height: 64})
		_, _ = Render(t.Context(), m, &Options{MaxPixels: 1 << 14, NoAntialias: true})
	})
}
