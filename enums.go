package wmf

// Function identifies the type of a record.
type Function uint16

const (
	FuncEOF                   Function = 0x0000
	FuncRealizePalette        Function = 0x0035
	FuncSetPalEntries         Function = 0x0037
	FuncSetBkMode             Function = 0x0102
	FuncSetMapMode            Function = 0x0103
	FuncSetROP2               Function = 0x0104
	FuncSetRelAbs             Function = 0x0105
	FuncSetPolyFillMode       Function = 0x0106
	FuncSetStretchBltMode     Function = 0x0107
	FuncSetTextCharExtra      Function = 0x0108
	FuncRestoreDC             Function = 0x0127
	FuncResizePalette         Function = 0x0139
	FuncDIBCreatePatternBrush Function = 0x0142
	FuncSetLayout             Function = 0x0149
	FuncSetBkColor            Function = 0x0201
	FuncSetTextColor          Function = 0x0209
	FuncOffsetViewportOrg     Function = 0x0211
	FuncLineTo                Function = 0x0213
	FuncMoveTo                Function = 0x0214
	FuncOffsetClipRgn         Function = 0x0220
	FuncFillRegion            Function = 0x0228
	FuncSetMapperFlags        Function = 0x0231
	FuncSelectPalette         Function = 0x0234
	FuncPolygon               Function = 0x0324
	FuncPolyline              Function = 0x0325
	FuncSetTextJustification  Function = 0x020a
	FuncSetWindowOrg          Function = 0x020b
	FuncSetWindowExt          Function = 0x020c
	FuncSetViewportOrg        Function = 0x020d
	FuncSetViewportExt        Function = 0x020e
	FuncOffsetWindowOrg       Function = 0x020f
	FuncScaleWindowExt        Function = 0x0410
	FuncScaleViewportExt      Function = 0x0412
	FuncExcludeClipRect       Function = 0x0415
	FuncIntersectClipRect     Function = 0x0416
	FuncEllipse               Function = 0x0418
	FuncFloodFill             Function = 0x0419
	FuncFrameRegion           Function = 0x0429
	FuncAnimatePalette        Function = 0x0436
	FuncTextOut               Function = 0x0521
	FuncPolyPolygon           Function = 0x0538
	FuncExtFloodFill          Function = 0x0548
	FuncRectangle             Function = 0x041b
	FuncSetPixel              Function = 0x041f
	FuncRoundRect             Function = 0x061c
	FuncPatBlt                Function = 0x061d
	FuncSaveDC                Function = 0x001e
	FuncPie                   Function = 0x081a
	FuncStretchBlt            Function = 0x0b23
	FuncEscape                Function = 0x0626
	FuncInvertRegion          Function = 0x012a
	FuncPaintRegion           Function = 0x012b
	FuncSelectClipRegion      Function = 0x012c
	FuncSelectObject          Function = 0x012d
	FuncSetTextAlign          Function = 0x012e
	FuncArc                   Function = 0x0817
	FuncChord                 Function = 0x0830
	FuncBitBlt                Function = 0x0922
	FuncExtTextOut            Function = 0x0a32
	FuncSetDIBToDev           Function = 0x0d33
	FuncDIBBitBlt             Function = 0x0940
	FuncDIBStretchBlt         Function = 0x0b41
	FuncStretchDIB            Function = 0x0f43
	FuncDeleteObject          Function = 0x01f0
	FuncCreatePalette         Function = 0x00f7
	FuncCreatePatternBrush    Function = 0x01f9
	FuncCreatePenIndirect     Function = 0x02fa
	FuncCreateFontIndirect    Function = 0x02fb
	FuncCreateBrushIndirect   Function = 0x02fc
	FuncCreateRegion          Function = 0x06ff
)

