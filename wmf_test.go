package wmf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// words encodes 16-bit values. Byte slices are copied as they are.
func words(vals ...any) []byte {
	var b []byte
	for _, v := range vals {
		switch v := v.(type) {
		case int:
			b = binary.LittleEndian.AppendUint16(b, uint16(v))
		case []byte:
			b = append(b, v...)
		default:
			panic("unsupported type")
		}
	}
	return b
}

func record(fn Function, body []byte) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(recordHeader+len(body)+1)/2)
	b = binary.LittleEndian.AppendUint16(b, uint16(fn))
	b = append(b, body...)
	if len(body)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

// metafile builds a file with a standard header and an EOF record.
func metafile(records ...[]byte) []byte {
	body := bytes.Join(records, nil)
	body = append(body, record(FuncEOF, nil)...)
	size := (headerSize + len(body)) / 2
	return append(words(1, 9, 0x300, size, size>>16, 0, 0, 0, 0), body...)
}

func placeable(b []byte) []byte {
	head := words(0xCDD7, 0x9AC6, 0, -10, -20, 1430, 700, 1440, 0, 0)
	var sum uint16
	for i := 0; i < len(head); i += 2 {
		sum ^= binary.LittleEndian.Uint16(head[i:])
	}
	return slices.Concat(head, words(int(sum)), b)
}

type recordTest struct {
	fn   Function
	body []byte
	want Record
}

