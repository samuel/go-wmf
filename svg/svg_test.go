package svg

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"image"
	"image/color"
	"io"
	"log/slog"
	"math"
	"strings"
	"testing"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// square returns a file of 100 by 100 pixels with one unit for each.
func square(records ...wmf.Record) *wmf.File {
	return &wmf.File{
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 100, Bottom: 100}, Inch: 96},
		Records:   records,
	}
}

func write(t *testing.T, f *wmf.File, opts *Options) string {
	t.Helper()
	var b bytes.Buffer
	if err := Write(t.Context(), &b, f, opts); err != nil {
		t.Fatal(err)
	}
	if err := wellFormed(b.Bytes()); err != nil {
		t.Errorf("%v in %s", err, b.String())
	}
	return b.String()
}

func wellFormed(b []byte) error {
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		if _, err := d.Token(); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
	}
}

func TestWrite(t *testing.T) {
	line := wmf.Polyline{Points: []wmf.Point{{X: 1, Y: 2}, {X: 3, Y: 4}}}
	box := wmf.Rectangle{Bounds: wmf.Rect{Left: 10, Top: 20, Right: 30, Bottom: 40}}
	const boxPath = `<path d="M10 20L30 20L30 40L10 40Z" `
	noPen := []wmf.Record{wmf.CreatePenIndirect{Style: wmf.PenNull}, wmf.SelectObject{}}
	rect := wmf.Rect{Left: 5, Top: 6, Right: 7, Bottom: 8}
	for _, tt := range []struct {
		name    string
		records []wmf.Record
		want    []string // in this order
		not     string
	}{
		{"pen", []wmf.Record{wmf.CreatePenIndirect{Width: 5, Color: 0x0000FF}, wmf.SelectObject{}, line}, []string{
			`<path d="M1.5 2.5L3.5 4.5" fill="none" stroke="#ff0000" stroke-width="5" stroke-linecap="round" stroke-linejoin="round"/>`,
		}, "<defs"},
		{"dashes", []wmf.Record{wmf.CreatePenIndirect{Style: wmf.PenDash}, wmf.SelectObject{}, line}, []string{
			`stroke="#000000"`, `stroke-dasharray="18 6" stroke-dashoffset="0"`, `stroke="#ffffff"`, `stroke-dasharray="6 18" stroke-dashoffset="6"`,
		}, ""},
		{"fill", append(noPen, box), []string{boxPath + `fill="#ffffff" fill-rule="evenodd"/>`}, "stroke"},
		{"xor", append(noPen, wmf.SetROP2{Mode: wmf.ROP2XorPen}, box), []string{
			boxPath + `fill="#ffffff" fill-rule="evenodd"/>`, // white paper
			boxPath + `fill="#ffffff" fill-rule="evenodd" style="mix-blend-mode:difference"/>`,
		}, ""},
		{"no operation", append(noPen, wmf.SetROP2{Mode: wmf.ROP2Nop}, box), nil, "<path"},
		{"clip is shared", append(noPen, wmf.IntersectClipRect{Rect: rect}, box, wmf.SelectClipRegion{Region: 0}, box,
			wmf.IntersectClipRect{Rect: rect}, box), []string{
			`<clipPath id="d1"><path d="M5 6L7 6L7 8L5 8Z"/></clipPath>`, `clip-path="url(#d1)"/>`, `fill-rule="evenodd"/>`, `clip-path="url(#d1)"/>`,
		}, "d2"},
		{"empty clip", append(noPen, wmf.IntersectClipRect{}, box), nil, "<path"},
		{"hatch", append(noPen, wmf.CreateBrushIndirect{Style: wmf.BrushHatched, Color: 0xFF, Hatch: wmf.HatchCross}, wmf.SelectObject{Object: 1}, box),
			[]string{`<pattern id="d1"`, `fill="#ffffff"/>`, `stroke="#ff0000"`, `</pattern>`, boxPath + `fill="url(#d1)"`}, ""},
	} {
		got := write(t, square(tt.records...), nil)
		rest := got
		for _, w := range tt.want {
			_, after, ok := strings.Cut(rest, w)
			if !ok {
				t.Errorf("%s: %s is missing or out of order in\n%s", tt.name, w, got)
				break
			}
			rest = after
		}
		if tt.not != "" && strings.Contains(got, tt.not) {
			t.Errorf("%s: unexpected %s in\n%s", tt.name, tt.not, got)
		}
	}
}

func TestBackground(t *testing.T) {
	xor := square(wmf.SetROP2{Mode: wmf.ROP2Not}, wmf.Polyline{Points: []wmf.Point{{}, {X: 9}}})
	// Paper is not needed on an opaque background.
	got := write(t, xor, &Options{Background: color.RGBA{255, 128, 0, 255}})
	if !strings.Contains(got, `<rect width="100" height="100" fill="#ff8000"/>`) || strings.Count(got, "<path") != 1 {
		t.Errorf("got %s", got)
	}
	got = write(t, xor, &Options{Background: color.NRGBA{255, 128, 0, 51}})
	if !strings.Contains(got, `fill="#ff8000" fill-opacity="0.2"/>`) || strings.Count(got, "<path") != 2 {
		t.Errorf("got %s", got)
	}
}

