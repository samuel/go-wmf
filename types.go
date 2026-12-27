package wmf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Point is a position in logical units.
type Point struct {
	X, Y int16
}

// Rect is a rectangle in logical units. Files may hold rectangles with the
// edges swapped.
type Rect struct {
	Left, Top, Right, Bottom int16
}

// Text is a string in the encoding given by the charset of the selected font.
type Text []byte

// String decodes the text as Latin-1.
func (t Text) String() string {
	r := make([]rune, len(t))
	for i, b := range t {
		r[i] = rune(b)
	}
	return string(r)
}

// ColorRef is an RGB color or a reference to the selected palette. The high
// byte selects which.
type ColorRef uint32

// RGB returns the color components. They are meaningless for a palette index.
func (c ColorRef) RGB() (r, g, b uint8) {
	return uint8(c), uint8(c >> 8), uint8(c >> 16)
}

// PaletteIndex returns the index into the selected palette, if c is one.
func (c ColorRef) PaletteIndex() (index uint16, ok bool) {
	return uint16(c), c>>24 == 1
}

// PaletteRelative reports whether the color should be matched to the nearest
// entry in the selected palette.
func (c ColorRef) PaletteRelative() bool { return c>>24 == 2 }

func (c ColorRef) String() string {
	if i, ok := c.PaletteIndex(); ok {
		return fmt.Sprintf("palette(%d)", i)
	}
	r, g, b := c.RGB()
	s := fmt.Sprintf("#%02x%02x%02x", r, g, b)
	if c.PaletteRelative() {
		return "palette(" + s + ")"
	}
	return s
}

// PenStyle combines a line style, an end cap, and a join.
type PenStyle uint16

// Line styles.
const (
	PenSolid       PenStyle = 0x0000
	PenDash        PenStyle = 0x0001
	PenDot         PenStyle = 0x0002
	PenDashDot     PenStyle = 0x0003
	PenDashDotDot  PenStyle = 0x0004
	PenNull        PenStyle = 0x0005
	PenInsideFrame PenStyle = 0x0006
	PenUserStyle   PenStyle = 0x0007
	PenAlternate   PenStyle = 0x0008
)

// End caps.
const (
	PenEndCapRound  PenStyle = 0x0000
	PenEndCapSquare PenStyle = 0x0100
	PenEndCapFlat   PenStyle = 0x0200
)

// Joins.
const (
	PenJoinRound PenStyle = 0x0000
	PenJoinBevel PenStyle = 0x1000
	PenJoinMiter PenStyle = 0x2000
)

var penLineNames = map[PenStyle]string{
	PenSolid:       "PS_SOLID",
	PenDash:        "PS_DASH",
	PenDot:         "PS_DOT",
	PenDashDot:     "PS_DASHDOT",
	PenDashDotDot:  "PS_DASHDOTDOT",
	PenNull:        "PS_NULL",
	PenInsideFrame: "PS_INSIDEFRAME",
	PenUserStyle:   "PS_USERSTYLE",
	PenAlternate:   "PS_ALTERNATE",
}

// Line returns the line style.
func (s PenStyle) Line() PenStyle { return s & 0x000F }

// EndCap returns the end cap.
func (s PenStyle) EndCap() PenStyle { return s & 0x0F00 }

// Join returns the join.
func (s PenStyle) Join() PenStyle { return s & 0xF000 }

func (s PenStyle) String() string {
	line, ok := penLineNames[s.Line()]
	if !ok {
		return fmt.Sprintf("PenStyle(%#x)", uint16(s))
	}
	return flagString(s&^0x000F, line, []flagName[PenStyle]{
		{PenEndCapSquare, "PS_ENDCAP_SQUARE"},
		{PenEndCapFlat, "PS_ENDCAP_FLAT"},
		{PenJoinBevel, "PS_JOIN_BEVEL"},
		{PenJoinMiter, "PS_JOIN_MITER"},
	})
}

// TextAlign says which part of the text is placed at the reference point.
type TextAlign uint16

// Text alignment flags. The zero value is the top left corner, without updating
// the drawing position.
const (
	TextAlignUpdateCP   TextAlign = 0x0001 // use and update the drawing position
	TextAlignRight      TextAlign = 0x0002
	TextAlignCenter     TextAlign = 0x0006
	TextAlignBottom     TextAlign = 0x0008
	TextAlignBaseline   TextAlign = 0x0018
	TextAlignRTLReading TextAlign = 0x0100
)

