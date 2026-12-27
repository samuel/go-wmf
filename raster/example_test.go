package raster_test

import (
	"context"
	"fmt"
	"image/color"
	"log"
	"time"

	"samuelks.com/wmf"
	"samuelks.com/wmf/raster"
)

func ExampleRender() {
	f := &wmf.File{ // usually from wmf.Parse
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 200, Bottom: 100}, Inch: 100},
		Records: []wmf.Record{
			wmf.SetWindowExt{Width: 200, Height: 100},
			wmf.CreateBrushIndirect{Color: 0x0000FF}, // red
			wmf.SelectObject{Object: 0},
			wmf.Ellipse{Bounds: wmf.Rect{Right: 200, Bottom: 100}},
		},
	}

	// A small file can take long to draw.
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	img, err := raster.Render(ctx, f, &raster.Options{
		Width:      800, // the height follows
		Background: color.White,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(img.Bounds().Size())
	fmt.Println(img.At(400, 200), img.At(0, 0))
	// Output:
	// (800,400)
	// {255 0 0 255} {255 255 255 255}
}
