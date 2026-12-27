package wmf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
)

const (
	defaultVersion = 0x0300
	faceNameSize   = 32
	regionType     = 6 // identifies a region in its object header
	regionHeader   = 22
	maxObjects     = math.MaxUint16
)

// Encode writes the metafile. It ignores Warnings and works out the checksum of
// the placeable header and the sizes in the standard header, including the size
// of the object table. If the type or version is zero, it writes TypeMemory or
// version 0x0300.
//
// Encode returns an error, without writing anything, if a record holds values
// that do not fit the format, such as a polygon with more than 65535 points. It
// does not check that object numbers and other values make sense.
//
// Records are padded to an even number of bytes, so a bitmap with an odd size is
// one byte longer when it is read again.
func (f *File) Encode(w io.Writer) error {
	h := f.Header
	if h.Type == 0 {
		h.Type = TypeMemory
	}
	if h.Type != TypeMemory && h.Type != TypeDisk {
		return fmt.Errorf("wmf: invalid metafile type %#x", uint16(h.Type))
	}
	if h.Version == 0 {
		h.Version = defaultVersion
	}

	var e encoder
	if f.Placeable != nil {
		e.placeable(f.Placeable)
	}
	start := len(e.b)
	e.b = append(e.b, make([]byte, headerSize)...)

	var objects objectCounter
	var maxRecord uint32
	for i, r := range f.Records {
		size, err := e.record(r)
		if err != nil {
			return fmt.Errorf("wmf: encoding record %d (%T): %w", i, r, err)
		}
		maxRecord = max(maxRecord, size)
		if d, ok := r.(DeleteObject); ok {
			objects.remove(d.Object)
		} else if r.Function().CreatesObject() {
			objects.add()
		}
	}
	if objects.max > maxObjects {
		return fmt.Errorf("wmf: %d objects exist at the same time, and the limit is %d", objects.max, maxObjects)
	}
	e.u32(recordHeader / 2)
	e.u16(uint16(FuncEOF))
	maxRecord = max(maxRecord, recordHeader/2)

	size := uint64(len(e.b)-start) / 2
	if size > math.MaxUint32 {
		return errors.New("wmf: metafile is too large")
	}
	head := encoder{b: e.b[start:start]}
	head.u16(uint16(h.Type))
	head.u16(headerSize / 2)
	head.u16(h.Version)
	head.u32(uint32(size))
	head.u16(uint16(objects.max))
	head.u32(maxRecord)
	head.u16(h.Members)

	if _, err := w.Write(e.b); err != nil {
		return fmt.Errorf("wmf: writing metafile: %w", err)
	}
	return nil
}

// objectCounter finds the size that a file needs for its object table.
type objectCounter struct {
	used [(maxObjects + 1) / 64]uint64 // a bit for each slot that a record can name
	free int                           // no word before this one has a free slot
	live int
	max  int
}

// add takes the lowest free slot.
func (c *objectCounter) add() {
	for c.free < len(c.used) && c.used[c.free] == math.MaxUint64 {
		c.free++
	}
	if c.free < len(c.used) {
		c.used[c.free] |= 1 << bits.TrailingZeros64(^c.used[c.free])
	}
	c.live++
	c.max = max(c.max, c.live)
}

func (c *objectCounter) remove(slot uint16) {
	word, bit := int(slot/64), uint64(1)<<(slot%64)
	if c.used[word]&bit != 0 {
		c.used[word] &^= bit
		c.free = min(c.free, word)
		c.live--
	}
}

// encoder appends fields to a buffer. The first failure is kept in err.
type encoder struct {
	b   []byte
	err error
}

func (e *encoder) fail(err error) {
	if e.err == nil {
		e.err = err
	}
}

func (e *encoder) bytes(b []byte) { e.b = append(e.b, b...) }
func (e *encoder) zeros(n int)    { e.b = append(e.b, make([]byte, n)...) }
func (e *encoder) u8(v uint8)     { e.b = append(e.b, v) }
func (e *encoder) u16(v uint16)   { e.b = binary.LittleEndian.AppendUint16(e.b, v) }
func (e *encoder) u32(v uint32)   { e.b = binary.LittleEndian.AppendUint32(e.b, v) }

func (e *encoder) i16(vals ...int16) {
	for _, v := range vals {
		e.u16(uint16(v))
	}
}

func (e *encoder) flag(v bool) {
	if v {
		e.u8(1)
	} else {
		e.u8(0)
	}
}

