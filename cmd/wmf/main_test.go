package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sample holds a polygon, a pen, and a text record.
const sample = "\x01\x00\x09\x00\x00\x03\x25\x00\x00\x00\x01\x00\x08\x00\x00\x00\x00\x00" +
	"\x08\x00\x00\x00\x24\x03\x02\x00\x01\x00\x02\x00\x03\x00\x04\x00" +
	"\x08\x00\x00\x00\xfa\x02\x01\x00\x05\x00\x00\x00\x11\x22\x33\x00" +
	"\x09\x00\x00\x00\x21\x05\x05\x00a \xe9\"b\x00\x02\x00\x01\x00" +
	"\x03\x00\x00\x00\x00\x00"

func writeSample(t *testing.T, data string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "sample.wmf")
	if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestDumpText(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"dump", writeSample(t, sample)}, &out); err != nil {
		t.Fatal(err)
	}
	want := `header Type=MEMORYMETAFILE HeaderSize=9 Version=768 Size=37 Objects=1 MaxRecord=8 Members=0
     0 META_POLYGON Points=[[1 2] [3 4]]
     1 META_CREATEPENINDIRECT Style=PS_DASH Width=5 Color=#112233
     2 META_TEXTOUT Point=[1 2] Text="a é\"b"
`
	if out.String() != want {
		t.Errorf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestDumpJSON(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"dump", "-json", writeSample(t, sample)}, &out); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Records []struct {
			Function string
			Points   [][2]int
			Text     string
		}
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Records) != 3 || got.Records[0].Points[1] != [2]int{3, 4} || got.Records[2].Text != `a é"b` {
		t.Errorf("got %+v", got)
	}
}

func TestInfo(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"info", writeSample(t, sample)}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"records:  3", "1  META_POLYGON", "no placeable header"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestTruncatedFile(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"dump", writeSample(t, sample[:40])}, &out); err == nil {
		t.Error("no error for a truncated file")
	}
	if !strings.Contains(out.String(), "META_POLYGON") {
		t.Errorf("records before the error are missing:\n%s", out.String())
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"other"}, {"info"}, {"dump"}, {"dump", "a", "b"}, {"dump", "-x", "a"}} {
		if err := run(args, &bytes.Buffer{}); !errors.Is(err, errUsage) {
			t.Errorf("%q: got %v, want a usage error", args, err)
		}
	}
}

func TestConvert(t *testing.T) {
	// The text would cover the background.
	in := writeSample(t, sample[:50]+sample[68:])
	out := filepath.Join(t.TempDir(), "out.png")
	if err := run([]string{"convert", "-width", "30", "-height", "20", "-background", "#ff8000", in, out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close() //nolint:errcheck // The file is only read.
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Size(); got != image.Pt(30, 20) {
		t.Errorf("size is %v", got)
	}
	if got := color.RGBAModel.Convert(img.At(29, 0)); got != (color.RGBA{255, 128, 0, 255}) {
		t.Errorf("background is %v", got)
	}

	out = filepath.Join(t.TempDir(), "out.SVG")
	if err := run([]string{"convert", "-width", "30", in, out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(out); err != nil || !bytes.HasPrefix(b, []byte("<svg ")) {
		t.Errorf("got %q, %v", b, err)
	}
	if err := run([]string{"convert", "-no-antialias", in, out}, io.Discard); err == nil {
		t.Error("no error for an option that SVG does not have")
	}

	for _, ext := range []string{".wmf", ".wmz"} {
		out := filepath.Join(t.TempDir(), "out"+ext)
		if err := run([]string{"convert", in, out}, io.Discard); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if compressed := bytes.HasPrefix(b, []byte("\x1f\x8b")); compressed != (ext == ".wmz") {
			t.Errorf("%s: compressed is %v", ext, compressed)
		}
		var info bytes.Buffer
		if err := run([]string{"info", out}, &info); err != nil {
			t.Fatal(err)
		}
		if s := info.String(); !strings.Contains(s, "records:  2") || strings.Contains(s, "warning") {
			t.Errorf("%s:\n%s", ext, s)
		}
		if err := run([]string{"convert", "-width", "30", in, out}, io.Discard); err == nil {
			t.Error("no error for a flag that WMF does not have")
		}
	}

	for _, args := range [][]string{{in}, {"-background", "blue", in, out}} {
		if err := run(append([]string{"convert"}, args...), io.Discard); !errors.Is(err, errUsage) {
			t.Errorf("%v: got %v", args, err)
		}
	}
	if err := run([]string{"convert", in, "out.gif"}, io.Discard); err == nil {
		t.Error("no error for an unsupported format")
	}
}
