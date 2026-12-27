package play

import (
	"image"
	"image/color"
	"math"
	"slices"
	"testing"

	"samuelks.com/wmf"
)

// numbered is a bitmap of 2 by 3 pixels whose red values count from 1, with the
// top row first. It is stored from the bottom, or from the top.
func numbered(topDown bool) wmf.DIB {
	d := wmf.DIB{40, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 1, 0, 24, 0}
	rows := [][]byte{{0, 0, 5, 0, 0, 6, 0, 0}, {0, 0, 3, 0, 0, 4, 0, 0}, {0, 0, 1, 0, 0, 2, 0, 0}}
	if topDown {
		copy(d[8:], []byte{0xFD, 0xFF, 0xFF, 0xFF})
		slices.Reverse(rows)
	}
	d = append(d, make([]byte, 24)...)
	return append(d, slices.Concat(rows...)...)
}

func blits(t *testing.T, records ...wmf.Record) []Blit {
	t.Helper()
	var r recorder
	if err := Play(t.Context(), inch(records...), &r, nil); err != nil {
		t.Fatal(err)
	}
	return r.blits
}

func TestBlit(t *testing.T) {
	flip := []wmf.Record{wmf.SetWindowOrg{Point: wmf.Point{Y: 960}}, wmf.SetWindowExt{Width: 960, Height: -960}}
	stretch := func(w, h, sx, sy, sw, sh int16) wmf.Record {
		return wmf.DIBStretchBlt{
			Width: w, Height: h, SrcX: sx, SrcY: sy, SrcWidth: sw, SrcHeight: sh, ROP: wmf.ROP3SrcCopy, DIB: numbered(false),
		}
	}
	rect := func(x0, y0, x1, y1 float64) Rect { return Rect{Point{x0, y0}, Point{x1, y1}} }
	for _, tt := range []struct {
		name         string
		setup        []wmf.Record
		rec          wmf.Record
		dest         Rect
		src          image.Rectangle
		flipX, flipY bool
	}{
		{"all", nil, stretch(200, 300, 0, 0, 2, 3), rect(0, 0, 20, 30), image.Rect(0, 0, 2, 3), false, false},
		{"part", nil, stretch(200, 300, 1, 1, 1, 2), rect(0, 0, 20, 30), image.Rect(1, 1, 2, 3), false, false},
		{"larger than the bitmap", nil, stretch(200, 300, 0, 0, 4, 6), rect(0, 0, 10, 15), image.Rect(0, 0, 2, 3), false, false},
		{"negative size", nil, stretch(-100, 100, 0, 0, 2, 3), rect(-10, 0, 0, 10), image.Rect(0, 0, 2, 3), true, false},
		{"both negative", nil, stretch(-100, 100, 2, 0, -2, 3), rect(-10, 0, 0, 10), image.Rect(0, 0, 2, 3), false, false},
		{"flipped and cut", nil, stretch(-200, 300, 1, 0, 2, 3), rect(-10, 0, 0, 30), image.Rect(1, 0, 2, 3), true, false},
		{"flipped axis", flip, stretch(100, -100, 0, 0, 2, 3), rect(0, 96, 10, 106), image.Rect(0, 0, 2, 3), false, false},
		{
			"right to left", []wmf.Record{wmf.SetLayout{Layout: wmf.LayoutRTL}},
			stretch(100, 100, 0, 0, 2, 3), rect(86, 0, 96, 10), image.Rect(0, 0, 2, 3), true, false,
		},
		{
			"keeps orientation", []wmf.Record{wmf.SetLayout{Layout: wmf.LayoutRTL | wmf.LayoutBitmapOrientationPreserved}},
			stretch(100, 100, 0, 0, 2, 3), rect(86, 0, 96, 10), image.Rect(0, 0, 2, 3), false, false,
		},
		{
			"StretchDIB counts from the bottom", nil,
			wmf.StretchDIB{Width: 100, Height: 100, SrcWidth: 2, SrcHeight: 1, ROP: wmf.ROP3SrcCopy, DIB: numbered(false)},
			rect(0, 0, 10, 10), image.Rect(0, 2, 2, 3), false, false,
		},
		{
			"StretchDIB top down", nil,
			wmf.StretchDIB{Width: 100, Height: 100, SrcWidth: 2, SrcHeight: 1, ROP: wmf.ROP3SrcCopy, DIB: numbered(true)},
			rect(0, 0, 10, 10), image.Rect(0, 0, 2, 1), false, false,
		},
		{
			"SetDIBToDev", flip,
			wmf.SetDIBToDev{X: 100, Y: 860, Width: 2, Height: 3, ScanCount: 3, DIB: numbered(false)},
			rect(10, 10, 12, 13), image.Rect(0, 0, 2, 3), false, false,
		},
		{
			"SetDIBToDev source", nil,
			wmf.SetDIBToDev{Width: 1, Height: 2, SrcX: 1, ScanCount: 3, DIB: numbered(false)},
			rect(0, 0, 1, 2), image.Rect(1, 1, 2, 3), false, false,
		},
		{
			// Rows 1 and 2 of 3, counted from the bottom.
			"SetDIBToDev scans", nil,
			wmf.SetDIBToDev{Width: 2, Height: 3, StartScan: 1, ScanCount: 2, DIB: numbered(false)},
			rect(0, 0, 2, 2), image.Rect(0, 0, 2, 2), false, false,
		},
		{
			"SetDIBToDev top down scans", nil,
			wmf.SetDIBToDev{Width: 2, Height: 3, StartScan: 1, ScanCount: 2, DIB: numbered(true)},
			rect(0, 1, 2, 3), image.Rect(0, 0, 2, 2), false, false,
		},
	} {
		got := blits(t, append(slices.Clone(tt.setup), tt.rec)...)
		if len(got) != 1 {
			t.Errorf("%s: got %d blits", tt.name, len(got))
			continue
		}
		b := got[0]
		if !near(b.Dest.Min, tt.dest.Min) || !near(b.Dest.Max, tt.dest.Max) || b.SourceRect != tt.src || b.FlipX != tt.flipX || b.FlipY != tt.flipY {
			t.Errorf("%s: got %v from %v, flipped %v %v", tt.name, b.Dest, b.SourceRect, b.FlipX, b.FlipY)
		}
	}
}