// recordTests returns records in the form that the encoder writes, and others
// that only the decoder accepts.
func recordTests() (exact, loose []recordTest) {
	bounds := Rect{Left: 1, Top: 2, Right: 3, Bottom: 4}
	reversed := words(4, 3, 2, 1)
	dib := words(12, 0, 8, 2, 1, 1, 0xAAAA)
	bitmap := words(0, 8, 2, 2, 0x0101, 0xAAAA, 0x5555)
	bitmap16 := Bitmap16{Width: 8, Height: 2, WidthBytes: 2, Planes: 1, BitsPixel: 1, Bits: words(0xAAAA, 0x5555)}
	font := LogFont{Height: -12, Width: 1, Escapement: 900, Orientation: 2, Weight: 700, Italic: true, StrikeOut: true, Charset: CharsetSymbol, OutPrecision: OutPrecisionTT, ClipPrecision: ClipPrecisionStroke, Quality: QualityProof, Pitch: PitchVariable, Family: FamilyRoman, FaceName: Text("Ab")}
	fontBytes := words(-12, 1, 900, 2, 700, []byte{1, 0, 1, 2, 4, 2, 2, 0x12}, []byte("Ab"))

	exact = []recordTest{
		{FuncArc, words(8, 7, 6, 5, reversed), Arc{Bounds: bounds, Start: Point{5, 6}, End: Point{7, 8}}},
		{FuncChord, words(8, 7, 6, 5, reversed), Chord{Bounds: bounds, Start: Point{5, 6}, End: Point{7, 8}}},
		{FuncPie, words(8, 7, 6, 5, reversed), Pie{Bounds: bounds, Start: Point{5, 6}, End: Point{7, 8}}},
		{FuncEllipse, reversed, Ellipse{bounds}},
		{FuncRectangle, reversed, Rectangle{bounds}},
		{FuncRoundRect, words(6, 5, reversed), RoundRect{Bounds: bounds, Width: 5, Height: 6}},
		{FuncLineTo, words(-2, 1), LineTo{Point{1, -2}}},
		{FuncPolyline, words(2, 1, 2, 3, -4), Polyline{[]Point{{1, 2}, {3, -4}}}},
		{FuncPolygon, words(0), Polygon{[]Point{}}},
		{FuncPolyPolygon, words(2, 1, 2, 1, 2, 3, 4, 5, 6), PolyPolygon{[][]Point{{{1, 2}}, {{3, 4}, {5, 6}}}}},
		{FuncSetPixel, words(0x2211, 0x33, 2, 1), SetPixel{Point{1, 2}, 0x332211}},
		{FuncFloodFill, words(0x2211, 0x33, 2, 1), FloodFill{Point{1, 2}, 0x332211}},
		{FuncExtFloodFill, words(1, 0x2211, 0x33, 2, 1), ExtFloodFill{Point{1, 2}, 0x332211, FloodFillSurface}},
		{FuncFillRegion, words(1, 2), FillRegion{Region: 1, Brush: 2}},
		{FuncFrameRegion, words(1, 2, 4, 3), FrameRegion{Region: 1, Brush: 2, Width: 3, Height: 4}},
		{FuncInvertRegion, words(1), InvertRegion{1}},
		{FuncPaintRegion, words(1), PaintRegion{1}},
		{FuncTextOut, words(3, []byte("abc\x00"), 2, 1), TextOut{Point{1, 2}, Text("abc")}},
		{FuncTextOut, words(2, []byte("ab"), 2, 1), TextOut{Point{1, 2}, Text("ab")}},
		{FuncExtTextOut, words(2, 1, 3, 0, []byte("abc")), ExtTextOut{Point: Point{1, 2}, Text: Text("abc")}},
		{FuncExtTextOut, words(2, 1, 1, 0x1000, []byte("a\x00"), 7), ExtTextOut{Point: Point{1, 2}, Options: TextIgnoreLanguage, Text: Text("a"), Dx: []int16{7}}},
		{FuncExtTextOut, words(2, 1, 2, 4, 1, 2, 3, 4, []byte("ab"), 7, -8), ExtTextOut{Point: Point{1, 2}, Options: TextClipped, Rect: bounds, Text: Text("ab"), Dx: []int16{7, -8}}},
		{FuncExtTextOut, words(2, 1, 1, 0x2000, []byte("a\x00"), 7, 8), ExtTextOut{Point: Point{1, 2}, Options: TextPDY, Text: Text("a"), Dx: []int16{7, 8}}},

		{FuncPatBlt, words(0x21, 0xF0, 4, 3, 2, 1), PatBlt{1, 2, 3, 4, ROP3PatCopy}},
		{FuncBitBlt, words(0x20, 0xCC, 6, 5, 4, 3, 2, 1, bitmap), BitBlt{1, 2, 3, 4, 5, 6, ROP3SrcCopy, &bitmap16}},
		{FuncStretchBlt, words(0x20, 0xCC, 8, 7, 6, 5, 4, 3, 2, 1, bitmap), StretchBlt{1, 2, 3, 4, 5, 6, 7, 8, ROP3SrcCopy, &bitmap16}},
		{FuncDIBBitBlt, words(0x20, 0xCC, 6, 5, 4, 3, 2, 1, dib), DIBBitBlt{1, 2, 3, 4, 5, 6, ROP3SrcCopy, dib}},
		{FuncDIBStretchBlt, words(0x20, 0xCC, 8, 7, 6, 5, 4, 3, 2, 1, dib), DIBStretchBlt{1, 2, 3, 4, 5, 6, 7, 8, ROP3SrcCopy, dib}},
		{FuncStretchDIB, words(0x20, 0xCC, 1, 8, 7, 6, 5, 4, 3, 2, 1, dib), StretchDIB{1, 2, 3, 4, 5, 6, 7, 8, DIBPalColors, ROP3SrcCopy, dib}},
		{FuncSetDIBToDev, words(0, 8, 7, 6, 5, 4, 3, 2, 1, dib), SetDIBToDev{1, 2, 3, 4, 5, 6, 7, 8, DIBRGBColors, dib}},

		{FuncCreateBrushIndirect, words(2, 0x2211, 0x33, 4), CreateBrushIndirect{BrushHatched, 0x332211, HatchCross}},
		{FuncCreatePatternBrush, words(bitmap[:10], make([]byte, 22), bitmap[10:]), CreatePatternBrush{bitmap16}},
		{FuncDIBCreatePatternBrush, words(3, 0, dib), DIBCreatePatternBrush{BrushPattern, DIBRGBColors, dib}},
		{FuncCreatePenIndirect, words(1, 5, 0, 0x2211, 0x33), CreatePenIndirect{PenDash, 5, 0x332211}},
		{FuncCreatePalette, words(0x300, 1, []byte{1, 2, 3, 4}), CreatePalette{Palette{0x300, []PaletteEntry{{1, 2, 3, PaletteNoCollapse}}}}},
		{FuncCreateRegion, words(0, 6, 0, 0, 50, 2, 4, 1, 2, 3, 4, 2, 5, 6, 7, 8, 2, 4, 9, 10, 11, 12, 13, 14, 4), CreateRegion{Region{bounds, []Scan{{5, 6, []Span{{7, 8}}}, {9, 10, []Span{{11, 12}, {13, 14}}}}}}},
		{FuncDeleteObject, words(1), DeleteObject{1}},
		{FuncSelectObject, words(1), SelectObject{1}},
		{FuncSelectPalette, words(1), SelectPalette{1}},
		{FuncSelectClipRegion, words(1), SelectClipRegion{1}},

		{FuncSaveDC, nil, SaveDC{}},
		{FuncRestoreDC, words(-1), RestoreDC{-1}},
		{FuncSetBkColor, words(0x2211, 0x33), SetBkColor{0x332211}},
		{FuncSetLayout, words(1, 0), SetLayout{LayoutRTL}},
		{FuncSetMapMode, words(8), SetMapMode{MapAnisotropic}},
		{FuncSetMapperFlags, words(1, 2), SetMapperFlags{0x20001}},
		{FuncSetPolyFillMode, words(1), SetPolyFillMode{PolyFillAlternate}},
		{FuncSetRelAbs, words(1), SetRelAbs{1}},
		{FuncSetRelAbs, nil, SetRelAbs{}},
		{FuncSetROP2, words(13), SetROP2{ROP2CopyPen}},
		{FuncSetStretchBltMode, words(3), SetStretchBltMode{StretchColorOnColor}},
		{FuncSetTextAlign, words(0x18), SetTextAlign{TextAlignBaseline}},
		{FuncSetTextCharExtra, words(-1), SetTextCharExtra{-1}},
		{FuncSetTextColor, words(0x2211, 0x33), SetTextColor{0x332211}},
		{FuncSetTextJustification, words(3, 9), SetTextJustification{Count: 3, Extra: 9}},
		{FuncMoveTo, words(2, 1), MoveTo{Point{1, 2}}},
		{FuncSetWindowOrg, words(2, 1), SetWindowOrg{Point{1, 2}}},
		{FuncSetWindowExt, words(2, 1), SetWindowExt{Width: 1, Height: 2}},
		{FuncSetViewportOrg, words(2, 1), SetViewportOrg{Point{1, 2}}},
		{FuncSetViewportExt, words(2, 1), SetViewportExt{Width: 1, Height: 2}},
		{FuncOffsetWindowOrg, words(2, 1), OffsetWindowOrg{X: 1, Y: 2}},
		{FuncOffsetViewportOrg, words(2, 1), OffsetViewportOrg{X: 1, Y: 2}},
		{FuncScaleWindowExt, words(4, 3, 2, 1), ScaleWindowExt{XNum: 1, XDenom: 2, YNum: 3, YDenom: 4}},
		{FuncScaleViewportExt, words(4, 3, 2, 1), ScaleViewportExt{XNum: 1, XDenom: 2, YNum: 3, YDenom: 4}},
		{FuncExcludeClipRect, reversed, ExcludeClipRect{bounds}},
		{FuncIntersectClipRect, reversed, IntersectClipRect{bounds}},
		{FuncOffsetClipRgn, words(2, 1), OffsetClipRgn{X: 1, Y: 2}},
		{FuncRealizePalette, nil, RealizePalette{}},
		{FuncResizePalette, words(3), ResizePalette{3}},
		{FuncSetPalEntries, words(5, 1, []byte{1, 2, 3, 0}), SetPalEntries{Palette{5, []PaletteEntry{{1, 2, 3, 0}}}}},
		{FuncAnimatePalette, words(5, 1, []byte{1, 2, 3, 0}), AnimatePalette{Palette{5, []PaletteEntry{{1, 2, 3, 0}}}}},
		{FuncEscape, words(15, 3, []byte("abc\x00")), Escape{EscapeEnhancedMetafile, []byte("abc")}},
		{FuncCreateFontIndirect, words(fontBytes, make([]byte, 30)), CreateFontIndirect{font}},
		{FuncSetBkMode, words(2), SetBkMode{BkOpaque}},
		{FuncPolygon, words(2, 1, 2, 3, 4), Polygon{[]Point{{1, 2}, {3, 4}}}},
		{FuncBitBlt, words(0x21, 0xF0, 6, 5, 0, 4, 3, 2, 1), BitBlt{1, 2, 3, 4, 5, 6, ROP3PatCopy, nil}},
		{FuncStretchBlt, words(0x21, 0xF0, 8, 7, 6, 5, 0, 4, 3, 2, 1), StretchBlt{1, 2, 3, 4, 5, 6, 7, 8, ROP3PatCopy, nil}},
		{FuncDIBBitBlt, words(0x21, 0xF0, 6, 5, 0, 4, 3, 2, 1), DIBBitBlt{1, 2, 3, 4, 5, 6, ROP3PatCopy, nil}},
		{FuncDIBStretchBlt, words(0x21, 0xF0, 8, 7, 6, 5, 0, 4, 3, 2, 1), DIBStretchBlt{1, 2, 3, 4, 5, 6, 7, 8, ROP3PatCopy, nil}},
	}
	loose = []recordTest{
		{FuncPolygon, words(2, 1, 2, 3, 4, 99), Polygon{[]Point{{1, 2}, {3, 4}}}},
		{FuncBitBlt, words(0x21, 0xF0, 6, 5, 99, 4, 3, 2, 1), BitBlt{1, 2, 3, 4, 5, 6, ROP3PatCopy, nil}},
		{FuncStretchBlt, words(0x21, 0xF0, 8, 7, 6, 5, 99, 4, 3, 2, 1), StretchBlt{1, 2, 3, 4, 5, 6, 7, 8, ROP3PatCopy, nil}},
		{FuncDIBBitBlt, words(0x21, 0xF0, 6, 5, 99, 4, 3, 2, 1), DIBBitBlt{1, 2, 3, 4, 5, 6, ROP3PatCopy, nil}},
		{FuncDIBStretchBlt, words(0x21, 0xF0, 8, 7, 6, 5, 99, 4, 3, 2, 1), DIBStretchBlt{1, 2, 3, 4, 5, 6, 7, 8, ROP3PatCopy, nil}},
		{FuncCreateFontIndirect, fontBytes, CreateFontIndirect{font}},
		{FuncCreateFontIndirect, words(fontBytes, []byte("\x00junk!")), CreateFontIndirect{font}},
		{FuncSetBkMode, words(2, 0), SetBkMode{BkOpaque}},
	}
	return exact, loose
}

