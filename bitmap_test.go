package wmf

import (
	"encoding/binary"
	"fmt"
	"image"
	"strings"
	"testing"
)

// dib builds a bitmap with a 40-byte header.
func dib(width, height int32, bitCount uint16, c Compression, used uint32, data ...byte) DIB {
	var b []byte
	b = binary.LittleEndian.AppendUint32(b, 40)
	b = binary.LittleEndian.AppendUint32(b, uint32(width))
	b = binary.LittleEndian.AppendUint32(b, uint32(height))
	b = binary.LittleEndian.AppendUint16(b, 1)
	b = binary.LittleEndian.AppendUint16(b, bitCount)
	b = binary.LittleEndian.AppendUint32(b, uint32(c))
	b = append(b, make([]byte, 12)...)
	b = binary.LittleEndian.AppendUint32(b, used)
	b = append(b, make([]byte, 4)...)
	return append(b, data...)
}

// picture writes each pixel as a letter: black, white, red, green, blue, or a
// question mark for any other color.
func picture(img *image.RGBA) string {
	letters := map[string]byte{"0 0 0": 'K', "255 255 255": 'W', "255 0 0": 'R', "0 255 0": 'G', "0 0 255": 'B'}
	var rows []string
	for y := range img.Rect.Dy() {
		var row []byte
		for x := range img.Rect.Dx() {
			c := img.RGBAAt(x, y)
			l, ok := letters[fmt.Sprint(c.R, c.G, c.B)]
			if !ok || c.A != 255 {
				l = '?'
			}
			row = append(row, l)
		}
		rows = append(rows, string(row))
	}
	return strings.Join(rows, "/")
}