func TestBlitSource(t *testing.T) {
	mono := &wmf.Bitmap16{Width: 2, Height: 1, WidthBytes: 2, Planes: 1, BitsPixel: 1, Bits: []byte{0x40, 0}}
	got := blits(t,
		wmf.SetTextColor{Color: 3}, wmf.SetBkColor{Color: 4},
		wmf.BitBlt{Width: 2, Height: 1, ROP: wmf.ROP3SrcCopy, Bitmap: mono},
		wmf.PatBlt{Width: 10, Height: 10, ROP: wmf.ROP3PatCopy},
		wmf.PatBlt{Width: 10, Height: 10, ROP: wmf.ROP3DstInvert},
		wmf.DIBBitBlt{Width: 10, Height: 10, ROP: wmf.ROP3PatCopy, DIB: wmf.DIB{1}}, // the source is not used
		// These draw nothing.
		wmf.DIBBitBlt{Width: 10, Height: 10, ROP: wmf.ROP3SrcCopy},
		wmf.DIBBitBlt{Width: 10, Height: 10, ROP: wmf.ROP3SrcCopy, DIB: wmf.DIB{1}},
		wmf.BitBlt{Width: 10, Height: 10, SrcX: 50, ROP: wmf.ROP3SrcCopy, Bitmap: mono},
		wmf.PatBlt{ROP: wmf.ROP3PatCopy},
		wmf.PatBlt{Width: 10, Height: 10, ROP: wmf.ROP3SrcCopy},
		wmf.CreateBrushIndirect{Style: wmf.BrushNull}, wmf.SelectObject{},
		wmf.PatBlt{Width: 10, Height: 10, ROP: wmf.ROP3PatCopy},
	)
	if len(got) != 4 {
		t.Fatalf("got %d blits", len(got))
	}
	if a, b := got[0].Source.RGBAAt(0, 0).R, got[0].Source.RGBAAt(1, 0).R; a != 3 || b != 4 {
		t.Errorf("monochrome source: got %d and %d", a, b)
	}
	if got[1].Brush.Color != (color.RGBA{255, 255, 255, 255}) || got[1].Source != nil {
		t.Errorf("pattern: got %+v", got[1])
	}
}

func TestPatternBrush(t *testing.T) {
	mono := wmf.DIB{12, 0, 0, 0, 2, 0, 1, 0, 1, 0, 1, 0, 0, 0, 0, 255, 255, 255, 0x40, 0, 0, 0}
	var r recorder
	paint := wmf.PatBlt{Width: 10, Height: 10, ROP: wmf.ROP3PatCopy}
	if err := Play(t.Context(), inch(
		wmf.DIBCreatePatternBrush{Style: wmf.BrushPattern, DIB: mono},
		wmf.DIBCreatePatternBrush{Style: wmf.BrushDIBPattern, DIB: mono},
		wmf.DIBCreatePatternBrush{Style: wmf.BrushDIBPattern},
		wmf.SetTextColor{Color: 3}, wmf.SetBkColor{Color: 4},
		wmf.SelectObject{Object: 0}, paint,
		wmf.SetTextColor{Color: 5}, paint,
		wmf.SelectObject{Object: 1}, paint,
		wmf.SelectObject{Object: 2}, paint, // not usable
	), &r, &Options{Width: 192}); err != nil {
		t.Fatal(err)
	}
	var got [][2]uint8
	for _, b := range r.blits {
		got = append(got, [2]uint8{b.Brush.Pattern.RGBAAt(0, 0).R, b.Brush.Pattern.RGBAAt(1, 0).R})
		if b.Brush.Scale != 2 {
			t.Errorf("scale is %v", b.Brush.Scale)
		}
	}
	if !slices.Equal(got, [][2]uint8{{3, 4}, {5, 4}, {0, 255}}) {
		t.Errorf("got %v", got)
	}
}

