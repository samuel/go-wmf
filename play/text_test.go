package play

import (
	"bytes"
	"errors"
	"image/color"
	"log/slog"
	"math"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/sfnt"

	"samuelks.com/wmf"
)

func TestDecodeText(t *testing.T) {
	for _, tt := range []struct {
		charset wmf.Charset
		text    string
		want    string
		sizes   []int
	}{
		{wmf.CharsetANSI, "a\x80\xe9", "a€é", []int{1, 1, 1}},
		{wmf.CharsetDefault, "\x93", "“", []int{1}},
		{wmf.CharsetGreek, "\xe1", "α", []int{1}},
		{wmf.CharsetRussian, "\xc6", "Ж", []int{1}},
		{wmf.CharsetEastEurope, "\xb3", "ł", []int{1}},
		{wmf.CharsetOEM, "\x82", "é", []int{1}},
		{wmf.CharsetSymbol, "a", "\uf061", []int{1}},
		{wmf.CharsetShiftJIS, "a\x82\xa0\xb1", "aあｱ", []int{1, 2, 1}},
		{wmf.CharsetHangul, "\xb0\xa1", "가", []int{2}},
		{wmf.CharsetGB2312, "\xc4\xe3b", "你b", []int{2, 1}},
		{wmf.CharsetChineseBig5, "\xa7\x41", "你", []int{2}},
		{wmf.CharsetShiftJIS, "\x82", "\uFFFD", []int{1}}, // cut short
	} {
		chars, ok := decodeText(wmf.Text(tt.text), tt.charset)
		var got string
		var sizes []int
		for _, c := range chars {
			got += string(c.r)
			sizes = append(sizes, c.size)
		}
		if !ok || got != tt.want || len(sizes) != len(tt.sizes) {
			t.Errorf("%v %q: got %q %v %v, want %q", tt.charset, tt.text, got, sizes, ok, tt.want)
			continue
		}
		for i := range sizes {
			if sizes[i] != tt.sizes[i] {
				t.Errorf("%v %q: got sizes %v, want %v", tt.charset, tt.text, sizes, tt.sizes)
			}
		}
	}
	if _, ok := decodeText(wmf.Text("a"), wmf.CharsetJohab); ok {
		t.Error("Johab is reported as supported")
	}
}

func TestSymbolRune(t *testing.T) {
	for b, want := range map[rune]rune{
		0x20: ' ', 0x41: 'Α', 0x57: 'Ω', 0x61: 'α', 0x77: 'ω', 0x7E: '∼', 0x7F: 0, 0xA0: '€', 0xA5: '∞', 0xAE: '→',
		0xB3: '≥', 0xB7: '•', 0xC5: '⊕', 0xD6: '√', 0xE0: '◊', 0xE5: '∑', 0xF0: 0, 0xF1: '〉', 0xF2: '∫', 0xFE: '⎭', 0xFF: 0,
	} {
		if got := symbolRune(symbolBase + b); got != want {
			t.Errorf("%#x: got %q, want %q", b, got, want)
		}
	}
}

// monoFonts supplies a font in which every character is 0.6 ems wide.
type monoFonts struct{ err error }

func (m monoFonts) Font(wmf.LogFont) (*sfnt.Font, error) {
	if m.err != nil {
		return nil, m.err
	}
	return sfnt.Parse(gomono.TTF)
}

var (
	ink   = color.RGBA{1, 2, 3, 255}
	paper = color.RGBA{255, 255, 255, 255}
)

// drawText plays records with text that is 100 units high, in a picture of 960
// units with one pixel for each. It returns the bounds of the fills in a color.
func drawText(t *testing.T, font wmf.LogFont, c color.RGBA, records ...wmf.Record) []Rect {
	t.Helper()
	if font.Height == 0 {
		font.Height = -100
	}
	all := append([]wmf.Record{
		wmf.CreateFontIndirect{Font: font},
		wmf.SelectObject{Object: 0},
		wmf.SetTextColor{Color: 0x030201},
	}, records...)
	var out []Rect
	for _, call := range play(t, inch(all...), &Options{Width: 960, Height: 960, Fonts: monoFonts{}}) {
		if !call.fill || call.color != c {
			continue
		}
		if call.op != wmf.ROP2CopyPen {
			t.Errorf("text drawn with %v", call.op)
		}
		var b bounds
		b.add(&Path{Points: call.points}, 0)
		out = append(out, Rect{b.min, b.max})
	}
	return out
}

func closeRect(a, b Rect) bool {
	return math.Abs(a.Min.X-b.Min.X) < 0.5 && math.Abs(a.Min.Y-b.Min.Y) < 0.5 &&
		math.Abs(a.Max.X-b.Max.X) < 0.5 && math.Abs(a.Max.Y-b.Max.Y) < 0.5
}

