package play

import (
	"math"
	"slices"

	"samuelks.com/wmf"
)

// Where and how thick the line through struck out text is, in ems.
const (
	strikeOutPosition  = 0.26
	strikeOutThickness = 0.05
)

// text draws a TextOut or ExtTextOut record.
func (p *player) text(rec wmf.ExtTextOut) {
	s := &p.state
	bk := Brush{Color: s.palette.color(s.bkColor)}
	if rec.Options&wmf.TextClipped != 0 {
		clip := s.clip
		p.setClip(&Clip{Rects: intersectRects(p.clipRects(), p.outputRect(rec.Rect))})
		defer p.setClip(clip)
	}
	if rec.Options&wmf.TextOpaque != 0 {
		var path Path
		path.addRect(p.outputRect(rec.Rect))
		p.dev.FillPath(&path, FillNonZero, bk, wmf.ROP2CopyPen)
	}
	if len(rec.Text) == 0 {
		return
	}
	if rec.Options&wmf.TextGlyphIndex != 0 {
		// The indexes are for a font that the file does not contain.
		p.unsupported(rec.Options & wmf.TextGlyphIndex)
		return
	}
	a := p.face(s.font)
	if a == nil {
		return
	}

	// Text is laid out along the x axis in reference pixels, and then turned.
	// Unlike other shapes, text is never mirrored by the mapping.
	toReference := p.mapping()
	if s.layout&wmf.LayoutRTL != 0 {
		toReference = toReference.Then(p.mirror())
	}
	em, xScale := p.fontSize(s.font, a, toReference)
	line := p.layoutText(rec, a, em*xScale, math.Abs(toReference.A))

	at := rec.Point
	if s.textAlign&wmf.TextAlignUpdateCP != 0 {
		at = s.position
	}
	origin := toReference.Apply(toPoint(at))
	sin, cos := math.Sincos(float64(s.font.Escapement) / 10 * math.Pi / 180)
	turn := Matrix{A: cos, B: -sin, C: sin, D: cos, E: origin.X, F: origin.Y}

	var start Point // of the baseline
	var move float64
	align := s.textAlign.Horizontal()
	if s.layout&wmf.LayoutRTL != 0 && align != wmf.TextAlignCenter {
		align ^= wmf.TextAlignRight
	}
	switch align {
	case wmf.TextAlignCenter:
		start.X = -line.width / 2
	case wmf.TextAlignRight:
		start.X, move = -line.width, -line.width
	default:
		move = line.width
	}
	switch s.textAlign.Vertical() {
	case wmf.TextAlignBaseline:
	case wmf.TextAlignBottom:
		start.Y = -a.descent * em
	default:
		start.Y = a.ascent * em
	}
	if s.textAlign&wmf.TextAlignUpdateCP != 0 {
		end := turn.Apply(Point{X: move})
		s.position = wmf.Point{
			X: roundInt16((end.X - toReference.E) / toReference.A),
			Y: roundInt16((end.Y - toReference.F) / toReference.D),
		}
	}

	toOutput := turn.Then(p.toOutput)
	// bar fills an area along the whole line, with top and bottom relative to the
	// baseline.
	bar := func(top, bottom float64, b Brush) {
		var path Path
		path.addRect(rectFrom(Point{start.X, start.Y + top}, Point{start.X + line.width, start.Y + bottom}))
		p.fillText(&path, toOutput, b)
	}
	if s.bkMode != wmf.BkTransparent {
		bar(-a.ascent*em, a.descent*em, bk)
	}
	ink := Brush{Color: s.palette.color(s.textColor)}
	// Each character is a path of its own, because a path for a long line in a
	// large font would need too much memory.
	for _, g := range line.glyphs {
		m := Matrix{A: em * xScale, D: em, E: start.X + g.at.X, F: start.Y + g.at.Y}
		p.fillText(&Path{Ops: g.outline.Ops, Points: slices.Clone(g.outline.Points)}, m.Then(toOutput), ink)
	}
	pixel := 1 / p.toOutput.scaleX()
	if s.font.Underline {
		top := a.underline * em
		bar(top, top+max(a.thickness*em, pixel), ink)
	}
	if s.font.StrikeOut {
		top := -strikeOutPosition * em
		bar(top, top+max(strikeOutThickness*em, pixel), ink)
	}
}

// fillText transforms a path in place and fills it. Text ignores the raster
// operation.
func (p *player) fillText(path *Path, m Matrix, b Brush) {
	if len(path.Ops) == 0 {
		return
	}
	for i, pt := range path.Points {
		path.Points[i] = m.Apply(pt)
	}
	p.dev.FillPath(path, FillNonZero, b, wmf.ROP2CopyPen)
}

// fontSize returns the size of an em in reference pixels, and the horizontal
// scale of the font.
func (p *player) fontSize(f *fontObject, a *face, toReference Matrix) (em, xScale float64) {
	em = math.Abs(float64(f.Height) * toReference.D)
	if f.Height == 0 {
		em = defaultFontHeight * p.screenPixel
	}
	if f.Height >= 0 {
		// The height is that of the whole line.
		em /= a.ascent + a.descent
	}
	if f.Width != 0 && a.average > 0 {
		return em, math.Abs(float64(f.Width)*toReference.A) / (a.average * em)
	}
	return em, a.narrow
}

type placedGlyph struct {
	*glyph
	at Point // relative to the start of the baseline
}

type textLine struct {
	glyphs []placedGlyph
	width  float64
}

// layoutText places characters on a horizontal line. The size is that of an em
// in reference pixels, and unit is that of a logical unit.
func (p *player) layoutText(rec wmf.ExtTextOut, a *face, size, unit float64) textLine {
	s := &p.state
	charset := s.font.Charset
	if a.symbol {
		charset = wmf.CharsetSymbol
	}
	chars, ok := decodeText(rec.Text, charset)
	if !ok {
		p.unsupported(charset)
	}

	step := 1
	if rec.Options&wmf.TextPDY != 0 {
		step = 2
	}
	var line textLine
	var at Point
	var i int // index of the first byte of the character
	for _, c := range chars {
		index := a.index(c.r)
		if index == 0 && c.r < ' ' {
			index = a.index(' ')
		}
		if index == 0 && !p.reported[missingGlyph] {
			p.reported[missingGlyph] = true
			p.log.Warn("character missing from font", "font", s.font.FaceName, "character", string(c.r))
		}
		var advance Point
		g, err := a.glyph(index)
		if err != nil {
			p.log.Warn("metafile character skipped", "font", s.font.FaceName, "error", err)
		} else {
			line.glyphs = append(line.glyphs, placedGlyph{g, at})
			advance.X = g.advance * size
		}
		// There is a distance for each byte.
		if n := (i + c.size) * step; n <= len(rec.Dx) {
			advance = Point{}
			for j := i * step; j < n; j += step {
				advance.X += float64(rec.Dx[j]) * unit
				if step == 2 {
					advance.Y -= float64(rec.Dx[j+1]) * unit
				}
			}
		} else if c.r == ' ' && s.breakCount > 0 {
			advance.X += float64(s.breakExtra) / float64(s.breakCount) * unit
		}
		advance.X += float64(s.charExtra) * unit
		at = Point{at.X + advance.X, at.Y + advance.Y}
		i += c.size
	}
	line.width = at.X
	return line
}

// missingGlyph is the key in player.reported for characters that a font lacks.
const missingGlyph = "missing glyph"

func roundInt16(v float64) int16 {
	return int16(max(math.MinInt16, min(math.MaxInt16, math.Round(v))))
}
