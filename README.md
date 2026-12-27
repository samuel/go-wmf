# wmf

A Go library and command for reading and writing Windows Metafile (WMF) files, and converting them to images and SVG.

The parser decodes every record type in [MS-WMF]. Rendering supports shapes, pens and brushes of all kinds,
text, bitmaps, clipping, regions, palettes, flood fills, and raster operations.

The API documentation is at [pkg.go.dev/samuelks.com/wmf](https://pkg.go.dev/samuelks.com/wmf).

[MS-WMF]: https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-wmf/4813e7fd-52d0-4f42-965f-228c8b7488d2

## Library

```go
f, err := wmf.Parse(r)
if err != nil {
	return err
}
for _, rec := range f.Records {
	switch rec := rec.(type) {
	case wmf.Polygon:
		fmt.Println(rec.Points)
	case wmf.RawRecord:
		fmt.Println("not decoded:", rec.Func)
	}
}
```

Use `wmf.NewReader` to read one record at a time.

Both also read files compressed with gzip (`.wmz`). These can hold up to 32 MiB of data, because a tiny file could
otherwise use a lot of memory. To read a larger one, pass it through `gzip.NewReader` first. `image.Decode` does not
recognize compressed files.

Real files often break the specification. Problems that can be worked around are listed in `File.Warnings`. A record
with invalid contents becomes a `RawRecord`. If a file is cut short, `Parse` returns the records it read along with the
error.

`DIB.Decode` and `Bitmap16.Decode` return the pixels of a bitmap record. JPEG, PNG, and CMYK bitmaps are not supported.

Text is returned as bytes, because its encoding depends on the font selected when it is drawn.

### Writing

```go
f := &wmf.File{
	Placeable: &wmf.Placeable{Bounds: wmf.Rect{Right: 1000, Bottom: 500}, Inch: 1000},
	Records: []wmf.Record{
		wmf.SetWindowExt{Width: 1000, Height: 500},
		wmf.CreateBrushIndirect{Color: 0x0000FF}, // red, in object slot 0
		wmf.SelectObject{Object: 0},
		wmf.Ellipse{Bounds: wmf.Rect{Right: 1000, Bottom: 500}},
	},
}
err := f.Encode(w)
```

`Encode` works out the sizes, the size of the object table, and the checksum. It returns an error for values that do not
fit the format, but does not check that the records make sense. To write a `.wmz` file, pass it a `gzip.Writer`.

### Rendering

```go
import "samuelks.com/wmf/raster"

img, err := raster.Render(ctx, f, &raster.Options{
	Width:      800,         // the height follows
	Background: color.White, // the default is transparent
})
```

Importing `raster` also registers the format with `image.Decode`. Output is antialiased unless `NoAntialias` is set.
Without a width or height, the size comes from the placeable header at 96 DPI. Set `Logger` to be told which records
were skipped.

WMF files name fonts but do not contain them. By default, text is drawn with the [Go fonts], narrowed to about the
width of the font they replace. They cover Latin, Greek, and Cyrillic, and the Symbol font is mapped to them. To use
other fonts, set `Fonts` to a `play.FontSource`:

```go
type fonts struct{ arial *sfnt.Font } // from golang.org/x/image/font/sfnt

func (f fonts) Font(lf wmf.LogFont) (*sfnt.Font, error) {
	if lf.FaceName.String() == "Arial" {
		return f.arial, nil
	}
	return nil, nil // use a built-in font
}
```

Characters are drawn one by one in the order of the file, so Arabic letters are not joined, and right-to-left text is
not reordered. Text in the Johab character set and text stored as glyph indexes are not supported.

[Go fonts]: https://go.dev/blog/go-fonts

A small file can take minutes to draw, for example with one huge self-crossing polygon. `Render` stops and returns an
error when its context is done, so use `context.WithTimeout` for files that are not trusted. `Options.MaxPixels` limits
the size of the image, and the memory for other data is roughly in proportion to the size of the file. `image.Decode` has no time limit.

### SVG

```go
import "samuelks.com/wmf/svg"

err := svg.Write(ctx, w, f, nil)
```

- Text becomes outlines, so it looks the same everywhere but cannot be selected or searched.
- Raster operations such as XOR become blend modes. The result is exact for black, white, and pure colors, and
  approximate for others. Viewers without support for `mix-blend-mode` show the wrong colors for them.
- Flood fills, and bitmaps combined with a pattern brush, are left out and reported to `Logger`.

`Options.MaxSize` limits the size of the output.

### Other output

To draw on something else, implement `play.Device` and pass it to `play.Play`. It receives paths,
bitmaps, and clip areas in output coordinates. `Play` checks its context between records, and a slow device should check
it too.

## Command

```
go install samuelks.com/wmf/cmd/wmf@latest

wmf info file.wmf...         show headers, record counts, and warnings
wmf dump [-json] file.wmf    show every record
wmf convert [flags] in.wmf out.png|out.svg|out.wmf|out.wmz
                             convert to an image, or write the metafile again
```

`wmf help` lists the flags. Input files can be compressed (`.wmz`).

## License

MIT. See [LICENSE](LICENSE).
