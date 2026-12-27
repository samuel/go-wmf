package wmf_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log"

	"samuelks.com/wmf"
)

// triangle returns the contents of a file, for examples that read one.
func triangle() []byte {
	f := &wmf.File{
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 100, Bottom: 50}, Inch: 100},
		Records: []wmf.Record{
			wmf.SetWindowExt{Width: 100, Height: 50},
			wmf.Polygon{Points: []wmf.Point{{X: 50, Y: 0}, {X: 100, Y: 50}, {X: 0, Y: 50}}},
		},
	}
	var b bytes.Buffer
	if err := f.Encode(&b); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}

func ExampleParse() {
	f, err := wmf.Parse(bytes.NewReader(triangle()))
	if err != nil {
		log.Fatal(err)
	}
	if f.Placeable != nil {
		fmt.Println("bounds:", f.Placeable.Bounds)
	}
	for _, rec := range f.Records {
		switch rec := rec.(type) {
		case wmf.Polygon:
			fmt.Println("polygon:", rec.Points)
		default:
			fmt.Println("other:", rec.Function())
		}
	}
	// Output:
	// bounds: {0 0 100 50}
	// other: META_SETWINDOWEXT
	// polygon: [{50 0} {100 50} {0 50}]
}

func ExampleReader() {
	r, err := wmf.NewReader(bytes.NewReader(triangle()))
	if err != nil {
		log.Fatal(err)
	}
	for {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(rec.Function())
	}
	// Output:
	// META_SETWINDOWEXT
	// META_POLYGON
}

func ExampleFile_Encode() {
	f := &wmf.File{
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 1000, Bottom: 500}, Inch: 1000},
		Records: []wmf.Record{
			wmf.SetWindowExt{Width: 1000, Height: 500},
			wmf.CreateBrushIndirect{Color: 0x0000FF}, // red, in object slot 0
			wmf.SelectObject{Object: 0},
			wmf.Ellipse{Bounds: wmf.Rect{Right: 1000, Bottom: 500}},
		},
	}
	var b bytes.Buffer
	if err := f.Encode(&b); err != nil {
		log.Fatal(err)
	}
	fmt.Println(b.Len(), "bytes")
	// Output: 92 bytes
}

// A compressed file, usually named .wmz, is written through a gzip.Writer. Parse
// reads it without further steps.
func ExampleFile_Encode_compressed() {
	f := &wmf.File{Records: []wmf.Record{wmf.Rectangle{Bounds: wmf.Rect{Right: 10, Bottom: 10}}}}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if err := f.Encode(z); err != nil {
		log.Fatal(err)
	}
	if err := z.Close(); err != nil {
		log.Fatal(err)
	}

	f, err := wmf.Parse(&b)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(f.Records[0].Function())
	// Output: META_RECTANGLE
}
