package play

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"log/slog"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"samuelks.com/wmf"
)

type call struct {
	ops    []PathOp
	points []Point
	fill   bool
	rule   FillRule
	color  color.RGBA
	pen    Pen
	op     wmf.ROP2
}

type recorder struct {
	calls []call
	clip  *Clip
	blits []Blit
	flood []Flood
}

func (r *recorder) Blit(b *Blit) { r.blits = append(r.blits, *b) }

func (r *recorder) FloodFill(_ Point, f Flood) { r.flood = append(r.flood, f) }

func (r *recorder) SetClip(c *Clip) { r.clip = c }

func (r *recorder) FillPath(p *Path, rule FillRule, b Brush, op wmf.ROP2) {
	r.calls = append(r.calls, call{ops: slices.Clone(p.Ops), points: slices.Clone(p.Points), fill: true, rule: rule, color: b.Color, op: op})
}

func (r *recorder) StrokePath(p *Path, pen Pen, op wmf.ROP2) {
	r.calls = append(r.calls, call{ops: slices.Clone(p.Ops), points: slices.Clone(p.Points), color: pen.Color, pen: pen, op: op})
}

// inch returns a file that is one inch wide and high, with 960 units per inch.
func inch(records ...wmf.Record) *wmf.File {
	return &wmf.File{
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 960, Bottom: 960}, Inch: 960},
		Records:   records,
	}
}

func play(t *testing.T, f *wmf.File, opts *Options) []call {
	t.Helper()
	var r recorder
	if err := Play(t.Context(), f, &r, opts); err != nil {
		t.Fatal(err)
	}
	return r.calls
}

func TestSize(t *testing.T) {
	window := &wmf.File{Records: []wmf.Record{wmf.SetWindowExt{Width: 4096, Height: -2048}}}
	line := &wmf.File{Records: []wmf.Record{
		wmf.MoveTo{Point: wmf.Point{X: -10, Y: 5}}, wmf.LineTo{Point: wmf.Point{X: 89, Y: 24}},
	}}
	reversed := &wmf.File{Placeable: &wmf.Placeable{Bounds: wmf.Rect{Left: 200, Bottom: 100}, Inch: 100}}
	for _, tt := range []struct {
		name string
		file *wmf.File
		opts *Options
		w, h int
	}{
		{"placeable", inch(), nil, 96, 96},
		{"dpi", inch(), &Options{DPI: 72.5}, 73, 73},
		{"width", inch(), &Options{Width: 200}, 200, 200},
		{"both", inch(), &Options{Width: 200, Height: 10}, 200, 10},
		{"reversed bounds", reversed, nil, 192, 96},
		{"window", window, nil, 1024, 512},
		{"window with dpi", window, &Options{DPI: 96}, 4096, 2048},
		{"measured", line, nil, 100, 20},
	} {
		w, h, err := Size(t.Context(), tt.file, tt.opts)
		if err != nil || w != tt.w || h != tt.h {
			t.Errorf("%s: got %dx%d, %v, want %dx%d", tt.name, w, h, err, tt.w, tt.h)
		}
	}

	if _, _, err := Size(t.Context(), &wmf.File{}, nil); !errors.Is(err, ErrNoSize) {
		t.Errorf("empty file: got %v", err)
	}
	if w, h, err := Size(t.Context(), &wmf.File{}, &Options{Width: 3, Height: 4}); err != nil || w != 3 || h != 4 {
		t.Errorf("empty file with a size: got %dx%d, %v", w, h, err)
	}
	for _, opts := range []Options{{Width: -1}, {DPI: math.NaN()}, {DPI: math.Inf(1)}, {DPI: 1e12}} {
		if _, _, err := Size(t.Context(), inch(), &opts); err == nil {
			t.Errorf("%+v: no error", opts)
		}
	}
}

