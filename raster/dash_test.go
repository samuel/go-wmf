package raster

import (
	"context"
	"math"
	"testing"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

func lengths(lines []line) (out []float64) {
	for _, l := range lines {
		var sum float64
		for i := range len(l.points) - 1 {
			sum += math.Hypot(l.points[i+1].X-l.points[i].X, l.points[i+1].Y-l.points[i].Y)
		}
		out = append(out, sum)
	}
	return out
}

func dashes(l line, pattern []float64, offset float64, area play.Rect) (out []line) {
	dash(context.Background(), []line{l}, pattern, offset, area, func(l line) { out = append(out, l) })
	return out
}

func TestDash(t *testing.T) {
	area := play.Rect{Min: play.Point{X: -5, Y: -5}, Max: play.Point{X: 100, Y: 100}}
	square := line{closed: true, points: []play.Point{{}, {X: 5}, {X: 5, Y: 5}, {Y: 5}}}
	straight := line{points: []play.Point{{}, {X: 12}}}
	for _, tt := range []struct {
		name    string
		line    line
		pattern []float64
		offset  float64
		want    []float64
	}{
		{"straight", straight, []float64{4, 3}, 0, []float64{4, 4}},
		{"offset", straight, []float64{4, 3}, 5, []float64{4, 3}},
		{"cut at the end", straight, []float64{10, 1}, 0, []float64{10, 1}},
		{"odd", straight, []float64{4}, 0, []float64{4, 4}},
		{"around corners", square, []float64{7, 1}, 0, []float64{7, 7, 4}},
	} {
		got := lengths(dashes(tt.line, tt.pattern, tt.offset, area))
		ok := len(got) == len(tt.want)
		for i := 0; ok && i < len(got); i++ {
			ok = math.Abs(got[i]-tt.want[i]) < 1e-9
		}
		if !ok {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}

	// Only the visible part of a long line is cut, and it stays in step.
	long := line{points: []play.Point{{X: -8e9, Y: 1}, {X: 8e9, Y: 1}}}
	got := dashes(long, []float64{4, 4}, 0, area)
	if len(got) < 13 || len(got) > 15 || got[1].points[0].X != 0 {
		t.Errorf("long line: got %d dashes, %v", len(got), got[:min(len(got), 2)])
	}
	if got := dashes(straight, []float64{0, 0}, 0, area); len(got) != 1 {
		t.Errorf("no length: got %v", got)
	}
}

// Dashes and gaps together cover the whole line once.
func TestDashesAndGaps(t *testing.T) {
	p := path(false, play.Point{X: 0, Y: 4}, play.Point{X: 20, Y: 4})
	at := coverage(true, func(d play.Device) {
		pen := play.Pen{Width: 1, Cap: play.CapFlat, Dashes: []float64{3, 2, 1, 2}}
		d.StrokePath(p, pen, wmf.ROP2CopyPen)
		pen.Dashes, pen.Offset = []float64{2, 1, 2, 3}, 5
		d.StrokePath(p, pen, wmf.ROP2CopyPen)
	})
	for x := 1; x < 20; x++ {
		if got := at(x, 4); got < 190 {
			t.Errorf("x=%d: got %d", x, got)
		}
	}
}

func TestClip(t *testing.T) {
	var p play.Path
	square(&p, 0, 0, 20, 20)
	rect := func(x0, y0, x1, y1 float64) play.Rect {
		return play.Rect{Min: play.Point{X: x0, Y: y0}, Max: play.Point{X: x1, Y: y1}}
	}
	for _, tt := range []struct {
		name string
		clip *play.Clip
		want float64
	}{
		{"none", nil, 400},
		{"empty", &play.Clip{}, 0},
		{"one", &play.Clip{Rects: []play.Rect{rect(2, 3, 7, 7)}}, 20},
		{"rounded", &play.Clip{Rects: []play.Rect{rect(1.6, 3.4, 7.4, 6.6)}}, 20},
		{"two", &play.Clip{Rects: []play.Rect{rect(2, 3, 7, 7), rect(10, 10, 1e9, 1e9)}}, 120},
		{"outside", &play.Clip{Rects: []play.Rect{rect(-9, -9, -1, 50)}}, 0},
	} {
		at := coverage(true, func(d play.Device) {
			d.SetClip(tt.clip)
			d.FillPath(&p, play.FillEvenOdd, black, wmf.ROP2CopyPen)
		})
		if got := total(at); got != tt.want {
			t.Errorf("%s: area is %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestHatch(t *testing.T) {
	for hatch, want := range map[wmf.HatchStyle][3]bool{ // at (3,0), (0,3), and (4,0)
		wmf.HatchHorizontal: {false, true, false},
		wmf.HatchVertical:   {true, false, false},
		wmf.HatchCross:      {true, true, false},
	} {
		b := play.Brush{Hatch: hatch, Scale: 1}
		got := [3]bool{hatchCoverage(&b, 3, 0) == 1, hatchCoverage(&b, 0, 3) == 1, hatchCoverage(&b, 4, 0) == 1}
		if got != want {
			t.Errorf("%v: got %v, want %v", hatch, got, want)
		}
	}
	// Diagonals go down to the right, or down to the left.
	for y := range 16 {
		for x := range 16 {
			f, b := play.Brush{Hatch: wmf.HatchFDiagonal, Scale: 1}, play.Brush{Hatch: wmf.HatchBDiagonal, Scale: 1}
			if hatchCoverage(&f, x, y) != hatchCoverage(&f, x+1, y+1) || hatchCoverage(&b, x+1, y) != hatchCoverage(&b, x, y+1) {
				t.Fatalf("not diagonal at (%d,%d)", x, y)
			}
		}
	}
}