var functionNames = map[Function]string{
	FuncEOF:                   "META_EOF",
	FuncRealizePalette:        "META_REALIZEPALETTE",
	FuncSetPalEntries:         "META_SETPALENTRIES",
	FuncSetBkMode:             "META_SETBKMODE",
	FuncSetMapMode:            "META_SETMAPMODE",
	FuncSetROP2:               "META_SETROP2",
	FuncSetRelAbs:             "META_SETRELABS",
	FuncSetPolyFillMode:       "META_SETPOLYFILLMODE",
	FuncSetStretchBltMode:     "META_SETSTRETCHBLTMODE",
	FuncSetTextCharExtra:      "META_SETTEXTCHAREXTRA",
	FuncRestoreDC:             "META_RESTOREDC",
	FuncResizePalette:         "META_RESIZEPALETTE",
	FuncDIBCreatePatternBrush: "META_DIBCREATEPATTERNBRUSH",
	FuncSetLayout:             "META_SETLAYOUT",
	FuncSetBkColor:            "META_SETBKCOLOR",
	FuncSetTextColor:          "META_SETTEXTCOLOR",
	FuncOffsetViewportOrg:     "META_OFFSETVIEWPORTORG",
	FuncLineTo:                "META_LINETO",
	FuncMoveTo:                "META_MOVETO",
	FuncOffsetClipRgn:         "META_OFFSETCLIPRGN",
	FuncFillRegion:            "META_FILLREGION",
	FuncSetMapperFlags:        "META_SETMAPPERFLAGS",
	FuncSelectPalette:         "META_SELECTPALETTE",
	FuncPolygon:               "META_POLYGON",
	FuncPolyline:              "META_POLYLINE",
	FuncSetTextJustification:  "META_SETTEXTJUSTIFICATION",
	FuncSetWindowOrg:          "META_SETWINDOWORG",
	FuncSetWindowExt:          "META_SETWINDOWEXT",
	FuncSetViewportOrg:        "META_SETVIEWPORTORG",
	FuncSetViewportExt:        "META_SETVIEWPORTEXT",
	FuncOffsetWindowOrg:       "META_OFFSETWINDOWORG",
	FuncScaleWindowExt:        "META_SCALEWINDOWEXT",
	FuncScaleViewportExt:      "META_SCALEVIEWPORTEXT",
	FuncExcludeClipRect:       "META_EXCLUDECLIPRECT",
	FuncIntersectClipRect:     "META_INTERSECTCLIPRECT",
	FuncEllipse:               "META_ELLIPSE",
	FuncFloodFill:             "META_FLOODFILL",
	FuncFrameRegion:           "META_FRAMEREGION",
	FuncAnimatePalette:        "META_ANIMATEPALETTE",
	FuncTextOut:               "META_TEXTOUT",
	FuncPolyPolygon:           "META_POLYPOLYGON",
	FuncExtFloodFill:          "META_EXTFLOODFILL",
	FuncRectangle:             "META_RECTANGLE",
	FuncSetPixel:              "META_SETPIXEL",
	FuncRoundRect:             "META_ROUNDRECT",
	FuncPatBlt:                "META_PATBLT",
	FuncSaveDC:                "META_SAVEDC",
	FuncPie:                   "META_PIE",
	FuncStretchBlt:            "META_STRETCHBLT",
	FuncEscape:                "META_ESCAPE",
	FuncInvertRegion:          "META_INVERTREGION",
	FuncPaintRegion:           "META_PAINTREGION",
	FuncSelectClipRegion:      "META_SELECTCLIPREGION",
	FuncSelectObject:          "META_SELECTOBJECT",
	FuncSetTextAlign:          "META_SETTEXTALIGN",
	FuncArc:                   "META_ARC",
	FuncChord:                 "META_CHORD",
	FuncBitBlt:                "META_BITBLT",
	FuncExtTextOut:            "META_EXTTEXTOUT",
	FuncSetDIBToDev:           "META_SETDIBTODEV",
	FuncDIBBitBlt:             "META_DIBBITBLT",
	FuncDIBStretchBlt:         "META_DIBSTRETCHBLT",
	FuncStretchDIB:            "META_STRETCHDIB",
	FuncDeleteObject:          "META_DELETEOBJECT",
	FuncCreatePalette:         "META_CREATEPALETTE",
	FuncCreatePatternBrush:    "META_CREATEPATTERNBRUSH",
	FuncCreatePenIndirect:     "META_CREATEPENINDIRECT",
	FuncCreateFontIndirect:    "META_CREATEFONTINDIRECT",
	FuncCreateBrushIndirect:   "META_CREATEBRUSHINDIRECT",
	FuncCreateRegion:          "META_CREATEREGION",
}

