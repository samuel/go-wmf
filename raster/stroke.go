package raster

import (
	"context"
	"math"
	"slices"

	"samuelks.com/wmf/play"
)

const (
	flatness    = 0.03 // largest distance in pixels between a curve and its lines
	maxArcSteps = 256
	// maxStrokePoints is how many points of a stroke are held at a time. A pen
	// can turn each point of a line into hundreds.
	maxStrokePoints = 1 << 17
)

// line is a flattened subpath.
type line struct {
	points []play.Point
	closed bool
}

// flatten converts a path to lines, moving it by offset.
func flatten(ctx context.Context, p *play.Path, offset float64) []line {
	var lines []line
	var cur line
	end := func() {
		if len(cur.points) > 0 {
			lines = append(lines, cur)
		}
		cur = line{}
	}
	pts := p.Points
	take := func() play.Point {
		pt := pts[0]
		pts = pts[1:]
		return play.Point{X: pt.X + offset, Y: pt.Y + offset}
	}
	for _, op := range p.Ops {
		if ctx.Err() != nil {
			return nil
		}
		switch op {
		case play.PathMove:
			end()
			cur.points = append(cur.points, take())
		case play.PathLine:
			cur.points = append(cur.points, take())
		case play.PathCubic:
			a, b, c := take(), take(), take()
			if len(cur.points) == 0 {
				cur.points = append(cur.points, a)
			}
			cur.points = appendCubic(cur.points, a, b, c)
		case play.PathClose:
			cur.closed = true
			end()
		}
	}
	end()
	return lines
}

// appendCubic adds a curve that starts at the last point.
func appendCubic(pts []play.Point, p1, p2, p3 play.Point) []play.Point {
	p0 := pts[len(pts)-1]
	// The error of n equal steps is at most d/n².
	d := max(math.Hypot(p0.X-2*p1.X+p2.X, p0.Y-2*p1.Y+p2.Y), math.Hypot(p1.X-2*p2.X+p3.X, p1.Y-2*p2.Y+p3.Y)) * 0.75
	n := int(min(max(math.Ceil(math.Sqrt(d/flatness)), 1), maxArcSteps))
	for i := 1; i < n; i++ {
		t := float64(i) / float64(n)
		u := 1 - t
		a, b, c, e := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
		pts = append(pts, play.Point{
			X: a*p0.X + b*p1.X + c*p2.X + e*p3.X,
			Y: a*p0.Y + b*p1.Y + c*p2.Y + e*p3.Y,
		})
	}
	return append(pts, p3)
}

// stroker builds the area covered by a pen as overlapping convex polygons. They
// all have the same direction, so the nonzero rule gives their union.
type stroker struct {
	ctx    context.Context
	pen    play.Pen
	radius float64
	polys  []polygon
	points int // in polys
	// flush uses polys when there are too many, and must not keep them.
	flush func(polys []polygon)
}

func newStroker(ctx context.Context, pen play.Pen, flush func([]polygon)) *stroker {
	return &stroker{ctx: ctx, pen: pen, radius: pen.Width / 2, flush: flush}
}

func (s *stroker) line(l line) {
	pts := slices.Compact(slices.Clone(l.points))
	if l.closed && len(pts) > 1 && pts[0] == pts[len(pts)-1] {
		pts = pts[:len(pts)-1]
	}
	if len(pts) == 1 {
		s.dot(pts[0])
		return
	}
	n := len(pts) - 1
	if l.closed {
		n++
	}
	normal := func(i int) play.Point { return s.normal(pts[i], pts[(i+1)%len(pts)]) }
	for i := range n {
		if s.ctx.Err() != nil {
			return
		}
		a, b, d := pts[i], pts[(i+1)%len(pts)], normal(i)
		s.add(add(a, d), add(b, d), sub(b, d), sub(a, d))
		if i+1 < n || l.closed {
			s.join(b, d, normal((i+1)%len(pts)))
		}
	}
	if !l.closed {
		// The outward direction of a cap is its normal turned by a quarter.
		s.cap(pts[0], neg(normal(0)))
		s.cap(pts[len(pts)-1], normal(n-1))
	}
}

