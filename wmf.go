// Package wmf reads and writes Windows Metafile (WMF) files.
//
// A metafile is a list of records, each a recorded call to the Windows GDI
// drawing API. [Parse] reads a whole file, and [Reader] reads one record at a
// time. Both also read files compressed with gzip, which are usually named .wmz.
// [File.Encode] writes a file.
package wmf

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	placeableKey  = 0x9AC6CDD7
	placeableSize = 22
	headerSize    = 18
	recordHeader  = 6 // size and function fields

	smallRecord = 4096 // records up to this size are allocated before reading
	maxWarnings = 1000

	gzipMagic = "\x1f\x8b"
	// maxDecompressed is the largest size of a compressed file after
	// decompression, in bytes.
	maxDecompressed = 1 << 25
)

var (
	// ErrFormat is returned when the input is not a WMF file.
	ErrFormat = errors.New("wmf: not a metafile")
	// ErrRecordSize is returned when a record is smaller than its own header.
	// The records after it cannot be located.
	ErrRecordSize = errors.New("wmf: invalid record size")
	// ErrTooLarge is returned when a compressed file holds more than 32 MiB. To
	// read a larger one, decompress it before passing it to this package.
	ErrTooLarge = errors.New("wmf: decompressed file is too large")
)

// File is a parsed metafile.
type File struct {
	Placeable *Placeable // nil when the file has no placeable header
	Header    Header
	Records   []Record  // excludes the EOF record
	Warnings  []Warning // at most about 1000
}

// Placeable is the optional header that gives an image its size.
type Placeable struct {
	Handle   uint16
	Bounds   Rect   // in logical units
	Inch     uint16 // logical units per inch
	Reserved uint32
	Checksum uint16
}

// Header is the standard metafile header.
type Header struct {
	Type       MetafileType
	HeaderSize uint16 // in 16-bit words
	Version    uint16 // 0x0100 or 0x0300
	// Size is the length of the metafile in 16-bit words. It is often wrong:
	// some writers include the placeable header.
	Size      uint32
	Objects   uint16 // size of the object table
	MaxRecord uint32 // size of the largest record in 16-bit words
	Members   uint16 // unused
}

// Warning is a recoverable problem in a file.
type Warning struct {
	Offset int64 // from the start of the file, after decompression
	Record int   // index of the record, or -1 when not specific to a record
	Err    error
}

func (w Warning) String() string {
	if w.Record < 0 {
		return fmt.Sprintf("offset %d: %v", w.Offset, w.Err)
	}
	return fmt.Sprintf("offset %d: record %d: %v", w.Offset, w.Record, w.Err)
}

// Parse reads a metafile. If reading fails after the headers, the returned File
// holds the records before the failure and the error is also returned.
func Parse(r io.Reader) (*File, error) {
	rd, err := NewReader(r)
	if err != nil {
		return nil, err
	}
	f := &File{Placeable: rd.placeable, Header: rd.header}
	for {
		rec, err := rd.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			f.Warnings = rd.warnings
			return f, err
		}
		f.Records = append(f.Records, rec)
	}
	switch _, err := rd.r.Peek(1); {
	case err == nil:
		rd.warn(-1, errors.New("data after the EOF record"))
	case !errors.Is(err, io.EOF):
		rd.warn(-1, fmt.Errorf("reading after the EOF record: %w", err))
	}
	f.Warnings = rd.warnings
	return f, nil
}

// Reader reads records from a metafile.
type Reader struct {
	r         *bufio.Reader
	placeable *Placeable
	header    Header
	warnings  []Warning
	start     int64 // offset of the standard header
	offset    int64
	index     int
	err       error // returned by every later call to Next
}

// NewReader reads the headers of a metafile. The Reader may read more from r
// than it returns.
func NewReader(r io.Reader) (*Reader, error) {
	rd := &Reader{r: bufio.NewReader(r)}
	if magic, err := rd.r.Peek(len(gzipMagic)); err == nil && string(magic) == gzipMagic {
		z, err := gzip.NewReader(rd.r)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrFormat, err)
		}
		rd.r = bufio.NewReader(&limitedReader{r: z, n: maxDecompressed})
	}
	if key, err := rd.r.Peek(4); err == nil && binary.LittleEndian.Uint32(key) == placeableKey {
		if err := rd.readPlaceable(); err != nil {
			return nil, err
		}
	}
	if err := rd.readHeader(); err != nil {
		return nil, err
	}
	return rd, nil
}

// Placeable returns the placeable header, or nil if the file has none.
func (r *Reader) Placeable() *Placeable { return r.placeable }

// Header returns the standard header.
func (r *Reader) Header() Header { return r.header }

// Warnings returns the problems found so far.
func (r *Reader) Warnings() []Warning { return r.warnings }

// Next returns the next record. It returns [io.EOF] at the EOF record, or at
// the end of the input if that record is missing. It returns
// [io.ErrUnexpectedEOF] if the input ends inside a record.
//
// A record that is unknown or has invalid contents is returned as a
// [RawRecord].
func (r *Reader) Next() (Record, error) {
	if r.err != nil {
		return nil, r.err
	}
	rec, err := r.next()
	if err != nil {
		r.err = err
		return nil, err
	}
	r.index++
	return rec, nil
}