func (v Function) String() string { return enumString("Function", functionNames, v) }

// ROP2 is a binary raster operation combining the pen or brush with the destination.
type ROP2 uint16

const (
	ROP2Black       ROP2 = 0x0001
	ROP2NotMergePen ROP2 = 0x0002
	ROP2MaskNotPen  ROP2 = 0x0003
	ROP2NotCopyPen  ROP2 = 0x0004
	ROP2MaskPenNot  ROP2 = 0x0005
	ROP2Not         ROP2 = 0x0006
	ROP2XorPen      ROP2 = 0x0007
	ROP2NotMaskPen  ROP2 = 0x0008
	ROP2MaskPen     ROP2 = 0x0009
	ROP2NotXorPen   ROP2 = 0x000a
	ROP2Nop         ROP2 = 0x000b
	ROP2MergeNotPen ROP2 = 0x000c
	ROP2CopyPen     ROP2 = 0x000d
	ROP2MergePenNot ROP2 = 0x000e
	ROP2MergePen    ROP2 = 0x000f
	ROP2White       ROP2 = 0x0010
)

var rop2Names = map[ROP2]string{
	ROP2Black:       "R2_BLACK",
	ROP2NotMergePen: "R2_NOTMERGEPEN",
	ROP2MaskNotPen:  "R2_MASKNOTPEN",
	ROP2NotCopyPen:  "R2_NOTCOPYPEN",
	ROP2MaskPenNot:  "R2_MASKPENNOT",
	ROP2Not:         "R2_NOT",
	ROP2XorPen:      "R2_XORPEN",
	ROP2NotMaskPen:  "R2_NOTMASKPEN",
	ROP2MaskPen:     "R2_MASKPEN",
	ROP2NotXorPen:   "R2_NOTXORPEN",
	ROP2Nop:         "R2_NOP",
	ROP2MergeNotPen: "R2_MERGENOTPEN",
	ROP2CopyPen:     "R2_COPYPEN",
	ROP2MergePenNot: "R2_MERGEPENNOT",
	ROP2MergePen:    "R2_MERGEPEN",
	ROP2White:       "R2_WHITE",
}

func (v ROP2) String() string { return enumString("ROP2", rop2Names, v) }

// BrushStyle is the kind of a brush.
type BrushStyle uint16

const (
	BrushSolid         BrushStyle = 0x0000
	BrushNull          BrushStyle = 0x0001
	BrushHatched       BrushStyle = 0x0002
	BrushPattern       BrushStyle = 0x0003
	BrushIndexed       BrushStyle = 0x0004
	BrushDIBPattern    BrushStyle = 0x0005
	BrushDIBPatternPt  BrushStyle = 0x0006
	BrushPattern8x8    BrushStyle = 0x0007
	BrushDIBPattern8x8 BrushStyle = 0x0008
	BrushMonoPattern   BrushStyle = 0x0009
)

var brushStyleNames = map[BrushStyle]string{
	BrushSolid:         "BS_SOLID",
	BrushNull:          "BS_NULL",
	BrushHatched:       "BS_HATCHED",
	BrushPattern:       "BS_PATTERN",
	BrushIndexed:       "BS_INDEXED",
	BrushDIBPattern:    "BS_DIBPATTERN",
	BrushDIBPatternPt:  "BS_DIBPATTERNPT",
	BrushPattern8x8:    "BS_PATTERN8X8",
	BrushDIBPattern8x8: "BS_DIBPATTERN8X8",
	BrushMonoPattern:   "BS_MONOPATTERN",
}

func (v BrushStyle) String() string { return enumString("BrushStyle", brushStyleNames, v) }

// Charset selects the character encoding of text drawn with a font.
type Charset uint8

