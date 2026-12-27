package play

import (
	"image"
	"image/color"

	"samuelks.com/wmf"
)

// Device receives drawing operations in output space. Paths are only valid
// during the call.
type Device interface {
	FillPath(p *Path, rule FillRule, b Brush, op wmf.ROP2)
	StrokePath(p *Path, pen Pen, op wmf.ROP2)
	Blit(b *Blit)
	// FloodFill fills the area around p.
	FloodFill(p Point, f Flood)
	// SetClip limits later operations to an area. Nil removes the limit.
	SetClip(c *Clip)
}

// FillRule decides which points are inside a path.
type FillRule uint8

// Fill rules.
const (
	FillEvenOdd FillRule = iota
	FillNonZero
)

// Brush fills areas.
type Brush struct {
	Color color.RGBA
	// Hatched selects a pattern of lines in Color instead of a solid fill.
	Hatched    bool
	Hatch      wmf.HatchStyle
	Background color.RGBA // between the lines; may be transparent
	// Pattern is repeated over the area, if it is not nil. Color is not used.
	Pattern *image.RGBA
	// Scale is the thickness of the lines of a hatch, or the size of a pixel of
	// Pattern. Patterns start at the origin. A hatch repeats every 8*Scale
	// pixels.
	Scale float64
}

// Blit combines a bitmap, a brush, and the output.
type Blit struct {
	Dest Rect
	// Source is nil if ROP does not use it. SourceRect is inside its bounds and
	// is stretched over Dest.
	Source       *image.RGBA
	SourceRect   image.Rectangle
	FlipX, FlipY bool
	Brush        Brush // set if ROP uses it
	ROP          wmf.ROP3
}

// Flood is an area that is found by its color.
type Flood struct {
	Brush Brush
	Color color.RGBA
	// Surface selects the area that has Color. Otherwise, the area extends to a
	// border that has Color.
	Surface bool
}

// Pen strokes lines.
type Pen struct {
	Color      color.RGBA
	Width      float64 // at least one pixel
	Cap        Cap
	Join       Join
	MiterLimit float64 // longest miter, as a multiple of Width
	// Dashes holds the lengths of alternating dashes and gaps, starting with a
	// dash. It is empty for a solid line.
	Dashes []float64
	Offset float64 // where in Dashes a line starts
}

// Cap is the shape at the ends of a line.
type Cap uint8

// Line caps.
const (
	CapRound Cap = iota
	CapSquare
	CapFlat
)

// Join is the shape where two lines meet.
type Join uint8

// Line joins.
const (
	JoinRound Join = iota
	JoinBevel
	JoinMiter
)