// count writes a number of items.
func (e *encoder) count(n int, items string) {
	if n > math.MaxUint16 {
		e.fail(fmt.Errorf("%d %s, and the limit is %d", n, items, math.MaxUint16))
	}
	e.u16(uint16(n))
}

// xy writes a point with x first.
func (e *encoder) xy(p Point) { e.i16(p.X, p.Y) }

// yx writes a point with y first.
func (e *encoder) yx(p Point) { e.i16(p.Y, p.X) }

// rect writes a rectangle with the left edge first.
func (e *encoder) rect(r Rect) { e.i16(r.Left, r.Top, r.Right, r.Bottom) }

// rectReversed writes a rectangle with the bottom edge first.
func (e *encoder) rectReversed(r Rect) { e.i16(r.Bottom, r.Right, r.Top, r.Left) }

func (e *encoder) points(pts []Point) {
	for _, p := range pts {
		e.xy(p)
	}
}

// text writes a string, padded to an even length.
func (e *encoder) text(t Text) {
	e.bytes(t)
	if len(t)%2 == 1 {
		e.u8(0)
	}
}

func (e *encoder) palette(p Palette) {
	e.u16(p.Start)
	e.count(len(p.Entries), "palette entries")
	for _, c := range p.Entries {
		e.bytes([]byte{c.R, c.G, c.B, uint8(c.Flags)})
	}
}

func (e *encoder) font(f LogFont) {
	e.i16(f.Height, f.Width, f.Escapement, f.Orientation, f.Weight)
	e.flag(f.Italic)
	e.flag(f.Underline)
	e.flag(f.StrikeOut)
	e.u8(uint8(f.Charset))
	e.u8(uint8(f.OutPrecision))
	e.u8(uint8(f.ClipPrecision))
	e.u8(uint8(f.Quality))
	if f.Pitch > 0x03 || f.Family > 0x0F {
		e.fail(fmt.Errorf("invalid font pitch %d or family %d", f.Pitch, f.Family))
	}
	e.u8(uint8(f.Pitch) | uint8(f.Family)<<4)
	if len(f.FaceName) > faceNameSize {
		e.fail(fmt.Errorf("font name has %d bytes, and the limit is %d", len(f.FaceName), faceNameSize))
		return
	}
	e.bytes(f.FaceName)
	e.zeros(faceNameSize - len(f.FaceName))
}

func (e *encoder) region(r Region) {
	size, largest := regionHeader, 0
	for _, s := range r.Scans {
		size += 8 + 4*len(s.Spans)
		largest = max(largest, 2*len(s.Spans))
	}
	e.u16(0) // next object
	e.u16(regionType)
	e.u32(0)                                // object count
	e.u16(uint16(min(size, math.MaxInt16))) // too small for large regions
	e.count(len(r.Scans), "region scans")
	e.count(largest, "edges in a region scan")
	e.rect(r.Bounds)
	for _, s := range r.Scans {
		n := uint16(2 * len(s.Spans))
		e.u16(n)
		e.i16(s.Top, s.Bottom)
		for _, span := range s.Spans {
			e.i16(span.Left, span.Right)
		}
		e.u16(n)
	}
}

func (e *encoder) bitmap16Header(b *Bitmap16) {
	e.i16(b.Type, b.Width, b.Height, b.WidthBytes)
	e.u8(b.Planes)
	e.u8(b.BitsPixel)
}

// noSource writes the unused field of bitmap records without a source.
func (e *encoder) noSource(v bool) {
	if v {
		e.u16(0)
	}
}

func (e *encoder) bitmap16(b *Bitmap16) {
	if b != nil {
		e.bitmap16Header(b)
		e.bytes(b.Bits)
	}
}

func (e *encoder) placeable(p *Placeable) {
	start := len(e.b)
	e.u32(placeableKey)
	e.u16(p.Handle)
	e.rect(p.Bounds)
	e.u16(p.Inch)
	e.u32(p.Reserved)
	e.u16(placeableChecksum(e.b[start:]))
}

