package wmf

// Record is one entry in a metafile. The concrete types are the record structs
// in this package, held by value.
type Record interface {
	// Function returns the record type.
	Function() Function
}

// RawRecord is a record that is unknown or has invalid contents. A raw record
// that creates an object still takes a slot in the object table.
type RawRecord struct {
	Func   Function
	Params []byte
}

// Drawing records.
type (
	// Arc draws part of an ellipse, counterclockwise from Start to End.
	Arc struct {
		Bounds     Rect
		Start, End Point
	}
	// Chord draws an arc closed by a straight line.
	Chord struct {
		Bounds     Rect
		Start, End Point
	}
	// Pie draws an arc closed by lines to the center.
	Pie struct {
		Bounds     Rect
		Start, End Point
	}
	Ellipse   struct{ Bounds Rect }
	Rectangle struct{ Bounds Rect }
	// RoundRect draws a rectangle with corners that are quarters of an ellipse.
	RoundRect struct {
		Bounds        Rect
		Width, Height int16 // of the ellipse
	}
	LineTo   struct{ Point Point }
	Polyline struct{ Points []Point }
	Polygon  struct{ Points []Point }
	// PolyPolygon draws polygons that are filled together.
	PolyPolygon struct{ Polygons [][]Point }
	SetPixel    struct {
		Point Point
		Color ColorRef
	}
	// FloodFill fills up to a boundary of the given color.
	FloodFill struct {
		Point Point
		Color ColorRef
	}
	ExtFloodFill struct {
		Point Point
		Color ColorRef
		Mode  FloodFillMode
	}
	FillRegion struct {
		Region uint16
		Brush  uint16
	}
	FrameRegion struct {
		Region        uint16
		Brush         uint16
		Width, Height int16
	}
	InvertRegion struct{ Region uint16 }
	PaintRegion  struct{ Region uint16 }
	TextOut      struct {
		Point Point
		Text  Text
	}
	ExtTextOut struct {
		Point   Point
		Options TextOptions
		Rect    Rect // set when Options has TextOpaque or TextClipped
		Text    Text
		// Dx holds the distance from each character to the next. It may be
		// empty, and may be shorter than Text in malformed files.
		Dx []int16
	}
)

// Bitmap records.
type (
	// PatBlt fills a rectangle using the selected brush.
	PatBlt struct {
		X, Y, Width, Height int16
		ROP                 ROP3
	}
	BitBlt struct {
		X, Y, Width, Height int16
		SrcX, SrcY          int16
		ROP                 ROP3
		Bitmap              *Bitmap16 // nil when the record has no source
	}
	StretchBlt struct {
		X, Y, Width, Height             int16
		SrcX, SrcY, SrcWidth, SrcHeight int16
		ROP                             ROP3
		Bitmap                          *Bitmap16 // nil when the record has no source
	}
	DIBBitBlt struct {
		X, Y, Width, Height int16
		SrcX, SrcY          int16
		ROP                 ROP3
		DIB                 DIB // nil when the record has no source
	}
	DIBStretchBlt struct {
		X, Y, Width, Height             int16
		SrcX, SrcY, SrcWidth, SrcHeight int16
		ROP                             ROP3
		DIB                             DIB // nil when the record has no source
	}
	StretchDIB struct {
		X, Y, Width, Height             int16
		SrcX, SrcY, SrcWidth, SrcHeight int16
		Usage                           ColorUsage
		ROP                             ROP3
		DIB                             DIB
	}
	// SetDIBToDev copies rows of a bitmap without resizing.
	SetDIBToDev struct {
		X, Y                 int16
		Width, Height        uint16
		SrcX, SrcY           uint16
		StartScan, ScanCount uint16
		Usage                ColorUsage
		DIB                  DIB
	}
)

// Object records. Records that create an object store it in the lowest free slot
// of the object table. Other records refer to objects by slot.
type (
	CreateBrushIndirect struct {
		Style BrushStyle
		Color ColorRef
		Hatch HatchStyle // used by BrushHatched
	}
	CreatePatternBrush    struct{ Bitmap Bitmap16 }
	DIBCreatePatternBrush struct {
		Style BrushStyle
		Usage ColorUsage
		DIB   DIB
	}
	CreatePenIndirect struct {
		Style PenStyle
		Width int16 // 0 means one device pixel
		Color ColorRef
	}
	CreateFontIndirect struct{ Font LogFont }
	CreatePalette      struct{ Palette Palette }
	CreateRegion       struct{ Region Region }
	DeleteObject       struct{ Object uint16 }
	SelectObject       struct{ Object uint16 }
	SelectPalette      struct{ Palette uint16 }
	SelectClipRegion   struct{ Region uint16 }
)