const (
	CharsetANSI        Charset = 0x00
	CharsetDefault     Charset = 0x01
	CharsetSymbol      Charset = 0x02
	CharsetMac         Charset = 0x4d
	CharsetShiftJIS    Charset = 0x80
	CharsetHangul      Charset = 0x81
	CharsetJohab       Charset = 0x82
	CharsetGB2312      Charset = 0x86
	CharsetChineseBig5 Charset = 0x88
	CharsetGreek       Charset = 0xa1
	CharsetTurkish     Charset = 0xa2
	CharsetVietnamese  Charset = 0xa3
	CharsetHebrew      Charset = 0xb1
	CharsetArabic      Charset = 0xb2
	CharsetBaltic      Charset = 0xba
	CharsetRussian     Charset = 0xcc
	CharsetThai        Charset = 0xde
	CharsetEastEurope  Charset = 0xee
	CharsetOEM         Charset = 0xff
)

var charsetNames = map[Charset]string{
	CharsetANSI:        "ANSI_CHARSET",
	CharsetDefault:     "DEFAULT_CHARSET",
	CharsetSymbol:      "SYMBOL_CHARSET",
	CharsetMac:         "MAC_CHARSET",
	CharsetShiftJIS:    "SHIFTJIS_CHARSET",
	CharsetHangul:      "HANGUL_CHARSET",
	CharsetJohab:       "JOHAB_CHARSET",
	CharsetGB2312:      "GB2312_CHARSET",
	CharsetChineseBig5: "CHINESEBIG5_CHARSET",
	CharsetGreek:       "GREEK_CHARSET",
	CharsetTurkish:     "TURKISH_CHARSET",
	CharsetVietnamese:  "VIETNAMESE_CHARSET",
	CharsetHebrew:      "HEBREW_CHARSET",
	CharsetArabic:      "ARABIC_CHARSET",
	CharsetBaltic:      "BALTIC_CHARSET",
	CharsetRussian:     "RUSSIAN_CHARSET",
	CharsetThai:        "THAI_CHARSET",
	CharsetEastEurope:  "EASTEUROPE_CHARSET",
	CharsetOEM:         "OEM_CHARSET",
}

func (v Charset) String() string { return enumString("Charset", charsetNames, v) }

// ColorUsage is the meaning of a DIB color table.
type ColorUsage uint16

const (
	DIBRGBColors  ColorUsage = 0x0000
	DIBPalColors  ColorUsage = 0x0001
	DIBPalIndices ColorUsage = 0x0002
)

var colorUsageNames = map[ColorUsage]string{
	DIBRGBColors:  "DIB_RGB_COLORS",
	DIBPalColors:  "DIB_PAL_COLORS",
	DIBPalIndices: "DIB_PAL_INDICES",
}

func (v ColorUsage) String() string { return enumString("ColorUsage", colorUsageNames, v) }

// Compression is the storage format of DIB pixels.
type Compression uint32

const (
	CompressionRGB       Compression = 0x0000
	CompressionRLE8      Compression = 0x0001
	CompressionRLE4      Compression = 0x0002
	CompressionBitfields Compression = 0x0003
	CompressionJPEG      Compression = 0x0004
	CompressionPNG       Compression = 0x0005
	CompressionCMYK      Compression = 0x000b
	CompressionCMYKRLE8  Compression = 0x000c
	CompressionCMYKRLE4  Compression = 0x000d
)

var compressionNames = map[Compression]string{
	CompressionRGB:       "BI_RGB",
	CompressionRLE8:      "BI_RLE8",
	CompressionRLE4:      "BI_RLE4",
	CompressionBitfields: "BI_BITFIELDS",
	CompressionJPEG:      "BI_JPEG",
	CompressionPNG:       "BI_PNG",
	CompressionCMYK:      "BI_CMYK",
	CompressionCMYKRLE8:  "BI_CMYKRLE8",
	CompressionCMYKRLE4:  "BI_CMYKRLE4",
}

func (v Compression) String() string { return enumString("Compression", compressionNames, v) }

// FontFamily describes the general appearance of a font.
type FontFamily uint8

const (
	FamilyDontCare   FontFamily = 0x00
	FamilyRoman      FontFamily = 0x01
	FamilySwiss      FontFamily = 0x02
	FamilyModern     FontFamily = 0x03
	FamilyScript     FontFamily = 0x04
	FamilyDecorative FontFamily = 0x05
)

