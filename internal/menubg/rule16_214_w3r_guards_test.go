package menubg

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

// 16 §2.14: menu pairs are named menu-shared-v1-<sha256 first 12 bytes of the lowercase
// packageId>-1920.jpg / -480.jpg, independent of the game's path, version and language.
func TestRule16214MenuPairNames(t *testing.T) {
	cache := t.TempDir()
	sum := sha256.Sum256([]byte("ludeon.rimworld.royalty"))
	base := filepath.Join(cache, "menu-shared-v1-"+hex.EncodeToString(sum[:12]))
	it := cacheItem(cache, expansion{Name: "Royalty", Mod: "Ludeon.RimWorld.Royalty"})
	if it.Full != base+"-1920.jpg" || it.Thumb != base+"-480.jpg" {
		t.Fatalf("pair %q %q, want %q -1920/-480", it.Full, it.Thumb, base)
	}
}

// 16 §2.14: ZIP menu entries are read up to 128 MiB; DDS sides up to 16384 and up to 40
// Mpx, checked from the header before any pixel buffer.
func TestRule16214DecodingLimits(t *testing.T) {
	if maxMenuTexture != 128<<20 {
		t.Fatalf("maxMenuTexture = %d, want 128 MiB", maxMenuTexture)
	}
	header := func(w, h uint32) []byte {
		b := make([]byte, 128)
		copy(b, "DDS ")
		binary.LittleEndian.PutUint32(b[4:], 124)
		binary.LittleEndian.PutUint32(b[12:], h)
		binary.LittleEndian.PutUint32(b[16:], w)
		binary.LittleEndian.PutUint32(b[76:], 32)
		copy(b[84:], "DXT1")
		return b
	}
	for _, c := range []struct {
		w, h uint32
		ok   bool
	}{{16384, 2000, true}, {16385, 64, false}, {64, 16385, false}, {8000, 6000, false}, {8000, 5000, true}} {
		_, err := ReadDDS(bytes.NewReader(header(c.w, c.h)))
		sizeErr := err != nil && strings.Contains(err.Error(), "supported 2D image size")
		if sizeErr == c.ok {
			t.Errorf("%dx%d: %v", c.w, c.h, err)
		}
	}
}
