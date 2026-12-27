package play

import (
	"math"
	"slices"
	"testing"

	"samuelks.com/wmf"
)

func near(a, b Point) bool { return math.Hypot(a.X-b.X, a.Y-b.Y) < 1e-9 }

func TestArcs(t *testing.T) {
	// The bounds are 20 by 10 pixels, centered on (10, 5).
	bounds := wmf.Rect{Right: 200, Bottom: 100}
	right, top := wmf.Point{X: 500, Y: 50}, wmf.Point{X: 100, Y: -7}
	flip := []wmf.Record{wmf.SetWindowOrg{Point: wmf.Point{Y: 100}}, wmf.SetWindowExt{Width: 960, Height: -960}}
	bottom := wmf.Point{X: 100, Y: 300}
	for _, tt := range []struct {
		name        string
		setup       []wmf.Record
		rec         wmf.Record
		first, last Point
		curves      int
	}{
		{"quarter", nil, wmf.Arc{Bounds: bounds, Start: right, End: top}, Point{20, 5}, Point{10, 0}, 1},
		{"three quarters", nil, wmf.Arc{Bounds: bounds, Start: top, End: right}, Point{10, 0}, Point{20, 5}, 3},
		{"full", nil, wmf.Arc{Bounds: bounds, Start: top, End: top}, Point{10, 0}, Point{10, 0}, 4},
		{"flipped", flip, wmf.Arc{Bounds: bounds, Start: right, End: bottom}, Point{20, 5}, Point{10, 0}, 1},
		{"pie", nil, wmf.Pie{Bounds: bounds, Start: right, End: top}, Point{10, 5}, Point{10, 0}, 1},
		{"ellipse", nil, wmf.Ellipse{Bounds: bounds}, Point{20, 5}, Point{20, 5}, 4},
	} {
		calls := play(t, inch(append(slices.Clone(tt.setup), tt.rec)...), nil)
		pts := calls[0].points
		n := 0
		for _, op := range calls[0].ops {
			if op == PathCubic {
				n++
			}
		}
		if !near(pts[0], tt.first) || !near(pts[len(pts)-1], tt.last) || n != tt.curves {
			t.Errorf("%s: got %v to %v with %d curves", tt.name, pts[0], pts[len(pts)-1], n)
		}
	}
	if calls := play(t, inch(wmf.Arc{}), nil); len(calls) != 0 {
		t.Errorf("empty arc: got %+v", calls)
	}
}

func TestRoundRect(t *testing.T) {
	calls := play(t, inch(wmf.RoundRect{Bounds: wmf.Rect{Right: 200, Bottom: 100}, Width: 40, Height: 400}), nil)
	pts := calls[0].points
	if !near(pts[0], Point{20, 5}) || !near(pts[3], Point{18, 10}) || !near(pts[4], Point{2, 10}) {
		t.Errorf("got %v", pts)
	}
}

func TestRegions(t *testing.T) {
	// An L shape: a column on the left and a foot at the bottom.
	region := wmf.CreateRegion{Region: wmf.Region{Scans: []wmf.Scan{
		{Top: 0, Bottom: 50, Spans: []wmf.Span{{Left: 0, Right: 50}}},
		{Top: 50, Bottom: 100, Spans: []wmf.Span{{Left: 0, Right: 100}}},
	}}}
	brush := wmf.CreateBrushIndirect{Color: 7}
	calls := play(t, inch(region, brush,
		wmf.PaintRegion{Region: 0},
		wmf.FillRegion{Region: 0, Brush: 1},
		wmf.InvertRegion{Region: 0},
		wmf.PaintRegion{Region: 1}, wmf.FillRegion{Region: 0, Brush: 0}, wmf.FillRegion{Region: 1, Brush: 1},
	), nil)
	if len(calls) != 3 || len(calls[0].points) != 8 || calls[0].color.R != 255 || calls[1].color.R != 7 || calls[2].op != wmf.ROP2Not {
		t.Errorf("got %+v", calls)
	}
	for _, c := range calls {
		if c.rule != FillNonZero {
			t.Errorf("got rule %d", c.rule)
		}
	}
}

func inRects(rects []Rect, x, y float64) bool {
	return slices.ContainsFunc(rects, func(r Rect) bool {
		return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
	})
}