// normal returns a vector at a right angle to the line from a to b, with the
// length of the pen radius.
func (s *stroker) normal(a, b play.Point) play.Point {
	dx, dy := b.X-a.X, b.Y-a.Y
	k := s.radius / math.Hypot(dx, dy)
	return play.Point{X: dy * k, Y: -dx * k}
}

// dot draws a line without length.
func (s *stroker) dot(p play.Point) {
	r := s.radius
	switch s.pen.Cap {
	case play.CapRound:
		s.add(s.arc(p, play.Point{X: r}, 2*math.Pi)...)
	case play.CapSquare:
		s.add(play.Point{X: p.X - r, Y: p.Y - r}, play.Point{X: p.X + r, Y: p.Y - r},
			play.Point{X: p.X + r, Y: p.Y + r}, play.Point{X: p.X - r, Y: p.Y + r})
	case play.CapFlat:
	}
}

// cap closes the end of a line at p. The line arrives with normal d.
func (s *stroker) cap(p, d play.Point) {
	switch s.pen.Cap {
	case play.CapRound:
		s.add(s.arc(p, d, math.Pi)...)
	case play.CapSquare:
		out := play.Point{X: -d.Y, Y: d.X}
		s.add(add(p, d), add(add(p, d), out), add(sub(p, d), out), sub(p, d))
	case play.CapFlat:
	}
}

// join fills the gap on the outside of the corner at p, between lines with
// normals d0 and d1.
func (s *stroker) join(p, d0, d1 play.Point) {
	cross := d0.X*d1.Y - d0.Y*d1.X
	dot := d0.X*d1.X + d0.Y*d1.Y
	// The sign is applied last, because a cross product of negative zero would
	// turn a half circle the wrong way.
	angle := math.Atan2(math.Abs(cross), dot)
	if cross < 0 {
		d0, d1, angle = neg(d0), neg(d1), -angle
	}
	switch s.pen.Join {
	case play.JoinRound:
		s.add(append(s.arc(p, d0, angle), p)...)
	case play.JoinMiter:
		// The miter length divided by the pen width is 1/cos(angle/2).
		r2 := s.radius * s.radius
		if cos2 := (1 + dot/r2) / 2; cos2*s.pen.MiterLimit*s.pen.MiterLimit >= 1 {
			k := 1 / (1 + dot/r2)
			tip := play.Point{X: (d0.X + d1.X) * k, Y: (d0.Y + d1.Y) * k}
			s.add(p, add(p, d0), add(p, tip), add(p, d1))
			return
		}
		s.add(p, add(p, d0), add(p, d1))
	case play.JoinBevel:
		s.add(p, add(p, d0), add(p, d1))
	}
}

// arc returns points on the circle around p, starting at p+d and turning by
// angle.
func (s *stroker) arc(p, d play.Point, angle float64) []play.Point {
	step := 2 * math.Acos(1-flatness/max(s.radius, 2*flatness))
	n := int(min(max(math.Ceil(math.Abs(angle)/step), 1), maxArcSteps))
	pts := make([]play.Point, 0, n+2)
	for i := range n + 1 {
		sin, cos := math.Sincos(angle * float64(i) / float64(n))
		pts = append(pts, play.Point{X: p.X + d.X*cos - d.Y*sin, Y: p.Y + d.X*sin + d.Y*cos})
	}
	return pts
}

// add stores a polygon with a positive area.
func (s *stroker) add(pts ...play.Point) {
	var area float64
	for i, a := range pts {
		b := pts[(i+1)%len(pts)]
		// Relative to the first point, to keep precision.
		area += (a.X-pts[0].X)*(b.Y-pts[0].Y) - (b.X-pts[0].X)*(a.Y-pts[0].Y)
	}
	if area < 0 {
		slices.Reverse(pts)
	}
	s.polys = append(s.polys, pts)
	if s.points += len(pts); s.points >= maxStrokePoints {
		s.flush(s.polys)
		clear(s.polys)
		s.polys, s.points = s.polys[:0], 0
	}
}

func add(a, b play.Point) play.Point { return play.Point{X: a.X + b.X, Y: a.Y + b.Y} }
func sub(a, b play.Point) play.Point { return play.Point{X: a.X - b.X, Y: a.Y - b.Y} }
func neg(a play.Point) play.Point    { return play.Point{X: -a.X, Y: -a.Y} }
