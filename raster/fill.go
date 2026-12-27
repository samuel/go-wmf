package raster

import (
	"cmp"
	"context"
	"math"
	"slices"

	"samuelks.com/wmf/play"
)

// subRows is the number of samples taken in each row of pixels when
// antialiasing. Coverage along a row is exact.
const subRows = 16

// polygon is a closed list of points.
type polygon []play.Point

type edge struct {
	top, bottom float64
	x           float64 // at top, and then at the current sample
	x0, slope   float64
	winding     int
}

// scanner converts polygons to coverage. It keeps its buffers between shapes.
type scanner struct {
	ctx           context.Context
	width, height int
	antialias     bool

	edges  []edge
	active []edge
	// The coverage of pixel x is partial[x] plus the sum of delta[:x+1].
	partial, delta []float64
}

func newScanner(ctx context.Context, width, height int, antialias bool) *scanner {
	return &scanner{
		ctx:       ctx,
		width:     width,
		height:    height,
		antialias: antialias,
		partial:   make([]float64, width+1),
		delta:     make([]float64, width+1),
	}
}

// fill calls paint for each visible pixel that is at least partly covered.
func (s *scanner) fill(polys []polygon, rule play.FillRule, c *clip, paint func(x, y int, coverage float64)) {
	s.setEdges(polys)
	if len(s.edges) == 0 {
		return
	}
	top, bottom := s.edges[0].top, s.edges[0].bottom
	for _, e := range s.edges {
		bottom = max(bottom, e.bottom)
	}
	clipTop, clipBottom := float64(c.box.Min.Y), float64(c.box.Max.Y)
	y0 := int(math.Floor(min(max(top, clipTop), clipBottom)))
	y1 := int(math.Ceil(max(min(bottom, clipBottom), clipTop)))

	samples := 1
	if s.antialias {
		samples = subRows
	}
	s.active = s.active[:0]
	next := 0
	for y := y0; y < y1; y++ {
		first, last := s.width, 0 // pixels touched in this row
		for i := range samples {
			if s.ctx.Err() != nil {
				return
			}
			sy := float64(y) + (float64(i)+0.5)/float64(samples)
			next = s.advance(sy, next)
			a, b := s.spans(rule)
			first, last = min(first, a), max(last, b)
		}
		var sum float64
		for x := first; x < min(last, c.box.Max.X); x++ {
			sum += s.delta[x]
			if n := sum + s.partial[x]; n > 0 && x >= c.box.Min.X && c.visible(x, y) {
				paint(x, y, min(n/float64(samples), 1))
			}
		}
		if first < last {
			clear(s.delta[first : last+1])
			clear(s.partial[first : last+1])
		}
	}
}

// setEdges stores the edges that can affect the image, ordered by top.
func (s *scanner) setEdges(polys []polygon) {
	s.edges = s.edges[:0]
	for _, poly := range polys {
		if s.ctx.Err() != nil {
			break
		}
		for i, a := range poly {
			b := poly[(i+1)%len(poly)]
			winding := 1
			if a.Y > b.Y {
				a, b, winding = b, a, -1
			}
			if a.Y == b.Y || b.Y <= 0 || a.Y >= float64(s.height) {
				continue
			}
			s.edges = append(s.edges, edge{
				top: a.Y, bottom: b.Y, x: a.X, x0: a.X, slope: (b.X - a.X) / (b.Y - a.Y), winding: winding,
			})
		}
	}
	slices.SortFunc(s.edges, func(a, b edge) int { return cmp.Compare(a.top, b.top) })
}

// advance moves to the sample at y. The active edges are those that cross it,
// ordered by x. It returns the index of the first edge that starts below y.
func (s *scanner) advance(y float64, next int) int {
	s.active = slices.DeleteFunc(s.active, func(e edge) bool { return e.bottom <= y })
	for ; next < len(s.edges) && s.edges[next].top <= y; next++ {
		if s.edges[next].bottom > y {
			s.active = append(s.active, s.edges[next])
		}
	}
	sorted := true
	for i := range s.active {
		e := &s.active[i]
		e.x = e.x0 + (y-e.top)*e.slope
		sorted = sorted && (i == 0 || s.active[i-1].x <= e.x)
	}
	if !sorted {
		slices.SortFunc(s.active, func(a, b edge) int { return cmp.Compare(a.x, b.x) })
	}
	return next
}

// spans adds the inside parts of the current sample. It returns the range of
// pixels touched.
func (s *scanner) spans(rule play.FillRule) (first, last int) {
	first = s.width
	var winding int
	for i := range s.active {
		if i > 0 && inside(winding, rule) {
			a, b := s.span(s.active[i-1].x, s.active[i].x)
			first, last = min(first, a), max(last, b)
		}
		winding += s.active[i].winding
	}
	return first, last
}

func inside(winding int, rule play.FillRule) bool {
	if rule == play.FillNonZero {
		return winding != 0
	}
	return winding&1 != 0
}

// span adds the range from x0 to x1. It returns the range of pixels touched.
func (s *scanner) span(x0, x1 float64) (first, last int) {
	w := float64(s.width)
	x0, x1 = min(max(x0, 0), w), min(max(x1, 0), w)
	if !s.antialias {
		// A pixel is covered when its center is.
		x0, x1 = math.Ceil(x0-0.5), math.Ceil(x1-0.5)
	}
	if x0 >= x1 {
		return s.width, 0
	}
	i0, i1 := int(x0), int(x1)
	if i0 == i1 {
		s.partial[i0] += x1 - x0
		return i0, i0 + 1
	}
	s.partial[i0] += float64(i0+1) - x0
	s.delta[i0+1]++
	s.delta[i1]--
	s.partial[i1] += x1 - float64(i1)
	return i0, min(i1+1, s.width)
}
