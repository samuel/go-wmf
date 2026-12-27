package raster

import (
	"context"
	"math"
	"slices"

	"samuelks.com/wmf/play"
)

// minPattern is the shortest dash pattern in pixels that is drawn as dashes.
const minPattern = 0.5

// dash cuts lines into dashes and passes each to emit. Dashes outside area are
// left out, which limits the number made for very long lines.
func dash(ctx context.Context, lines []line, pattern []float64, offset float64, area play.Rect, emit func(line)) {
	if len(pattern)%2 != 0 {
		pattern = slices.Concat(pattern, pattern)
	}
	var total float64
	for _, d := range pattern {
		total += max(d, 0)
	}
	if !(total >= minPattern) || math.IsInf(total, 0) {
		for _, l := range lines {
			emit(l)
		}
		return
	}
	d := &dasher{pattern: pattern, total: total, area: area, emit: emit}
	for _, l := range lines {
		d.seek(offset)
		pts := l.points
		if l.closed {
			pts = append(slices.Clone(pts), pts[0])
		}
		for i := range len(pts) - 1 {
			if ctx.Err() != nil {
				return
			}
			d.segment(pts[i], pts[i+1])
		}
		d.end()
	}
}

type dasher struct {
	pattern []float64
	total   float64
	area    play.Rect
	emit    func(line)

	phase float64 // position in the pattern at the start of a segment
	index int     // current entry in pattern; dashes are even
	left  float64 // length left in the current entry
	cur   []play.Point
}

// seek moves to a position in the pattern.
func (d *dasher) seek(phase float64) {
	d.phase = math.Mod(phase, d.total)
	if d.phase < 0 {
		d.phase += d.total
	}
	rest := d.phase
	for i, n := range d.pattern {
		d.index, d.left = i, max(n, 0)-rest
		if d.left > 0 {
			return
		}
		rest -= max(n, 0)
	}
	d.index, d.left = 0, max(d.pattern[0], 0)
}

// end finishes the current dash.
func (d *dasher) end() {
	if len(d.cur) > 1 {
		d.emit(line{points: d.cur})
	}
	d.cur = nil
}

func (d *dasher) segment(a, b play.Point) {
	length := math.Hypot(b.X-a.X, b.Y-a.Y)
	if length == 0 {
		return
	}
	start := d.phase
	t0, t1 := visibleRange(a, b, d.area)
	if t0 >= t1 {
		d.end()
		d.seek(start + length)
		return
	}
	if t0 > 0 {
		d.end()
		d.seek(start + t0*length)
	}
	at := func(pos float64) play.Point {
		t := pos / length
		return play.Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
	}
	for pos, stop := t0*length, t1*length; pos < stop; {
		step := min(d.left, stop-pos)
		if d.index%2 == 0 {
			if d.cur == nil {
				d.cur = append(d.cur, at(pos))
			}
			d.cur = append(d.cur, at(pos+step))
		}
		pos += step
		if d.left -= step; d.left <= 0 {
			d.end()
			d.index = (d.index + 1) % len(d.pattern)
			d.left = max(d.pattern[d.index], 0)
		}
	}
	if t1 < 1 {
		d.end()
		d.seek(start + length)
	} else {
		d.phase = math.Mod(start+length, d.total)
	}
}

// visibleRange returns the part of a line that is inside r, as fractions of its
// length. The first is not less than the second if no part is.
func visibleRange(a, b play.Point, r play.Rect) (t0, t1 float64) {
	t0, t1 = 0, 1
	for _, axis := range [2][4]float64{
		{a.X, b.X, r.Min.X, r.Max.X},
		{a.Y, b.Y, r.Min.Y, r.Max.Y},
	} {
		from, d := axis[0], axis[1]-axis[0]
		if d == 0 {
			if from < axis[2] || from > axis[3] {
				return 1, 0
			}
			continue
		}
		u, v := (axis[2]-from)/d, (axis[3]-from)/d
		t0, t1 = max(t0, min(u, v)), min(t1, max(u, v))
	}
	return t0, t1
}
