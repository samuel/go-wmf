package wmf

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func encode(t *testing.T, f *File) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := f.Encode(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// checkRoundTrip encodes a file, reads it back, and compares the two.
func checkRoundTrip(t *testing.T, f *File) {
	t.Helper()
	var b bytes.Buffer
	if err := f.Encode(&b); err != nil {
		for _, r := range f.Records {
			// The decoder can produce a bitmap that is too small to write.
			if s, ok := r.(DIBBitBlt); ok && len(s.DIB) == 2 {
				return
			}
			if s, ok := r.(DIBStretchBlt); ok && len(s.DIB) == 2 {
				return
			}
		}
		t.Fatal(err)
	}
	got, err := Parse(&b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Records, f.Records) {
		if len(got.Records) != len(f.Records) {
			t.Fatalf("got %d records, want %d", len(got.Records), len(f.Records))
		}
		for i, r := range got.Records {
			if !reflect.DeepEqual(r, f.Records[i]) {
				t.Fatalf("record %d: got %#v, want %#v", i, r, f.Records[i])
			}
		}
	}
	if (got.Placeable == nil) != (f.Placeable == nil) {
		t.Fatalf("got placeable header %v, want %v", got.Placeable, f.Placeable)
	}
	if got.Placeable != nil {
		want := *f.Placeable
		want.Checksum = got.Placeable.Checksum
		if *got.Placeable != want {
			t.Errorf("got %+v, want %+v", *got.Placeable, want)
		}
	}
	for _, w := range got.Warnings {
		if w.Record < 0 {
			t.Errorf("warning: %v", w)
		}
	}
}

func TestEncodeRecord(t *testing.T) {
	exact, loose := recordTests()
	for _, tt := range exact {
		t.Run(tt.fn.String(), func(t *testing.T) {
			b := encode(t, &File{Records: []Record{tt.want}})
			if got, want := b[headerSize:len(b)-recordHeader], record(tt.fn, tt.body); !bytes.Equal(got, want) {
				t.Errorf("got  % x\nwant % x", got, want)
			}
		})
	}
	for _, tt := range loose {
		t.Run(tt.fn.String(), func(t *testing.T) {
			checkRoundTrip(t, &File{Records: []Record{tt.want}})
		})
	}
}

func TestEncodeHeader(t *testing.T) {
	f := &File{
		Placeable: &Placeable{Bounds: Rect{-10, -20, 1430, 700}, Inch: 1440, Checksum: 1},
		Records: []Record{
			CreatePenIndirect{},
			CreateBrushIndirect{},
			DeleteObject{0},
			DeleteObject{0},                   // already free
			DeleteObject{9},                   // never used
			RawRecord{Func: FuncCreateRegion}, // still takes a slot
			CreatePenIndirect{},
			SetRelAbs{},
		},
	}
	b := encode(t, f)
	got, err := Parse(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	want := Header{Type: TypeMemory, HeaderSize: 9, Version: 0x300, Size: uint32(len(b)-placeableSize) / 2, Objects: 3, MaxRecord: 8}
	if got.Header != want {
		t.Errorf("got %+v, want %+v", got.Header, want)
	}
	if len(got.Warnings) != 1 || got.Warnings[0].Record != 5 {
		t.Errorf("got warnings %v, want one for the raw record", got.Warnings)
	}
	if !bytes.HasPrefix(b, placeable(nil)) {
		t.Errorf("got placeable header % x", b[:placeableSize])
	}

	f = &File{Header: Header{Type: TypeDisk, Version: 0x100, Size: 99, Objects: 99, Members: 5}}
	got, err = Parse(bytes.NewReader(encode(t, f)))
	if err != nil {
		t.Fatal(err)
	}
	want = Header{Type: TypeDisk, HeaderSize: 9, Version: 0x100, Size: 12, MaxRecord: 3, Members: 5}
	if got.Header != want {
		t.Errorf("got %+v, want %+v", got.Header, want)
	}
}

func TestEncodeObjectCount(t *testing.T) {
	f := &File{}
	for range maxObjects {
		f.Records = append(f.Records, CreatePenIndirect{})
	}
	if got := binary.LittleEndian.Uint16(encode(t, f)[10:]); got != maxObjects {
		t.Errorf("got %d objects", got)
	}
	f.Records = append(f.Records, DeleteObject{100}, CreatePenIndirect{}, DeleteObject{65000}, CreatePenIndirect{})
	if got := binary.LittleEndian.Uint16(encode(t, f)[10:]); got != maxObjects {
		t.Errorf("got %d objects after replacing some", got)
	}
	f.Records = append(f.Records, CreatePenIndirect{})
	if err := f.Encode(io.Discard); err == nil {
		t.Error("no error for too many objects")
	}
}

type otherRecord struct{}

func (otherRecord) Function() Function { return FuncSaveDC }

func TestEncodeErrors(t *testing.T) {
	const tooMany = 0x10000
	tests := map[string]Record{
		"nil":              nil,
		"other type":       otherRecord{},
		"EOF":              RawRecord{Func: FuncEOF},
		"polyline":         Polyline{make([]Point, tooMany)},
		"polygon":          Polygon{make([]Point, tooMany)},
		"polygons":         PolyPolygon{make([][]Point, tooMany)},
		"polygon in group": PolyPolygon{[][]Point{make([]Point, tooMany)}},
		"text":             TextOut{Text: make(Text, tooMany)},
		"extended text":    ExtTextOut{Text: make(Text, tooMany)},
		"distances":        ExtTextOut{Text: Text("ab"), Dx: make([]int16, 3)},
		"distance pairs":   ExtTextOut{Options: TextPDY, Text: Text("ab"), Dx: make([]int16, 5)},
		"palette":          CreatePalette{Palette{Entries: make([]PaletteEntry, tooMany)}},
		"font name":        CreateFontIndirect{LogFont{FaceName: make(Text, 33)}},
		"font pitch":       CreateFontIndirect{LogFont{Pitch: 4}},
		"font family":      CreateFontIndirect{LogFont{Family: 16}},
		"scans":            CreateRegion{Region{Scans: make([]Scan, tooMany)}},
		"spans":            CreateRegion{Region{Scans: []Scan{{Spans: make([]Span, tooMany/2)}}}},
		"escape":           Escape{Data: make([]byte, tooMany)},
		"DIBBitBlt":        DIBBitBlt{DIB: DIB{1, 2}},
		"DIBStretchBlt":    DIBStretchBlt{DIB: DIB{1}},
	}
	for name, r := range tests {
		t.Run(name, func(t *testing.T) {
			var b bytes.Buffer
			if err := (&File{Records: []Record{SaveDC{}, r}}).Encode(&b); err == nil {
				t.Error("no error")
			}
			if b.Len() != 0 {
				t.Errorf("wrote %d bytes", b.Len())
			}
		})
	}
	if err := (&File{Header: Header{Type: 3}}).Encode(io.Discard); err == nil {
		t.Error("no error for an invalid type")
	}
	r, w := io.Pipe()
	r.CloseWithError(fs.ErrClosed)
	if err := (&File{}).Encode(w); !errors.Is(err, fs.ErrClosed) {
		t.Errorf("got %v, want the error of the writer", err)
	}
}

func compress(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err := z.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompressed(t *testing.T) {
	plain := placeable(metafile(record(FuncSaveDC, nil), record(FuncRectangle, words(4, 3, 2, 1))))
	want, err := Parse(bytes.NewReader(plain))
	if err != nil {
		t.Fatal(err)
	}
	data := compress(t, plain)
	got, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	data[len(data)-8] ^= 1 // checksum
	got, err = Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Records) != 2 || len(got.Warnings) != 1 || !errors.Is(got.Warnings[0].Err, gzip.ErrChecksum) {
		t.Errorf("got %+v, want a checksum warning", got)
	}

	for name, data := range map[string][]byte{
		"bad gzip header": []byte("\x1f\x8bnot a compressed file"),
		"not a metafile":  compress(t, []byte("this is not a metafile, only text")),
	} {
		if _, err := Parse(bytes.NewReader(data)); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestCompressedLimit(t *testing.T) {
	fill := func(extra int) []byte {
		n := maxDecompressed - headerSize - 2*recordHeader + extra
		return compress(t, metafile(record(0x0999, make([]byte, n))))
	}
	f, err := Parse(bytes.NewReader(fill(0)))
	if err != nil || len(f.Records) != 1 || len(f.Warnings) != 0 {
		t.Errorf("at the limit: got %v", err)
	}
	f, err = Parse(bytes.NewReader(fill(recordHeader + 2)))
	if !errors.Is(err, ErrTooLarge) || f == nil {
		t.Errorf("over the limit: got %v", err)
	}
}

// TestSamplesRoundTrip encodes every metafile below the directory in WMF_SAMPLES.
func TestSamplesRoundTrip(t *testing.T) {
	dir := os.Getenv("WMF_SAMPLES")
	if dir == "" {
		t.Skip("WMF_SAMPLES is not set")
	}
	var files, identical int
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := Parse(bytes.NewReader(data))
		if err != nil {
			return nil //nolint:nilerr // TestSamples reports files that do not parse.
		}
		files++
		t.Run(filepath.Base(path), func(t *testing.T) {
			checkRoundTrip(t, f)
			if bytes.Equal(encode(t, f), data) {
				identical++
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d files, %d with identical bytes", files, identical)
}
