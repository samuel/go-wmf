package svg_test

import (
	"context"
	"log"
	"os"

	"samuelks.com/wmf"
	"samuelks.com/wmf/svg"
)

func ExampleWrite() {
	f := &wmf.File{ // usually from wmf.Parse
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 100, Bottom: 50}, Inch: 96},
		Records: []wmf.Record{
			wmf.SetWindowExt{Width: 100, Height: 50},
			wmf.CreatePenIndirect{Style: wmf.PenNull},
			wmf.SelectObject{Object: 0},
			wmf.CreateBrushIndirect{Color: 0x0000FF}, // red
			wmf.SelectObject{Object: 1},
			wmf.Polygon{Points: []wmf.Point{{X: 50, Y: 0}, {X: 100, Y: 50}, {X: 0, Y: 50}}},
		},
	}
	if err := svg.Write(context.Background(), os.Stdout, f, nil); err != nil {
		log.Fatal(err)
	}
	// Output:
	// <svg xmlns="http://www.w3.org/2000/svg" width="100" height="50" viewBox="0 0 100 50">
	// <path d="M50 0L100 50L0 50Z" fill="#ff0000" fill-rule="evenodd"/>
	// </svg>
}
