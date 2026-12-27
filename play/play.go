// Package play runs the records of a metafile and sends the resulting shapes to
// a [Device].
//
// It keeps the state that records change, such as the coordinate mapping and the
// selected objects, so a device only has to draw paths in its own coordinates.
//
// Files name fonts but do not contain them. Without a [FontSource], text is drawn
// with the Go fonts, narrowed to about the width of the font that is replaced.
package play

import (
	"context"
	"log/slog"
	"math"
	"slices"

	"golang.org/x/image/font/sfnt"

	"samuelks.com/wmf"
)

const defaultMiterLimit = 10

// Options controls the size of the output.
type Options struct {
	// Width and Height are the output size in pixels. If one is zero, it follows
	// from the shape of the picture. If both are zero, DPI sets the size.
	Width, Height int
	// DPI is the output resolution. Zero means 96, with files that have no
	// physical size limited to 1024 pixels on the longer side.
	DPI float64
	// Logger receives a warning for each kind of record that is not supported.
	// Nil disables logging.
	Logger *slog.Logger
	// Fonts supplies the fonts for text. Nil uses built-in fonts.
	Fonts FontSource
}

// Size returns the output size in pixels.
//
// It comes from the placeable header. Without one, the window that is set when
// drawing starts is used, with one pixel for each unit, and otherwise the area
// that the file draws on. Finding that area can take long, and ends with an error
// when ctx is done.
func Size(ctx context.Context, f *wmf.File, opts *Options) (width, height int, err error) {
	l, err := newLayout(ctx, f, orDefault(opts))
	if err != nil {
		return 0, 0, err
	}
	return l.width, l.height, nil
}

// Play draws the file on dev. The picture fills an area of the size returned by
// [Size], with the top left corner at the origin. Shapes may extend outside it.
//
// Play stops between records and returns an error when ctx is done. A device that
// takes long to draw a shape should watch ctx itself.
func Play(ctx context.Context, f *wmf.File, dev Device, opts *Options) error {
	o := orDefault(opts)
	l, err := newLayout(ctx, f, o)
	if err != nil {
		return err
	}
	return newPlayer(dev, l, o).play(ctx, f.Records)
}

func orDefault(opts *Options) Options {
	if opts == nil {
		return Options{}
	}
	return *opts
}

// state is the part of the device context that SaveDC saves.
type state struct {
	mapMode              wmf.MapMode
	windowOrg, windowExt Point
	viewportOrg          Point
	viewportExt          Point
	position             wmf.Point
	pen                  pen
	brush                brush
	polyFill             wmf.PolyFillMode
	rop                  wmf.ROP2
	bkMode               wmf.BkMode
	textColor            wmf.ColorRef
	bkColor              wmf.ColorRef
	font                 *fontObject
	textAlign            wmf.TextAlign
	charExtra            int16
	breakCount           uint16 // spaces that share breakExtra
	breakExtra           int16
	palette              *palette
	layout               wmf.Layout
	clip                 *Clip
}

type pen struct {
	style wmf.PenStyle
	width int16
	color wmf.ColorRef
}

type brush struct {
	style   wmf.BrushStyle
	color   wmf.ColorRef
	hatch   wmf.HatchStyle
	pattern *pattern // if style is BrushPattern
}

type player struct {
	dev         Device
	log         *slog.Logger
	picture     Rect    // in reference pixels
	dpi         float64 // of the reference device
	screenPixel float64 // in reference pixels
	toOutput    Matrix
	fonts       FontSource
	faces       map[*sfnt.Font]*face
	lastPattern *pattern // the only one that holds a decoded bitmap
	state       state
	saved       []savedState
	savedRects  int // in the clips of saved
	objects     objectTable
	reported    map[any]bool // unsupported features that have been logged
}

