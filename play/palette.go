package play

import (
	"image/color"
	"slices"

	"samuelks.com/wmf"
)

// maxPaletteEntries is the largest palette in GDI. Without a limit, a small record
// could make a large one.
const maxPaletteEntries = 1024

// palette is a palette object. States share it, so changes affect all of them.
type palette struct {
	entries []wmf.PaletteEntry
}

// newPalette copies the entries, because records can change them.
func newPalette(entries []wmf.PaletteEntry) *palette {
	return &palette{entries: slices.Clone(entries[:min(len(entries), maxPaletteEntries)])}
}

// defaultPalette returns the palette used until a file selects one.
func defaultPalette() *palette {
	var p palette
	for _, c := range []uint32{
		0x000000, 0x800000, 0x008000, 0x808000, 0x000080, 0x800080, 0x008080, 0xC0C0C0, 0xC0DCC0, 0xA6CAF0,
		0xFFFBF0, 0xA0A0A4, 0x808080, 0xFF0000, 0x00FF00, 0xFFFF00, 0x0000FF, 0xFF00FF, 0x00FFFF, 0xFFFFFF,
	} {
		p.entries = append(p.entries, wmf.PaletteEntry{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c)})
	}
	return &p
}

// set changes the entries from start. If onlyReserved is set, it leaves entries
// that are not marked for animation.
func (p *palette) set(start uint16, entries []wmf.PaletteEntry, onlyReserved bool) {
	for i, e := range entries {
		j := int(start) + i
		if j >= len(p.entries) {
			return
		}
		if !onlyReserved || p.entries[j].Flags&wmf.PaletteReserved != 0 {
			p.entries[j] = e
		}
	}
}

// resize changes the number of entries. New ones are black.
func (p *palette) resize(n uint16) {
	if n > maxPaletteEntries {
		return
	}
	if int(n) <= len(p.entries) {
		p.entries = p.entries[:n]
		return
	}
	p.entries = append(p.entries, make([]wmf.PaletteEntry, int(n)-len(p.entries))...)
}

// color returns an opaque color. An index outside the palette is black.
func (p *palette) color(c wmf.ColorRef) color.RGBA {
	if i, ok := c.PaletteIndex(); ok {
		if int(i) >= len(p.entries) {
			return color.RGBA{A: 255}
		}
		e := p.entries[i]
		return color.RGBA{e.R, e.G, e.B, 255}
	}
	r, g, b := c.RGB()
	return color.RGBA{r, g, b, 255}
}
