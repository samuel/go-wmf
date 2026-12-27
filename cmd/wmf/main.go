// Command wmf inspects and converts Windows Metafile files.
package main

import (
	"bufio"
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"samuelks.com/wmf"
)

const usage = `usage:
  wmf info file.wmf...         show headers, record counts, and warnings
  wmf dump [-json] file.wmf    show every record
  wmf convert [flags] in.wmf out.png|out.svg|out.wmf|out.wmz
                               convert to an image, or write the metafile again
    -width N, -height N        size in pixels; one alone keeps the shape
    -dpi N                     resolution, when no size is given
    -background RRGGBB         background color; the default is transparent
    -no-antialias              draw hard edges (PNG only)
                               flags do not apply to WMF and WMZ output

Input files can be compressed (.wmz).
`

var errUsage = errors.New("invalid arguments")

func main() {
	err := run(os.Args[1:], os.Stdout)
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(os.Stderr, usage)
	case errors.Is(err, errUsage):
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	case err != nil:
		fmt.Fprintln(os.Stderr, "wmf:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errUsage
	}
	w := bufio.NewWriter(stdout)
	var err error
	switch args[0] {
	case "info":
		err = runInfo(args[1:], w)
	case "dump":
		err = runDump(args[1:], w)
	case "convert":
		err = runConvert(args[1:])
	case "help", "-h", "-help", "--help":
		err = flag.ErrHelp
	default:
		err = errUsage
	}
	return errors.Join(err, w.Flush())
}

// parseArgs parses flags and returns the remaining arguments.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %w", errUsage, err)
	}
	return fs.Args(), nil
}

// parseFile returns what could be read along with any error.
func parseFile(name string) (*wmf.File, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // The file is only read.
	m, err := wmf.Parse(f)
	if err != nil {
		err = fmt.Errorf("%s: %w", name, err)
	}
	return m, err
}

func runInfo(args []string, w *bufio.Writer) error {
	names, err := parseArgs(flag.NewFlagSet("info", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return errUsage
	}
	var errs []error
	for i, name := range names {
		m, err := parseFile(name)
		if err != nil {
			errs = append(errs, err)
		}
		if m == nil {
			continue
		}
		if i > 0 {
			fmt.Fprintln(w)
		}
		writeInfo(w, name, m)
	}
	return errors.Join(errs...)
}

func writeInfo(w *bufio.Writer, name string, m *wmf.File) {
	fmt.Fprintf(w, "%s\n", name)
	if p := m.Placeable; p != nil {
		b := p.Bounds
		fmt.Fprintf(w, "  bounds:   (%d,%d)-(%d,%d), %d units per inch\n", b.Left, b.Top, b.Right, b.Bottom, p.Inch)
		if p.Inch != 0 {
			width, height := int(b.Right)-int(b.Left), int(b.Bottom)-int(b.Top)
			inch := float64(p.Inch)
			fmt.Fprintf(w, "  size:     %.2f x %.2f inches\n", float64(max(width, -width))/inch, float64(max(height, -height))/inch)
		}
	} else {
		fmt.Fprintln(w, "  bounds:   none (no placeable header)")
	}
	h := m.Header
	fmt.Fprintf(w, "  header:   %v, version %#x, %d words, %d objects\n", h.Type, h.Version, h.Size, h.Objects)

	counts := make(map[wmf.Function]int)
	for _, r := range m.Records {
		counts[r.Function()]++
	}
	fmt.Fprintf(w, "  records:  %d\n", len(m.Records))
	funcs := slices.SortedFunc(maps.Keys(counts), func(a, b wmf.Function) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	})
	for _, f := range funcs {
		fmt.Fprintf(w, "    %6d  %v\n", counts[f], f)
	}
	for _, warn := range m.Warnings {
		fmt.Fprintf(w, "  warning:  %v\n", warn)
	}
}