func newPlayer(dev Device, l *layout, opts Options) *player {
	log := opts.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &player{
		dev:         dev,
		log:         log,
		picture:     Rect{l.origin, Point{l.origin.X + l.size.X, l.origin.Y + l.size.Y}},
		dpi:         l.dpi,
		screenPixel: l.screenPixel(),
		toOutput:    l.toOutput(),
		fonts:       opts.Fonts,
		faces:       make(map[*sfnt.Font]*face),
		reported:    make(map[any]bool),
		state: state{
			mapMode:     wmf.MapAnisotropic,
			windowOrg:   l.windowOrg,
			windowExt:   l.windowExt,
			viewportOrg: l.origin,
			viewportExt: l.size,
			brush:       brush{color: 0xFFFFFF},
			bkMode:      wmf.BkOpaque,
			bkColor:     0xFFFFFF,
			font:        &fontObject{LogFont: systemFont},
			palette:     defaultPalette(),
			polyFill:    wmf.PolyFillAlternate,
			rop:         wmf.ROP2CopyPen,
		},
	}
}

func (p *player) play(ctx context.Context, records []wmf.Record) error {
	for _, rec := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		p.record(rec)
	}
	// A device may have left the last shape unfinished.
	return ctx.Err()
}

func (p *player) record(rec wmf.Record) {
	s := &p.state
	switch rec := rec.(type) {
	case wmf.Polygon:
		p.shape(p.polygons(rec.Points), fillRule(s.polyFill))
	case wmf.PolyPolygon:
		p.shape(p.polygons(rec.Polygons...), fillRule(s.polyFill))
	case wmf.Polyline:
		p.stroke(p.polyline(rec.Points))
	case wmf.Rectangle:
		p.shape(p.rectangle(rec.Bounds), FillEvenOdd)
	case wmf.RoundRect:
		p.shape(p.roundRect(rec), FillEvenOdd)
	case wmf.Ellipse:
		p.shape(p.ellipse(rec.Bounds), FillEvenOdd)
	case wmf.Pie:
		p.shape(p.arc(rec.Bounds, rec.Start, rec.End, arcPie), FillEvenOdd)
	case wmf.Chord:
		p.shape(p.arc(rec.Bounds, rec.Start, rec.End, arcChord), FillEvenOdd)
	case wmf.Arc:
		p.stroke(p.arc(rec.Bounds, rec.Start, rec.End, arcOpen))
	case wmf.SetPixel:
		p.dev.FillPath(p.pixel(rec.Point), FillNonZero, Brush{Color: s.palette.color(rec.Color)}, wmf.ROP2CopyPen)
	case wmf.FloodFill:
		p.floodFill(rec.Point, rec.Color, false)
	case wmf.ExtFloodFill:
		p.floodFill(rec.Point, rec.Color, rec.Mode == wmf.FloodFillSurface)
	case wmf.PatBlt, wmf.BitBlt, wmf.StretchBlt, wmf.DIBBitBlt, wmf.DIBStretchBlt, wmf.StretchDIB, wmf.SetDIBToDev:
		p.bitmapRecord(rec)
	case wmf.TextOut:
		p.text(wmf.ExtTextOut{Point: rec.Point, Text: rec.Text})
	case wmf.ExtTextOut:
		p.text(rec)
	case wmf.MoveTo:
		s.position = rec.Point
	case wmf.LineTo:
		p.stroke(p.polyline([]wmf.Point{s.position, rec.Point}))
		s.position = rec.Point

	case wmf.PaintRegion:
		if region, ok := p.region(rec.Region); ok {
			p.fill(p.rectsPath(region), FillNonZero, s.brush, s.rop)
		}
	case wmf.FillRegion:
		region, _ := p.region(rec.Region)
		if b, ok := p.objects.get(rec.Brush).(brush); ok {
			p.fill(p.rectsPath(region), FillNonZero, b, s.rop)
		}
	case wmf.InvertRegion:
		region, _ := p.region(rec.Region)
		p.fill(p.rectsPath(region), FillNonZero, brush{}, wmf.ROP2Not)
	case wmf.FrameRegion:
		p.frameRegion(rec)

	case wmf.CreatePenIndirect:
		p.objects.add(pen{style: rec.Style, width: rec.Width, color: rec.Color})
	case wmf.CreateBrushIndirect:
		p.objects.add(brush{style: rec.Style, color: rec.Color, hatch: rec.Hatch})
	case wmf.CreatePatternBrush:
		p.objects.add(p.bitmapBrush(rec))
	case wmf.DIBCreatePatternBrush:
		p.objects.add(p.dibBrush(rec))
	case wmf.CreateFontIndirect:
		p.objects.add(&fontObject{LogFont: rec.Font})
	case wmf.CreateRegion:
		p.objects.add(rec.Region)
	case wmf.CreatePalette:
		p.objects.add(newPalette(rec.Palette.Entries))
	case wmf.DeleteObject:
		p.objects.remove(rec.Object)
	case wmf.SelectObject:
		switch obj := p.objects.get(rec.Object).(type) {
		case pen:
			s.pen = obj
		case brush:
			s.brush = obj
		case *fontObject:
			s.font = obj
		case wmf.Region:
			p.selectClipRegion(rec.Object)
		}
	case wmf.SelectPalette:
		if obj, ok := p.objects.get(rec.Palette).(*palette); ok {
			s.palette = obj
		}
	case wmf.SetPalEntries:
		s.palette.set(rec.Palette.Start, rec.Palette.Entries, false)
	case wmf.AnimatePalette:
		s.palette.set(rec.Palette.Start, rec.Palette.Entries, true)
	case wmf.ResizePalette:
		s.palette.resize(rec.Entries)

	case wmf.SelectClipRegion:
		p.selectClipRegion(rec.Region)
	case wmf.IntersectClipRect:
		p.setClip(&Clip{Rects: intersectRects(p.clipRects(), p.outputRect(rec.Rect))})
	case wmf.ExcludeClipRect:
		p.excludeClip(rec.Rect)
	case wmf.OffsetClipRgn:
		p.offsetClip(rec.X, rec.Y)

	case wmf.SaveDC:
		p.save()
	case wmf.RestoreDC:
		p.restore(int(rec.Saved))
	case wmf.SetPolyFillMode:
		s.polyFill = rec.Mode
	case wmf.SetROP2:
		s.rop = rec.Mode
	case wmf.SetBkMode:
		s.bkMode = rec.Mode
	case wmf.SetTextColor:
		s.textColor = rec.Color
	case wmf.SetBkColor:
		s.bkColor = rec.Color
	case wmf.SetTextAlign:
		s.textAlign = rec.Align
	case wmf.SetTextCharExtra:
		s.charExtra = rec.Extra
	case wmf.SetTextJustification:
		s.breakCount, s.breakExtra = rec.Count, rec.Extra
	case wmf.SetLayout:
		s.layout = rec.Layout

	case wmf.SetMapMode:
		s.mapMode = rec.Mode
	case wmf.SetWindowOrg:
		s.windowOrg = toPoint(rec.Point)
	case wmf.SetWindowExt:
		setExtent(&s.windowExt, float64(rec.Width), float64(rec.Height))
	case wmf.SetViewportOrg:
		s.viewportOrg = toPoint(rec.Point)
	case wmf.SetViewportExt:
		setExtent(&s.viewportExt, float64(rec.Width), float64(rec.Height))
	case wmf.OffsetWindowOrg:
		s.windowOrg.X += float64(rec.X)
		s.windowOrg.Y += float64(rec.Y)
	case wmf.OffsetViewportOrg:
		s.viewportOrg.X += float64(rec.X)
		s.viewportOrg.Y += float64(rec.Y)
	case wmf.ScaleWindowExt:
		scaleExtent(&s.windowExt, rec.XNum, rec.XDenom, rec.YNum, rec.YDenom)
	case wmf.ScaleViewportExt:
		scaleExtent(&s.viewportExt, rec.XNum, rec.XDenom, rec.YNum, rec.YDenom)

	case wmf.Escape, wmf.SetRelAbs, wmf.SetMapperFlags, wmf.RealizePalette,
		wmf.SetStretchBltMode:
		// These do not affect the picture.
	default:
		if rec.Function().CreatesObject() {
			p.objects.add(unsupportedObject{})
		}
		p.unsupported(rec.Function())
	}
}

