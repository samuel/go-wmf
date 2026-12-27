package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"samuelks.com/wmf"
	"samuelks.com/wmf/raster"
	"samuelks.com/wmf/svg"
)

func runConvert(args []string) error {
	var opts raster.Options
	opts.Logger = slog.Default()
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	fs.IntVar(&opts.Width, "width", 0, "")
	fs.IntVar(&opts.Height, "height", 0, "")
	fs.Float64Var(&opts.DPI, "dpi", 0, "")
	fs.BoolVar(&opts.NoAntialias, "no-antialias", false, "")
	fs.Func("background", "", func(s string) error {
		b, err := hex.DecodeString(strings.TrimPrefix(s, "#"))
		if err != nil || len(b) != 3 {
			return errors.New("want a color such as ff8000")
		}
		opts.Background = color.RGBA{b[0], b[1], b[2], 255}
		return nil
	})
	names, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(names) != 2 {
		return errUsage
	}
	in, out := names[0], names[1]
	ext := strings.ToLower(filepath.Ext(out))
	switch ext {
	case ".png":
	case ".svg":
		if opts.NoAntialias {
			return errors.New("-no-antialias does not apply to SVG output")
		}
	case ".wmf", ".wmz":
		if fs.NFlag() > 0 {
			return errors.New("the flags do not apply to WMF output")
		}
	default:
		return fmt.Errorf("unsupported output format %q", ext)
	}
	m, err := parseFile(in)
	if err != nil {
		return err
	}
	if ext == ".wmf" || ext == ".wmz" {
		return writeWMF(out, m, ext == ".wmz")
	}
	if ext == ".svg" {
		var b bytes.Buffer
		if err := svg.Write(context.Background(), &b, m, &svg.Options{Options: opts.Options, Background: opts.Background}); err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}
		return os.WriteFile(out, b.Bytes(), 0o666)
	}
	img, err := raster.Render(context.Background(), m, &opts)
	if err != nil {
		return fmt.Errorf("%s: %w", in, err)
	}
	return writePNG(out, img)
}

func writePNG(name string, img image.Image) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	return errors.Join(png.Encode(f, img), f.Close())
}

func writeWMF(name string, m *wmf.File, compress bool) error {
	var b bytes.Buffer
	if compress {
		z := gzip.NewWriter(&b)
		if err := errors.Join(m.Encode(z), z.Close()); err != nil {
			return err
		}
	} else if err := m.Encode(&b); err != nil {
		return err
	}
	return os.WriteFile(name, b.Bytes(), 0o666)
}