func TestDecodeRecord(t *testing.T) {
	exact, loose := recordTests()
	covered := map[Function]bool{FuncEOF: true}
	for _, tt := range slices.Concat(exact, loose) {
		covered[tt.fn] = true
		t.Run(tt.fn.String(), func(t *testing.T) {
			f, err := Parse(bytes.NewReader(metafile(record(tt.fn, tt.body))))
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Warnings) != 0 {
				t.Errorf("warnings: %v", f.Warnings)
			}
			if len(f.Records) != 1 || !reflect.DeepEqual(f.Records[0], tt.want) {
				t.Errorf("got  %#v\nwant %#v", f.Records, tt.want)
			}
			if got := tt.want.Function(); got != tt.fn {
				t.Errorf("Function() = %v, want %v", got, tt.fn)
			}
		})
	}
	for fn := range functionNames {
		if !covered[fn] {
			t.Errorf("no test for %v", fn)
		}
	}
}

func TestFunctionLowBytesUnique(t *testing.T) {
	if got, want := len(functionByLowByte), len(functionNames)-1; got != want {
		t.Errorf("%d low bytes for %d functions", got, want)
	}
}

func TestFunctionHighByteIgnored(t *testing.T) {
	f, err := Parse(bytes.NewReader(metafile(record(0x7F1B, words(4, 3, 2, 1)))))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Rectangle{Rect{1, 2, 3, 4}}); f.Records[0] != want {
		t.Errorf("got %#v, want %#v", f.Records[0], want)
	}
}

