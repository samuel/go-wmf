package play_test

import (
	"context"
	"fmt"
	"log"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/sfnt"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// printer is a device that prints the operations it receives.
type printer struct{}

func (printer) FillPath(p *play.Path, _ play.FillRule, b play.Brush, _ wmf.ROP2) {
	fmt.Println("fill", p.Points, b.Color)
}

func (printer) StrokePath(p *play.Path, pen play.Pen, _ wmf.ROP2) {
	fmt.Println("stroke", p.Points, pen.Color)
}

func (printer) Blit(b *play.Blit)                    { fmt.Println("blit", b.Dest) }
func (printer) FloodFill(p play.Point, _ play.Flood) { fmt.Println("flood fill", p) }
func (printer) SetClip(*play.Clip)                   {}

func ExamplePlay() {
	f := &wmf.File{ // usually from wmf.Parse
		Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 100, Bottom: 50}, Inch: 96},
		Records: []wmf.Record{
			wmf.SetWindowExt{Width: 100, Height: 50},
			wmf.CreateBrushIndirect{Color: 0x0000FF}, // red
			wmf.SelectObject{Object: 0},
			wmf.Polygon{Points: []wmf.Point{{X: 50, Y: 0}, {X: 100, Y: 50}, {X: 0, Y: 50}}},
		},
	}
	// The picture is drawn at twice its size.
	if err := play.Play(context.Background(), f, printer{}, &play.Options{Width: 200}); err != nil {
		log.Fatal(err)
	}
	// Output:
	// fill [{100 0} {200 100} {0 100}] {255 0 0 255}
	// stroke [{100 0} {200 100} {0 100}] {0 0 0 255}
}

// fonts replaces one font and leaves the others to the built-in fonts.
type fonts struct{ mono *sfnt.Font }

func (f fonts) Font(lf wmf.LogFont) (*sfnt.Font, error) {
	if lf.FaceName.String() == "Courier New" {
		return f.mono, nil
	}
	return nil, nil
}

func ExampleFontSource() {
	mono, err := sfnt.Parse(gomono.TTF)
	if err != nil {
		log.Fatal(err)
	}
	opts := play.Options{Fonts: fonts{mono}}

	font, err := opts.Fonts.Font(wmf.LogFont{FaceName: wmf.Text("Courier New")})
	if err != nil {
		log.Fatal(err)
	}
	name, err := font.Name(nil, sfnt.NameIDFull)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(name)
	// Output: Go Mono
}