// Horizontal returns 0 for left, [TextAlignRight], or [TextAlignCenter].
func (a TextAlign) Horizontal() TextAlign { return a & 0x0006 }

// Vertical returns 0 for top, [TextAlignBottom], or [TextAlignBaseline].
func (a TextAlign) Vertical() TextAlign { return a & 0x0018 }

func (a TextAlign) String() string {
	h, v := "TA_LEFT", "TA_TOP"
	rest := a
	switch a.Horizontal() {
	case TextAlignRight:
		h = "TA_RIGHT"
		rest &^= 0x0006
	case TextAlignCenter:
		h = "TA_CENTER"
		rest &^= 0x0006
	}
	switch a.Vertical() {
	case TextAlignBottom:
		v = "TA_BOTTOM"
		rest &^= 0x0018
	case TextAlignBaseline:
		v = "TA_BASELINE"
		rest &^= 0x0018
	}
	return flagString(rest, h+"|"+v, []flagName[TextAlign]{
		{TextAlignUpdateCP, "TA_UPDATECP"},
		{TextAlignRTLReading, "TA_RTLREADING"},
	})
}

// TextOptions are flags for [ExtTextOut].
type TextOptions uint16

// Text output options.
const (
	TextOpaque          TextOptions = 0x0002 // fill the rectangle first
	TextClipped         TextOptions = 0x0004 // clip to the rectangle
	TextGlyphIndex      TextOptions = 0x0010
	TextRTLReading      TextOptions = 0x0080
	TextNumericsLocal   TextOptions = 0x0400
	TextNumericsLatin   TextOptions = 0x0800
	TextIgnoreLanguage  TextOptions = 0x1000
	TextPDY             TextOptions = 0x2000 // Dx holds pairs of x and y distances
	textOptionsWithRect             = TextOpaque | TextClipped
)

func (o TextOptions) String() string {
	return flagString(o, "", []flagName[TextOptions]{
		{TextOpaque, "ETO_OPAQUE"},
		{TextClipped, "ETO_CLIPPED"},
		{TextGlyphIndex, "ETO_GLYPH_INDEX"},
		{TextRTLReading, "ETO_RTLREADING"},
		{TextNumericsLocal, "ETO_NUMERICSLOCAL"},
		{TextNumericsLatin, "ETO_NUMERICSLATIN"},
		{TextIgnoreLanguage, "ETO_IGNORELANGUAGE"},
		{TextPDY, "ETO_PDY"},
	})
}

// Layout is the direction in which text and graphics are drawn.
type Layout uint16

// Layout flags. The zero value is left to right.
const (
	LayoutRTL                        Layout = 0x0001
	LayoutBitmapOrientationPreserved Layout = 0x0008
)

func (l Layout) String() string {
	if l == 0 {
		return "LAYOUT_LTR"
	}
	return flagString(l, "", []flagName[Layout]{
		{LayoutRTL, "LAYOUT_RTL"},
		{LayoutBitmapOrientationPreserved, "LAYOUT_BITMAPORIENTATIONPRESERVED"},
	})
}

// ClipPrecision controls how partly clipped characters are drawn.
type ClipPrecision uint8

// Clip precision flags.
const (
	ClipPrecisionCharacter  ClipPrecision = 0x01
	ClipPrecisionStroke     ClipPrecision = 0x02
	ClipPrecisionLHAngles   ClipPrecision = 0x10
	ClipPrecisionTTAlways   ClipPrecision = 0x20
	ClipPrecisionDFADisable ClipPrecision = 0x40
	ClipPrecisionEmbedded   ClipPrecision = 0x80
)

func (c ClipPrecision) String() string {
	if c == 0 {
		return "CLIP_DEFAULT_PRECIS"
	}
	return flagString(c, "", []flagName[ClipPrecision]{
		{ClipPrecisionCharacter, "CLIP_CHARACTER_PRECIS"},
		{ClipPrecisionStroke, "CLIP_STROKE_PRECIS"},
		{ClipPrecisionLHAngles, "CLIP_LH_ANGLES"},
		{ClipPrecisionTTAlways, "CLIP_TT_ALWAYS"},
		{ClipPrecisionDFADisable, "CLIP_DFA_DISABLE"},
		{ClipPrecisionEmbedded, "CLIP_EMBEDDED"},
	})
}