func TestFrameRects(t *testing.T) {
	region := []Rect{{Point{0, 0}, Point{5, 5}}, {Point{0, 5}, Point{10, 10}}}
	frame := frameRects(region, 1, 2)
	for y := -1.0; y < 11; y++ {
		for x := -1.0; x < 11; x++ {
			// A point is on the frame if a step of the frame size leaves the region.
			want := false
			if inRects(region, x+.5, y+.5) {
				for _, dx := range []float64{-1, 0, 1} {
					for _, dy := range []float64{-2, -1, 0, 1, 2} {
						want = want || !inRects(region, x+.5+dx, y+.5+dy)
					}
				}
			}
			if got := inRects(frame, x+.5, y+.5); got != want {
				t.Errorf("(%v,%v): got %v", x, y, got)
			}
		}
	}
}

func TestClip(t *testing.T) {
	clip := func(records ...wmf.Record) *Clip {
		t.Helper()
		var r recorder
		if err := Play(t.Context(), inch(records...), &r, nil); err != nil {
			t.Fatal(err)
		}
		return r.clip
	}
	square := wmf.IntersectClipRect{Rect: wmf.Rect{Left: 100, Top: 100, Right: 200, Bottom: 200}}
	if got := clip(square); !slices.Equal(got.Rects, []Rect{{Point{10, 10}, Point{20, 20}}}) {
		t.Errorf("intersect: got %+v", got)
	}
	if got := clip(square, wmf.OffsetClipRgn{X: 50, Y: -10}); !slices.Equal(got.Rects, []Rect{{Point{15, 9}, Point{25, 19}}}) {
		t.Errorf("offset: got %+v", got)
	}
	if got := clip(square, wmf.SaveDC{}, wmf.OffsetClipRgn{X: 50}, wmf.RestoreDC{Saved: -1}); got.Rects[0].Min.X != 10 {
		t.Errorf("restore: got %+v", got)
	}
	if got := clip(square, wmf.IntersectClipRect{}); got == nil || len(got.Rects) != 0 {
		t.Errorf("empty: got %+v", got)
	}
	if got := clip(wmf.CreatePenIndirect{}, square, wmf.SelectClipRegion{Region: 0}); got != nil {
		t.Errorf("region zero: got %+v", got)
	}

	hole := clip(square, wmf.ExcludeClipRect{Rect: wmf.Rect{Left: 130, Top: 140, Right: 170, Bottom: 160}})
	outside := clip(wmf.ExcludeClipRect{Rect: wmf.Rect{Left: 130, Top: 140, Right: 170, Bottom: 160}})
	for y := range 30 {
		for x := range 30 {
			fx, fy := float64(x)+.5, float64(y)+.5
			inHole := x >= 13 && x < 17 && y >= 14 && y < 16
			inSquare := x >= 10 && x < 20 && y >= 10 && y < 20
			if got := inRects(hole.Rects, fx, fy); got != (inSquare && !inHole) {
				t.Errorf("exclude: (%d,%d) is %v", x, y, got)
			}
			if got := inRects(outside.Rects, fx, fy); got == inHole {
				t.Errorf("exclude without a clip: (%d,%d) is %v", x, y, got)
			}
		}
	}
}

func TestDashes(t *testing.T) {
	line := wmf.Polyline{Points: []wmf.Point{{}, {X: 960}}}
	dash := func(width int16) []wmf.Record {
		return []wmf.Record{wmf.CreatePenIndirect{Style: wmf.PenDashDot, Width: width}, wmf.SelectObject{}}
	}
	calls := play(t, inch(append(dash(0), wmf.SetBkColor{Color: 9}, line)...), &Options{Width: 192})
	if len(calls) != 2 {
		t.Fatalf("got %d calls", len(calls))
	}
	if p := calls[0].pen; !slices.Equal(p.Dashes, []float64{18, 12, 6, 12}) || p.Offset != 0 || p.Cap != CapFlat {
		t.Errorf("dashes: got %+v", p)
	}
	if p := calls[1].pen; !slices.Equal(p.Dashes, []float64{12, 6, 12, 18}) || p.Offset != 30 || p.Color.R != 9 {
		t.Errorf("gaps: got %+v", p)
	}
	if calls := play(t, inch(append(dash(0), wmf.SetBkMode{Mode: wmf.BkTransparent}, line)...), nil); len(calls) != 1 {
		t.Errorf("transparent: got %d calls", len(calls))
	}
	// 20 units are two pixels, which is too wide for dashes.
	if calls := play(t, inch(append(dash(20), line)...), nil); len(calls) != 1 || calls[0].pen.Dashes != nil {
		t.Errorf("wide: got %+v", calls)
	}
}