// State records.
type (
	SaveDC struct{}
	// RestoreDC restores a saved state. A negative value is relative to the
	// most recent one.
	RestoreDC         struct{ Saved int16 }
	SetBkColor        struct{ Color ColorRef }
	SetBkMode         struct{ Mode BkMode }
	SetLayout         struct{ Layout Layout }
	SetMapMode        struct{ Mode MapMode }
	SetMapperFlags    struct{ Flags uint32 }
	SetPolyFillMode   struct{ Mode PolyFillMode }
	SetRelAbs         struct{ Mode uint16 }
	SetROP2           struct{ Mode ROP2 }
	SetStretchBltMode struct{ Mode StretchMode }

	SetTextAlign     struct{ Align TextAlign }
	SetTextCharExtra struct{ Extra int16 }
	SetTextColor     struct{ Color ColorRef }
	// SetTextJustification spreads Extra logical units over Count spaces.
	SetTextJustification struct {
		Count uint16
		Extra int16
	}

	MoveTo            struct{ Point Point }
	SetWindowOrg      struct{ Point Point }
	SetWindowExt      struct{ Width, Height int16 }
	SetViewportOrg    struct{ Point Point }
	SetViewportExt    struct{ Width, Height int16 }
	OffsetWindowOrg   struct{ X, Y int16 }
	OffsetViewportOrg struct{ X, Y int16 }
	// ScaleWindowExt multiplies the window size by XNum/XDenom and YNum/YDenom.
	ScaleWindowExt struct{ XNum, XDenom, YNum, YDenom int16 }
	// ScaleViewportExt multiplies the viewport size by XNum/XDenom and
	// YNum/YDenom.
	ScaleViewportExt struct{ XNum, XDenom, YNum, YDenom int16 }

	ExcludeClipRect   struct{ Rect Rect }
	IntersectClipRect struct{ Rect Rect }
	OffsetClipRgn     struct{ X, Y int16 }

	RealizePalette struct{}
	ResizePalette  struct{ Entries uint16 }
	SetPalEntries  struct{ Palette Palette }
	AnimatePalette struct{ Palette Palette }
)

// Escape holds data for a printer driver, or a comment.
type Escape struct {
	Escape EscapeFunction
	Data   []byte
}

// Function implements [Record].
func (RealizePalette) Function() Function { return FuncRealizePalette }

// Function implements [Record].
func (SetPalEntries) Function() Function { return FuncSetPalEntries }

// Function implements [Record].
func (SetBkMode) Function() Function { return FuncSetBkMode }

// Function implements [Record].
func (SetMapMode) Function() Function { return FuncSetMapMode }

// Function implements [Record].
func (SetROP2) Function() Function { return FuncSetROP2 }

// Function implements [Record].
func (SetRelAbs) Function() Function { return FuncSetRelAbs }

// Function implements [Record].
func (SetPolyFillMode) Function() Function { return FuncSetPolyFillMode }

// Function implements [Record].
func (SetStretchBltMode) Function() Function { return FuncSetStretchBltMode }

// Function implements [Record].
func (SetTextCharExtra) Function() Function { return FuncSetTextCharExtra }

// Function implements [Record].
func (RestoreDC) Function() Function { return FuncRestoreDC }

// Function implements [Record].
func (ResizePalette) Function() Function { return FuncResizePalette }

// Function implements [Record].
func (DIBCreatePatternBrush) Function() Function { return FuncDIBCreatePatternBrush }

// Function implements [Record].
func (SetLayout) Function() Function { return FuncSetLayout }

// Function implements [Record].
func (SetBkColor) Function() Function { return FuncSetBkColor }

// Function implements [Record].
func (SetTextColor) Function() Function { return FuncSetTextColor }

// Function implements [Record].
func (OffsetViewportOrg) Function() Function { return FuncOffsetViewportOrg }

// Function implements [Record].
func (LineTo) Function() Function { return FuncLineTo }

// Function implements [Record].
func (MoveTo) Function() Function { return FuncMoveTo }

// Function implements [Record].
func (OffsetClipRgn) Function() Function { return FuncOffsetClipRgn }

// Function implements [Record].
func (FillRegion) Function() Function { return FuncFillRegion }

// Function implements [Record].
func (SetMapperFlags) Function() Function { return FuncSetMapperFlags }

// Function implements [Record].
func (SelectPalette) Function() Function { return FuncSelectPalette }

// Function implements [Record].
func (Polygon) Function() Function { return FuncPolygon }

// Function implements [Record].
func (Polyline) Function() Function { return FuncPolyline }

// Function implements [Record].
func (SetTextJustification) Function() Function { return FuncSetTextJustification }