func TestInvalidContents(t *testing.T) {
	tests := map[string]struct {
		fn       Function
		body     []byte
		warnings int
	}{
		"short rectangle":     {FuncRectangle, words(1, 2), 1},
		"polygon count":       {FuncPolygon, words(0xFFFF, 1, 2), 1},
		"polypolygon count":   {FuncPolyPolygon, words(0xFFFF, 1, 2), 1},
		"polypolygon points":  {FuncPolyPolygon, words(2, 1, 9, 1, 2), 1},
		"palette count":       {FuncCreatePalette, words(0x300, 0xFFFF, 0, 0, 0), 1},
		"text length":         {FuncTextOut, words(9, 1, 2), 1},
		"escape length":       {FuncEscape, words(15, 9, 1), 1},
		"region scan count":   {FuncCreateRegion, words(0, 6, 0, 0, 0, 9, 4, 1, 2, 3, 4), 1},
		"region odd endpoint": {FuncCreateRegion, words(0, 6, 0, 0, 0, 1, 1, 1, 2, 3, 4, 1, 5, 6, 7, 1), 1},
		"unknown function":    {0x0999, words(1, 2), 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := Parse(bytes.NewReader(metafile(record(tt.fn, tt.body), record(FuncSaveDC, nil))))
			if err != nil {
				t.Fatal(err)
			}
			want := []Record{RawRecord{tt.fn, tt.body}, SaveDC{}}
			if !reflect.DeepEqual(f.Records, want) {
				t.Errorf("got %#v, want %#v", f.Records, want)
			}
			if len(f.Warnings) != tt.warnings {
				t.Errorf("got warnings %v, want %d", f.Warnings, tt.warnings)
			}
		})
	}
}