var fontFamilyNames = map[FontFamily]string{
	FamilyDontCare:   "FF_DONTCARE",
	FamilyRoman:      "FF_ROMAN",
	FamilySwiss:      "FF_SWISS",
	FamilyModern:     "FF_MODERN",
	FamilyScript:     "FF_SCRIPT",
	FamilyDecorative: "FF_DECORATIVE",
}

func (v FontFamily) String() string { return enumString("FontFamily", fontFamilyNames, v) }

// FloodFillMode selects how a flood fill finds its boundary.
type FloodFillMode uint16

const (
	FloodFillBorder  FloodFillMode = 0x0000
	FloodFillSurface FloodFillMode = 0x0001
)

var floodFillModeNames = map[FloodFillMode]string{
	FloodFillBorder:  "FLOODFILLBORDER",
	FloodFillSurface: "FLOODFILLSURFACE",
}

func (v FloodFillMode) String() string { return enumString("FloodFillMode", floodFillModeNames, v) }

// FontQuality is the requested output quality of a font.
type FontQuality uint8

const (
	QualityDefault        FontQuality = 0x00
	QualityDraft          FontQuality = 0x01
	QualityProof          FontQuality = 0x02
	QualityNonAntialiased FontQuality = 0x03
	QualityAntialiased    FontQuality = 0x04
	QualityClearType      FontQuality = 0x05
)

var fontQualityNames = map[FontQuality]string{
	QualityDefault:        "DEFAULT_QUALITY",
	QualityDraft:          "DRAFT_QUALITY",
	QualityProof:          "PROOF_QUALITY",
	QualityNonAntialiased: "NONANTIALIASED_QUALITY",
	QualityAntialiased:    "ANTIALIASED_QUALITY",
	QualityClearType:      "CLEARTYPE_QUALITY",
}

func (v FontQuality) String() string { return enumString("FontQuality", fontQualityNames, v) }

// HatchStyle is the line pattern of a hatched brush.
type HatchStyle uint16

const (
	HatchHorizontal HatchStyle = 0x0000
	HatchVertical   HatchStyle = 0x0001
	HatchFDiagonal  HatchStyle = 0x0002
	HatchBDiagonal  HatchStyle = 0x0003
	HatchCross      HatchStyle = 0x0004
	HatchDiagCross  HatchStyle = 0x0005
)

var hatchStyleNames = map[HatchStyle]string{
	HatchHorizontal: "HS_HORIZONTAL",
	HatchVertical:   "HS_VERTICAL",
	HatchFDiagonal:  "HS_FDIAGONAL",
	HatchBDiagonal:  "HS_BDIAGONAL",
	HatchCross:      "HS_CROSS",
	HatchDiagCross:  "HS_DIAGCROSS",
}

func (v HatchStyle) String() string { return enumString("HatchStyle", hatchStyleNames, v) }

// MapMode defines how logical units map to device units.
type MapMode uint16

const (
	MapText        MapMode = 0x0001
	MapLoMetric    MapMode = 0x0002
	MapHiMetric    MapMode = 0x0003
	MapLoEnglish   MapMode = 0x0004
	MapHiEnglish   MapMode = 0x0005
	MapTwips       MapMode = 0x0006
	MapIsotropic   MapMode = 0x0007
	MapAnisotropic MapMode = 0x0008
)

var mapModeNames = map[MapMode]string{
	MapText:        "MM_TEXT",
	MapLoMetric:    "MM_LOMETRIC",
	MapHiMetric:    "MM_HIMETRIC",
	MapLoEnglish:   "MM_LOENGLISH",
	MapHiEnglish:   "MM_HIENGLISH",
	MapTwips:       "MM_TWIPS",
	MapIsotropic:   "MM_ISOTROPIC",
	MapAnisotropic: "MM_ANISOTROPIC",
}

func (v MapMode) String() string { return enumString("MapMode", mapModeNames, v) }

// EscapeFunction identifies a printer escape.
type EscapeFunction uint16

