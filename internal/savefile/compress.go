package savefile

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/klauspost/compress/flate"
	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zstd"
)

// Compression is how a save file is stored (12 §1.3): "" for plain XML, as the game
// writes it, or the format a compressing Mod (Save File Compression) wrote the whole file in.
type Compression string

const (
	Plain   Compression = ""
	Zstd    Compression = "zstd"
	Gzip    Compression = "gzip"
	Deflate Compression = "deflate" // raw deflate, no header
)

// sniffSize is how many bytes Detect looks at.
const sniffSize = 4096

var (
	zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}
	gzipMagic = []byte{0x1f, 0x8b, 0x08}
)

// Detect tells the storage of a save from its first bytes, never from its name. Text that
// starts like XML is plain; zstd and gzip have their magic numbers; anything else that
// inflates as raw deflate into the start of an XML document or a save is Deflate. What none of these fits is Plain, so the
// XML reader reports it as it would any other file that is not a save.
func Detect(head []byte) Compression {
	if len(head) == 0 || looksLikeXML(head) {
		return Plain
	}
	switch {
	case bytes.HasPrefix(head, zstdMagic):
		return Zstd
	case bytes.HasPrefix(head, gzipMagic):
		return Gzip
	}
	// Raw deflate has no magic number, so random bytes can inflate to something: only a
	// start the game writes counts.
	var out [64]byte
	n, _ := io.ReadFull(flate.NewReader(bytes.NewReader(head)), out[:])
	if t := bytes.TrimLeft(bytes.TrimPrefix(out[:n], bom), " \t\r\n"); bytes.HasPrefix(t, []byte("<?xml")) || bytes.HasPrefix(t, []byte("<savegame")) {
		return Deflate
	}
	return Plain
}

var bom = []byte{0xef, 0xbb, 0xbf}

// looksLikeXML: b starts, after a byte order mark and white space, with '<'.
func looksLikeXML(b []byte) bool {
	b = bytes.TrimPrefix(b, bom)
	for _, c := range b {
		switch c {
		case ' ', '\t', '\r', '\n':
			continue
		case '<':
			return true
		}
		return false
	}
	return len(b) == 0
}

// Reader reads a save's XML, decompressing it when the file is compressed. Read errors of
// a compressed stream are given as ErrDamaged; a stream that ends early ends the XML (the
// reader then sees a file cut off) and sets Truncated.
type Reader struct {
	io.Reader
	Compression Compression
	// Truncated: the compressed stream ended before its end marker.
	Truncated bool
	dec       io.Reader // the decompressor, nil for plain
	closeDec  func()
}

// ErrDamaged wraps the decompressor's error for a compressed save that does not decode.
var ErrDamaged = errors.New("the compressed save is damaged")

// NewReader reads a save's XML from br, which starts at the file's first byte. A plain
// save is read from br itself, so it costs nothing more than before; Close releases a
// decompressor.
func NewReader(br *bufio.Reader) (*Reader, error) {
	head, err := br.Peek(sniffSize)
	if err != nil && err != io.EOF && !errors.Is(err, bufio.ErrBufferFull) {
		return nil, err
	}
	r := &Reader{Compression: Detect(head)}
	switch r.Compression {
	case Plain:
		r.Reader = br
		return r, nil
	case Zstd:
		d, err := zstd.NewReader(br, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true),
			zstd.WithDecoderMaxWindow(zstdMaxWindow))
		if err != nil {
			return nil, err
		}
		r.dec, r.closeDec = d, d.Close
	case Gzip:
		g, err := gzip.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("%w (gzip): %v", ErrDamaged, err)
		}
		r.dec, r.closeDec = g, func() { g.Close() }
	case Deflate:
		f := flate.NewReader(br)
		r.dec, r.closeDec = f, func() { f.Close() }
	}
	r.Reader = (*decodeReader)(r)
	return r, nil
}