func TestPlaceable(t *testing.T) {
	data := placeable(metafile())
	f, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Warnings) != 0 {
		t.Errorf("warnings: %v", f.Warnings)
	}
	if want := (Rect{-10, -20, 1430, 700}); f.Placeable.Bounds != want || f.Placeable.Inch != 1440 {
		t.Errorf("got %+v", f.Placeable)
	}

	data[20] ^= 1
	f, err = Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Warnings) != 1 || !strings.Contains(f.Warnings[0].String(), "checksum") {
		t.Errorf("got warnings %v, want a checksum warning", f.Warnings)
	}
}

func TestFileWarnings(t *testing.T) {
	good := metafile(record(FuncSaveDC, nil))
	wrongSize := slices.Clone(good)
	wrongSize[6]++
	tests := map[string]struct {
		data []byte
		want string
	}{
		"size":     {wrongSize, "header size"},
		"trailing": {append(slices.Clone(good), 0), "data after"},
		"no EOF":   {good[:len(good)-recordHeader], "missing EOF"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := Parse(bytes.NewReader(tt.data))
			if err != nil {
				t.Fatal(err)
			}
			if len(f.Records) != 1 {
				t.Errorf("got %d records, want 1", len(f.Records))
			}
			if len(f.Warnings) != 1 || !strings.Contains(f.Warnings[0].String(), tt.want) {
				t.Errorf("got warnings %v, want %q", f.Warnings, tt.want)
			}
		})
	}
}

