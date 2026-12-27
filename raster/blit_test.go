package raster

import (
	"context"
	"image"
	"image/color"
	"testing"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// gray returns an image with the given red values.
func gray(width int, values ...uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, len(values)/width))
	for i, v := range values {
		img.SetRGBA(i%width, i/width, color.RGBA{v, v, v, 255})
	}
	return img
}

func row(img *image.RGBA, y int) []uint8 {
	var out []uint8
	for x := range img.Rect.Dx() {
		out = append(out, img.RGBAAt(x, y).R)
	}
	return out
}

func rect(x0, y0, x1, y1 float64) play.Rect {
	return play.Rect{Min: play.Point{X: x0, Y: y0}, Max: play.Point{X: x1, Y: y1}}
}

func TestBlitStretch(t *testing.T) {
	src := gray(4, 0, 100, 200, 40)
	for _, tt := range []struct {
		name      string
		dest      play.Rect
		from      image.Rectangle
		flip      bool
		rop       wmf.ROP3
		antialias bool
		want      [6]uint8
	}{
		{"same size", rect(1, 0, 5, 1), src.Rect, false, wmf.ROP3SrcCopy, true, [6]uint8{9, 0, 100, 200, 40, 9}},
		{"flipped", rect(1, 0, 5, 1), src.Rect, true, wmf.ROP3SrcCopy, true, [6]uint8{9, 40, 200, 100, 0, 9}},
		{"part", rect(0, 0, 2, 1), image.Rect(1, 0, 3, 1), false, wmf.ROP3SrcCopy, true, [6]uint8{100, 200, 9, 9, 9, 9}},
		{"larger", rect(0, 0, 6, 1), image.Rect(1, 0, 3, 1), false, wmf.ROP3SrcCopy, true, [6]uint8{100, 100, 100, 200, 200, 200}},
		{"smaller", rect(0, 0, 2, 1), src.Rect, false, wmf.ROP3SrcCopy, true, [6]uint8{50, 120, 9, 9, 9, 9}},
		{"smaller without averages", rect(0, 0, 2, 1), src.Rect, false, wmf.ROP3SrcCopy, false, [6]uint8{100, 40, 9, 9, 9, 9}},
		{"uneven", rect(0, 0, 3, 1), src.Rect, false, wmf.ROP3SrcCopy, true, [6]uint8{25, 150, 80, 9, 9, 9}},
		{"smaller with an operation", rect(0, 0, 2, 1), src.Rect, false, wmf.ROP3SrcInvert, true, [6]uint8{100 ^ 9, 40 ^ 9, 9, 9, 9, 9}},
		{"cut by the image", rect(-2, -5, 2, 9), src.Rect, false, wmf.ROP3SrcCopy, true, [6]uint8{200, 40, 9, 9, 9, 9}},
		{"outside", rect(-9, 0, -5, 1), src.Rect, false, wmf.ROP3SrcCopy, true, [6]uint8{9, 9, 9, 9, 9, 9}},
		{"far outside", rect(-1e12, -1e12, 1e12, -1e11), src.Rect, false, wmf.ROP3SrcCopy, true, [6]uint8{9, 9, 9, 9, 9, 9}},
	} {
		img := gray(6, 9, 9, 9, 9, 9, 9)
		newDevice(context.Background(), img, tt.antialias).Blit(&play.Blit{Dest: tt.dest, Source: src, SourceRect: tt.from, FlipX: tt.flip, ROP: tt.rop})
		if got := [6]uint8(row(img, 0)); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestBlitPattern(t *testing.T) {
	img := gray(6, 9, 9, 9, 9, 9, 9)
	d := newDevice(context.Background(), img, true)
	d.SetClip(&play.Clip{Rects: []play.Rect{rect(0, 0, 5, 1)}})
	b := play.Brush{Pattern: gray(2, 0, 255), Scale: 2}
	d.Blit(&play.Blit{Dest: rect(0, 0, 6, 1), Brush: b, ROP: 0x000A0329})
	if got, want := [6]uint8(row(img, 0)), [6]uint8{9, 9, 0, 0, 9, 9}; got != want {
		t.Errorf("got %v, want %v", got, want)
	}

	// A transparent image counts as white.
	img = image.NewRGBA(image.Rect(0, 0, 1, 1))
	newDevice(context.Background(), img, true).Blit(&play.Blit{Dest: rect(0, 0, 1, 1), ROP: wmf.ROP3DstInvert})
	if got := img.RGBAAt(0, 0); got != (color.RGBA{A: 255}) {
		t.Errorf("got %v", got)
	}
}

func TestFloodFill(t *testing.T) {
	gray8 := func(v uint8) color.RGBA { return color.RGBA{v, v, v, 255} }
	fill := play.Brush{Color: gray8(7)}
	picture := []uint8{
		0, 0, 0, 0, 0,
		0, 9, 0, 9, 0,
		0, 9, 9, 9, 0,
		0, 0, 0, 0, 9,
	}
	for _, tt := range []struct {
		name string
		at   play.Point
		f    play.Flood
		want int // pixels filled
	}{
		{"surface", play.Point{X: 1, Y: 1}, play.Flood{Brush: fill, Color: gray8(9), Surface: true}, 5},
		{"other surface", play.Point{X: 0, Y: 0}, play.Flood{Brush: fill, Color: gray8(9), Surface: true}, 0},
		{"border", play.Point{X: 1, Y: 1}, play.Flood{Brush: fill, Color: gray8(0)}, 5},
		{"on the border", play.Point{X: 0, Y: 0}, play.Flood{Brush: fill, Color: gray8(0)}, 0},
		{"no border", play.Point{X: 0, Y: 0}, play.Flood{Brush: fill, Color: gray8(200)}, 20},
		{"outside", play.Point{X: -1, Y: 0}, play.Flood{Brush: fill, Color: gray8(200)}, 0},
	} {
		img := gray(5, picture...)
		newDevice(context.Background(), img, false).FloodFill(tt.at, tt.f)
		n := 0
		for y := range 4 {
			for _, v := range row(img, y) {
				if v == 7 {
					n++
				}
			}
		}
		if n != tt.want {
			t.Errorf("%s: filled %d pixels, want %d", tt.name, n, tt.want)
		}
	}
}

// A fill stays inside thin antialiased borders of any direction.
func TestFloodFillAntialiased(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	d := newDevice(context.Background(), img, true)
	p := path(true, play.Point{X: 50, Y: 3}, play.Point{X: 93, Y: 41}, play.Point{X: 61, Y: 95}, play.Point{X: 4, Y: 60})
	d.StrokePath(p, play.Pen{Color: color.RGBA{A: 255}, Width: 1}, wmf.ROP2CopyPen)
	red := color.RGBA{255, 0, 0, 255}
	d.FloodFill(play.Point{X: 50, Y: 50}, play.Flood{Brush: play.Brush{Color: red}, Color: color.RGBA{A: 255}})
	if img.RGBAAt(50, 50) != red || img.RGBAAt(50, 80) != red {
		t.Error("the inside is not filled")
	}
	for _, pt := range []image.Point{{0, 0}, {99, 0}, {0, 99}, {99, 99}} {
		if got := img.RGBAAt(pt.X, pt.Y); got.A != 0 {
			t.Errorf("%v: got %v", pt, got)
		}
	}
}