func TestMapping(t *testing.T) {
	// Where the point (100, 200) goes on a picture of 96 by 96 pixels.
	for _, tt := range []struct {
		name    string
		records []wmf.Record
		want    Point
	}{
		{"bounds", nil, Point{10, 20}},
		{"window", []wmf.Record{
			wmf.SetWindowOrg{Point: wmf.Point{X: 50, Y: 100}}, wmf.SetWindowExt{Width: 100, Height: 400},
		}, Point{48, 24}},
		{"flipped", []wmf.Record{
			wmf.SetWindowOrg{Point: wmf.Point{Y: 400}}, wmf.SetWindowExt{Width: 200, Height: -400},
		}, Point{48, 48}},
		{"offset and scale", []wmf.Record{
			wmf.OffsetWindowOrg{X: 100, Y: 100}, wmf.OffsetViewportOrg{X: 3, Y: 4},
			wmf.ScaleWindowExt{XNum: 1, XDenom: 1, YNum: 1, YDenom: 2},
		}, Point{3, 24}},
		{"zero scale is ignored", []wmf.Record{
			wmf.ScaleWindowExt{XNum: 0, XDenom: 1, YNum: 1, YDenom: 0}, wmf.SetWindowExt{},
		}, Point{10, 20}},
		{"viewport", []wmf.Record{wmf.SetViewportExt{Width: 48, Height: 24}}, Point{5, 5}},
		{"text", []wmf.Record{wmf.SetMapMode{Mode: wmf.MapText}}, Point{100, 200}},
		{"twips", []wmf.Record{
			wmf.SetMapMode{Mode: wmf.MapTwips}, wmf.SetViewportOrg{Point: wmf.Point{Y: 96}},
		}, Point{100.0 / 15, 96 - 200.0/15}},
		{"isotropic", []wmf.Record{
			wmf.SetMapMode{Mode: wmf.MapIsotropic}, wmf.SetWindowExt{Width: 960, Height: 1920},
		}, Point{5, 10}},
	} {
		records := append(slices.Clone(tt.records), wmf.Polyline{Points: []wmf.Point{{X: 100, Y: 200}, {}}})
		got := play(t, inch(records...), nil)[0].points[0]
		if math.Hypot(got.X-tt.want.X, got.Y-tt.want.Y) > 1e-9 {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestShapes(t *testing.T) {
	triangle := []wmf.Point{{}, {X: 100}, {Y: 100}}
	calls := play(t, inch(
		wmf.CreatePenIndirect{Style: wmf.PenEndCapFlat | wmf.PenJoinMiter, Width: 50, Color: 0x0000FF},
		wmf.CreateBrushIndirect{Color: 0xFF0000},
		wmf.SelectObject{Object: 0},
		wmf.SelectObject{Object: 1},
		wmf.SetPolyFillMode{Mode: wmf.PolyFillWinding},
		wmf.SetROP2{Mode: wmf.ROP2XorPen},
		wmf.Polygon{Points: triangle},
		wmf.Polygon{},
	), nil)
	if len(calls) != 2 {
		t.Fatalf("got %d calls", len(calls))
	}
	if c := calls[0]; !c.fill || c.rule != FillNonZero || c.color != (color.RGBA{0, 0, 255, 255}) || c.op != wmf.ROP2XorPen {
		t.Errorf("fill: got %+v", c)
	}
	want := Pen{Color: color.RGBA{255, 0, 0, 255}, Width: 5, Cap: CapFlat, Join: JoinMiter, MiterLimit: 10}
	if c := calls[1]; c.fill || !reflect.DeepEqual(c.pen, want) {
		t.Errorf("stroke: got %+v", c)
	}

	// The default pen is one output pixel wide at any scale.
	if c := play(t, inch(wmf.Polyline{Points: triangle}), &Options{Width: 960}); c[0].pen.Width != 1 {
		t.Errorf("default pen width is %v", c[0].pen.Width)
	}

	calls = play(t, inch(
		wmf.CreatePenIndirect{Style: wmf.PenInsideFrame, Width: 20},
		wmf.SelectObject{},
		wmf.Rectangle{Bounds: wmf.Rect{Left: 100, Right: 0, Top: 0, Bottom: 100}},
	), nil)
	if got := calls[1].points; !slices.Equal(got, []Point{{1, 1}, {9, 1}, {9, 9}, {1, 9}}) {
		t.Errorf("inside frame: got %v", got)
	}

	calls = play(t, inch(
		wmf.MoveTo{Point: wmf.Point{X: 10}},
		wmf.LineTo{Point: wmf.Point{X: 20}},
		wmf.LineTo{Point: wmf.Point{X: 20, Y: 10}},
	), nil)
	if len(calls) != 2 || !slices.Equal(calls[1].points, []Point{{2, 0}, {2, 1}}) {
		t.Errorf("lines: got %+v", calls)
	}
}

func TestObjects(t *testing.T) {
	brush := func(c wmf.ColorRef) wmf.Record { return wmf.CreateBrushIndirect{Color: c} }
	calls := play(t, inch(
		wmf.CreatePenIndirect{Style: wmf.PenNull},  // 0
		wmf.CreateFontIndirect{},                   // 1
		wmf.RawRecord{Func: wmf.FuncCreatePalette}, // 2
		brush(1),                                                           // 3
		wmf.DeleteObject{Object: 1}, wmf.DeleteObject{Object: 9}, brush(2), // 1
		brush(3), // 4
		wmf.SelectObject{Object: 0}, wmf.SelectObject{Object: 3}, wmf.Rectangle{Bounds: wmf.Rect{Right: 9, Bottom: 9}},
		wmf.SelectObject{Object: 1}, wmf.Rectangle{Bounds: wmf.Rect{Right: 9, Bottom: 9}},
		wmf.SelectObject{Object: 4}, wmf.DeleteObject{Object: 4}, wmf.SelectObject{Object: 4},
		wmf.SelectObject{Object: 2}, wmf.SelectObject{Object: 99},
		wmf.Rectangle{Bounds: wmf.Rect{Right: 9, Bottom: 9}},
	), nil)
	var got []uint8
	for _, c := range calls {
		got = append(got, c.color.R)
	}
	if !slices.Equal(got, []uint8{1, 2, 3}) {
		t.Errorf("got colors %v", got)
	}
}

func TestSaveRestore(t *testing.T) {
	var records []wmf.Record
	at := func(x int16) { records = append(records, wmf.MoveTo{Point: wmf.Point{X: x}}, wmf.SaveDC{}) }
	line := func() { records = append(records, wmf.LineTo{}) }
	at(10)
	at(20)
	at(30)
	at(40)
	records = append(records, wmf.MoveTo{}, wmf.RestoreDC{Saved: -1})
	line() // 40
	records = append(records, wmf.RestoreDC{Saved: 2})
	line() // 20
	records = append(records, wmf.RestoreDC{Saved: 2}, wmf.RestoreDC{Saved: -5}, wmf.RestoreDC{})
	line() // still at the origin
	records = append(records, wmf.RestoreDC{Saved: -1})
	line() // 10
	var got []float64
	for _, c := range play(t, inch(records...), nil) {
		got = append(got, c.points[0].X)
	}
	if !slices.Equal(got, []float64{4, 2, 0, 1}) {
		t.Errorf("got %v", got)
	}
}

func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var r recorder
	f := inch(wmf.Rectangle{Bounds: wmf.Rect{Right: 9, Bottom: 9}})
	if err := Play(ctx, f, &r, nil); !errors.Is(err, context.Canceled) || len(r.calls) != 0 {
		t.Errorf("got %v and %d calls", err, len(r.calls))
	}
	// Only a size that has to be measured takes time.
	if _, _, err := Size(ctx, f, nil); err != nil {
		t.Error(err)
	}
	f.Placeable = nil
	if _, _, err := Size(ctx, f, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestUnsupportedIsLoggedOnce(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	raw := wmf.RawRecord{Func: wmf.FuncPolygon}
	play(t, inch(raw, raw, wmf.RawRecord{Func: wmf.FuncPolyline}), &Options{Logger: log})
	if s := buf.String(); strings.Count(s, "META_POLYGON") != 1 || !strings.Contains(s, "META_POLYLINE") {
		t.Errorf("got %s", s)
	}
}

func TestMatrixThen(t *testing.T) {
	a, b := Matrix{2, 1, -1, 3, 5, 6}, Matrix{0, 1, -1, 0, 7, 8}
	p := Point{3, 4}
	if got, want := a.Then(b).Apply(p), b.Apply(a.Apply(p)); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}
