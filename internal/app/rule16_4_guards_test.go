package app_test

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule164PNGHeader is the start of a PNG that claims w×h pixels: enough for a decoder's
// size check, nothing to decode.
func rule164PNGHeader(w, h uint32) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 2 // 8-bit RGB
	binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

// 16 §4.4: a description image over 40 megapixels or a download over 16 MB is refused before
// it is decoded, and nothing is cached for it; a small picture is cached at its own size,
// never enlarged to the 720 px cache width.
func TestRule164DescImageLimits(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	small := func() []byte {
		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 100, 50)))
		return b.Bytes()
	}()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/huge.png": // 8000 × 6000 = 48 megapixels
			w.Write(rule164PNGHeader(8000, 6000))
		case "/edge.png": // 40 megapixels exactly is still allowed past the size check
			w.Write(rule164PNGHeader(8000, 5000))
		case "/big.png": // 16 MB and one byte
			w.Write(bytes.Repeat([]byte{0}, 16<<20+1))
		case "/small.png":
			w.Write(small)
		}
	}))
	t.Cleanup(srv.Close)

	if _, _, _, err := e.App.DescImage(srv.URL + "/huge.png"); err == nil || !strings.Contains(err.Error(), "size") {
		t.Errorf("a 48-megapixel picture: %v, want a size refusal", err)
	}
	if _, _, _, err := e.App.DescImage(srv.URL + "/edge.png"); err == nil || strings.Contains(err.Error(), "size out of range") {
		t.Errorf("a 40-megapixel header: %v, want past the size check (then a decode error)", err)
	}
	if _, _, _, err := e.App.DescImage(srv.URL + "/big.png"); err == nil || !strings.Contains(err.Error(), "16 MB") {
		t.Errorf("a download over 16 MB: %v, want refused", err)
	}
	p, w, h, err := e.App.DescImage(srv.URL + "/small.png")
	if err != nil || w != 100 || h != 50 {
		t.Fatalf("a 100×50 picture: %s %d×%d %v, want 100×50 (never enlarged)", p, w, h, err)
	}
	// Only the small picture is in the cache, and no temporary file is left beside it.
	files, _ := os.ReadDir(filepath.Dir(p))
	if len(files) != 1 || files[0].Name() != filepath.Base(p) {
		var names []string
		for _, f := range files {
			names = append(names, f.Name())
		}
		t.Errorf("cache holds %v, want only %s", names, filepath.Base(p))
	}
}
