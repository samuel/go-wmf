package play

import (
	"math"

	"samuelks.com/wmf"
)

// ellipse is an ellipse in logical units.
type ellipse struct {
	center Point
	rx, ry float64
}

func inscribed(r Rect) ellipse {
	return ellipse{
		center: Point{(r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2},
		rx:     (r.Max.X - r.Min.X) / 2,
		ry:     (r.Max.Y - r.Min.Y) / 2,
	}
}

func (e ellipse) at(angle float64) Point {
	sin, cos := math.Sincos(angle)
	return Point{e.center.X + e.rx*cos, e.center.Y + e.ry*sin}
}

// angle returns the parameter of the point where the line from the center to p
// crosses the ellipse.
func (e ellipse) angle(p wmf.Point) float64 {
	return math.Atan2((float64(p.Y)-e.center.Y)/e.ry, (float64(p.X)-e.center.X)/e.rx)
}

// addArc adds curves to a path that is at the start of the arc.
func (e ellipse) addArc(path *Path, m Matrix, start, sweep float64) {
	n := int(math.Ceil(math.Abs(sweep)/(math.Pi/2) - 1e-9))
	step := sweep / float64(n)
	k := 4.0 / 3 * math.Tan(step/4)
	// tangent returns the point moved along the ellipse's direction there.
	tangent := func(angle, k float64) Point {
		sin, cos := math.Sincos(angle)
		at := e.at(angle)
		return Point{at.X - k*e.rx*sin, at.Y + k*e.ry*cos}
	}
	for i := range n {
		a, b := start+step*float64(i), start+step*float64(i+1)
		path.CubicTo(m.Apply(tangent(a, k)), m.Apply(tangent(b, -k)), m.Apply(e.at(b)))
	}
}

// shapeRect returns the bounds of a shape in logical units, moved inward for a
// pen that draws inside the shape.
func (p *player) shapeRect(r wmf.Rect) Rect {
	rect := rectFrom(toPoint(wmf.Point{X: r.Left, Y: r.Top}), toPoint(wmf.Point{X: r.Right, Y: r.Bottom}))
	if pen := p.state.pen; pen.style.Line() == wmf.PenInsideFrame {
		inset := abs16(pen.width) / 2
		rect = rect.expand(-min(inset, (rect.Max.X-rect.Min.X)/2), -min(inset, (rect.Max.Y-rect.Min.Y)/2))
	}
	return rect
}

func (p *player) rectangle(bounds wmf.Rect) *Path {
	r, m := p.shapeRect(bounds), p.transform()
	var path Path
	path.MoveTo(m.Apply(r.Min))
	path.LineTo(m.Apply(Point{r.Max.X, r.Min.Y}))
	path.LineTo(m.Apply(r.Max))
	path.LineTo(m.Apply(Point{r.Min.X, r.Max.Y}))
	path.Close()
	return &path
}

func (p *player) ellipse(bounds wmf.Rect) *Path {
	e, m := inscribed(p.shapeRect(bounds)), p.transform()
	var path Path
	path.MoveTo(m.Apply(e.at(0)))
	e.addArc(&path, m, 0, 2*math.Pi)
	path.Close()
	return &path
}

func (p *player) roundRect(rec wmf.RoundRect) *Path {
	r, m := p.shapeRect(rec.Bounds), p.transform()
	rx := min(abs16(rec.Width), r.Max.X-r.Min.X) / 2
	ry := min(abs16(rec.Height), r.Max.Y-r.Min.Y) / 2
	if rx == 0 || ry == 0 {
		return p.rectangle(rec.Bounds)
	}
	var path Path
	for i, center := range []Point{
		{r.Max.X - rx, r.Max.Y - ry},
		{r.Min.X + rx, r.Max.Y - ry},
		{r.Min.X + rx, r.Min.Y + ry},
		{r.Max.X - rx, r.Min.Y + ry},
	} {
		corner := ellipse{center: center, rx: rx, ry: ry}
		start := float64(i) * math.Pi / 2
		if i == 0 {
			path.MoveTo(m.Apply(corner.at(start)))
		} else {
			path.LineTo(m.Apply(corner.at(start)))
		}
		corner.addArc(&path, m, start, math.Pi/2)
	}
	path.Close()
	return &path
}

type arcKind uint8

const (
	arcOpen  arcKind = iota
	arcChord         // closed by a straight line
	arcPie           // closed by lines to the center
)

func (p *player) arc(bounds wmf.Rect, start, end wmf.Point, kind arcKind) *Path {
	e, m := inscribed(p.shapeRect(bounds)), p.transform()
	var path Path
	if e.rx == 0 || e.ry == 0 {
		return &path
	}
	a0, a1 := e.angle(start), e.angle(end)
	// Arcs are counterclockwise in the output, whichever way the axes point.
	// Angles increase clockwise when y increases downward.
	dir := 1.0
	if base := p.mapping(); base.A*base.D > 0 {
		dir = -1
	}
	sweep := math.Mod((a1-a0)*dir, 2*math.Pi)
	if sweep <= 0 {
		sweep += 2 * math.Pi
	}
	if kind == arcPie {
		path.MoveTo(m.Apply(e.center))
		path.LineTo(m.Apply(e.at(a0)))
	} else {
		path.MoveTo(m.Apply(e.at(a0)))
	}
	e.addArc(&path, m, a0, sweep*dir)
	if kind != arcOpen {
		path.Close()
	}
	return &path
}

// pixel returns the square for a pixel of the recording device. It covers whole
// output pixels, so that pixels next to each other leave no gap.
func (p *player) pixel(pt wmf.Point) *Path {
	m := p.transform()
	at := toPoint(pt)
	r := m.applyRect(Rect{at, Point{at.X + 1, at.Y + 1}})
	r.Min = Point{math.Round(r.Min.X), math.Round(r.Min.Y)}
	r.Max = Point{max(math.Round(r.Max.X), r.Min.X+1), max(math.Round(r.Max.Y), r.Min.Y+1)}
	var path Path
	path.addRect(r)
	return &path
}

func abs16(v int16) float64 { return math.Abs(float64(v)) }