func TestWarningLimit(t *testing.T) {
	bad := bytes.Repeat(record(FuncRectangle, nil), maxWarnings+5)
	f, err := Parse(bytes.NewReader(metafile(bad)))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Records) != maxWarnings+5 {
		t.Errorf("got %d records", len(f.Records))
	}
	if len(f.Warnings) != maxWarnings+1 || !strings.Contains(f.Warnings[maxWarnings].String(), "too many") {
		t.Errorf("got %d warnings, ending with %v", len(f.Warnings), f.Warnings[len(f.Warnings)-1])
	}
}

func TestParseErrors(t *testing.T) {
	good := metafile(record(FuncSaveDC, nil), record(FuncRectangle, words(4, 3, 2, 1)))
	huge := slices.Concat(good[:headerSize], []byte{0xFF, 0xFF, 0xFF, 0xFF, 0x1B, 0x04, 1, 2})
	tests := map[string]struct {
		data    []byte
		want    error
		records int // -1 when no File is returned
	}{
		"empty":            {nil, ErrFormat, -1},
		"not a metafile":   {[]byte("this is not a metafile, only text"), ErrFormat, -1},
		"short header":     {good[:10], ErrFormat, -1},
		"short placeable":  {placeable(nil)[:12], ErrFormat, -1},
		"no header":        {placeable(nil), ErrFormat, -1},
		"in record header": {good[:headerSize+recordHeader+3], io.ErrUnexpectedEOF, 1},
		"in record":        {good[:headerSize+2*recordHeader+4], io.ErrUnexpectedEOF, 1},
		"huge record":      {huge, io.ErrUnexpectedEOF, 0},
		"zero size":        {slices.Concat(good[:headerSize], words(0, 0, 0x1E)), ErrRecordSize, 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := Parse(bytes.NewReader(tt.data))
			if !errors.Is(err, tt.want) {
				t.Fatalf("got error %v, want %v", err, tt.want)
			}
			if tt.records < 0 {
				if f != nil {
					t.Errorf("got %+v, want nil", f)
				}
			} else if f == nil || len(f.Records) != tt.records {
				t.Errorf("got %+v, want %d records", f, tt.records)
			}
		})
	}
}

func TestReaderErrorRepeats(t *testing.T) {
	r, err := NewReader(bytes.NewReader(metafile()))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := r.Next(); !errors.Is(err, io.EOF) {
			t.Errorf("got %v, want EOF", err)
		}
	}
}

func TestDIBHeader(t *testing.T) {
	core := DIB(words(12, 0, 8, 0xFFFF, 1, 4))
	if h, err := core.Header(); err != nil || h != (DIBHeader{Size: 12, Width: 8, Height: 0xFFFF, Planes: 1, BitCount: 4}) {
		t.Errorf("core: got %+v, %v", h, err)
	}
	info := DIB(words(40, 0, 8, 0, -2, -1, 1, 8, 1, 0, 6, 0, 7, 0, 8, 0, 9, 0, 10, 0))
	want := DIBHeader{40, 8, -2, 1, 8, CompressionRLE8, 6, 7, 8, 9, 10}
	if h, err := info.Header(); err != nil || h != want {
		t.Errorf("info: got %+v, %v", h, err)
	}
	for _, d := range []DIB{nil, info[:2], info[:39], words(20, 0, make([]byte, 40))} {
		if _, err := d.Header(); err == nil {
			t.Errorf("no error for % x", []byte(d))
		}
	}
}