// TestTextLine checks the box behind the text, which shows its position.
func TestTextLine(t *testing.T) {
	font, err := monoFonts{}.Font(wmf.LogFont{})
	if err != nil {
		t.Fatal(err)
	}
	a, err := newFace(font)
	if err != nil {
		t.Fatal(err)
	}
	up, down := 100*a.ascent, 100*a.descent
	full := up + down
	at := wmf.Point{X: 400, Y: 500}
	text := func(s string) wmf.Record { return wmf.TextOut{Point: at, Text: wmf.Text(s)} }
	box := func(x0, y0, x1, y1 float64) Rect { return Rect{Point{x0, y0}, Point{x1, y1}} }

	for _, tt := range []struct {
		name    string
		font    wmf.LogFont
		records []wmf.Record
		want    Rect
	}{
		{"top left", wmf.LogFont{}, []wmf.Record{text("abc")}, box(400, 500, 580, 500+full)},
		{"cell height", wmf.LogFont{Height: 100}, []wmf.Record{text("a")}, box(400, 500, 400+6000/full, 600)},
		{"width", wmf.LogFont{Width: 30}, []wmf.Record{text("ab")}, box(400, 500, 460, 500+full)},
		{"baseline right", wmf.LogFont{}, []wmf.Record{
			wmf.SetTextAlign{Align: wmf.TextAlignBaseline | wmf.TextAlignRight}, text("abc"),
		}, box(220, 500-up, 400, 500+down)},
		{"bottom center", wmf.LogFont{}, []wmf.Record{
			wmf.SetTextAlign{Align: wmf.TextAlignBottom | wmf.TextAlignCenter}, text("abc"),
		}, box(310, 500-full, 490, 500)},
		{"turned", wmf.LogFont{Escapement: 900}, []wmf.Record{text("abc")}, box(400, 320, 400+full, 500)},
		{"extra", wmf.LogFont{}, []wmf.Record{wmf.SetTextCharExtra{Extra: 5}, text("abc")}, box(400, 500, 595, 500+full)},
		{"justified", wmf.LogFont{}, []wmf.Record{
			wmf.SetTextJustification{Count: 2, Extra: 20}, text("a b c"),
		}, box(400, 500, 720, 500+full)},
		{"distances", wmf.LogFont{}, []wmf.Record{
			wmf.ExtTextOut{Point: at, Text: wmf.Text("abc"), Dx: []int16{10, 20, 30}},
		}, box(400, 500, 460, 500+full)},
		{"distances for bytes", wmf.LogFont{Charset: wmf.CharsetShiftJIS}, []wmf.Record{
			wmf.ExtTextOut{Point: at, Text: wmf.Text("\x82\xa0b"), Dx: []int16{40, 40, 30}},
		}, box(400, 500, 510, 500+full)},
		{"too few distances", wmf.LogFont{}, []wmf.Record{
			wmf.ExtTextOut{Point: at, Text: wmf.Text("ab"), Dx: []int16{10}},
		}, box(400, 500, 470, 500+full)},
		{"y increases upward", wmf.LogFont{}, []wmf.Record{
			wmf.SetWindowOrg{Point: wmf.Point{Y: 960}}, wmf.SetWindowExt{Width: 960, Height: -960}, text("abc"),
		}, box(400, 460, 580, 460+full)},
		{"right to left", wmf.LogFont{}, []wmf.Record{
			wmf.SetLayout{Layout: wmf.LayoutRTL}, text("abc"),
		}, box(380, 500, 560, 500+full)},
	} {
		got := drawText(t, tt.font, paper, tt.records...)
		if len(got) != 1 || !closeRect(got[0], tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestTextPosition(t *testing.T) {
	for align, want := range map[wmf.TextAlign][2]float64{
		wmf.TextAlignUpdateCP:                       {200, 260},
		wmf.TextAlignUpdateCP | wmf.TextAlignRight:  {140, 80},
		wmf.TextAlignUpdateCP | wmf.TextAlignCenter: {170, 170},
	} {
		text := wmf.TextOut{Point: wmf.Point{X: 700}, Text: wmf.Text("a")}
		got := drawText(t, wmf.LogFont{}, paper,
			wmf.MoveTo{Point: wmf.Point{X: 200, Y: 300}}, wmf.SetTextAlign{Align: align}, text, text)
		if len(got) != 2 || math.Abs(got[0].Min.X-want[0]) > 0.5 || math.Abs(got[1].Min.X-want[1]) > 0.5 {
			t.Errorf("%v: got %v, want x of %v", align, got, want)
		}
	}
}

func TestTextInk(t *testing.T) {
	transparent := wmf.SetBkMode{Mode: wmf.BkTransparent}
	text := wmf.TextOut{Point: wmf.Point{X: 100, Y: 500}, Text: wmf.Text("H")}
	baseline := wmf.SetTextAlign{Align: wmf.TextAlignBaseline}

	if got := drawText(t, wmf.LogFont{}, paper, transparent, text); len(got) != 0 {
		t.Errorf("transparent text has a background: %v", got)
	}
	got := drawText(t, wmf.LogFont{Underline: true, StrikeOut: true}, ink, transparent, baseline, text)
	if len(got) != 3 {
		t.Fatalf("got %d fills, want the letter and two lines", len(got))
	}
	letter, under, strike := got[0], got[1], got[2]
	if letter.Min.X < 100 || letter.Max.X > 160 || math.Abs(letter.Max.Y-500) > 0.5 || letter.Min.Y > 440 || letter.Min.Y < 420 {
		t.Errorf("letter is at %v", letter)
	}
	if under.Min.Y <= 500 || under.Max.Y > 530 || strike.Min.Y <= letter.Min.Y || strike.Max.Y >= 500 {
		t.Errorf("lines are at %v and %v", under, strike)
	}

	// Pairs of distances move characters up.
	got = drawText(t, wmf.LogFont{}, ink, transparent, baseline, wmf.ExtTextOut{
		Point: wmf.Point{X: 100, Y: 500}, Options: wmf.TextPDY, Text: wmf.Text("HH"), Dx: []int16{60, 40, 60, 0},
	})
	if len(got) != 2 || math.Abs(got[0].Max.Y-500) > 0.5 || math.Abs(got[1].Max.Y-460) > 0.5 {
		t.Errorf("got %v", got)
	}
}

func TestTextRect(t *testing.T) {
	var r recorder
	rect := wmf.Rect{Left: 96, Top: 192, Right: 288, Bottom: 384}
	f := inch(wmf.ExtTextOut{Options: wmf.TextOpaque | wmf.TextClipped, Rect: rect})
	if err := Play(t.Context(), f, &r, nil); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || !near(r.calls[0].points[0], Point{9.6, 19.2}) || r.calls[0].color != paper {
		t.Errorf("got %v", r.calls)
	}
	if r.clip != nil {
		t.Errorf("clip is left at %v", r.clip)
	}
}

func TestBuiltinFonts(t *testing.T) {
	name := func(f wmf.LogFont) string {
		font, _, err := builtinFont(&f)
		if err != nil {
			t.Fatal(err)
		}
		s, err := font.Name(nil, sfnt.NameIDFull)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for want, f := range map[string]wmf.LogFont{
		"Go Regular":          {FaceName: wmf.Text("Arial")},
		"Go Bold":             {Weight: 700},
		"Go Italic":           {Italic: true},
		"Go Bold Italic":      {Weight: 700, Italic: true, Family: wmf.FamilyRoman},
		"Go Mono":             {Pitch: wmf.PitchFixed},
		"Go Mono Bold":        {FaceName: wmf.Text("Courier New"), Weight: 700},
		"Go Mono Italic":      {Family: wmf.FamilyModern, Italic: true},
		"Go Mono Bold Italic": {FaceName: wmf.Text("Consolas"), Weight: 900, Italic: true},
	} {
		if got := name(f); got != want {
			t.Errorf("%v: got %s, want %s", f, got, want)
		}
	}
}

func TestFontProblemsAreLogged(t *testing.T) {
	var buf bytes.Buffer
	opts := &Options{Logger: slog.New(slog.NewTextHandler(&buf, nil)), Fonts: monoFonts{errors.New("no such font")}}
	calls := play(t, inch(
		wmf.TextOut{Text: wmf.Text("ab")},
		wmf.CreateFontIndirect{Font: wmf.LogFont{Charset: wmf.CharsetGB2312}},
		wmf.SelectObject{},
		wmf.TextOut{Text: wmf.Text("\xc4\xe3\xc4\xe3")},
	), opts)
	if len(calls) != 6 {
		t.Errorf("got %d fills, want two letters and a background twice", len(calls))
	}
	if s := buf.String(); !strings.Contains(s, "no such font") || strings.Count(s, "character missing") != 1 {
		t.Errorf("got %s", s)
	}
}

func TestDefaultFontSize(t *testing.T) {
	// Without a physical size, the default font is 16 pixels high in a picture
	// that is reduced to 1024 pixels.
	f := &wmf.File{Records: []wmf.Record{
		wmf.SetWindowExt{Width: 10240, Height: 10240},
		wmf.TextOut{Text: wmf.Text("a")},
	}}
	calls := play(t, f, nil)
	if len(calls) != 2 || math.Abs(calls[0].points[2].Y-16) > 1e-6 {
		t.Errorf("got %v", calls)
	}
	// The same text must fit when the size is measured.
	f.Records[0] = wmf.SetPixel{Point: wmf.Point{X: 10239}}
	f.Records[1] = wmf.TextOut{Point: wmf.Point{Y: 1000}, Text: wmf.Text("a")}
	if _, h, err := Size(t.Context(), f, nil); err != nil || h != 116 {
		t.Errorf("height is %d, %v", h, err)
	}
}