// unsupported logs the first use of a feature.
func (p *player) unsupported(feature any) {
	if !p.reported[feature] {
		p.reported[feature] = true
		p.log.Warn("unsupported metafile feature", "feature", feature)
	}
}

// failed logs a bitmap that cannot be drawn.
func (p *player) failed(f wmf.Function, err error) {
	p.log.Warn("metafile bitmap skipped", "record", f, "error", err)
}

// savedState is a state on the stack. rects is the number of clip rectangles
// that only it holds.
type savedState struct {
	state
	rects int
}

func (p *player) save() {
	saved := savedState{state: p.state}
	c := p.state.clip
	if c != nil && (len(p.saved) == 0 || p.saved[len(p.saved)-1].clip != c) {
		saved.rects = len(c.Rects)
		if p.savedRects+saved.rects > maxSavedRects {
			p.unsupported("many saved complex clips")
			saved.clip = c.box()
			saved.rects = len(saved.clip.Rects)
		}
	}
	p.savedRects += saved.rects
	p.saved = append(p.saved, saved)
}

func (p *player) restore(n int) {
	if n < 0 {
		n += len(p.saved)
	} else {
		n--
	}
	if n < 0 || n >= len(p.saved) {
		return
	}
	clip := p.state.clip
	p.state = p.saved[n].state
	for _, s := range p.saved[n:] {
		p.savedRects -= s.rects
	}
	if p.state.clip != clip {
		p.dev.SetClip(p.state.clip)
	}
	clear(p.saved[n:])
	p.saved = p.saved[:n]
}

