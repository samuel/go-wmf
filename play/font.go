package play

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"

	"samuelks.com/wmf"
)

// FontSource finds the fonts that a file asks for.
type FontSource interface {
	// Font returns the font to use. If it returns nil, a built-in font is used.
	Font(f wmf.LogFont) (*sfnt.Font, error)
}

const (
	defaultFontHeight = 16 // in screen pixels
	minBoldWeight     = 600
)

// systemFont is selected until a file selects another font.
var systemFont = wmf.LogFont{Weight: 700, Family: wmf.FamilySwiss, FaceName: wmf.Text("System")}

// fontObject is a font in the object table.
type fontObject struct {
	wmf.LogFont
	face *face // set on first use
}

// builtin is a font that stands in for one that is not available.
type builtin struct {
	parse func() (*sfnt.Font, error)
}

func newBuiltin(data []byte) *builtin {
	return &builtin{parse: sync.OnceValues(func() (*sfnt.Font, error) { return sfnt.Parse(data) })}
}

// The built-in fonts. The index is 1 for bold, plus 2 for italic.
var (
	builtinSans = [4]*builtin{
		newBuiltin(goregular.TTF), newBuiltin(gobold.TTF), newBuiltin(goitalic.TTF), newBuiltin(gobolditalic.TTF),
	}
	builtinMono = [4]*builtin{
		newBuiltin(gomono.TTF), newBuiltin(gomonobold.TTF), newBuiltin(gomonoitalic.TTF), newBuiltin(gomonobolditalic.TTF),
	}
)

// builtinFont returns the built-in font that is closest to f, and the average
// character width of the font it replaces, in ems.
func builtinFont(f *wmf.LogFont) (*sfnt.Font, float64, error) {
	name := strings.ToLower(f.FaceName.String())
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(name, p) {
				return true
			}
		}
		return false
	}
	var style int
	if f.Weight >= minBoldWeight {
		style = 1
	}
	if f.Italic {
		style += 2
	}
	// These are the average widths of Courier New, Times New Roman, Arial Narrow,
	// and Arial.
	set, width := &builtinSans, [2]float64{0.441, 0.479}
	switch {
	case f.Pitch&3 == wmf.PitchFixed || f.Family == wmf.FamilyModern || has("courier", "consol", "mono", "terminal"):
		set, width = &builtinMono, [2]float64{0.6, 0.6}
	case has("narrow"):
		width = [2]float64{0.362, 0.393}
	case f.Family == wmf.FamilyRoman || has("times", "tms rmn", "roman"):
		width = [2]float64{0.401, 0.428}
	}
	font, err := set[style].parse()
	return font, width[style&1], err
}

// face is a font prepared for drawing. Its sizes are in ems.
type face struct {
	font      *sfnt.Font
	buf       sfnt.Buffer
	em        float64 // font units in an em
	builtin   bool
	symbol    bool // the built-in font replaces the Symbol font
	glyphs    map[sfnt.GlyphIndex]*glyph
	ascent    float64
	descent   float64
	average   float64 // character width, or 0 if it is not known
	narrow    float64 // horizontal scale
	underline float64 // top of the line, below the baseline
	thickness float64 // of the underline
}

// glyph is the shape of a character, with y increasing downward.
type glyph struct {
	outline Path
	advance float64
}

func newFace(f *sfnt.Font) (*face, error) {
	a := &face{font: f, em: float64(f.UnitsPerEm()), narrow: 1, glyphs: make(map[sfnt.GlyphIndex]*glyph)}
	if a.em <= 0 {
		return nil, errors.New("font has no size")
	}
	m, err := f.Metrics(&a.buf, a.ppem(), font.HintingNone)
	if err != nil {
		return nil, err
	}
	a.ascent, a.descent = float64(m.Ascent)/a.em, float64(m.Descent)/a.em
	if a.ascent+a.descent <= 0 {
		return nil, errors.New("font has no height")
	}
	a.average = a.averageWidth()
	a.underline, a.thickness = 0.1, 0.05
	if post := f.PostTable(); post != nil && post.UnderlineThickness > 0 {
		a.underline = -float64(post.UnderlinePosition) / a.em
		a.thickness = float64(post.UnderlineThickness) / a.em
	}
	return a, nil
}

// ppem is the size at which the font package returns font units.
func (a *face) ppem() fixed.Int26_6 { return fixed.Int26_6(a.font.UnitsPerEm()) }

