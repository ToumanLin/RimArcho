package textures

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The zips of RimWorld 1.7's texture cache (gamecache.go; read from caches and measured on
// 1.7.5041, 2026-12-27, docs/research/2026-12-27_test-run-texture-cache.md): one per content
// folder, <folder name, spaces as _>-<hash>.zip, the hash the first 8 bytes of the SHA-256 of
// the folder's path as the game sees it; the zip's comment is that path. "pages.<hash>.zip"
// holds the game folder's atlas pages, by content. The game takes a zip copied under another
// path's name as its own, and encodes again what is missing, damaged or changed in it.

// ErrNotGameZip: the file is not a zip of the game's texture cache as described above.
var ErrNotGameZip = errors.New("not a zip of the game's texture cache")

const eocdLen = 22 // a zip's end record without its comment

// GameZipName is the name of the zip of the content folder at path.
func GameZipName(path string) string {
	return strings.ReplaceAll(filepath.Base(path), " ", "_") + "-" + gameZipHash(path) + ".zip"
}

func gameZipHash(path string) string {
	h := sha256.Sum256([]byte(path))
	return hex.EncodeToString(h[:8])
}

// GameZipPath reads the content folder a cache zip belongs to: its comment, which the hash in
// its name must confirm.
func GameZipPath(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	_, path, err := gameZipEnd(f, fi.Size())
	if err != nil {
		return "", err
	}
	if name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)); path == "" || !strings.HasSuffix(name, gameZipHash(path)) {
		return "", ErrNotGameZip
	}
	return path, nil
}

// gameZipEnd finds the end record of a zip of size bytes: where it starts, and the comment.
func gameZipEnd(r io.ReaderAt, size int64) (at int64, comment string, err error) {
	n := min(size, eocdLen+1<<16-1)
	b := make([]byte, n)
	if _, err := r.ReadAt(b, size-n); err != nil && err != io.EOF {
		return 0, "", err
	}
	for i := bytes.LastIndex(b, []byte("PK\x05\x06")); i >= 0; i = bytes.LastIndex(b[:i], []byte("PK\x05\x06")) {
		if len(b)-i >= eocdLen && i+eocdLen+int(binary.LittleEndian.Uint16(b[i+20:])) == len(b) {
			return size - n + int64(i), string(b[i+eocdLen:]), nil
		}
	}
	return 0, "", ErrNotGameZip
}

// CopyGameZip copies the cache zip src to dst, a new file, as the zip of the content folder
// path. src is only read; dst appears whole or not at all. A src that changes meanwhile (the
// game writes its zips in place) is an error.
func CopyGameZip(ctx context.Context, src, dst, path string) (size int64, err error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	before, err := in.Stat()
	if err != nil {
		return 0, err
	}
	end, _, err := gameZipEnd(in, before.Size())
	if err != nil {
		return 0, err
	}
	rec := make([]byte, eocdLen)
	if _, err := in.ReadAt(rec, end); err != nil {
		return 0, err
	}
	if len(path) >= 1<<16 {
		return 0, ErrNotGameZip
	}
	binary.LittleEndian.PutUint16(rec[20:], uint16(len(path)))
	tmp := dst + GameZipTemp
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			out.Close()
			os.Remove(tmp)
		}
	}()
	buf := make([]byte, 1<<20)
	if _, err = io.CopyBuffer(struct{ io.Writer }{out}, &ctxReader{ctx, io.NewSectionReader(in, 0, end)}, buf); err != nil {
		return 0, err
	}
	if _, err = out.Write(append(rec, path...)); err != nil {
		return 0, err
	}
	if err = out.Close(); err != nil {
		return 0, err
	}
	after, err := os.Stat(src)
	if err != nil {
		return 0, err
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		err = errors.New("it changed while it was copied")
		return 0, err
	}
	if err = os.Rename(tmp, dst); err != nil {
		return 0, err
	}
	return end + eocdLen + int64(len(path)), nil
}

// GameZipTemp ends the name of a copy that is not whole yet.
const GameZipTemp = ".archo-tmp"

// ctxReader stops a copy when ctx is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c *ctxReader) Read(b []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(b)
}