// record appends a whole record and returns its size in 16-bit words.
func (e *encoder) record(r Record) (uint32, error) {
	if r == nil {
		return 0, errors.New("record is nil")
	}
	start := len(e.b)
	fn := r.Function()
	e.u32(0) // set below
	e.u16(uint16(fn))
	e.contents(r)
	if e.err != nil {
		return 0, e.err
	}
	if (len(e.b)-start)%2 == 1 {
		e.u8(0)
	}
	size := uint64(len(e.b)-start) / 2
	if size > math.MaxUint32 {
		return 0, errors.New("record is too large")
	}
	var dib DIB
	switch r := r.(type) {
	case DIBBitBlt:
		dib = r.DIB
	case DIBStretchBlt:
		dib = r.DIB
	}
	if dib != nil && hasNoSource(fn, uint32(size)) {
		return 0, fmt.Errorf("a bitmap of %d bytes cannot be told apart from no bitmap", len(dib))
	}
	binary.LittleEndian.PutUint32(e.b[start:], uint32(size))
	return uint32(size), nil
}

// contents writes the fields of a record.
func (e *encoder) contents(r Record) {
	switch r := r.(type) {
	case RawRecord:
		if r.Func == FuncEOF {
			e.fail(errors.New("the EOF record is written automatically"))
		}
		e.bytes(r.Params)

	case Arc:
		e.yx(r.End)
		e.yx(r.Start)
		e.rectReversed(r.Bounds)
	case Chord:
		e.yx(r.End)
		e.yx(r.Start)
		e.rectReversed(r.Bounds)
	case Pie:
		e.yx(r.End)
		e.yx(r.Start)
		e.rectReversed(r.Bounds)
	case Ellipse:
		e.rectReversed(r.Bounds)
	case Rectangle:
		e.rectReversed(r.Bounds)
	case RoundRect:
		e.i16(r.Height, r.Width)
		e.rectReversed(r.Bounds)
	case LineTo:
		e.yx(r.Point)
	case Polyline:
		e.count(len(r.Points), "points")
		e.points(r.Points)
	case Polygon:
		e.count(len(r.Points), "points")
		e.points(r.Points)
	case PolyPolygon:
		e.count(len(r.Polygons), "polygons")
		for _, p := range r.Polygons {
			e.count(len(p), "points")
		}
		for _, p := range r.Polygons {
			e.points(p)
		}
	case SetPixel:
		e.u32(uint32(r.Color))
		e.yx(r.Point)
	case FloodFill:
		e.u32(uint32(r.Color))
		e.yx(r.Point)
	case ExtFloodFill:
		e.u16(uint16(r.Mode))
		e.u32(uint32(r.Color))
		e.yx(r.Point)
	case FillRegion:
		e.u16(r.Region)
		e.u16(r.Brush)
	case FrameRegion:
		e.u16(r.Region)
		e.u16(r.Brush)
		e.i16(r.Height, r.Width)
	case InvertRegion:
		e.u16(r.Region)
	case PaintRegion:
		e.u16(r.Region)
	case TextOut:
		e.count(len(r.Text), "bytes of text")
		e.text(r.Text)
		e.yx(r.Point)
	case ExtTextOut:
		e.extTextOut(r)

	case PatBlt:
		e.u32(uint32(r.ROP))
		e.i16(r.Height, r.Width, r.Y, r.X)
	case BitBlt:
		e.u32(uint32(r.ROP))
		e.i16(r.SrcY, r.SrcX)
		e.noSource(r.Bitmap == nil)
		e.i16(r.Height, r.Width, r.Y, r.X)
		e.bitmap16(r.Bitmap)
	case StretchBlt:
		e.u32(uint32(r.ROP))
		e.i16(r.SrcHeight, r.SrcWidth, r.SrcY, r.SrcX)
		e.noSource(r.Bitmap == nil)
		e.i16(r.Height, r.Width, r.Y, r.X)
		e.bitmap16(r.Bitmap)
	case DIBBitBlt:
		e.u32(uint32(r.ROP))
		e.i16(r.SrcY, r.SrcX)
		e.noSource(r.DIB == nil)
		e.i16(r.Height, r.Width, r.Y, r.X)
		e.bytes(r.DIB)
	case DIBStretchBlt:
		e.u32(uint32(r.ROP))
		e.i16(r.SrcHeight, r.SrcWidth, r.SrcY, r.SrcX)
		e.noSource(r.DIB == nil)
		e.i16(r.Height, r.Width, r.Y, r.X)
		e.bytes(r.DIB)
	case StretchDIB:
		e.u32(uint32(r.ROP))
		e.u16(uint16(r.Usage))
		e.i16(r.SrcHeight, r.SrcWidth, r.SrcY, r.SrcX, r.Height, r.Width, r.Y, r.X)
		e.bytes(r.DIB)
	case SetDIBToDev:
		e.u16(uint16(r.Usage))
		e.u16(r.ScanCount)
		e.u16(r.StartScan)
		e.u16(r.SrcY)
		e.u16(r.SrcX)
		e.u16(r.Height)
		e.u16(r.Width)
		e.i16(r.Y, r.X)
		e.bytes(r.DIB)

	case CreateBrushIndirect:
		e.u16(uint16(r.Style))
		e.u32(uint32(r.Color))
		e.u16(uint16(r.Hatch))
	case CreatePatternBrush:
		e.bitmap16Header(&r.Bitmap)
		e.zeros(4 + 18) // pointer and reserved
		e.bytes(r.Bitmap.Bits)
	case DIBCreatePatternBrush:
		e.u16(uint16(r.Style))
		e.u16(uint16(r.Usage))
		e.bytes(r.DIB)
	case CreatePenIndirect:
		e.u16(uint16(r.Style))
		e.i16(r.Width, 0) // the y coordinate of the width is unused
		e.u32(uint32(r.Color))
	case CreateFontIndirect:
		e.font(r.Font)
	case CreatePalette:
		e.palette(r.Palette)
	case CreateRegion:
		e.region(r.Region)
	case DeleteObject:
		e.u16(r.Object)
	case SelectObject:
		e.u16(r.Object)
	case SelectPalette:
		e.u16(r.Palette)
	case SelectClipRegion:
		e.u16(r.Region)

	case SaveDC, RealizePalette:
	case RestoreDC:
		e.i16(r.Saved)
	case SetBkColor:
		e.u32(uint32(r.Color))
	case SetBkMode:
		e.u16(uint16(r.Mode))
	case SetLayout:
		e.u16(uint16(r.Layout))
		e.u16(0) // reserved
	case SetMapMode:
		e.u16(uint16(r.Mode))
	case SetMapperFlags:
		e.u32(r.Flags)
	case SetPolyFillMode:
		e.u16(uint16(r.Mode))
	case SetRelAbs:
		if r.Mode != 0 { // the specification does not define any fields
			e.u16(r.Mode)
		}
	case SetROP2:
		e.u16(uint16(r.Mode))
	case SetStretchBltMode:
		e.u16(uint16(r.Mode))
	case SetTextAlign:
		e.u16(uint16(r.Align))
	case SetTextCharExtra:
		e.i16(r.Extra)
	case SetTextColor:
		e.u32(uint32(r.Color))
	case SetTextJustification:
		e.u16(r.Count)
		e.i16(r.Extra)
	case MoveTo:
		e.yx(r.Point)
	case SetWindowOrg:
		e.yx(r.Point)
	case SetWindowExt:
		e.i16(r.Height, r.Width)
	case SetViewportOrg:
		e.yx(r.Point)
	case SetViewportExt:
		e.i16(r.Height, r.Width)
	case OffsetWindowOrg:
		e.i16(r.Y, r.X)
	case OffsetViewportOrg:
		e.i16(r.Y, r.X)
	case ScaleWindowExt:
		e.i16(r.YDenom, r.YNum, r.XDenom, r.XNum)
	case ScaleViewportExt:
		e.i16(r.YDenom, r.YNum, r.XDenom, r.XNum)
	case ExcludeClipRect:
		e.rectReversed(r.Rect)
	case IntersectClipRect:
		e.rectReversed(r.Rect)
	case OffsetClipRgn:
		e.i16(r.Y, r.X)
	case ResizePalette:
		e.u16(r.Entries)
	case SetPalEntries:
		e.palette(r.Palette)
	case AnimatePalette:
		e.palette(r.Palette)

	case Escape:
		e.u16(uint16(r.Escape))
		e.count(len(r.Data), "bytes of escape data")
		e.bytes(r.Data)
	default:
		e.fail(errors.New("unsupported record type"))
	}
}

func (e *encoder) extTextOut(r ExtTextOut) {
	e.yx(r.Point)
	e.count(len(r.Text), "bytes of text")
	e.u16(uint16(r.Options))
	if r.Options&textOptionsWithRect != 0 {
		e.rect(r.Rect)
	}
	e.text(r.Text)
	limit := len(r.Text)
	if r.Options&TextPDY != 0 {
		limit *= 2
	}
	if len(r.Dx) > limit {
		e.fail(fmt.Errorf("%d distances for %d bytes of text", len(r.Dx), len(r.Text)))
	}
	e.i16(r.Dx...)
}