const (
	EscapeNewFrame               EscapeFunction = 0x0001
	EscapeAbortDoc               EscapeFunction = 0x0002
	EscapeNextBand               EscapeFunction = 0x0003
	EscapeSetColorTable          EscapeFunction = 0x0004
	EscapeGetColorTable          EscapeFunction = 0x0005
	EscapeFlushOut               EscapeFunction = 0x0006
	EscapeDraftMode              EscapeFunction = 0x0007
	EscapeQueryEscSupport        EscapeFunction = 0x0008
	EscapeSetAbortProc           EscapeFunction = 0x0009
	EscapeStartDoc               EscapeFunction = 0x000a
	EscapeEndDoc                 EscapeFunction = 0x000b
	EscapeGetPhysPageSize        EscapeFunction = 0x000c
	EscapeGetPrintingOffset      EscapeFunction = 0x000d
	EscapeGetScalingFactor       EscapeFunction = 0x000e
	EscapeEnhancedMetafile       EscapeFunction = 0x000f
	EscapeSetPenWidth            EscapeFunction = 0x0010
	EscapeSetCopyCount           EscapeFunction = 0x0011
	EscapeSetPaperSource         EscapeFunction = 0x0012
	EscapePassthrough            EscapeFunction = 0x0013
	EscapeGetTechnology          EscapeFunction = 0x0014
	EscapeSetLineCap             EscapeFunction = 0x0015
	EscapeSetLineJoin            EscapeFunction = 0x0016
	EscapeSetMiterLimit          EscapeFunction = 0x0017
	EscapeBandInfo               EscapeFunction = 0x0018
	EscapeDrawPatternRect        EscapeFunction = 0x0019
	EscapeGetVectorPenSize       EscapeFunction = 0x001a
	EscapeGetVectorBrushSize     EscapeFunction = 0x001b
	EscapeEnableDuplex           EscapeFunction = 0x001c
	EscapeGetSetPaperBins        EscapeFunction = 0x001d
	EscapeGetSetPrintOrient      EscapeFunction = 0x001e
	EscapeEnumPaperBins          EscapeFunction = 0x001f
	EscapeSetDIBScaling          EscapeFunction = 0x0020
	EscapeEPSPrinting            EscapeFunction = 0x0021
	EscapeEnumPaperMetrics       EscapeFunction = 0x0022
	EscapeGetSetPaperMetrics     EscapeFunction = 0x0023
	EscapePostScriptData         EscapeFunction = 0x0025
	EscapePostScriptIgnore       EscapeFunction = 0x0026
	EscapeGetDeviceUnits         EscapeFunction = 0x002a
	EscapeGetExtendedTextMetrics EscapeFunction = 0x0100
	EscapeGetPairKernTable       EscapeFunction = 0x0102
	EscapeExtTextOut             EscapeFunction = 0x0200
	EscapeGetFaceName            EscapeFunction = 0x0201
	EscapeDownloadFace           EscapeFunction = 0x0202
	EscapeMetafileDriver         EscapeFunction = 0x0801
	EscapeQueryDIBSupport        EscapeFunction = 0x0c01
	EscapeBeginPath              EscapeFunction = 0x1000
	EscapeClipToPath             EscapeFunction = 0x1001
	EscapeEndPath                EscapeFunction = 0x1002
	EscapeOpenChannel            EscapeFunction = 0x100e
	EscapeDownloadHeader         EscapeFunction = 0x100f
	EscapeCloseChannel           EscapeFunction = 0x1010
	EscapePostScriptPassthrough  EscapeFunction = 0x1013
	EscapeEncapsulatedPostScript EscapeFunction = 0x1014
	EscapePostScriptIdentify     EscapeFunction = 0x1015
	EscapePostScriptInjection    EscapeFunction = 0x1016
	EscapeCheckJPEGFormat        EscapeFunction = 0x1017
	EscapeCheckPNGFormat         EscapeFunction = 0x1018
	EscapeGetPSFeatureSetting    EscapeFunction = 0x1019
	EscapeMXDC                   EscapeFunction = 0x101a
	EscapeSpclPassthrough2       EscapeFunction = 0x11d8
)