// TestPatternMemory uses compressed bitmaps that are much larger than their
// records.
func TestPatternMemory(t *testing.T) {
	d := make(wmf.DIB, 48)
	copy(d, []byte{40, 0, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 1, 0, 8, 0, 1})
	d[32] = 1 // color
	var records []wmf.Record
	for i := range uint16(20) {
		records = append(records, wmf.DIBCreatePatternBrush{Style: wmf.BrushDIBPattern, DIB: d}, wmf.SelectObject{Object: i})
	}
	paint := wmf.PatBlt{Width: 1, Height: 1, ROP: wmf.ROP3PatCopy}
	l := &layout{size: Point{1, 1}, windowExt: Point{1, 1}, width: 1, height: 1}
	var r recorder
	p := newPlayer(&r, l, Options{})
	decoded := func() (n int) {
		for _, o := range p.objects.slots {
			if o.(brush).pattern.img != nil {
				n++
			}
		}
		return n
	}
	if err := p.play(t.Context(), records); err != nil || decoded() != 0 {
		t.Errorf("unused: %v, %d bitmaps are decoded", err, decoded())
	}
	for i := range uint16(20) {
		p.record(wmf.SelectObject{Object: i})
		p.record(paint)
		p.record(paint)
	}
	if len(r.blits) != 40 || decoded() != 1 {
		t.Errorf("used: got %d blits, and %d bitmaps are decoded", len(r.blits), decoded())
	}
	if r.blits[38].Brush.Pattern != r.blits[39].Brush.Pattern {
		t.Error("the bitmap was decoded again for the second use")
	}
}

// TestPatternPalette changes the palette between creating and using a brush.
func TestPatternPalette(t *testing.T) {
	dib := wmf.DIB{40, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 8, 0}
	dib = append(append(dib, make([]byte, 24)...), 1, 0, 0, 0) // one pixel with index 1
	device := &wmf.Bitmap16{Width: 1, Height: 1, WidthBytes: 2, Planes: 1, BitsPixel: 8, Bits: []byte{1, 0}}
	paint := wmf.PatBlt{Width: 1, Height: 1, ROP: wmf.ROP3PatCopy}
	got := blits(t,
		wmf.CreatePalette{Palette: wmf.Palette{Entries: []wmf.PaletteEntry{{R: 1}, {R: 2}}}},
		wmf.SelectPalette{},
		wmf.DIBCreatePatternBrush{Style: wmf.BrushDIBPattern, Usage: wmf.DIBPalIndices, DIB: dib},
		wmf.CreatePatternBrush{Bitmap: *device},
		wmf.SetPalEntries{Palette: wmf.Palette{Entries: []wmf.PaletteEntry{{R: 8}, {R: 9}}}},
		wmf.SelectObject{Object: 1}, paint,
		wmf.SelectObject{Object: 2}, paint,
		wmf.SelectObject{Object: 1}, paint,
	)
	if len(got) != 3 {
		t.Fatalf("got %d blits", len(got))
	}
	for i, b := range got {
		if r := b.Brush.Pattern.RGBAAt(0, 0).R; r != 2 {
			t.Errorf("blit %d: red is %d, want 2", i, r)
		}
	}
}

func TestScreenResolution(t *testing.T) {
	f := &wmf.File{
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 144, Bottom: 72}, Inch: 72},
		Records: []wmf.Record{
			wmf.SetMapMode{Mode: wmf.MapText}, wmf.Polyline{Points: []wmf.Point{{X: 144}, {}}},
			wmf.SetMapMode{Mode: wmf.MapTwips}, wmf.Polyline{Points: []wmf.Point{{X: 1440}, {}}},
		},
	}
	if w, h, err := Size(t.Context(), f, nil); err != nil || w != 192 || h != 96 {
		t.Errorf("size is %dx%d, %v", w, h, err)
	}
	calls := play(t, f, nil)
	if a, b := calls[0].points[0].X, calls[1].points[0].X; math.Abs(a-192) > 1e-9 || math.Abs(b-96) > 1e-9 {
		t.Errorf("got %v and %v", a, b)
	}
}