// Function implements [Record].
func (SetWindowOrg) Function() Function { return FuncSetWindowOrg }

// Function implements [Record].
func (SetWindowExt) Function() Function { return FuncSetWindowExt }

// Function implements [Record].
func (SetViewportOrg) Function() Function { return FuncSetViewportOrg }

// Function implements [Record].
func (SetViewportExt) Function() Function { return FuncSetViewportExt }

// Function implements [Record].
func (OffsetWindowOrg) Function() Function { return FuncOffsetWindowOrg }

// Function implements [Record].
func (ScaleWindowExt) Function() Function { return FuncScaleWindowExt }

// Function implements [Record].
func (ScaleViewportExt) Function() Function { return FuncScaleViewportExt }

// Function implements [Record].
func (ExcludeClipRect) Function() Function { return FuncExcludeClipRect }

// Function implements [Record].
func (IntersectClipRect) Function() Function { return FuncIntersectClipRect }

// Function implements [Record].
func (Ellipse) Function() Function { return FuncEllipse }

// Function implements [Record].
func (FloodFill) Function() Function { return FuncFloodFill }

// Function implements [Record].
func (FrameRegion) Function() Function { return FuncFrameRegion }

// Function implements [Record].
func (AnimatePalette) Function() Function { return FuncAnimatePalette }

// Function implements [Record].
func (TextOut) Function() Function { return FuncTextOut }

// Function implements [Record].
func (PolyPolygon) Function() Function { return FuncPolyPolygon }

// Function implements [Record].
func (ExtFloodFill) Function() Function { return FuncExtFloodFill }

// Function implements [Record].
func (Rectangle) Function() Function { return FuncRectangle }

// Function implements [Record].
func (SetPixel) Function() Function { return FuncSetPixel }

// Function implements [Record].
func (RoundRect) Function() Function { return FuncRoundRect }

// Function implements [Record].
func (PatBlt) Function() Function { return FuncPatBlt }

// Function implements [Record].
func (SaveDC) Function() Function { return FuncSaveDC }

// Function implements [Record].
func (Pie) Function() Function { return FuncPie }

// Function implements [Record].
func (StretchBlt) Function() Function { return FuncStretchBlt }

// Function implements [Record].
func (Escape) Function() Function { return FuncEscape }

// Function implements [Record].
func (InvertRegion) Function() Function { return FuncInvertRegion }

// Function implements [Record].
func (PaintRegion) Function() Function { return FuncPaintRegion }

// Function implements [Record].
func (SelectClipRegion) Function() Function { return FuncSelectClipRegion }

// Function implements [Record].
func (SelectObject) Function() Function { return FuncSelectObject }

// Function implements [Record].
func (SetTextAlign) Function() Function { return FuncSetTextAlign }

// Function implements [Record].
func (Arc) Function() Function { return FuncArc }

// Function implements [Record].
func (Chord) Function() Function { return FuncChord }

// Function implements [Record].
func (BitBlt) Function() Function { return FuncBitBlt }

// Function implements [Record].
func (ExtTextOut) Function() Function { return FuncExtTextOut }

// Function implements [Record].
func (SetDIBToDev) Function() Function { return FuncSetDIBToDev }

// Function implements [Record].
func (DIBBitBlt) Function() Function { return FuncDIBBitBlt }

// Function implements [Record].
func (DIBStretchBlt) Function() Function { return FuncDIBStretchBlt }

// Function implements [Record].
func (StretchDIB) Function() Function { return FuncStretchDIB }

// Function implements [Record].
func (DeleteObject) Function() Function { return FuncDeleteObject }

// Function implements [Record].
func (CreatePalette) Function() Function { return FuncCreatePalette }

// Function implements [Record].
func (CreatePatternBrush) Function() Function { return FuncCreatePatternBrush }

// Function implements [Record].
func (CreatePenIndirect) Function() Function { return FuncCreatePenIndirect }

// Function implements [Record].
func (CreateFontIndirect) Function() Function { return FuncCreateFontIndirect }

// Function implements [Record].
func (CreateBrushIndirect) Function() Function { return FuncCreateBrushIndirect }

// Function implements [Record].
func (CreateRegion) Function() Function { return FuncCreateRegion }

// Function implements [Record].
func (r RawRecord) Function() Function { return r.Func }

// CreatesObject reports whether a record of this type takes a slot in the object
// table. Only the low byte identifies the type. The values from 0xF7 up include
// obsolete functions that are not in the specification.
func (f Function) CreatesObject() bool {
	low := lowByte(f)
	return low == lowByte(FuncDIBCreatePatternBrush) || low >= lowByte(FuncCreatePalette)
}
