package raster

import (
	"image"
	"image/color"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"samuelks.com/wmf"
	"samuelks.com/wmf/play"
)

// TestReference compares metafiles in WMF_SAMPLES with the PNGs of the same name
// in WMF_REFERENCE, which must be drawn at 72 DPI on white without antialiasing.
func TestReference(t *testing.T) {
	samples, reference := os.Getenv("WMF_SAMPLES"), os.Getenv("WMF_REFERENCE")
	if samples == "" || reference == "" {
		t.Skip("WMF_SAMPLES and WMF_REFERENCE are not set")
	}
	names, err := filepath.Glob(filepath.Join(samples, "*.wmf"))
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no metafiles found")
	}
	for _, name := range names {
		base := strings.TrimSuffix(filepath.Base(name), ".wmf")
		t.Run(base, func(t *testing.T) {
			t.Parallel()
			got := renderFile(t, name)
			want := readImage(t, filepath.Join(reference, base+".png"))
			if got.Bounds() != want.Bounds() {
				t.Fatalf("size is %v, want %v", got.Bounds().Max, want.Bounds().Max)
			}
			diff, far := compare(got, want)
			total := float64(got.Rect.Dx() * got.Rect.Dy())
			t.Logf("%.3f%% of pixels differ, %.4f%% by more than a pixel", 100*diff/total, 100*far/total)
			if diff > 0.04*total || far > 0.005*total {
				t.Error("too many pixels differ")
			}
		})
	}
}

func renderFile(t *testing.T, name string) *image.RGBA {
	t.Helper()
	r, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close() //nolint:errcheck // The file is only read.
	f, err := wmf.Parse(r)
	if err != nil {
		t.Fatal(err)
	}
	opts := &Options{DPI: 72, Background: color.White, NoAntialias: true}
	matchReference(t, f, &opts.Options)
	img, err := Render(t.Context(), f, opts)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// matchReference changes a file to be drawn the way ImageMagick does. It leaves
// out polygons with two points, and fits everything in the file, including those
// polygons and the width of lines, to the image.
func matchReference(t *testing.T, f *wmf.File, opts *play.Options) {
	t.Helper()
	w, h, err := play.Size(t.Context(), f, opts)
	if err != nil {
		t.Fatal(err)
	}
	var e extent
	if err := play.Play(t.Context(), f, &e, opts); err != nil {
		t.Fatal(err)
	}
	var org, ext int
	for i, r := range f.Records {
		switch r.(type) {
		case wmf.SetWindowOrg:
			org = i
		case wmf.SetWindowExt:
			ext = i
		}
	}
	o, x := f.Records[org].(wmf.SetWindowOrg), f.Records[ext].(wmf.SetWindowExt)
	sx, sy := float64(x.Width)/float64(w), float64(x.Height)/float64(h)
	o.Point.X += int16(math.Round(e.min.X * sx))
	o.Point.Y += int16(math.Round(e.min.Y * sy))
	x.Width = int16(math.Round((e.max.X - e.min.X) * sx))
	x.Height = int16(math.Round((e.max.Y - e.min.Y) * sy))
	f.Records[org], f.Records[ext] = o, x
	f.Records = slices.DeleteFunc(f.Records, func(r wmf.Record) bool {
		p, ok := r.(wmf.Polygon)
		return ok && len(p.Points) < 3
	})
}

// extent is a [play.Device] that finds the area drawn on.
type extent struct {
	set      bool
	min, max play.Point
}

func (e *extent) SetClip(*play.Clip) {}

func (e *extent) Blit(*play.Blit) {}

func (e *extent) FloodFill(play.Point, play.Flood) {}

func (e *extent) FillPath(p *play.Path, _ play.FillRule, _ play.Brush, _ wmf.ROP2) { e.add(p, 0) }

func (e *extent) StrokePath(p *play.Path, pen play.Pen, _ wmf.ROP2) { e.add(p, pen.Width/2) }

func (e *extent) add(p *play.Path, margin float64) {
	for _, pt := range p.Points {
		if !e.set {
			e.set, e.min, e.max = true, pt, pt
		}
		e.min.X, e.min.Y = min(e.min.X, pt.X-margin), min(e.min.Y, pt.Y-margin)
		e.max.X, e.max.Y = max(e.max.X, pt.X+margin), max(e.max.Y, pt.Y+margin)
	}
}

func readImage(t *testing.T, name string) image.Image {
	t.Helper()
	r, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close() //nolint:errcheck // The file is only read.
	img, _, err := image.Decode(r)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// compare counts the pixels that differ, and those whose color in one image does
// not appear at or next to the same position in the other.
func compare(got *image.RGBA, want image.Image) (diff, far float64) {
	b := got.Rect
	ref := image.NewRGBA(b)
	for y := range b.Dy() {
		for x := range b.Dx() {
			ref.Set(x, y, want.At(x, y))
		}
	}
	near := func(img *image.RGBA, x, y int, c color.RGBA) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if (image.Point{X: x + dx, Y: y + dy}).In(b) && img.RGBAAt(x+dx, y+dy) == c {
					return true
				}
			}
		}
		return false
	}
	for y := range b.Dy() {
		for x := range b.Dx() {
			g, w := got.RGBAAt(x, y), ref.RGBAAt(x, y)
			if g == w {
				continue
			}
			diff++
			if !near(ref, x, y, g) || !near(got, x, y, w) {
				far++
			}
		}
	}
	return diff, far
}