func TestROP2(t *testing.T) {
	const pen, dst = 0b1100, 0b1010
	for op, want := range map[ROP2]uint8{
		ROP2Black:       0,
		ROP2NotMergePen: 0b0001,
		ROP2MaskNotPen:  0b0010,
		ROP2NotCopyPen:  0b0011,
		ROP2MaskPenNot:  0b0100,
		ROP2Not:         0b0101,
		ROP2XorPen:      0b0110,
		ROP2NotMaskPen:  0b0111,
		ROP2MaskPen:     0b1000,
		ROP2NotXorPen:   0b1001,
		ROP2Nop:         0b1010,
		ROP2MergeNotPen: 0b1011,
		ROP2CopyPen:     0b1100,
		ROP2MergePenNot: 0b1101,
		ROP2MergePen:    0b1110,
		ROP2White:       0b1111,
		0:               0b1100,
	} {
		if got := op.Apply(pen, dst) & 0xF; got != want {
			t.Errorf("%v: got %04b, want %04b", op, got, want)
		}
	}
}

func TestROP3(t *testing.T) {
	const p, s, d = 0xF0, 0xCC, 0xAA
	// With these operands, every operation gives its own number.
	for i := range uint32(256) {
		if got := ROP3(i<<16).Apply(p, s, d); uint32(got) != i {
			t.Errorf("got %#x, want %#x", got, i)
		}
	}
}

func TestStrings(t *testing.T) {
	tests := []struct {
		got  interface{ String() string }
		want string
	}{
		{FuncPolygon, "META_POLYGON"},
		{Function(0x999), "Function(0x999)"},
		{ColorRef(0x332211), "#112233"},
		{ColorRef(0x01000005), "palette(5)"},
		{ColorRef(0x02332211), "palette(#112233)"},
		{PenDash | PenEndCapFlat | PenJoinMiter, "PS_DASH|PS_ENDCAP_FLAT|PS_JOIN_MITER"},
		{PenStyle(0xF), "PenStyle(0xf)"},
		{TextAlign(0), "TA_LEFT|TA_TOP"},
		{TextAlignCenter | TextAlignBaseline | TextAlignUpdateCP, "TA_CENTER|TA_BASELINE|TA_UPDATECP"},
		{TextOptions(0), "0x0"},
		{TextOpaque | 0x4000, "ETO_OPAQUE|0x4000"},
		{ROP3SrcCopy, "SRCCOPY"},
		{ROP3PatPaint, "PATPAINT"},
		{ROP3(0x000A0329), "DPNA"},
		{Text("caf\xe9"), "café"},
	}
	for _, tt := range tests {
		if got := tt.got.String(); got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

// TestSamples parses every metafile below the directory in WMF_SAMPLES.
func TestSamples(t *testing.T) {
	dir := os.Getenv("WMF_SAMPLES")
	if dir == "" {
		t.Skip("WMF_SAMPLES is not set")
	}
	var parsed int
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := Parse(bytes.NewReader(data))
		if errors.Is(err, ErrFormat) {
			return nil
		}
		parsed++
		if err != nil {
			t.Errorf("%s: %v", path, err)
			return nil
		}
		for _, w := range f.Warnings {
			t.Logf("%s: %v", path, w)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if parsed == 0 {
		t.Error("no metafiles found")
	}
	t.Logf("parsed %d files", parsed)
}

func FuzzParse(f *testing.F) {
	f.Add(placeable(metafile(record(FuncPolygon, words(2, 1, 2, 3, 4)))))
	f.Add(metafile(record(FuncPolyPolygon, words(2, 1, 1, 1, 2, 3, 4)), record(FuncEscape, words(15, 2, 0))))
	f.Add(metafile(record(FuncCreateRegion, words(0, 6, 0, 0, 0, 1, 2, 1, 2, 3, 4, 2, 5, 6, 7, 8, 2))))
	f.Add(metafile(record(FuncStretchDIB, words(0x20, 0xCC, 0, 8, 7, 6, 5, 4, 3, 2, 1, 12, 0, 8, 2, 1, 1, 0))))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := Parse(bytes.NewReader(data))
		if m == nil && err == nil {
			t.Fatal("no file and no error")
		}
		if m == nil {
			return
		}
		checkRoundTrip(t, m)
		for _, r := range m.Records {
			if r, ok := r.(StretchDIB); ok {
				_, _ = r.DIB.Header() // only checking for panics
			}
		}
	})
}