func TestErrors(t *testing.T) {
	f := square(wmf.Rectangle{Bounds: wmf.Rect{Right: 9, Bottom: 9}}, wmf.FloodFill{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var b bytes.Buffer
	if err := Write(ctx, &b, f, nil); !errors.Is(err, context.Canceled) || b.Len() > 0 {
		t.Errorf("canceled: got %v and %d bytes", err, b.Len())
	}
	if err := Write(t.Context(), &b, f, &Options{MaxSize: 10}); err == nil || !strings.Contains(err.Error(), "limit of 10") || b.Len() > 0 {
		t.Errorf("too large: got %v and %d bytes", err, b.Len())
	}
	var log bytes.Buffer
	opts := &Options{Logger: slog.New(slog.NewTextHandler(&log, nil))}
	if write(t, f, opts); !strings.Contains(log.String(), "flood fill") {
		t.Errorf("logged %q", log.String())
	}
}

// TestLayers applies the layers of every operation as a viewer would.
func TestLayers(t *testing.T) {
	for i := range uint32(256) {
		op := wmf.ROP3(i << 16)
		for bits := range 8 {
			brush, src, dst := uint8(bits>>2&1)*255, uint8(bits>>1&1)*255, uint8(bits&1)*255
			black, white := combine([]byte{src, src, src, 255}, func(_ int, c, d uint8) uint8 { return op.Apply(brush, c, d) })
			got := float64(dst) / 255
			for _, l := range layers(black, white) {
				c := float64(l.colors[0]) / 255
				switch l.mode {
				case blendNormal:
					got = c
				case blendMultiply:
					got *= c
				case blendScreen:
					got = got + c - got*c
				case blendDifference:
					got = math.Abs(got - c)
				}
			}
			if want := float64(op.Apply(brush, src, dst)) / 255; got != want {
				t.Errorf("operation %#x with %d, %d, %d: got %v, want %v", i, brush, src, dst, got, want)
			}
		}
	}
	// Colors that need different modes are drawn in two layers.
	if got := layers([]byte{0, 255, 0, 255}, []byte{0, 0, 255, 255}); len(got) != 2 {
		t.Errorf("got %d layers", len(got))
	}
}

func TestBlitImage(t *testing.T) {
	d := newDevice(1<<20, nil, nil)
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	b := &play.Blit{
		Dest: play.Rect{Min: play.Point{X: 10.2, Y: 20}, Max: play.Point{X: 15.8, Y: 24.4}}, Source: src,
		SourceRect: image.Rect(1, 0, 3, 2), FlipX: true, ROP: wmf.ROP3SrcCopy,
	}
	d.Blit(b)
	want := `<g><image x="10" y="20" width="6" height="4" transform="matrix(-1 0 0 1 26 0)" style="image-rendering:pixelated"` +
		` preserveAspectRatio="none" href="data:image/png;base64,`
	if got := d.body.String(); !strings.HasPrefix(got, want) {
		t.Errorf("got %s", got)
	}
}

func TestNumber(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", 10: "10", 100.5: "100.5", 1.0 / 3: "0.333", -0.0001: "0", -2.25: "-2.25", 0.9999: "1", math.Inf(1): "0",
	} {
		var b buffer
		b.number(v)
		if got := b.String(); got != want {
			t.Errorf("%v: got %s, want %s", v, got, want)
		}
	}
}

func FuzzWrite(f *testing.F) {
	file := func(records ...[]uint16) []byte {
		b := binary.LittleEndian.AppendUint16(nil, 1)
		for _, w := range []uint16{9, 0x300, 0, 0, 8, 0, 0} {
			b = binary.LittleEndian.AppendUint16(b, w)
		}
		b = append(b, 0, 0)
		for _, r := range append(records, []uint16{0}) {
			b = binary.LittleEndian.AppendUint32(b, uint32(len(r)+2))
			for _, w := range r {
				b = binary.LittleEndian.AppendUint16(b, w)
			}
		}
		return b
	}
	bitmap := []uint16{40, 0, 2, 0, 1, 0, 1, 8, 1, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0, 0, 0xFFFF, 0xFF, 0x0101, 0x0001, 0x0100}
	f.Add(file(
		[]uint16{uint16(wmf.FuncSetROP2), uint16(wmf.ROP2MaskPenNot)},
		[]uint16{uint16(wmf.FuncCreateBrushIndirect), uint16(wmf.BrushHatched), 0xFF, 0, uint16(wmf.HatchDiagCross)},
		[]uint16{uint16(wmf.FuncSelectObject), 0},
		[]uint16{uint16(wmf.FuncIntersectClipRect), 15, 15, 2, 2},
		[]uint16{uint16(wmf.FuncEllipse), 18, 18, 2, 2},
		append([]uint16{uint16(wmf.FuncStretchDIB), 0x46, 0x66, 0, 1, 2, 0, 0, 6, 9, 1, 1}, bitmap...),
		append([]uint16{uint16(wmf.FuncDIBCreatePatternBrush), uint16(wmf.BrushDIBPattern), 0}, bitmap...),
		[]uint16{uint16(wmf.FuncSelectObject), 1},
		[]uint16{uint16(wmf.FuncPatBlt), 0x49, 0x5A, 5, 5, 12, 12},
		[]uint16{uint16(wmf.FuncTextOut), 2, 0x4241, 9, 9},
	))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, _ := wmf.Parse(bytes.NewReader(data))
		if m == nil {
			return
		}
		var b bytes.Buffer
		if err := Write(t.Context(), &b, m, &Options{MaxSize: 1 << 20}); err != nil {
			return
		}
		if err := wellFormed(b.Bytes()); err != nil {
			t.Error(err)
		}
	})
}
