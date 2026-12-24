package menubg

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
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

// 16 §2.14: 1.7 menu art comes from Assets.zip; on macOS that archive sits beside the program in
// RimWorld.app/Contents/MacOS, not in the game folder (real install, M4, 2026-12-14).
func TestRule16214MacBundleAssetsZip(t *testing.T) {
	game, cache := gameFixture(t), t.TempDir()
	fixtureZIP(t, game, 93, false)
	inBundle := filepath.Join(game, "RimWorld.app", "Contents", "MacOS", "Assets.zip")
	if err := os.MkdirAll(filepath.Dir(inBundle), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(game, "Assets.zip"), inBundle); err != nil {
		t.Fatal(err)
	}
	items, err := Prepare(context.Background(), game, cache, "en")
	if err != nil || len(items) != 2 || !validPair(items[0]) || !validPair(items[1]) {
		t.Fatalf("Mac bundle: %+v %v", items, err)
	}
	if s := Stamp(game); !strings.HasPrefix(s, inBundle) {
		t.Fatalf("stamp %q does not follow the bundle's archive", s)
	}
}

// 16 §2.14: since 1.7.5041 the macOS game keeps Data/ inside RimWorld.app too, so the pictures
// and the DLC the player owns are read there (real install, 2026-12-24).
func TestRule16214MacBundleData(t *testing.T) {
	game, cache := gameFixture(t), t.TempDir()
	fixtureZIP(t, game, 93, false)
	want, err := Prepare(context.Background(), game, t.TempDir(), "en")
	if err != nil {
		t.Fatal(err)
	}
	before := InventoryStamp(game)
	app := filepath.Join(game, "RimWorld.app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(game, "Data"), filepath.Join(app, "Data")); err != nil {
		t.Fatal(err)
	}
	if InventoryStamp(game) == before {
		t.Error("the moved Data folder went unseen")
	}
	items, err := Prepare(context.Background(), game, cache, "en")
	if err != nil || len(items) != len(want) || !validPair(items[0]) {
		t.Fatalf("Data in the bundle: %+v %v, want %d", items, err, len(want))
	}
}
