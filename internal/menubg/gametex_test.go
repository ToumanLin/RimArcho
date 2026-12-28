package menubg

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// textureZIP writes an Assets.zip of invented entries.
func textureZIP(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	z.RegisterCompressor(93, func(w io.Writer) (io.WriteCloser, error) { return zstd.NewWriter(w) })
	for name, data := range entries {
		method := uint16(93)
		if name == "textures.info" {
			method = zip.Deflate
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		w.Write(data)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	put(t, path, buf.Bytes())
}

// bc1DDS is a 4×8 BC1 file: its first block row in the colour top, the second in bottom.
func bc1DDS(top, bottom uint16) []byte {
	h := make([]byte, 128)
	copy(h, "DDS ")
	le := binary.LittleEndian
	le.PutUint32(h[4:], 124)
	le.PutUint32(h[12:], 8)
	le.PutUint32(h[16:], 4)
	le.PutUint32(h[28:], 1)
	le.PutUint32(h[76:], 32)
	le.PutUint32(h[80:], 4)
	copy(h[84:], "DXT1")
	for _, c := range []uint16{top, bottom} {
		b := make([]byte, 8)
		le.PutUint16(b, c)
		h = append(h, b...)
	}
	return h
}

// listing is every file under dir with its size and time.
func listing(t *testing.T, dir string) string {
	t.Helper()
	var out strings.Builder
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if !d.IsDir() {
			out.WriteString(fileStamp(p) + "\n")
		}
		return nil
	})
	return out.String()
}

// 21 §2: the game's own textures are read in place, only those asked for, and nothing of
// the game is written. 1.7: Assets.zip of the game and of each DLC, upright, split BC7 or
// plain DDS; one that the archive only lists is known but has no picture.
func TestRule21GameTextures17(t *testing.T) {
	game := t.TempDir()
	const red, blue = 0xF800, 0x001F
	textureZIP(t, filepath.Join(game, "Assets.zip"), map[string][]byte{
		"Resources/Textures/Things/Item/Meal.png.dds":        bc1DDS(red, blue),
		"Resources/Textures/Things/Item/Split.png.dds.split": mixedSplitFixture(t),
		"Resources/Textures/Things/Item/Other.png.dds":       bc1DDS(red, red),
		"Resources/Textures/Things/Shared.png.dds":           bc1DDS(red, red),
		"Resources/Sounds/Things/Item/Meal.ogg":              {1},
		"textures.info":                                      []byte("Resources/Textures/Things/Item/Meal.png 4 8\nResources/Textures/Things/Item/InAtlas.png 4 4\n"),
	})
	textureZIP(t, filepath.Join(game, "Data", "Royalty", "Assets.zip"), map[string][]byte{
		"Textures/Things/Throne.png.dds": bc1DDS(blue, blue),
		"Textures/Things/Shared.png.dds": bc1DDS(blue, blue),
	})
	before := listing(t, game)
	want := map[string]bool{"things/item/meal": true, "things/item/split": true, "things/item/inatlas": true, "things/throne": true, "things/shared": true, "things/mine": true}
	g, err := ReadGameTextures(context.Background(), game, func(k string) bool { return want[k] })
	if err != nil || g.Problem != "" {
		t.Fatal(err, g.Problem)
	}
	if p := g.ByKey["things/item/split"].Path(); p != "Textures/Things/Item/Split.png" {
		t.Fatal(p)
	}
	if len(g.ByKey) != 5 || g.ByKey["things/item/other"] != nil || g.ByKey["things/mine"] != nil {
		t.Fatalf("textures: %v", g.ByKey)
	}
	if g.ByKey["things/throne"].From != "Royalty" || g.ByKey["things/item/meal"].From != "Core" || g.ByKey["things/shared"].From != "Royalty" {
		t.Fatal("the content a texture belongs to")
	}
	w, h, format, err := g.ByKey["things/item/meal"].Info(context.Background())
	if err != nil || w != 4 || h != 8 || format != "BC1" {
		t.Fatal(w, h, format, err)
	}
	img, err := g.ByKey["things/item/meal"].Decode(context.Background())
	if err != nil || img.NRGBAAt(0, 0) != (color.NRGBA{255, 0, 0, 255}) || img.NRGBAAt(0, 7) != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatal("upright picture", err)
	}
	img, err = g.ByKey["things/item/split"].Decode(context.Background())
	if err != nil || !bytes.Equal(img.Pix, splitReference(t).Pix) {
		t.Fatal("split picture", err)
	}
	atlas := g.ByKey["things/item/inatlas"]
	if _, err := atlas.Decode(context.Background()); !atlas.Unread || err == nil {
		t.Fatal("a texture without an entry has no picture")
	}
	if listing(t, game) != before {
		t.Fatal("the game's folder changed")
	}
	// no archive is held open: the game can be updated between two reads
	if err := os.Remove(filepath.Join(game, "Assets.zip")); err != nil {
		t.Fatal(err)
	}
	if TextureStamp(game) == g.Stamp {
		t.Fatal("the stamp did not follow the archive")
	}
}

