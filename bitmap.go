package wmf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math/bits"
)

// maxCompressedPixels limits the size of run-length encoded bitmaps, whose
// dimensions are not backed by data.
const maxCompressedPixels = 1 << 24

var (
	errBitmapSize = errors.New("wmf: invalid bitmap size")
	errBitmapData = errors.New("wmf: not enough bitmap data")
)

// vgaPalette holds the colors of bitmaps with 4 bits per pixel and no color
// table.
var vgaPalette = []PaletteEntry{
	{}, {R: 128}, {G: 128}, {R: 128, G: 128}, {B: 128}, {R: 128, B: 128}, {G: 128, B: 128}, {R: 192, G: 192, B: 192},
	{R: 128, G: 128, B: 128}, {R: 255}, {G: 255}, {R: 255, G: 255}, {B: 255}, {R: 255, B: 255}, {G: 255, B: 255},
	{R: 255, G: 255, B: 255},
}

// Decode returns the pixels, with the top row first. All pixels are opaque.
// The palette is only used when usage says that the bitmap refers to it.
//
// JPEG, PNG, and CMYK contents are not supported.
func (d DIB) Decode(usage ColorUsage, palette []PaletteEntry) (*image.RGBA, error) {
	h, err := d.Header()
	if err != nil {
		return nil, err
	}
	width, height := int64(h.Width), int64(h.Height)
	topDown := height < 0
	if topDown {
		height = -height
	}
	if width <= 0 || height == 0 {
		return nil, errBitmapSize
	}
	switch h.BitCount {
	case 1, 4, 8, 16, 24, 32:
	default:
		return nil, fmt.Errorf("wmf: unsupported bitmap with %d bits per pixel", h.BitCount)
	}

	rest := d[h.Size:]
	masks := [3]uint32{0xFF0000, 0xFF00, 0xFF}
	if h.BitCount == 16 {
		masks = [3]uint32{0x7C00, 0x03E0, 0x001F}
	}
	if h.Compression == CompressionBitfields {
		if h.BitCount != 16 && h.BitCount != 32 {
			return nil, errors.New("wmf: bitmap has color masks and an invalid number of bits per pixel")
		}
		// The masks follow the basic header, or are part of a longer one.
		b := d[dibInfoHeaderSize:]
		if len(b) < 12 {
			return nil, errBitmapData
		}
		for i := range masks {
			masks[i] = binary.LittleEndian.Uint32(b[4*i:])
		}
		if h.Size < dibInfoHeaderSize+12 {
			rest = b[12:]
		}
	}
	colors, pixels, err := d.colorTable(h, rest, usage, palette)
	if err != nil {
		return nil, err
	}

	switch {
	case h.Compression == CompressionRGB, h.Compression == CompressionBitfields:
	case h.Compression == CompressionRLE8 && h.BitCount == 8, h.Compression == CompressionRLE4 && h.BitCount == 4:
		if width > maxCompressedPixels/height {
			return nil, errBitmapSize
		}
		indexes := decodeRLE(pixels, int(width), int(height), h.BitCount == 4)
		return decodePixels(indexes, int(width), int(height), int(width), 8, topDown, colors, masks), nil
	default:
		return nil, fmt.Errorf("wmf: unsupported bitmap compression %v", h.Compression)
	}

	rowBits := width * int64(h.BitCount)
	stride := (rowBits + 31) / 32 * 4
	// Some files leave out the padding of the last row. The division avoids an
	// overflow.
	if spare := int64(len(pixels)) - (rowBits+7)/8; spare < 0 || height-1 > spare/stride {
		return nil, errBitmapData
	}
	return decodePixels(pixels, int(width), int(height), int(stride), int(h.BitCount), topDown, colors, masks), nil
}

// WithHeight returns a copy that has another height, for a bitmap that holds
// only some of its rows. A bitmap with an invalid header is returned unchanged.
func (d DIB) WithHeight(rows int32) DIB {
	h, err := d.Header()
	if err != nil || h.Height == rows {
		return d
	}
	d = append(DIB(nil), d...)
	if h.Size == dibCoreHeaderSize {
		binary.LittleEndian.PutUint16(d[6:], uint16(rows))
	} else {
		binary.LittleEndian.PutUint32(d[8:], uint32(rows))
	}
	return d
}

// colorTable reads the colors at the start of b, and returns the data after them.
func (d DIB) colorTable(h DIBHeader, b []byte, usage ColorUsage, palette []PaletteEntry) ([]PaletteEntry, []byte, error) {
	n := int64(h.ColorsUsed)
	if h.BitCount <= 8 && n == 0 {
		n = 1 << h.BitCount
	}
	size := int64(4)
	switch {
	case usage == DIBPalIndices && h.BitCount <= 8:
		return palette, b, nil
	case usage == DIBPalColors:
		size = 2
	case h.Size == dibCoreHeaderSize:
		size = 3
	}
	if n*size > int64(len(b)) {
		return nil, nil, errBitmapData
	}
	table, pixels := b[:n*size], b[n*size:]
	if h.BitCount > 8 {
		return nil, pixels, nil
	}
	colors := make([]PaletteEntry, min(n, 256))
	for i := range colors {
		if size == 2 {
			if j := int(binary.LittleEndian.Uint16(table[2*i:])); j < len(palette) {
				colors[i] = palette[j]
			}
			continue
		}
		c := table[i*int(size):]
		colors[i] = PaletteEntry{R: c[2], G: c[1], B: c[0]}
	}
	return colors, pixels, nil
}