var escapeFunctionNames = map[EscapeFunction]string{
	EscapeNewFrame:               "NEWFRAME",
	EscapeAbortDoc:               "ABORTDOC",
	EscapeNextBand:               "NEXTBAND",
	EscapeSetColorTable:          "SETCOLORTABLE",
	EscapeGetColorTable:          "GETCOLORTABLE",
	EscapeFlushOut:               "FLUSHOUT",
	EscapeDraftMode:              "DRAFTMODE",
	EscapeQueryEscSupport:        "QUERYESCSUPPORT",
	EscapeSetAbortProc:           "SETABORTPROC",
	EscapeStartDoc:               "STARTDOC",
	EscapeEndDoc:                 "ENDDOC",
	EscapeGetPhysPageSize:        "GETPHYSPAGESIZE",
	EscapeGetPrintingOffset:      "GETPRINTINGOFFSET",
	EscapeGetScalingFactor:       "GETSCALINGFACTOR",
	EscapeEnhancedMetafile:       "META_ESCAPE_ENHANCED_METAFILE",
	EscapeSetPenWidth:            "SETPENWIDTH",
	EscapeSetCopyCount:           "SETCOPYCOUNT",
	EscapeSetPaperSource:         "SETPAPERSOURCE",
	EscapePassthrough:            "PASSTHROUGH",
	EscapeGetTechnology:          "GETTECHNOLOGY",
	EscapeSetLineCap:             "SETLINECAP",
	EscapeSetLineJoin:            "SETLINEJOIN",
	EscapeSetMiterLimit:          "SETMITERLIMIT",
	EscapeBandInfo:               "BANDINFO",
	EscapeDrawPatternRect:        "DRAWPATTERNRECT",
	EscapeGetVectorPenSize:       "GETVECTORPENSIZE",
	EscapeGetVectorBrushSize:     "GETVECTORBRUSHSIZE",
	EscapeEnableDuplex:           "ENABLEDUPLEX",
	EscapeGetSetPaperBins:        "GETSETPAPERBINS",
	EscapeGetSetPrintOrient:      "GETSETPRINTORIENT",
	EscapeEnumPaperBins:          "ENUMPAPERBINS",
	EscapeSetDIBScaling:          "SETDIBSCALING",
	EscapeEPSPrinting:            "EPSPRINTING",
	EscapeEnumPaperMetrics:       "ENUMPAPERMETRICS",
	EscapeGetSetPaperMetrics:     "GETSETPAPERMETRICS",
	EscapePostScriptData:         "POSTSCRIPT_DATA",
	EscapePostScriptIgnore:       "POSTSCRIPT_IGNORE",
	EscapeGetDeviceUnits:         "GETDEVICEUNITS",
	EscapeGetExtendedTextMetrics: "GETEXTENDEDTEXTMETRICS",
	EscapeGetPairKernTable:       "GETPAIRKERNTABLE",
	EscapeExtTextOut:             "EXTTEXTOUT",
	EscapeGetFaceName:            "GETFACENAME",
	EscapeDownloadFace:           "DOWNLOADFACE",
	EscapeMetafileDriver:         "METAFILE_DRIVER",
	EscapeQueryDIBSupport:        "QUERYDIBSUPPORT",
	EscapeBeginPath:              "BEGIN_PATH",
	EscapeClipToPath:             "CLIP_TO_PATH",
	EscapeEndPath:                "END_PATH",
	EscapeOpenChannel:            "OPENCHANNEL",
	EscapeDownloadHeader:         "DOWNLOADHEADER",
	EscapeCloseChannel:           "CLOSECHANNEL",
	EscapePostScriptPassthrough:  "POSTSCRIPT_PASSTHROUGH",
	EscapeEncapsulatedPostScript: "ENCAPSULATED_POSTSCRIPT",
	EscapePostScriptIdentify:     "POSTSCRIPT_IDENTIFY",
	EscapePostScriptInjection:    "POSTSCRIPT_INJECTION",
	EscapeCheckJPEGFormat:        "CHECKJPEGFORMAT",
	EscapeCheckPNGFormat:         "CHECKPNGFORMAT",
	EscapeGetPSFeatureSetting:    "GET_PS_FEATURESETTING",
	EscapeMXDC:                   "MXDC_ESCAPE",
	EscapeSpclPassthrough2:       "SPCLPASSTHROUGH2",
}

func (v EscapeFunction) String() string { return enumString("EscapeFunction", escapeFunctionNames, v) }

// MetafileType is where a metafile was stored when it was written.
type MetafileType uint16