func (r *Reader) next() (Record, error) {
	var head [recordHeader]byte
	n, err := io.ReadFull(r.r, head[:])
	if errors.Is(err, io.EOF) {
		r.warn(-1, errors.New("missing EOF record"))
		return nil, io.EOF
	}
	if err != nil {
		r.offset += int64(n)
		return nil, fmt.Errorf("wmf: reading record %d: %w", r.index, err)
	}
	size := binary.LittleEndian.Uint32(head[:])
	fn := Function(binary.LittleEndian.Uint16(head[4:]))
	if fn == FuncEOF {
		r.offset += recordHeader
		if words := (r.offset - r.start) / 2; words != int64(r.header.Size) {
			r.warn(-1, fmt.Errorf("header size is %d words, but records end at %d", r.header.Size, words))
		}
		return nil, io.EOF
	}
	if size < recordHeader/2 {
		return nil, fmt.Errorf("%w: record %d at offset %d has size %d", ErrRecordSize, r.index, r.offset, size)
	}

	want := int64(size)*2 - recordHeader
	body, err := r.readBody(want)
	if err != nil {
		return nil, fmt.Errorf("wmf: reading record %d (%v) at offset %d: got %d of %d bytes: %w",
			r.index, fn, r.offset, len(body), want, err)
	}
	rec, err := decodeRecord(fn, size, body)
	if err != nil {
		r.warn(r.index, fmt.Errorf("%v: %w", fn, err))
		rec = RawRecord{Func: fn, Params: body}
	}
	r.offset += recordHeader + want
	return rec, nil
}

// readBody reads n bytes. On failure it returns the bytes before the error.
func (r *Reader) readBody(n int64) ([]byte, error) {
	if n <= smallRecord {
		b := make([]byte, n)
		got, err := io.ReadFull(r.r, b)
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return b[:got], err
	}
	// The size is untrusted, so the buffer grows with the data actually read.
	var buf bytes.Buffer
	_, err := io.CopyN(&buf, r.r, n)
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return buf.Bytes(), err
}

// warn adds a warning. After maxWarnings it adds one that says so, and drops the
// rest.
func (r *Reader) warn(record int, err error) {
	if len(r.warnings) > maxWarnings {
		return
	}
	if len(r.warnings) == maxWarnings {
		record, err = -1, errors.New("too many warnings, the rest are left out")
	}
	r.warnings = append(r.warnings, Warning{Offset: r.offset, Record: record, Err: err})
}

func (r *Reader) readPlaceable() error {
	var b [placeableSize]byte
	if err := r.readFull(b[:]); err != nil {
		return err
	}
	p := params{b: b[4:]}
	r.placeable = &Placeable{
		Handle:   p.u16(),
		Bounds:   p.rect(),
		Inch:     p.u16(),
		Reserved: p.u32(),
		Checksum: p.u16(),
	}
	if sum := placeableChecksum(b[:placeableSize-2]); sum != r.placeable.Checksum {
		r.warn(-1, fmt.Errorf("placeable checksum is %#04x, want %#04x", r.placeable.Checksum, sum))
	}
	r.offset = placeableSize
	r.start = r.offset
	return nil
}

// placeableChecksum returns the checksum of a placeable header, given the bytes
// before the checksum field.
func placeableChecksum(b []byte) uint16 {
	var sum uint16
	for ; len(b) >= 2; b = b[2:] {
		sum ^= binary.LittleEndian.Uint16(b)
	}
	return sum
}

func (r *Reader) readHeader() error {
	var b [headerSize]byte
	if err := r.readFull(b[:]); err != nil {
		return err
	}
	p := params{b: b[:]}
	r.header = Header{
		Type:       MetafileType(p.u16()),
		HeaderSize: p.u16(),
		Version:    p.u16(),
		Size:       p.u32(),
		Objects:    p.u16(),
		MaxRecord:  p.u32(),
		Members:    p.u16(),
	}
	if (r.header.Type != TypeMemory && r.header.Type != TypeDisk) || r.header.HeaderSize != headerSize/2 {
		return ErrFormat
	}
	r.offset += headerSize
	return nil
}

// readFull reads part of a header. Input too short to hold it is not a metafile.
func (r *Reader) readFull(b []byte) error {
	_, err := io.ReadFull(r.r, b)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %w", ErrFormat, err)
	}
	if err != nil {
		return fmt.Errorf("wmf: reading header: %w", err)
	}
	return nil
}

// limitedReader returns [ErrTooLarge] if r has more than n bytes.
type limitedReader struct {
	r io.Reader
	n int64 // bytes left
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if int64(len(p)) > l.n+1 {
		p = p[:l.n+1]
	}
	n, err := l.r.Read(p)
	if int64(n) > l.n {
		n, err = int(l.n), ErrTooLarge
	}
	l.n -= int64(n)
	return n, err
}