// decodePixels converts rows that are stride bytes long. Indexes outside the
// color table are black. The data must be long enough.
func decodePixels(b []byte, width, height, stride, bitCount int, topDown bool, colors []PaletteEntry, masks [3]uint32) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	var table [256]color.RGBA
	for i := range table {
		table[i].A = 255
		if i < len(colors) {
			table[i] = color.RGBA{colors[i].R, colors[i].G, colors[i].B, 255}
		}
	}
	var channels [3]channel
	for i, m := range masks {
		channels[i] = newChannel(m)
	}
	for y := range height {
		row := b[y*stride:]
		if !topDown {
			row = b[(height-1-y)*stride:]
		}
		out := img.Pix[y*img.Stride : (y+1)*img.Stride]
		for x := range width {
			var c color.RGBA
			switch bitCount {
			case 1:
				c = table[row[x/8]>>(7-x%8)&1]
			case 4:
				c = table[row[x/2]>>(4*(1-x%2))&0xF]
			case 8:
				c = table[row[x]]
			case 24:
				c = color.RGBA{row[3*x+2], row[3*x+1], row[3*x], 255}
			case 16:
				v := uint32(binary.LittleEndian.Uint16(row[2*x:]))
				c = color.RGBA{channels[0].value(v), channels[1].value(v), channels[2].value(v), 255}
			case 32:
				v := binary.LittleEndian.Uint32(row[4*x:])
				c = color.RGBA{channels[0].value(v), channels[1].value(v), channels[2].value(v), 255}
			}
			out[4*x], out[4*x+1], out[4*x+2], out[4*x+3] = c.R, c.G, c.B, c.A
		}
	}
	return img
}

// channel extracts one color component from a pixel.
type channel struct {
	mask, highest uint32
	shift         int
}

func newChannel(mask uint32) channel {
	if mask == 0 {
		return channel{highest: 1}
	}
	shift := bits.TrailingZeros32(mask)
	return channel{mask: mask, highest: mask >> shift, shift: shift}
}

func (c channel) value(v uint32) uint8 {
	return uint8((uint64(v&c.mask>>c.shift)*255 + uint64(c.highest)/2) / uint64(c.highest))
}

// decodeRLE returns one byte for each pixel, with rows in file order. Pixels
// that are not set, and those after an error, are zero.
func decodeRLE(b []byte, width, height int, fourBits bool) []byte {
	out := make([]byte, width*height)
	x, y := 0, 0
	set := func(v byte) {
		if x < width && y < height {
			out[y*width+x] = v
		}
		x++
	}
	for len(b) >= 2 && y < height {
		count, value := int(b[0]), b[1]
		b = b[2:]
		if count > 0 {
			for i := range count {
				v := value
				if fourBits {
					v = value >> (4 * (1 - i%2)) & 0xF
				}
				set(v)
			}
			continue
		}
		switch value {
		case 0: // end of row
			x = 0
			y++
		case 1: // end of bitmap
			return out
		case 2: // move
			if len(b) < 2 {
				return out
			}
			x += int(b[0])
			y += int(b[1])
			b = b[2:]
		default: // literal pixels, padded to 16 bits
			n := int(value)
			size := n
			if fourBits {
				size = (n + 1) / 2
			}
			if size > len(b) {
				return out
			}
			for i := range n {
				if fourBits {
					set(b[i/2] >> (4 * (1 - i%2)) & 0xF)
				} else {
					set(b[i])
				}
			}
			b = b[min(size+size%2, len(b)):]
		}
	}
	return out
}

// Decode returns the pixels. All of them are opaque. The palette is used for
// bitmaps with 8 bits per pixel. In bitmaps with 1 bit per pixel, 0 is black and
// 1 is white.
func (b Bitmap16) Decode(palette []PaletteEntry) (*image.RGBA, error) {
	width, height, stride := int(b.Width), int(b.Height), int(b.WidthBytes)
	if width <= 0 || height <= 0 {
		return nil, errBitmapSize
	}
	if b.Planes != 1 {
		return nil, fmt.Errorf("wmf: unsupported bitmap with %d planes", b.Planes)
	}
	var colors []PaletteEntry
	masks := [3]uint32{0xFF0000, 0xFF00, 0xFF}
	switch b.BitsPixel {
	case 1:
		colors = []PaletteEntry{{}, {R: 255, G: 255, B: 255}}
	case 4:
		colors = vgaPalette
	case 8:
		colors = palette
	case 16:
		masks = [3]uint32{0xF800, 0x07E0, 0x001F}
	case 24, 32:
	default:
		return nil, fmt.Errorf("wmf: unsupported bitmap with %d bits per pixel", b.BitsPixel)
	}
	rowBytes := (width*int(b.BitsPixel) + 7) / 8
	if stride < rowBytes || (height-1)*stride+rowBytes > len(b.Bits) {
		return nil, errBitmapData
	}
	return decodePixels(b.Bits, width, height, stride, int(b.BitsPixel), true, colors, masks), nil
}