const (
	TypeMemory MetafileType = 0x0001
	TypeDisk   MetafileType = 0x0002
)

var metafileTypeNames = map[MetafileType]string{
	TypeMemory: "MEMORYMETAFILE",
	TypeDisk:   "DISKMETAFILE",
}

func (v MetafileType) String() string { return enumString("MetafileType", metafileTypeNames, v) }

// BkMode is how the gaps in text, hatches, and dashed lines are drawn.
type BkMode uint16

const (
	BkTransparent BkMode = 0x0001
	BkOpaque      BkMode = 0x0002
)

var bkModeNames = map[BkMode]string{
	BkTransparent: "TRANSPARENT",
	BkOpaque:      "OPAQUE",
}

func (v BkMode) String() string { return enumString("BkMode", bkModeNames, v) }

// OutPrecision controls how a font is matched.
type OutPrecision uint8

const (
	OutPrecisionDefault       OutPrecision = 0x00
	OutPrecisionString        OutPrecision = 0x01
	OutPrecisionStroke        OutPrecision = 0x03
	OutPrecisionTT            OutPrecision = 0x04
	OutPrecisionDevice        OutPrecision = 0x05
	OutPrecisionRaster        OutPrecision = 0x06
	OutPrecisionTTOnly        OutPrecision = 0x07
	OutPrecisionOutline       OutPrecision = 0x08
	OutPrecisionScreenOutline OutPrecision = 0x09
	OutPrecisionPSOnly        OutPrecision = 0x0a
)

var outPrecisionNames = map[OutPrecision]string{
	OutPrecisionDefault:       "OUT_DEFAULT_PRECIS",
	OutPrecisionString:        "OUT_STRING_PRECIS",
	OutPrecisionStroke:        "OUT_STROKE_PRECIS",
	OutPrecisionTT:            "OUT_TT_PRECIS",
	OutPrecisionDevice:        "OUT_DEVICE_PRECIS",
	OutPrecisionRaster:        "OUT_RASTER_PRECIS",
	OutPrecisionTTOnly:        "OUT_TT_ONLY_PRECIS",
	OutPrecisionOutline:       "OUT_OUTLINE_PRECIS",
	OutPrecisionScreenOutline: "OUT_SCREEN_OUTLINE_PRECIS",
	OutPrecisionPSOnly:        "OUT_PS_ONLY_PRECIS",
}

func (v OutPrecision) String() string { return enumString("OutPrecision", outPrecisionNames, v) }

// FontPitch is whether characters have a fixed width.
type FontPitch uint8

const (
	PitchDefault  FontPitch = 0x00
	PitchFixed    FontPitch = 0x01
	PitchVariable FontPitch = 0x02
)

var fontPitchNames = map[FontPitch]string{
	PitchDefault:  "DEFAULT_PITCH",
	PitchFixed:    "FIXED_PITCH",
	PitchVariable: "VARIABLE_PITCH",
}

func (v FontPitch) String() string { return enumString("FontPitch", fontPitchNames, v) }

// PolyFillMode is the rule deciding which areas are inside a polygon.
type PolyFillMode uint16

const (
	PolyFillAlternate PolyFillMode = 0x0001
	PolyFillWinding   PolyFillMode = 0x0002
)

var polyFillModeNames = map[PolyFillMode]string{
	PolyFillAlternate: "ALTERNATE",
	PolyFillWinding:   "WINDING",
}

func (v PolyFillMode) String() string { return enumString("PolyFillMode", polyFillModeNames, v) }

// StretchMode is how pixels are combined when a bitmap is resized.
type StretchMode uint16

const (
	StretchBlackOnWhite StretchMode = 0x0001
	StretchWhiteOnBlack StretchMode = 0x0002
	StretchColorOnColor StretchMode = 0x0003
	StretchHalftone     StretchMode = 0x0004
)

var stretchModeNames = map[StretchMode]string{
	StretchBlackOnWhite: "BLACKONWHITE",
	StretchWhiteOnBlack: "WHITEONBLACK",
	StretchColorOnColor: "COLORONCOLOR",
	StretchHalftone:     "HALFTONE",
}

func (v StretchMode) String() string { return enumString("StretchMode", stretchModeNames, v) }