// zstdMaxWindow bounds a zstd save's window, and with it the decoder's memory. Save File
// Compression's highest level (17) uses 8 MB.
const zstdMaxWindow = 64 << 20

// Close releases the decompressor.
func (r *Reader) Close() {
	if r.closeDec != nil {
		r.closeDec()
		r.closeDec = nil
	}
}

type decodeReader Reader

func (d *decodeReader) Read(p []byte) (int, error) {
	n, err := d.dec.Read(p)
	switch {
	case err == nil || err == io.EOF:
	case errors.Is(err, io.ErrUnexpectedEOF):
		d.Truncated = true
		err = io.EOF
	default:
		err = fmt.Errorf("%w (%s): %v", ErrDamaged, d.Compression, err)
	}
	return n, err
}

// OpenFile is an open save: its XML through Reader, and the file itself.
type OpenFile struct {
	*Reader
	File *os.File
	Info os.FileInfo // as stat'ed when opened
}

// Open opens a save for reading its XML, decompressed when it is compressed. bufSize is
// the read buffer (at least sniffSize).
func Open(path string, bufSize int) (*OpenFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	r, err := NewReader(bufio.NewReaderSize(f, max(bufSize, sniffSize)))
	if err != nil {
		f.Close()
		return nil, err
	}
	return &OpenFile{Reader: r, File: f, Info: fi}, nil
}

// Close closes the decompressor and the file.
func (o *OpenFile) Close() error {
	o.Reader.Close()
	return o.File.Close()
}

// ScanSave is Scan over a save opened with NewReader or Open. When a compressed save's XML
// stops early, the rest of the stream is decoded too: damaged compressed data reads as
// broken XML, and the decompressor's own error is the true one (ErrDamaged). A stream
// that ends early leaves the facts' Malformed.EOF and sets r.Truncated.
func ScanSave(r *Reader) (*Facts, error) {
	f, err := Scan(r)
	if err == nil && f.Malformed != nil && r.Compression != Plain {
		if _, err := io.Copy(io.Discard, r); err != nil {
			return f, err
		}
	}
	return f, err
}

// zstdComplete reports whether the zstd frames of f end where the file ends, the last
// block of the last frame marked last: what a cut-off write lacks. It reads only the
// three-byte block headers, not the data (12 §1.7 L0).
func zstdComplete(f io.ReaderAt, size int64) bool {
	var off int64
	var b [14]byte
	for off < size {
		if _, err := f.ReadAt(b[:4], off); err != nil {
			return false
		}
		magic := binary.LittleEndian.Uint32(b[:4])
		if magic&0xfffffff0 == 0x184d2a50 { // skippable frame
			if _, err := f.ReadAt(b[:8], off); err != nil {
				return false
			}
			off += 8 + int64(binary.LittleEndian.Uint32(b[4:8]))
			continue
		}
		if magic != 0xfd2fb528 {
			return false
		}
		off += 4
		if _, err := f.ReadAt(b[:1], off); err != nil {
			return false
		}
		fhd := b[0]
		dictID := [4]int64{0, 1, 2, 4}[fhd&3]
		single := fhd>>5&1 == 1
		fcs := [4]int64{0, 2, 4, 8}[fhd>>6]
		if fcs == 0 && single {
			fcs = 1
		}
		hdr := 1 + dictID + fcs
		if !single {
			hdr++ // window descriptor
		}
		off += hdr
		for {
			if _, err := f.ReadAt(b[:3], off); err != nil {
				return false
			}
			bh := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16
			last, typ, bsize := bh&1 == 1, bh>>1&3, int64(bh>>3)
			switch typ {
			case 1: // RLE: one byte
				bsize = 1
			case 3:
				return false // reserved
			}
			off += 3 + bsize
			if off > size {
				return false
			}
			if last {
				break
			}
		}
		if fhd>>2&1 == 1 {
			off += 4 // content checksum
		}
	}
	return off == size
}
