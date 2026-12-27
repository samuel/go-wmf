package raster

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"samuelks.com/wmf"
)

// TestCancel stops files that take long to draw, each in another part of the
// renderer.
func TestCancel(t *testing.T) {
	const side = 4000
	zigzag := make([]wmf.Point, 32000)
	for i := range zigzag {
		zigzag[i] = wmf.Point{X: int16(i * 7919 % side), Y: int16(i % 2 * side)}
	}
	all := wmf.Rect{Right: side, Bottom: side}
	repeat := func(n int, records ...wmf.Record) []wmf.Record {
		var out []wmf.Record
		for range n {
			out = append(out, records...)
		}
		return out
	}
	var region wmf.Region
	for i := range int16(side / 2) {
		region.Scans = append(region.Scans, wmf.Scan{Top: 0, Bottom: side, Spans: []wmf.Span{{Left: i, Right: side - i}}})
	}
	pen := func(style wmf.PenStyle, width int16) []wmf.Record {
		return []wmf.Record{wmf.CreatePenIndirect{Style: style, Width: width}, wmf.SelectObject{}}
	}
	font := []wmf.Record{wmf.CreateFontIndirect{Font: wmf.LogFont{Height: 32000}}, wmf.SelectObject{}}
	text := wmf.Text(bytes.Repeat([]byte("@"), 32000))

	for _, tt := range []struct {
		name    string
		records []wmf.Record
	}{
		{"fill", []wmf.Record{wmf.Polygon{Points: zigzag}}},
		{"wide pen", append(pen(wmf.PenSolid, 200), wmf.Polyline{Points: zigzag})},
		{"dashes", append(pen(wmf.PenDot, 0), wmf.Polyline{Points: zigzag})},
		{"text", append(font, wmf.ExtTextOut{Text: text, Dx: make([]int16, len(text))})},
		{"clip", []wmf.Record{wmf.CreateRegion{Region: region}, wmf.SelectClipRegion{}, wmf.Rectangle{Bounds: all}}},
		{"blits", repeat(1000, wmf.PatBlt{Width: side, Height: side, ROP: wmf.ROP3DstInvert})},
		{"flood fills", repeat(1000,
			wmf.ExtFloodFill{Color: 0xFFFFFF, Mode: wmf.FloodFillSurface},
			wmf.PatBlt{Width: side, Height: side, ROP: wmf.ROP3Whiteness},
		)},
		{"shapes", repeat(100000, wmf.Ellipse{Bounds: all})},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &wmf.File{Records: append([]wmf.Record{wmf.SetWindowExt{Width: side, Height: side}}, tt.records...)}
			const limit = 100 * time.Millisecond
			ctx, cancel := context.WithTimeout(t.Context(), limit)
			defer cancel()
			start := time.Now()
			img, err := Render(ctx, f, &Options{Width: side, Height: side})
			if !errors.Is(err, context.DeadlineExceeded) || img != nil {
				t.Fatalf("got %v", err)
			}
			late := time.Since(start) - limit
			t.Logf("stopped after another %v", late)
			if late > 3*time.Second {
				t.Errorf("took another %v to stop", late)
			}
		})
	}
}