// transform returns the mapping from logical units to output pixels.
func (p *player) transform() Matrix {
	m := p.mapping()
	if p.state.layout&wmf.LayoutRTL != 0 {
		m = m.Then(p.mirror())
	}
	return m.Then(p.toOutput)
}

// mirror returns the change that a layout from right to left makes.
func (p *player) mirror() Matrix {
	return Matrix{A: -1, D: 1, E: p.picture.Min.X + p.picture.Max.X}
}

// mapping returns the mapping from logical units to reference pixels, for a
// layout from left to right.
func (p *player) mapping() Matrix {
	s := &p.state
	var sx, sy float64
	switch s.mapMode {
	case wmf.MapText:
		sx, sy = 1, 1
	case wmf.MapLoMetric:
		sx = p.dpi / 254.0
	case wmf.MapHiMetric:
		sx = p.dpi / 2540.0
	case wmf.MapLoEnglish:
		sx = p.dpi / 100.0
	case wmf.MapHiEnglish:
		sx = p.dpi / 1000.0
	case wmf.MapTwips:
		sx = p.dpi / 1440.0
	default:
		sx, sy = s.viewportExt.X/s.windowExt.X, s.viewportExt.Y/s.windowExt.Y
		if s.mapMode == wmf.MapIsotropic {
			scale := min(math.Abs(sx), math.Abs(sy))
			sx, sy = math.Copysign(scale, sx), math.Copysign(scale, sy)
		}
	}
	if sy == 0 {
		sy = -sx // y increases upward in the physical modes
	}
	return Matrix{
		A: sx,
		D: sy,
		E: s.viewportOrg.X - s.windowOrg.X*sx,
		F: s.viewportOrg.Y - s.windowOrg.Y*sy,
	}
}

func (p *player) polygons(polys ...[]wmf.Point) *Path {
	m := p.transform()
	var path Path
	for _, pts := range polys {
		if len(pts) == 0 {
			continue
		}
		addLines(&path, m, pts)
		path.Close()
	}
	return &path
}

func (p *player) polyline(pts []wmf.Point) *Path {
	var path Path
	addLines(&path, p.transform(), pts)
	return &path
}

func addLines(path *Path, m Matrix, pts []wmf.Point) {
	for i, pt := range pts {
		if i == 0 {
			path.MoveTo(m.Apply(toPoint(pt)))
		} else {
			path.LineTo(m.Apply(toPoint(pt)))
		}
	}
}

// shape fills and then outlines a path.
func (p *player) shape(path *Path, rule FillRule) {
	p.fill(path, rule, p.state.brush, p.state.rop)
	p.stroke(path)
}

func (p *player) fill(path *Path, rule FillRule, b brush, op wmf.ROP2) {
	if len(path.Ops) == 0 {
		return
	}
	if out, ok := p.brush(b); ok {
		p.dev.FillPath(path, rule, out, op)
	}
}

