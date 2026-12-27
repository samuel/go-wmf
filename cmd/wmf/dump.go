package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"samuelks.com/wmf"
)

func runDump(args []string, w *bufio.Writer) error {
	fs := flag.NewFlagSet("dump", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "write JSON")
	names, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(names) != 1 {
		return errUsage
	}
	m, err := parseFile(names[0])
	if m == nil {
		return err
	}
	if *asJSON {
		return errors.Join(err, dumpJSON(w, m))
	}
	dumpText(w, m)
	return err
}

func dumpText(w *bufio.Writer, m *wmf.File) {
	if m.Placeable != nil {
		fmt.Fprintf(w, "placeable %s\n", formatFields(convert(reflect.ValueOf(*m.Placeable))))
	}
	fmt.Fprintf(w, "header %s\n", formatFields(convert(reflect.ValueOf(m.Header))))
	for i, r := range m.Records {
		fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("%6d %v %s", i, r.Function(), formatFields(recordFields(r))), " "))
	}
	for _, warn := range m.Warnings {
		fmt.Fprintf(w, "warning: %v\n", warn)
	}
}

func dumpJSON(w *bufio.Writer, m *wmf.File) error {
	out := object{}
	if m.Placeable != nil {
		out = append(out, field{"Placeable", convert(reflect.ValueOf(*m.Placeable))})
	}
	records := make([]any, len(m.Records))
	for i, r := range m.Records {
		records[i] = append(object{{"Function", r.Function().String()}}, recordFields(r)...)
	}
	warnings := make([]any, len(m.Warnings))
	for i, warn := range m.Warnings {
		warnings[i] = warn.String()
	}
	out = append(out,
		field{"Header", convert(reflect.ValueOf(m.Header))},
		field{"Records", records},
		field{"Warnings", warnings},
	)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	return enc.Encode(out)
}

func recordFields(r wmf.Record) object {
	if raw, ok := r.(wmf.RawRecord); ok {
		return object{{"Raw", hex.EncodeToString(raw.Params)}}
	}
	o, ok := convert(reflect.ValueOf(r)).(object)
	if !ok {
		return nil
	}
	return o
}

type field struct {
	name  string
	value any
}

// object is a JSON object that keeps its fields in order.
type object []field

// MarshalJSON implements [json.Marshaler].
func (o object) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, f := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		v, err := json.Marshal(f.value)
		if err != nil {
			return nil, err
		}
		buf.WriteString(strconv.Quote(f.name))
		buf.WriteByte(':')
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// convert turns a record field into objects, slices, strings, numbers, booleans,
// and nil. Enums become their names and bytes become hex.
func convert(v reflect.Value) any {
	switch x := v.Interface().(type) {
	case wmf.DIB:
		return convertDIB(x)
	case wmf.Point:
		return []any{x.X, x.Y}
	case fmt.Stringer:
		return x.String()
	case []byte:
		return hex.EncodeToString(x)
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		return convert(v.Elem())
	case reflect.Struct:
		o := make(object, v.NumField())
		for i := range o {
			o[i] = field{v.Type().Field(i).Name, convert(v.Field(i))}
		}
		return o
	case reflect.Slice:
		s := make([]any, v.Len())
		for i := range s {
			s[i] = convert(v.Index(i))
		}
		return s
	default:
		return v.Interface()
	}
}

// convertDIB describes a bitmap without its pixels.
func convertDIB(d wmf.DIB) any {
	if d == nil {
		return nil
	}
	o := object{{"Bytes", len(d)}}
	h, err := d.Header()
	if err != nil {
		return append(o, field{"Error", err.Error()})
	}
	return append(o, field{"Header", convert(reflect.ValueOf(h))})
}

// formatFields writes an object as space-separated name=value pairs.
func formatFields(v any) string {
	o, ok := v.(object)
	if !ok {
		return format(v)
	}
	parts := make([]string, len(o))
	for i, f := range o {
		parts[i] = f.name + "=" + format(f.value)
	}
	return strings.Join(parts, " ")
}

func format(v any) string {
	switch v := v.(type) {
	case object:
		return "{" + formatFields(v) + "}"
	case []any:
		parts := make([]string, len(v))
		for i, e := range v {
			parts[i] = format(e)
		}
		return "[" + strings.Join(parts, " ") + "]"
	case string:
		if v == "" || strings.ContainsFunc(v, func(r rune) bool { return r <= ' ' || r == '"' || !strconv.IsPrint(r) }) {
			return strconv.Quote(v)
		}
		return v
	case nil:
		return "none"
	default:
		return fmt.Sprint(v)
	}
}