// 21 §2: a damaged archive costs its own textures only, and says so.
func TestRule21GameTexturesDamagedArchive(t *testing.T) {
	game := t.TempDir()
	textureZIP(t, filepath.Join(game, "Assets.zip"), map[string][]byte{"Resources/Textures/A.png.dds": bc1DDS(1, 1)})
	put(t, filepath.Join(game, "Data", "Biotech", "Assets.zip"), []byte("not a zip"))
	g, err := ReadGameTextures(context.Background(), game, func(string) bool { return true })
	if err != nil || g.ByKey["a"] == nil || !strings.Contains(g.Problem, "Biotech") {
		t.Fatalf("%+v %v", g, err)
	}
}

// 21 §2: 1.6 and earlier keep them in resources.assets, found through the game's resource
// paths, rows bottom first; a path that also names another kind of asset still has its texture.
func TestRule21GameTextures16(t *testing.T) {
	game := t.TempDir()
	root := filepath.Join(game, "RimWorldWin64_Data")
	engine := "2022.3.35f1"
	objects := []unityFixtureObject{{7, 28, textureFixture(engine, "Meal", 8, 8, 4, rgbaRows(8, 8), 0, "")}, {9, 114, []byte{0, 0, 0, 0}}}
	put(t, filepath.Join(root, "resources.assets"), serializedFixture(22, engine, binary.LittleEndian, false, objects, nil))
	m := unityWriter{order: binary.LittleEndian}
	m.u(uint32(3))
	for _, p := range []struct {
		path string
		id   int64
	}{{"textures/things/meal", 9}, {"textures/things/meal", 7}, {"sounds/things/meal", 9}} {
		m.str(p.path)
		m.u(int32(1))
		m.u(p.id)
	}
	m.u(uint32(0))
	put(t, filepath.Join(root, "globalgamemanagers"), serializedFixture(22, engine, binary.LittleEndian, true, []unityFixtureObject{{13, 147, m.Bytes()}}, []string{"resources.assets"}))
	g, err := ReadGameTextures(context.Background(), game, func(k string) bool { return k == "things/meal" })
	if err != nil || g.Problem != "" || g.ByKey["things/meal"] == nil {
		t.Fatalf("%+v %v", g, err)
	}
	img, err := g.ByKey["things/meal"].Decode(context.Background())
	if err != nil || img.NRGBAAt(3, 0) != (color.NRGBA{140, 60, 80, 255}) || img.NRGBAAt(0, 7) != (color.NRGBA{0, 0, 80, 255}) {
		t.Fatal("bottom-first rows are turned upright", err)
	}
	// no game files at all: nothing is found, and the reason is kept
	if g, err := ReadGameTextures(context.Background(), t.TempDir(), func(string) bool { return true }); err != nil || g.Problem == "" || len(g.ByKey) != 0 {
		t.Fatalf("%+v %v", g, err)
	}
}

// 1.7 stores one-channel textures (stone, masks) as BC4 with every block's endpoints before
// every block's indices: they show as grey, whatever block they are in.
func TestRule21GameTextureBC4(t *testing.T) {
	h := make([]byte, 148)
	copy(h, "DDS ")
	for at, v := range map[int]uint32{4: 124, 12: 4, 16: 8, 28: 1, 76: 32, 128: 80, 132: 3, 140: 1} {
		binary.LittleEndian.PutUint32(h[at:], v)
	}
	copy(h[84:], "DX10")
	raw := append(h, 200, 10, 90, 20) // two blocks' endpoints
	raw = append(raw, make([]byte, 6)...)
	raw = append(raw, bytes.Repeat([]byte{0}, 6)...) // index 0: the first endpoint
	d, err := readSplitDDS(context.Background(), bytes.NewReader(raw), uint64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if d.formatName() != "BC4" {
		t.Errorf("format %s", d.formatName())
	}
	if err := d.Rows(context.Background(), func(_ int, rows *image.NRGBA) error {
		if l, r := rows.NRGBAAt(1, 1), rows.NRGBAAt(5, 2); l != (color.NRGBA{200, 200, 200, 255}) || r != (color.NRGBA{90, 90, 90, 255}) {
			t.Errorf("%v %v", l, r)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := readSplitDDS(context.Background(), bytes.NewReader(raw[:len(raw)-1]), uint64(len(raw)-1)); err == nil {
		t.Error("a short payload was taken")
	}
}