// letterWeights is how often a to z and the space occur in a thousand characters
// of text. TrueType defines the average character width with it.
var letterWeights = [27]float64{
	64, 14, 27, 35, 100, 20, 14, 42, 63, 3, 6, 35, 20, 56, 56, 17, 4, 49, 56, 71, 31, 10, 18, 3, 18, 2, 166,
}

func (a *face) averageWidth() float64 {
	var sum float64
	for i, weight := range letterWeights {
		r := 'a' + rune(i)
		if i == 26 {
			r = ' '
		}
		index, err := a.font.GlyphIndex(&a.buf, r)
		if err != nil || index == 0 {
			return 0
		}
		advance, err := a.font.GlyphAdvance(&a.buf, index, a.ppem(), font.HintingNone)
		if err != nil {
			return 0
		}
		sum += weight / 1000 * float64(advance)
	}
	return sum / a.em
}

// index returns the glyph for a character, or 0 if there is none.
func (a *face) index(r rune) sfnt.GlyphIndex {
	tries := []rune{r}
	if r >= symbolBase && r <= symbolBase+0xFF {
		switch {
		case !a.builtin:
			tries = append(tries, r-symbolBase)
		case a.symbol:
			tries[0] = symbolRune(r)
		}
	}
	for _, r := range tries {
		if i, err := a.font.GlyphIndex(&a.buf, r); err == nil && i != 0 {
			return i
		}
	}
	return 0
}

// glyph returns the shape of a glyph.
func (a *face) glyph(i sfnt.GlyphIndex) (*glyph, error) {
	if g := a.glyphs[i]; g != nil {
		return g, nil
	}
	advance, err := a.font.GlyphAdvance(&a.buf, i, a.ppem(), font.HintingNone)
	if err != nil {
		return nil, fmt.Errorf("glyph %d: %w", i, err)
	}
	segments, err := a.font.LoadGlyph(&a.buf, i, a.ppem(), nil)
	if err != nil {
		return nil, fmt.Errorf("glyph %d: %w", i, err)
	}
	g := &glyph{advance: float64(advance) / a.em}
	at := func(p fixed.Point26_6) Point { return Point{float64(p.X) / a.em, float64(p.Y) / a.em} }
	var last Point
	for n, s := range segments {
		end := at(s.Args[0])
		switch s.Op {
		case sfnt.SegmentOpMoveTo:
			if n > 0 {
				g.outline.Close()
			}
			g.outline.MoveTo(end)
		case sfnt.SegmentOpLineTo:
			g.outline.LineTo(end)
		case sfnt.SegmentOpQuadTo:
			c := end
			end = at(s.Args[1])
			g.outline.CubicTo(
				Point{(last.X + 2*c.X) / 3, (last.Y + 2*c.Y) / 3},
				Point{(end.X + 2*c.X) / 3, (end.Y + 2*c.Y) / 3},
				end,
			)
		case sfnt.SegmentOpCubeTo:
			end = at(s.Args[2])
			g.outline.CubicTo(at(s.Args[0]), at(s.Args[1]), end)
		}
		last = end
	}
	if len(segments) > 0 {
		g.outline.Close()
	}
	a.glyphs[i] = g
	return g, nil
}

// face returns the font to draw with, or nil if there is none.
func (p *player) face(f *fontObject) *face {
	if f.face != nil {
		return f.face
	}
	if p.fonts != nil {
		font, err := p.fonts.Font(f.LogFont)
		if err == nil && font != nil {
			f.face, err = p.sharedFace(font)
		}
		if err != nil {
			p.log.Warn("metafile font not available", "font", f.FaceName, "error", err)
		}
	}
	if f.face != nil {
		return f.face
	}
	font, width, err := builtinFont(&f.LogFont)
	var shared *face
	if err == nil {
		shared, err = p.sharedFace(font)
	}
	if err != nil {
		p.log.Warn("built-in font not available", "error", err)
		return nil
	}
	a := *shared
	a.builtin = true
	a.symbol = strings.EqualFold(f.FaceName.String(), "Symbol")
	if a.average > 0 {
		a.narrow = width / a.average
	}
	f.face = &a
	return f.face
}

// sharedFace returns the face for a font, which keeps its glyphs.
func (p *player) sharedFace(f *sfnt.Font) (*face, error) {
	if a := p.faces[f]; a != nil {
		return a, nil
	}
	a, err := newFace(f)
	if err != nil {
		return nil, err
	}
	p.faces[f] = a
	return a, nil
}
