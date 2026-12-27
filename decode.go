package wmf

import (
	"bytes"
	"encoding/binary"
	"errors"
)

var (
	errShort  = errors.New("contents are too short")
	errRegion = errors.New("invalid region")
)

// functionByLowByte finds the function for a record. Only the low byte
// identifies it, since writers do not all set the high byte the same way.
var functionByLowByte = func() map[uint8]Function {
	m := make(map[uint8]Function, len(functionNames))
	for f := range functionNames {
		if f != FuncEOF {
			m[lowByte(f)] = f
		}
	}
	return m
}()

func lowByte(f Function) uint8 {
	return uint8(f)
}

// params reads fields from the contents of a record. Reads past the end return
// zero and set short.
type params struct {
	b     []byte
	short bool
}

// take returns the next n bytes, or nil if there are not enough.
func (p *params) take(n int) []byte {
	if n > len(p.b) {
		p.short = true
		p.b = nil
		return nil
	}
	b := p.b[:n:n]
	p.b = p.b[n:]
	return b
}

// rest returns all remaining bytes.
func (p *params) rest() []byte { return p.take(len(p.b)) }

func (p *params) u8() uint8 {
	if b := p.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (p *params) u16() uint16 {
	if b := p.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (p *params) u32() uint32 {
	if b := p.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (p *params) i16() int16 {
	return int16(p.u16())
}

func (p *params) i32() int32 {
	return int32(p.u32())
}

func (p *params) color() ColorRef { return ColorRef(p.u32()) }
func (p *params) rop3() ROP3      { return ROP3(p.u32()) }

// xy reads a point stored x first.
func (p *params) xy() Point { return Point{X: p.i16(), Y: p.i16()} }

// yx reads a point stored y first.
func (p *params) yx() Point {
	y, x := p.i16(), p.i16()
	return Point{X: x, Y: y}
}

// rect reads a rectangle stored left first.
func (p *params) rect() Rect {
	return Rect{Left: p.i16(), Top: p.i16(), Right: p.i16(), Bottom: p.i16()}
}

// rectReversed reads a rectangle stored bottom first.
func (p *params) rectReversed() Rect {
	return Rect{Bottom: p.i16(), Right: p.i16(), Top: p.i16(), Left: p.i16()}
}

func (p *params) points(n int) []Point {
	b := p.take(n * 4)
	if b == nil {
		return nil
	}
	q := params{b: b}
	pts := make([]Point, n)
	for i := range pts {
		pts[i] = q.xy()
	}
	return pts
}

// text reads n bytes followed by padding to an even length. The padding may be
// missing at the end of a record.
func (p *params) text(n int) Text {
	t := p.take(n)
	if n%2 == 1 && len(p.b) > 0 {
		p.take(1)
	}
	return t
}

func (p *params) palette() Palette {
	pal := Palette{Start: p.u16()}
	n := int(p.u16())
	b := p.take(n * 4)
	if b == nil {
		return pal
	}
	pal.Entries = make([]PaletteEntry, n)
	for i := range pal.Entries {
		e := b[i*4:]
		pal.Entries[i] = PaletteEntry{R: e[0], G: e[1], B: e[2], Flags: PaletteFlags(e[3])}
	}
	return pal
}

func (p *params) font() LogFont {
	f := LogFont{
		Height:        p.i16(),
		Width:         p.i16(),
		Escapement:    p.i16(),
		Orientation:   p.i16(),
		Weight:        p.i16(),
		Italic:        p.u8() != 0,
		Underline:     p.u8() != 0,
		StrikeOut:     p.u8() != 0,
		Charset:       Charset(p.u8()),
		OutPrecision:  OutPrecision(p.u8()),
		ClipPrecision: ClipPrecision(p.u8()),
		Quality:       FontQuality(p.u8()),
	}
	pf := p.u8()
	f.Pitch = FontPitch(pf & 0x03)
	f.Family = FontFamily(pf >> 4)
	// The name is up to 32 bytes, but the field is often cut short.
	name, _, _ := bytes.Cut(p.take(min(faceNameSize, len(p.b))), []byte{0})
	f.FaceName = name
	return f
}

func (p *params) region() (Region, error) {
	p.take(2 + 2 + 4 + 2) // next, type, object count, size
	n := int(p.u16())
	p.take(2) // largest scan
	r := Region{Bounds: p.rect()}
	for range n {
		count := int(p.u16())
		s := Scan{Top: p.i16(), Bottom: p.i16()}
		b := p.take(count * 2)
		p.take(2) // copy of count
		if p.short {
			return r, errShort
		}
		if count%2 != 0 {
			return r, errRegion
		}
		q := params{b: b}
		s.Spans = make([]Span, count/2)
		for i := range s.Spans {
			s.Spans[i] = Span{Left: q.i16(), Right: q.i16()}
		}
		r.Scans = append(r.Scans, s)
	}
	return r, nil
}

func (p *params) bitmap16Header() Bitmap16 {
	return Bitmap16{
		Type:       p.i16(),
		Width:      p.i16(),
		Height:     p.i16(),
		WidthBytes: p.i16(),
		Planes:     p.u8(),
		BitsPixel:  p.u8(),
	}
}

func (p *params) bitmap16() *Bitmap16 {
	b := p.bitmap16Header()
	b.Bits = p.rest()
	return &b
}

// decodeRecord decodes the contents of a record. The size is the one stored in
// the record, in 16-bit words.
func decodeRecord(fn Function, size uint32, b []byte) (Record, error) {
	raw := RawRecord{Func: fn, Params: b}
	known, ok := functionByLowByte[lowByte(fn)]
	if !ok {
		return raw, nil
	}
	p := &params{b: b}
	rec, err := p.record(known, hasNoSource(fn, size))
	if err != nil {
		return nil, err
	}
	if p.short {
		return nil, errShort
	}
	return rec, nil
}

// hasNoSource reports whether a bitmap record has no source bitmap. The size is
// in 16-bit words.
func hasNoSource(fn Function, size uint32) bool {
	return size == uint32(fn>>8)+3
}

// record decodes a record of type fn. The noSource argument says that a bitmap
// record has no source bitmap. Contents after the known fields are ignored.
func (p *params) record(fn Function, noSource bool) (Record, error) {
	switch fn {
	case FuncArc:
		end, start := p.yx(), p.yx()
		return Arc{Start: start, End: end, Bounds: p.rectReversed()}, nil
	case FuncChord:
		end, start := p.yx(), p.yx()
		return Chord{Start: start, End: end, Bounds: p.rectReversed()}, nil
	case FuncPie:
		end, start := p.yx(), p.yx()
		return Pie{Start: start, End: end, Bounds: p.rectReversed()}, nil
	case FuncEllipse:
		return Ellipse{Bounds: p.rectReversed()}, nil
	case FuncRectangle:
		return Rectangle{Bounds: p.rectReversed()}, nil
	case FuncRoundRect:
		h, w := p.i16(), p.i16()
		return RoundRect{Width: w, Height: h, Bounds: p.rectReversed()}, nil
	case FuncLineTo:
		return LineTo{Point: p.yx()}, nil
	case FuncPolyline:
		return Polyline{Points: p.points(int(p.u16()))}, nil
	case FuncPolygon:
		return Polygon{Points: p.points(int(p.u16()))}, nil
	case FuncPolyPolygon:
		return p.polyPolygon(), nil
	case FuncSetPixel:
		return SetPixel{Color: p.color(), Point: p.yx()}, nil
	case FuncFloodFill:
		return FloodFill{Color: p.color(), Point: p.yx()}, nil
	case FuncExtFloodFill:
		return ExtFloodFill{Mode: FloodFillMode(p.u16()), Color: p.color(), Point: p.yx()}, nil
	case FuncFillRegion:
		return FillRegion{Region: p.u16(), Brush: p.u16()}, nil
	case FuncFrameRegion:
		return FrameRegion{Region: p.u16(), Brush: p.u16(), Height: p.i16(), Width: p.i16()}, nil
	case FuncInvertRegion:
		return InvertRegion{Region: p.u16()}, nil
	case FuncPaintRegion:
		return PaintRegion{Region: p.u16()}, nil
	case FuncTextOut:
		return TextOut{Text: p.text(int(p.u16())), Point: p.yx()}, nil
	case FuncExtTextOut:
		return p.extTextOut(), nil

	case FuncPatBlt:
		return PatBlt{ROP: p.rop3(), Height: p.i16(), Width: p.i16(), Y: p.i16(), X: p.i16()}, nil
	case FuncBitBlt:
		r := BitBlt{ROP: p.rop3(), SrcY: p.i16(), SrcX: p.i16()}
		p.skipReserved(noSource)
		r.Height, r.Width, r.Y, r.X = p.i16(), p.i16(), p.i16(), p.i16()
		if !noSource {
			r.Bitmap = p.bitmap16()
		}
		return r, nil
	case FuncStretchBlt:
		r := StretchBlt{ROP: p.rop3(), SrcHeight: p.i16(), SrcWidth: p.i16(), SrcY: p.i16(), SrcX: p.i16()}
		p.skipReserved(noSource)
		r.Height, r.Width, r.Y, r.X = p.i16(), p.i16(), p.i16(), p.i16()
		if !noSource {
			r.Bitmap = p.bitmap16()
		}
		return r, nil
	case FuncDIBBitBlt:
		r := DIBBitBlt{ROP: p.rop3(), SrcY: p.i16(), SrcX: p.i16()}
		p.skipReserved(noSource)
		r.Height, r.Width, r.Y, r.X = p.i16(), p.i16(), p.i16(), p.i16()
		if !noSource {
			r.DIB = p.rest()
		}
		return r, nil
	case FuncDIBStretchBlt:
		r := DIBStretchBlt{ROP: p.rop3(), SrcHeight: p.i16(), SrcWidth: p.i16(), SrcY: p.i16(), SrcX: p.i16()}
		p.skipReserved(noSource)
		r.Height, r.Width, r.Y, r.X = p.i16(), p.i16(), p.i16(), p.i16()
		if !noSource {
			r.DIB = p.rest()
		}
		return r, nil
	case FuncStretchDIB:
		return StretchDIB{
			ROP:       p.rop3(),
			Usage:     ColorUsage(p.u16()),
			SrcHeight: p.i16(),
			SrcWidth:  p.i16(),
			SrcY:      p.i16(),
			SrcX:      p.i16(),
			Height:    p.i16(),
			Width:     p.i16(),
			Y:         p.i16(),
			X:         p.i16(),
			DIB:       p.rest(),
		}, nil
	case FuncSetDIBToDev:
		return SetDIBToDev{
			Usage:     ColorUsage(p.u16()),
			ScanCount: p.u16(),
			StartScan: p.u16(),
			SrcY:      p.u16(),
			SrcX:      p.u16(),
			Height:    p.u16(),
			Width:     p.u16(),
			Y:         p.i16(),
			X:         p.i16(),
			DIB:       p.rest(),
		}, nil

	case FuncCreateBrushIndirect:
		return CreateBrushIndirect{Style: BrushStyle(p.u16()), Color: p.color(), Hatch: HatchStyle(p.u16())}, nil
	case FuncCreatePatternBrush:
		b := p.bitmap16Header()
		p.take(4 + 18) // pointer and reserved
		b.Bits = p.rest()
		return CreatePatternBrush{Bitmap: b}, nil
	case FuncDIBCreatePatternBrush:
		return DIBCreatePatternBrush{Style: BrushStyle(p.u16()), Usage: ColorUsage(p.u16()), DIB: p.rest()}, nil
	case FuncCreatePenIndirect:
		r := CreatePenIndirect{Style: PenStyle(p.u16()), Width: p.i16()}
		p.take(2) // y coordinate of the width
		r.Color = p.color()
		return r, nil
	case FuncCreateFontIndirect:
		return CreateFontIndirect{Font: p.font()}, nil
	case FuncCreatePalette:
		return CreatePalette{Palette: p.palette()}, nil
	case FuncCreateRegion:
		r, err := p.region()
		return CreateRegion{Region: r}, err
	case FuncDeleteObject:
		return DeleteObject{Object: p.u16()}, nil
	case FuncSelectObject:
		return SelectObject{Object: p.u16()}, nil
	case FuncSelectPalette:
		return SelectPalette{Palette: p.u16()}, nil
	case FuncSelectClipRegion:
		return SelectClipRegion{Region: p.u16()}, nil

	case FuncSaveDC:
		return SaveDC{}, nil
	case FuncRestoreDC:
		return RestoreDC{Saved: p.i16()}, nil
	case FuncSetBkColor:
		return SetBkColor{Color: p.color()}, nil
	case FuncSetBkMode:
		return SetBkMode{Mode: BkMode(p.u16())}, nil
	case FuncSetLayout:
		return SetLayout{Layout: Layout(p.u16())}, nil
	case FuncSetMapMode:
		return SetMapMode{Mode: MapMode(p.u16())}, nil
	case FuncSetMapperFlags:
		return SetMapperFlags{Flags: p.u32()}, nil
	case FuncSetPolyFillMode:
		return SetPolyFillMode{Mode: PolyFillMode(p.u16())}, nil
	case FuncSetRelAbs:
		var r SetRelAbs
		if len(p.b) >= 2 { // the specification does not define any fields
			r.Mode = p.u16()
		}
		return r, nil
	case FuncSetROP2:
		return SetROP2{Mode: ROP2(p.u16())}, nil
	case FuncSetStretchBltMode:
		return SetStretchBltMode{Mode: StretchMode(p.u16())}, nil
	case FuncSetTextAlign:
		return SetTextAlign{Align: TextAlign(p.u16())}, nil
	case FuncSetTextCharExtra:
		return SetTextCharExtra{Extra: p.i16()}, nil
	case FuncSetTextColor:
		return SetTextColor{Color: p.color()}, nil
	case FuncSetTextJustification:
		return SetTextJustification{Count: p.u16(), Extra: p.i16()}, nil
	case FuncMoveTo:
		return MoveTo{Point: p.yx()}, nil
	case FuncSetWindowOrg:
		return SetWindowOrg{Point: p.yx()}, nil
	case FuncSetWindowExt:
		return SetWindowExt{Height: p.i16(), Width: p.i16()}, nil
	case FuncSetViewportOrg:
		return SetViewportOrg{Point: p.yx()}, nil
	case FuncSetViewportExt:
		return SetViewportExt{Height: p.i16(), Width: p.i16()}, nil
	case FuncOffsetWindowOrg:
		return OffsetWindowOrg{Y: p.i16(), X: p.i16()}, nil
	case FuncOffsetViewportOrg:
		return OffsetViewportOrg{Y: p.i16(), X: p.i16()}, nil
	case FuncScaleWindowExt:
		return ScaleWindowExt{YDenom: p.i16(), YNum: p.i16(), XDenom: p.i16(), XNum: p.i16()}, nil
	case FuncScaleViewportExt:
		return ScaleViewportExt{YDenom: p.i16(), YNum: p.i16(), XDenom: p.i16(), XNum: p.i16()}, nil
	case FuncExcludeClipRect:
		return ExcludeClipRect{Rect: p.rectReversed()}, nil
	case FuncIntersectClipRect:
		return IntersectClipRect{Rect: p.rectReversed()}, nil
	case FuncOffsetClipRgn:
		return OffsetClipRgn{Y: p.i16(), X: p.i16()}, nil
	case FuncRealizePalette:
		return RealizePalette{}, nil
	case FuncResizePalette:
		return ResizePalette{Entries: p.u16()}, nil
	case FuncSetPalEntries:
		return SetPalEntries{Palette: p.palette()}, nil
	case FuncAnimatePalette:
		return AnimatePalette{Palette: p.palette()}, nil

	case FuncEscape:
		return Escape{Escape: EscapeFunction(p.u16()), Data: p.take(int(p.u16()))}, nil
	}
	return nil, errors.New("no decoder")
}

// skipReserved skips the unused field in bitmap records without a source.
func (p *params) skipReserved(noSource bool) {
	if noSource {
		p.take(2)
	}
}

func (p *params) polyPolygon() PolyPolygon {
	b := p.take(int(p.u16()) * 2)
	if b == nil {
		return PolyPolygon{}
	}
	counts := params{b: b}
	r := PolyPolygon{Polygons: make([][]Point, len(b)/2)}
	for i := range r.Polygons {
		r.Polygons[i] = p.points(int(counts.u16()))
	}
	return r
}

func (p *params) extTextOut() ExtTextOut {
	r := ExtTextOut{Point: p.yx()}
	n := int(p.u16())
	r.Options = TextOptions(p.u16())
	if r.Options&textOptionsWithRect != 0 {
		r.Rect = p.rect()
	}
	r.Text = p.text(n)
	if r.Options&TextPDY != 0 {
		n *= 2
	}
	if n = min(n, len(p.b)/2); n > 0 {
		r.Dx = make([]int16, n)
		for i := range r.Dx {
			r.Dx[i] = p.i16()
		}
	}
	return r
}
