package dotnet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// MVID reads an assembly's module version ID, which every build of other code changes: the
// first GUID of the #GUID heap, which the module table's one row names. It reads the PE and
// metadata headers only, so a page can ask for hundreds of files.
func MVID(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return mvid(f)
}

var errNoMVID = errors.New("not a .NET assembly")

func mvid(r io.ReaderAt) (string, error) {
	read := func(off int64, n int) ([]byte, error) {
		b := make([]byte, n)
		if _, err := r.ReadAt(b, off); err != nil {
			return nil, errNoMVID
		}
		return b, nil
	}
	le := binary.LittleEndian
	head, err := read(0, 64)
	if err != nil || string(head[:2]) != "MZ" {
		return "", errNoMVID
	}
	pe := int64(le.Uint32(head[60:]))
	coff, err := read(pe, 24)
	if err != nil || string(coff[:4]) != "PE\x00\x00" {
		return "", errNoMVID
	}
	sections, optSize := int(le.Uint16(coff[6:])), int(le.Uint16(coff[20:]))
	if optSize < 96 || sections > 96 {
		return "", errNoMVID
	}
	opt, err := read(pe+24, optSize)
	if err != nil {
		return "", err
	}
	dirs := 96 // PE32; PE32+ has them 16 bytes later
	if le.Uint16(opt) == 0x20b {
		dirs = 112
	}
	if len(opt) < dirs+15*8 {
		return "", errNoMVID
	}
	table, err := read(pe+24+int64(optSize), sections*40)
	if err != nil {
		return "", err
	}
	at := func(rva uint32) int64 {
		for i := 0; i < sections; i++ {
			s := table[i*40:]
			va, size := le.Uint32(s[12:]), max(le.Uint32(s[8:]), le.Uint32(s[16:]))
			if rva >= va && rva-va < size {
				return int64(rva-va) + int64(le.Uint32(s[20:]))
			}
		}
		return -1
	}
	cli := at(le.Uint32(opt[dirs+14*8:]))
	if cli <= 0 {
		return "", errNoMVID
	}
	h, err := read(cli, 16)
	if err != nil {
		return "", err
	}
	md := at(le.Uint32(h[8:]))
	if md <= 0 {
		return "", errNoMVID
	}
	m, err := read(md, 16)
	if err != nil || string(m[:4]) != "BSJB" {
		return "", errNoMVID
	}
	version := int64(le.Uint32(m[12:]))
	if version > 255 {
		return "", errNoMVID
	}
	// flags, stream count, then each stream's offset, size and padded name (five streams)
	streams := make([]byte, 512)
	n, _ := r.ReadAt(streams, md+16+version)
	streams = streams[:n]
	if len(streams) < 4 {
		return "", errNoMVID
	}
	count := int(le.Uint16(streams[2:]))
	streams = streams[4:]
	for range count {
		if len(streams) < 9 {
			break
		}
		off, size := le.Uint32(streams), le.Uint32(streams[4:])
		end := bytes.IndexByte(streams[8:], 0)
		if end < 0 {
			break
		}
		if string(streams[8:8+end]) == "#GUID" && size >= 16 {
			g, err := read(md+int64(off), 16)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%08x-%04x-%04x-%x-%x", le.Uint32(g), le.Uint16(g[4:]), le.Uint16(g[6:]), g[8:10], g[10:]), nil
		}
		next := 8 + (end/4+1)*4
		if next > len(streams) {
			break
		}
		streams = streams[next:]
	}
	return "", errNoMVID
}

// NoMVID: err says that the file was read and is no .NET assembly.
func NoMVID(err error) bool { return errors.Is(err, errNoMVID) }