// PaletteFlags says how a palette entry is used.
type PaletteFlags uint8

// Palette entry flags.
const (
	PaletteReserved   PaletteFlags = 0x01
	PaletteExplicit   PaletteFlags = 0x02
	PaletteNoCollapse PaletteFlags = 0x04
)

func (f PaletteFlags) String() string {
	return flagString(f, "", []flagName[PaletteFlags]{
		{PaletteReserved, "PC_RESERVED"},
		{PaletteExplicit, "PC_EXPLICIT"},
		{PaletteNoCollapse, "PC_NOCOLLAPSE"},
	})
}

// ROP3 is a ternary raster operation combining the source, brush, and
// destination.
type ROP3 uint32

// Raster operations that have a name in the Windows API.
const (
	ROP3Blackness   ROP3 = 0x00000042
	ROP3NotSrcErase ROP3 = 0x001100A6
	ROP3NotSrcCopy  ROP3 = 0x00330008
	ROP3SrcErase    ROP3 = 0x00440328
	ROP3DstInvert   ROP3 = 0x00550009
	ROP3PatInvert   ROP3 = 0x005A0049
	ROP3SrcInvert   ROP3 = 0x00660046
	ROP3SrcAnd      ROP3 = 0x008800C6
	ROP3MergePaint  ROP3 = 0x00BB0226
	ROP3MergeCopy   ROP3 = 0x00C000CA
	ROP3SrcCopy     ROP3 = 0x00CC0020
	ROP3SrcPaint    ROP3 = 0x00EE0086
	ROP3PatCopy     ROP3 = 0x00F00021
	ROP3PatPaint    ROP3 = 0x00FB0A09
	ROP3Whiteness   ROP3 = 0x00FF0062
)

// Index returns the operation index. It is a truth table: the result for a bit
// is bit (brush<<2 | source<<1 | destination) of the index.
func (r ROP3) Index() uint8 {
	return uint8(r >> 16)
}

// UsesDest reports whether the result depends on the destination.
func (r ROP3) UsesDest() bool { i := r.Index(); return (i>>1^i)&0x55 != 0 }

// UsesSource reports whether the result depends on the source bitmap.
func (r ROP3) UsesSource() bool { i := r.Index(); return (i>>2^i)&0x33 != 0 }

// UsesBrush reports whether the result depends on the brush.
func (r ROP3) UsesBrush() bool { i := r.Index(); return (i>>4^i)&0x0F != 0 }

// Apply combines the bits of a brush, a source, and a destination.
func (r ROP3) Apply(brush, src, dst uint8) uint8 {
	// The index is a truth table: the result for a combination is bit
	// (brush<<2 | source<<1 | destination) of it.
	table := r.Index()
	switch table {
	case ROP3SrcCopy.Index():
		return src
	case ROP3PatCopy.Index():
		return brush
	}
	var out uint8
	for i := range uint8(8) {
		if table>>i&1 == 0 {
			continue
		}
		// Each mask is zero to keep a value and all ones to invert it.
		out |= (brush ^ (i>>2&1 - 1)) & (src ^ (i>>1&1 - 1)) & (dst ^ (i&1 - 1))
	}
	return out
}

func (r ROP3) String() string { return rop3Names[r.Index()] }

// LogFont describes the font requested for text.
type LogFont struct {
	Height        int16 // cell height if positive, character height if negative
	Width         int16 // average character width, or 0 for the default
	Escapement    int16 // angle of the text line in tenths of a degree
	Orientation   int16 // angle of each character in tenths of a degree
	Weight        int16 // 400 is normal and 700 is bold
	Italic        bool
	Underline     bool
	StrikeOut     bool
	Charset       Charset
	OutPrecision  OutPrecision
	ClipPrecision ClipPrecision
	Quality       FontQuality
	Pitch         FontPitch
	Family        FontFamily
	FaceName      Text
}