func TestDIBDecode(t *testing.T) {
	table := []byte{0, 0, 0, 0, 0, 0, 255, 0, 0, 255, 0, 0, 255, 0, 0, 0} // black, red, green, blue
	with := func(data ...byte) []byte { return append(append([]byte(nil), table...), data...) }
	palette := []PaletteEntry{{R: 255}, {}, {G: 255}}
	core := DIB{12, 0, 0, 0, 2, 0, 1, 0, 1, 0, 1, 0, 0, 0, 0, 255, 0, 0, 0x40, 0, 0, 0} // black and blue
	for _, tt := range []struct {
		name  string
		dib   DIB
		usage ColorUsage
		want  string
	}{
		{"1 bit", dib(3, 2, 1, CompressionRGB, 2, append(table[:8:8], 0x40, 0, 0, 0, 0xA0, 0, 0, 0)...), 0, "RKR/KRK"},
		{"1 bit top down", dib(3, -2, 1, CompressionRGB, 2, append(table[:8:8], 0x40, 0, 0, 0, 0xA0, 0, 0, 0)...), 0, "KRK/RKR"},
		{"core header", core, 0, "KB"},
		{"4 bits", dib(3, 1, 4, CompressionRGB, 4, with(0x12, 0x30, 0, 0)...), 0, "RGB"},
		{"4 bits outside the table", dib(2, 1, 4, CompressionRGB, 4, with(0x19, 0, 0, 0)...), 0, "RK"},
		{"8 bits", dib(3, 1, 8, CompressionRGB, 4, with(3, 2, 1, 0)...), 0, "BGR"},
		{"without the last padding", dib(3, 1, 8, CompressionRGB, 4, with(3, 2, 1)...), 0, "BGR"},
		{"16 bits", dib(2, 1, 16, CompressionRGB, 0, 0x00, 0x7C, 0x1F, 0), 0, "RB"},
		{"24 bits", dib(1, 2, 24, CompressionRGB, 0, 0, 0, 255, 0, 0, 255, 0, 0), 0, "G/R"},
		{"32 bits", dib(2, 1, 32, CompressionRGB, 0, 0, 0, 255, 0, 255, 0, 0, 9), 0, "RB"},
		{"24 bits with a table", dib(1, 1, 24, CompressionRGB, 1, 9, 9, 9, 9, 0, 255, 0, 0), 0, "G"},
		{"masks", dib(2, 1, 16, CompressionBitfields, 0, 0, 0xF8, 0, 0, 0xE0, 7, 0, 0, 0x1F, 0, 0, 0, 0xE0, 7, 0, 0xF8), 0, "GR"},
		{"palette colors", dib(3, 1, 8, CompressionRGB, 3, 2, 0, 0, 0, 9, 0, 0, 1, 2, 0), DIBPalColors, "GRK"},
		{"palette indexes", dib(3, 1, 8, CompressionRGB, 0, 0, 1, 2, 0), DIBPalIndices, "RKG"},
		// Two red, then the rest of the row. Three literal pixels with padding.
		{"RLE8", dib(3, 2, 8, CompressionRLE8, 4, with(2, 1, 0, 0, 0, 3, 3, 2, 1, 0, 0, 1)...), 0, "BGR/RRK"},
		{"RLE8 move", dib(3, 2, 8, CompressionRLE8, 4, with(1, 1, 0, 2, 1, 1, 1, 2, 0, 1)...), 0, "KKG/RKK"},
		{"RLE8 too long", dib(2, 1, 8, CompressionRLE8, 4, with(255, 1, 9)...), 0, "RR"},
		{"RLE4", dib(5, 1, 4, CompressionRLE4, 4, with(2, 0x12, 0, 3, 0x32, 0x10, 0, 1)...), 0, "RGBGR"},
	} {
		img, err := tt.dib.Decode(tt.usage, palette)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if got := picture(img); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}

	for name, d := range map[string]DIB{
		"empty":             {},
		"no width":          dib(0, 1, 24, CompressionRGB, 0, 0, 0, 0, 0),
		"negative width":    dib(-1, 1, 24, CompressionRGB, 0, 0, 0, 0, 0),
		"lowest height":     dib(1, -1<<31, 24, CompressionRGB, 0, 0, 0, 0, 0),
		"no height":         dib(1, 0, 24, CompressionRGB, 0, 0, 0, 0, 0),
		"bits per pixel":    dib(1, 1, 7, CompressionRGB, 0, 0, 0, 0, 0),
		"short table":       dib(1, 1, 8, CompressionRGB, 0, 0, 0, 0, 0),
		"huge table":        dib(1, 1, 8, CompressionRGB, 1<<32-1, 0, 0, 0, 0),
		"short pixels":      dib(2, 2, 24, CompressionRGB, 0, make([]byte, 12)...),
		"short masks":       dib(1, 1, 16, CompressionBitfields, 0, 0, 0),
		"masks for 8 bits":  dib(1, 1, 8, CompressionBitfields, 1, make([]byte, 40)...),
		"JPEG":              dib(1, 1, 24, CompressionJPEG, 0, make([]byte, 40)...),
		"RLE4 for 8 bits":   dib(1, 1, 8, CompressionRLE4, 1, make([]byte, 40)...),
		"huge RLE":          dib(1<<20, 1<<20, 8, CompressionRLE8, 1, make([]byte, 40)...),
		"largest dimension": dib(1<<31-1, 1<<31-1, 32, CompressionRGB, 0, make([]byte, 40)...),
	} {
		if _, err := d.Decode(DIBRGBColors, nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestDIBWithHeight(t *testing.T) {
	d := dib(1, 3, 24, CompressionRGB, 0, 0, 0, 255, 0)
	img, err := d.WithHeight(1).Decode(DIBRGBColors, nil)
	if err != nil || picture(img) != "R" {
		t.Errorf("got %v", err)
	}
	if h, _ := d.Header(); h.Height != 3 {
		t.Error("the original was changed")
	}
}

func TestBitmap16Decode(t *testing.T) {
	palette := []PaletteEntry{{R: 255}, {B: 255}}
	for _, tt := range []struct {
		name string
		b    Bitmap16
		want string
	}{
		{"1 bit", Bitmap16{Width: 3, Height: 2, WidthBytes: 2, BitsPixel: 1, Bits: []byte{0x40, 0, 0xA0, 0}}, "KWK/WKW"},
		{"4 bits", Bitmap16{Width: 2, Height: 1, WidthBytes: 2, BitsPixel: 4, Bits: []byte{0x9C, 0}}, "RB"},
		{"8 bits", Bitmap16{Width: 2, Height: 1, WidthBytes: 2, BitsPixel: 8, Bits: []byte{1, 0}}, "BR"},
		{"16 bits", Bitmap16{Width: 1, Height: 1, WidthBytes: 2, BitsPixel: 16, Bits: []byte{0xE0, 7}}, "G"},
		{"24 bits", Bitmap16{Width: 1, Height: 1, WidthBytes: 4, BitsPixel: 24, Bits: []byte{0, 0, 255}}, "R"},
		{"32 bits", Bitmap16{Width: 1, Height: 1, WidthBytes: 4, BitsPixel: 32, Bits: []byte{255, 0, 0, 0}}, "B"},
	} {
		tt.b.Planes = 1
		img, err := tt.b.Decode(palette)
		if err != nil {
			t.Errorf("%s: %v", tt.name, err)
			continue
		}
		if got := picture(img); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
	for name, b := range map[string]Bitmap16{
		"empty":      {},
		"planes":     {Width: 1, Height: 1, WidthBytes: 2, Planes: 4, BitsPixel: 1, Bits: make([]byte, 8)},
		"stride":     {Width: 9, Height: 1, WidthBytes: 1, Planes: 1, BitsPixel: 1, Bits: make([]byte, 8)},
		"short":      {Width: 9, Height: 5, WidthBytes: 2, Planes: 1, BitsPixel: 1, Bits: make([]byte, 8)},
		"bits/pixel": {Width: 1, Height: 1, WidthBytes: 2, Planes: 1, BitsPixel: 2, Bits: make([]byte, 8)},
	} {
		if _, err := b.Decode(nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestROP3Uses(t *testing.T) {
	for rop, want := range map[ROP3][3]bool{ // destination, source, brush
		ROP3SrcCopy:   {false, true, false},
		ROP3PatCopy:   {false, false, true},
		ROP3SrcAnd:    {true, true, false},
		ROP3PatInvert: {true, false, true},
		ROP3DstInvert: {true, false, false},
		ROP3Blackness: {},
		ROP3Whiteness: {},
		ROP3PatPaint:  {true, true, true},
	} {
		if got := [3]bool{rop.UsesDest(), rop.UsesSource(), rop.UsesBrush()}; got != want {
			t.Errorf("%v: got %v, want %v", rop, got, want)
		}
	}
}

func FuzzDIBDecode(f *testing.F) {
	f.Add([]byte(dib(3, 2, 8, CompressionRLE8, 4, make([]byte, 40)...)), uint16(0))
	f.Add([]byte(dib(3, 2, 4, CompressionRLE4, 4, make([]byte, 40)...)), uint16(1))
	f.Add([]byte(dib(3, 2, 16, CompressionBitfields, 0, make([]byte, 40)...)), uint16(2))
	f.Add([]byte(dib(3, 2, 1, CompressionRGB, 0, make([]byte, 40)...)), uint16(0))
	f.Fuzz(func(t *testing.T, data []byte, usage uint16) {
		h, err := DIB(data).Header()
		if err == nil && h.Compression != CompressionRGB && int64(h.Width)*int64(h.Height) > 1<<16 {
			return // Large compressed bitmaps are valid but slow.
		}
		img, err := DIB(data).Decode(ColorUsage(usage), []PaletteEntry{{R: 1}})
		if err == nil && img.Rect.Empty() {
			t.Error("empty image")
		}
	})
}
