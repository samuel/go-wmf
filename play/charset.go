package play

import (
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"

	"samuelks.com/wmf"
)

// symbolBase is added to the bytes of text in the symbol character set. Symbol
// fonts have their characters in this private range.
const symbolBase = 0xF000

// character is one character of a string.
type character struct {
	r    rune
	size int // in bytes
}

// singleByte holds the code pages with one byte for each character.
var singleByte = map[wmf.Charset]*charmap.Charmap{
	wmf.CharsetANSI:       charmap.Windows1252,
	wmf.CharsetDefault:    charmap.Windows1252,
	wmf.CharsetMac:        charmap.Macintosh,
	wmf.CharsetGreek:      charmap.Windows1253,
	wmf.CharsetTurkish:    charmap.Windows1254,
	wmf.CharsetVietnamese: charmap.Windows1258,
	wmf.CharsetHebrew:     charmap.Windows1255,
	wmf.CharsetArabic:     charmap.Windows1256,
	wmf.CharsetBaltic:     charmap.Windows1257,
	wmf.CharsetRussian:    charmap.Windows1251,
	wmf.CharsetThai:       charmap.Windows874,
	wmf.CharsetEastEurope: charmap.Windows1250,
	wmf.CharsetOEM:        charmap.CodePage437,
}

// doubleByte holds the code pages with one or two bytes for each character.
var doubleByte = map[wmf.Charset]encoding.Encoding{
	wmf.CharsetShiftJIS:    japanese.ShiftJIS,
	wmf.CharsetHangul:      korean.EUCKR,
	wmf.CharsetGB2312:      simplifiedchinese.GBK,
	wmf.CharsetChineseBig5: traditionalchinese.Big5,
}

// decodeText splits text into characters. It returns false if the character set
// is not supported, and then reads the text as Windows-1252.
func decodeText(t wmf.Text, charset wmf.Charset) ([]character, bool) {
	out := make([]character, 0, len(t))
	if charset == wmf.CharsetSymbol {
		for _, b := range t {
			out = append(out, character{symbolBase + rune(b), 1})
		}
		return out, true
	}
	if enc, ok := doubleByte[charset]; ok {
		dec := enc.NewDecoder()
		var buf [8]byte
		for len(t) > 0 {
			size := 1
			if len(t) > 1 && isLeadByte(charset, t[0]) {
				size = 2
			}
			n, _, err := dec.Transform(buf[:], t[:size], true)
			c := character{'\uFFFD', size}
			if rs := []rune(string(buf[:n])); err == nil && len(rs) == 1 {
				c.r = rs[0]
			}
			out = append(out, c)
			t = t[size:]
		}
		return out, true
	}
	page, ok := singleByte[charset]
	if !ok {
		page = charmap.Windows1252
	}
	for _, b := range t {
		out = append(out, character{page.DecodeByte(b), 1})
	}
	return out, ok
}

func isLeadByte(charset wmf.Charset, b byte) bool {
	if charset == wmf.CharsetShiftJIS {
		// The bytes between are single half-width characters.
		return b >= 0x81 && b <= 0x9F || b >= 0xE0 && b <= 0xFC
	}
	return b >= 0x81 && b <= 0xFE
}

// The characters of the Symbol font, from 0x20 and from 0xA0. Spaces in the
// second part have no character.
var (
	symbolLow = []rune(" !∀#∃%&∋()∗+,−./0123456789:;<=>?≅ΑΒΧΔΕΦΓΗΙϑΚΛΜΝΟΠΘΡΣΤΥςΩΞΨΖ[∴]⊥_‾" +
		"αβχδεφγηιϕκλμνοπθρστυϖωξψζ{|}∼")
	symbolHigh = []rune("€ϒ′≤⁄∞ƒ♣♦♥♠↔←↑→↓°±″≥×∝∂•÷≠≡≈…⏐⎯↵ℵℑℜ℘⊗⊕∅∩∪⊃⊇⊄⊂⊆∈∉∠∇®©™∏√⋅¬∧∨⇔⇐⇑⇒⇓" +
		"◊〈®©™∑⎛⎜⎝⎡⎢⎣⎧⎨⎩⎪ 〉∫⌠⎮⌡⎞⎟⎠⎤⎥⎦⎫⎬⎭")
)

// symbolRune returns the Unicode character for a character of the Symbol font,
// or 0 if there is none.
func symbolRune(r rune) rune {
	switch i := int(r) - symbolBase; {
	case i >= 0x20 && i < 0x20+len(symbolLow):
		return symbolLow[i-0x20]
	case i >= 0xA0 && i < 0xA0+len(symbolHigh) && i != 0xF0:
		return symbolHigh[i-0xA0]
	}
	return 0
}
