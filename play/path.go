package play

import "math"

// Point is a position in output space, where y increases downward.
type Point struct {
	X, Y float64
}

// PathOp is a step in a [Path].
type PathOp uint8

// Path operations.
const (
	PathMove  PathOp = iota // starts a subpath; uses one point
	PathLine                // uses one point
	PathCubic               // a Bezier curve; uses two control points and an end point
	PathClose               // joins the end of a subpath to its start; uses no points
)

// Path is a list of subpaths made of lines and curves.
type Path struct {
	Ops    []PathOp
	Points []Point // used in order by Ops
}

// MoveTo starts a subpath.
func (p *Path) MoveTo(a Point) { p.add(PathMove, a) }

// LineTo adds a line to the current subpath.
func (p *Path) LineTo(a Point) { p.add(PathLine, a) }

// CubicTo adds a Bezier curve that ends at c to the current subpath.
func (p *Path) CubicTo(a, b, c Point) { p.add(PathCubic, a, b, c) }

// Close closes the current subpath.
func (p *Path) Close() { p.add(PathClose) }

func (p *Path) addRect(r Rect) {
	p.MoveTo(r.Min)
	p.LineTo(Point{r.Max.X, r.Min.Y})
	p.LineTo(r.Max)
	p.LineTo(Point{r.Min.X, r.Max.Y})
	p.Close()
}

func (p *Path) add(op PathOp, pts ...Point) {
	p.Ops = append(p.Ops, op)
	p.Points = append(p.Points, pts...)
}

// Matrix is an affine transform:
//
//	x' = A*x + C*y + E
//	y' = B*x + D*y + F
type Matrix struct {
	A, B, C, D, E, F float64
}

// Apply transforms a point.
func (m Matrix) Apply(p Point) Point {
	return Point{m.A*p.X + m.C*p.Y + m.E, m.B*p.X + m.D*p.Y + m.F}
}

// Then returns the transform that applies m and then n.
func (m Matrix) Then(n Matrix) Matrix {
	return Matrix{
		A: n.A*m.A + n.C*m.B,
		B: n.B*m.A + n.D*m.B,
		C: n.A*m.C + n.C*m.D,
		D: n.B*m.C + n.D*m.D,
		E: n.A*m.E + n.C*m.F + n.E,
		F: n.B*m.E + n.D*m.F + n.F,
	}
}

// scaleX returns the length of a transformed horizontal unit vector.
func (m Matrix) scaleX() float64 { return math.Hypot(m.A, m.B) }