// brush prepares a brush for a device. It returns false if the brush draws
// nothing.
func (p *player) brush(b brush) (Brush, bool) {
	s := &p.state
	out := Brush{Color: s.palette.color(b.color)}
	switch b.style {
	case wmf.BrushSolid:
	case wmf.BrushNull:
		return out, false
	case wmf.BrushHatched:
		// The other values stand for solid colors.
		if b.hatch <= wmf.HatchDiagCross {
			out.Hatched, out.Hatch, out.Scale = true, b.hatch, p.patternScale()
			if s.bkMode != wmf.BkTransparent {
				out.Background = s.palette.color(s.bkColor)
			}
		}
	case wmf.BrushPattern:
		if b.pattern == nil {
			return out, false
		}
		if out.Pattern = p.patternImage(b.pattern); out.Pattern == nil {
			return out, false
		}
		out.Scale = p.patternScale()
	default:
		p.unsupported(b.style)
		return out, false
	}
	return out, true
}

// patternScale returns the size of a reference pixel for hatches, patterns, and
// dashes. In a small picture they keep their size, because they would blur.
func (p *player) patternScale() float64 { return max(1, p.toOutput.scaleX()) }

// dashes holds the dash patterns of thin pens, in reference pixels.
var dashes = map[wmf.PenStyle][]float64{
	wmf.PenDash:       {18, 6},
	wmf.PenDot:        {3, 3},
	wmf.PenDashDot:    {9, 6, 3, 6},
	wmf.PenDashDotDot: {9, 3, 3, 3, 3, 3},
	wmf.PenAlternate:  {1, 1},
}

func (p *player) stroke(path *Path) {
	s := &p.state
	if len(path.Ops) == 0 || s.pen.style.Line() == wmf.PenNull {
		return
	}
	width := abs16(s.pen.width) * p.transform().scaleX()
	out := Pen{
		Color:      s.palette.color(s.pen.color),
		Width:      max(1, width),
		MiterLimit: defaultMiterLimit,
	}
	switch s.pen.style.EndCap() {
	case wmf.PenEndCapSquare:
		out.Cap = CapSquare
	case wmf.PenEndCapFlat:
		out.Cap = CapFlat
	}
	switch s.pen.style.Join() {
	case wmf.PenJoinBevel:
		out.Join = JoinBevel
	case wmf.PenJoinMiter:
		out.Join = JoinMiter
	}
	// Only pens that are one pixel wide on the recording device have dashes.
	pattern := dashes[s.pen.style.Line()]
	if pattern == nil || width >= 1.5*p.toOutput.scaleX() {
		p.dev.StrokePath(path, out, s.rop)
		return
	}
	out.Cap = CapFlat
	var total float64
	for _, d := range pattern {
		out.Dashes = append(out.Dashes, d*p.patternScale())
		total += d * p.patternScale()
	}
	p.dev.StrokePath(path, out, s.rop)
	if s.bkMode != wmf.BkTransparent {
		// Draw the gaps, by moving the first dash to the end of the pattern.
		first := out.Dashes[0]
		out.Dashes = append(slices.Clone(out.Dashes[1:]), first)
		out.Offset = total - first
		out.Color = s.palette.color(s.bkColor)
		p.dev.StrokePath(path, out, s.rop)
	}
}

func fillRule(m wmf.PolyFillMode) FillRule {
	if m == wmf.PolyFillWinding {
		return FillNonZero
	}
	return FillEvenOdd
}

func toPoint(p wmf.Point) Point { return Point{float64(p.X), float64(p.Y)} }

// setExtent sets a window or viewport size. Sizes that would make the mapping
// unusable are ignored.
func setExtent(ext *Point, x, y float64) {
	if usableExtent(x) && usableExtent(y) {
		*ext = Point{x, y}
	}
}

func usableExtent(v float64) bool {
	return math.Abs(v) >= 1 && math.Abs(v) <= math.MaxInt32
}

func scaleExtent(ext *Point, xNum, xDenom, yNum, yDenom int16) {
	if xDenom == 0 || yDenom == 0 {
		return
	}
	setExtent(ext, ext.X*float64(xNum)/float64(xDenom), ext.Y*float64(yNum)/float64(yDenom))
}