func TestPalette(t *testing.T) {
	entries := []wmf.PaletteEntry{{R: 1}, {R: 2, Flags: wmf.PaletteReserved}}
	const second, third = 0x01000001, 0x01000002
	use := func(c wmf.ColorRef) wmf.Record { return wmf.SetPixel{Color: c} }
	calls := play(t, inch(
		use(second), // the default palette
		wmf.CreatePalette{Palette: wmf.Palette{Entries: entries}},
		wmf.SelectPalette{},
		use(second), use(third),
		wmf.AnimatePalette{Palette: wmf.Palette{Entries: []wmf.PaletteEntry{{R: 8}, {R: 9}}}},
		use(0x01000000), use(second),
		wmf.SetPalEntries{Palette: wmf.Palette{Start: 1, Entries: []wmf.PaletteEntry{{R: 5}, {R: 6}}}},
		use(second),
		wmf.ResizePalette{Entries: 1},
		use(second),
		use(0x02000004), // a color to match, not an index
	), nil)
	var got []uint8
	for _, c := range calls {
		got = append(got, c.color.R)
	}
	if want := []uint8{128, 2, 0, 1, 9, 5, 0, 4}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if entries[1].R != 2 {
		t.Error("the file was changed")
	}
}

func TestSavedClipLimit(t *testing.T) {
	var r recorder
	p := newPlayer(&r, &layout{size: Point{1, 1}, windowExt: Point{1, 1}, width: 1, height: 1}, Options{})
	complexClip := func() *Clip {
		return &Clip{Rects: slices.Repeat([]Rect{{Point{1, 2}, Point{3, 4}}, {Point{5, 6}, Point{7, 8}}}, 1<<13)}
	}
	first := complexClip()
	p.setClip(first)
	for range 100 {
		p.save() // the same clip counts once
	}
	if p.savedRects != 1<<14 {
		t.Errorf("got %d rectangles", p.savedRects)
	}
	for range 100 {
		p.setClip(complexClip())
		p.save()
	}
	if p.savedRects > maxSavedRects+len(p.saved) { // the boxes count too
		t.Errorf("got %d rectangles", p.savedRects)
	}
	p.restore(-1)
	if want := (Rect{Point{1, 2}, Point{7, 8}}); len(r.clip.Rects) != 1 || r.clip.Rects[0] != want {
		t.Errorf("got a clip of %d rectangles", len(r.clip.Rects))
	}
	p.restore(1)
	if r.clip != first || p.savedRects != 0 || len(p.saved) != 0 {
		t.Errorf("%d rectangles are left in %d states", p.savedRects, len(p.saved))
	}
}

func TestPaletteLimit(t *testing.T) {
	p := newPalette(make([]wmf.PaletteEntry, 5000))
	if len(p.entries) != maxPaletteEntries {
		t.Errorf("created with %d entries", len(p.entries))
	}
	p.resize(3)
	p.resize(5000)
	if len(p.entries) != 3 {
		t.Errorf("resized to %d entries", len(p.entries))
	}
}

func TestLayoutRTL(t *testing.T) {
	calls := play(t, inch(wmf.SetLayout{Layout: wmf.LayoutRTL}, wmf.Polyline{Points: []wmf.Point{{X: 100, Y: 20}, {}}}), nil)
	if got := calls[0].points[0]; !near(got, Point{86, 2}) {
		t.Errorf("got %v", got)
	}
}

func TestWindowWhenDrawingStarts(t *testing.T) {
	f := &wmf.File{Records: []wmf.Record{
		wmf.SetWindowExt{Width: 100, Height: 50},
		wmf.Polyline{Points: []wmf.Point{{X: 10, Y: 10}, {}}},
		wmf.SetWindowOrg{Point: wmf.Point{X: 500}},
	}}
	if got := play(t, f, nil)[0].points[0]; !near(got, Point{10, 10}) {
		t.Errorf("got %v", got)
	}
}