// Palette is a list of colors.
type Palette struct {
	Start   uint16 // first entry to change, or 0x0300 when creating a palette
	Entries []PaletteEntry
}

// PaletteEntry is a color in a [Palette].
type PaletteEntry struct {
	R, G, B uint8
	Flags   PaletteFlags
}

// Region is an area made of horizontal bands.
type Region struct {
	Bounds Rect
	Scans  []Scan
}

// Scan is a band of a [Region].
type Scan struct {
	Top, Bottom int16
	Spans       []Span
}

// Span is a horizontal range in a [Scan].
type Span struct {
	Left, Right int16
}

// Bitmap16 is a device-dependent bitmap.
type Bitmap16 struct {
	Type       int16
	Width      int16
	Height     int16
	WidthBytes int16 // bytes per row
	Planes     uint8
	BitsPixel  uint8
	Bits       []byte
}

// DIB is a device-independent bitmap: a header, a color table, and pixels.
type DIB []byte

// DIBHeader describes the pixels of a [DIB]. A core header sets only the fields
// up to BitCount.
type DIBHeader struct {
	Size            uint32 // of the header, in bytes
	Width           int32
	Height          int32 // negative when the first row is the top one
	Planes          uint16
	BitCount        uint16
	Compression     Compression
	ImageSize       uint32
	XPelsPerMeter   int32
	YPelsPerMeter   int32
	ColorsUsed      uint32
	ColorsImportant uint32
}

const (
	dibCoreHeaderSize = 12
	dibInfoHeaderSize = 40
)

var errDIBHeader = errors.New("wmf: invalid DIB header")

// Header decodes the bitmap header.
func (d DIB) Header() (DIBHeader, error) {
	if len(d) < 4 {
		return DIBHeader{}, errDIBHeader
	}
	size := binary.LittleEndian.Uint32(d)
	if uint64(size) > uint64(len(d)) {
		return DIBHeader{}, errDIBHeader
	}
	p := params{b: d[4:]}
	switch {
	case size == dibCoreHeaderSize:
		return DIBHeader{
			Size:     size,
			Width:    int32(p.u16()),
			Height:   int32(p.u16()),
			Planes:   p.u16(),
			BitCount: p.u16(),
		}, nil
	case size >= dibInfoHeaderSize:
		return DIBHeader{
			Size:            size,
			Width:           p.i32(),
			Height:          p.i32(),
			Planes:          p.u16(),
			BitCount:        p.u16(),
			Compression:     Compression(p.u32()),
			ImageSize:       p.u32(),
			XPelsPerMeter:   p.i32(),
			YPelsPerMeter:   p.i32(),
			ColorsUsed:      p.u32(),
			ColorsImportant: p.u32(),
		}, nil
	}
	return DIBHeader{}, errDIBHeader
}

func enumString[T ~uint8 | ~uint16 | ~uint32](typ string, names map[T]string, v T) string {
	if s, ok := names[v]; ok {
		return s
	}
	return fmt.Sprintf("%s(%#x)", typ, uint32(v))
}

type flagName[T any] struct {
	bit  T
	name string
}

// flagString joins the names of the bits set in v, starting with prefix if it is
// not empty. Bits without a name are written in hex.
func flagString[T ~uint8 | ~uint16](v T, prefix string, names []flagName[T]) string {
	var parts []string
	if prefix != "" {
		parts = append(parts, prefix)
	}
	for _, f := range names {
		if v&f.bit != 0 {
			parts = append(parts, f.name)
			v &^= f.bit
		}
	}
	if v != 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%#x", uint32(v)))
	}
	return strings.Join(parts, "|")
}

// Apply combines the bits of a pen or brush and a destination. Unknown
// operations copy the pen.
func (r ROP2) Apply(pen, dst uint8) uint8 {
	if r < ROP2Black || r > ROP2White {
		return pen
	}
	// The number minus one is a truth table: the result for a combination is bit
	// (pen<<1 | destination) of it.
	table := uint16(r - 1)
	var out uint8
	if table&1 != 0 {
		out |= ^pen & ^dst
	}
	if table&2 != 0 {
		out |= ^pen & dst
	}
	if table&4 != 0 {
		out |= pen & ^dst
	}
	if table&8 != 0 {
		out |= pen & dst
	}
	return out
}
