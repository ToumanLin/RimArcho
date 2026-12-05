package savefile_test

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/savefile"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

var bom = []byte{0xef, 0xbb, 0xbf}

var formats = []string{"zstd", "gzip", "deflate"}

// bigSpec is a save large enough that its compressed data spans several zstd blocks, so a
// cut leaves <meta> readable as it does in a real save.
func bigSpec() testkit.SaveSpec {
	var b strings.Builder
	for i := range 6000 {
		fmt.Fprintf(&b, "<thing Class=\"ThingWithComps\"><def>Steel</def><id>Steel%d</id><stackCount>%d</stackCount></thing>\n", i, i*7%75)
	}
	return testkit.SaveSpec{Mods: []string{"Ludeon.RimWorld", "AmCh.SaveFileCompression", "tester.ws"},
		Names: []string{"Core", "Save File Compression", "Workshop Mod"}, SteamIDs: []string{"", "3562729067", "3000000002"},
		World: "Squeezed", Seed: "seed", PRV: 7, Faction: "New Arrivals", Body: b.String()}
}

func write(t *testing.T, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func scanFile(t *testing.T, path string) (*savefile.Facts, *savefile.OpenFile, error) {
	t.Helper()
	o, err := savefile.Open(path, 256<<10)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer o.Close()
	f, err := savefile.ScanSave(o.Reader)
	return f, o, err
}

// A compressed save reads as its plain XML does: the same head and the same facts, by
// content and whatever its name (issue #52).
func TestCompressedSaveReads(t *testing.T) {
	t.Parallel()
	spec := bigSpec()
	plainPath := write(t, "plain.rws", testkit.SaveBytes(spec))
	wantHead, _, _, err := savefile.ReadHead(plainPath)
	if err != nil || !wantHead.Complete || wantHead.Compression != savefile.Plain {
		t.Fatalf("plain head %+v %v", wantHead, err)
	}
	wantFacts, _, err := scanFile(t, plainPath)
	if err != nil || wantFacts.Malformed != nil || wantFacts.World.Name != "Squeezed" {
		t.Fatalf("plain facts %+v %v", wantFacts, err)
	}
	for _, format := range formats {
		t.Run(format, func(t *testing.T) {
			s := spec
			s.Compress = format
			b := testkit.SaveBytes(s)
			if len(b) >= int(wantFacts.Bytes)/4 {
				t.Fatalf("%d bytes compressed from %d: not compressed", len(b), wantFacts.Bytes)
			}
			if got := savefile.Detect(b[:min(len(b), 4096)]); got != savefile.Compression(format) {
				t.Fatalf("detect %q", got)
			}
			for _, name := range []string{"Colony.rws", "Colony.sav"} {
				p := write(t, name, b)
				h, f, changed, err := savefile.ReadHead(p)
				if err != nil || changed || f.Size != int64(len(b)) {
					t.Fatalf("%s: head %v changed=%v size=%d", name, err, changed, f.Size)
				}
				if h.Compression != savefile.Compression(format) || !h.Complete {
					t.Fatalf("%s: compression %q complete %v", name, h.Compression, h.Complete)
				}
				h.Compression = savefile.Plain
				if !reflect.DeepEqual(h, wantHead) {
					t.Fatalf("%s: head %+v, want %+v", name, h, wantHead)
				}
				facts, o, err := scanFile(t, p)
				if err != nil || o.Truncated || o.Info.Size() != int64(len(b)) {
					t.Fatalf("%s: scan %v truncated=%v", name, err, o.Truncated)
				}
				if !reflect.DeepEqual(facts, wantFacts) {
					t.Fatalf("%s: facts differ from the plain save's", name)
				}
			}
		})
	}
}

// A cut-off compressed save is cut off, not an error: zstd shows it in the head, gzip and
// deflate in the full read, which stops at the end of the stream (Malformed.EOF).
func TestCompressedSaveCutOff(t *testing.T) {
	t.Parallel()
	for _, format := range formats {
		t.Run(format, func(t *testing.T) {
			s := bigSpec()
			s.Compress, s.CutOff = format, true
			p := write(t, "cut.rws", testkit.SaveBytes(s))
			h, _, _, err := savefile.ReadHead(p)
			if err != nil || len(h.ModIDs) != 3 {
				t.Fatalf("head %+v %v", h, err)
			}
			if h.Complete != (format != "zstd") {
				t.Fatalf("complete %v", h.Complete)
			}
			f, o, err := scanFile(t, p)
			if err != nil || f.Malformed == nil || !f.Malformed.EOF || !o.Truncated {
				t.Fatalf("scan %v malformed %+v truncated %v", err, f.Malformed, o.Truncated)
			}
		})
	}
}

// Damaged compressed data gives a clear error naming the format, never a panic.
func TestCompressedSaveDamaged(t *testing.T) {
	t.Parallel()
	for _, format := range formats {
		t.Run(format, func(t *testing.T) {
			s := bigSpec()
			s.Compress, s.Damaged = format, true
			p := write(t, "bad.rws", testkit.SaveBytes(s))
			savefile.ReadHead(p) // <meta> may still read; it must not panic
			f, o, err := scanFile(t, p)
			if format != "gzip" && err == nil && f.Malformed != nil && f.Malformed.EOF && o.Truncated {
				return // a damaged block size reads past the end: cut off, which it now is
			}
			if format == "deflate" && err == nil {
				return // raw deflate has no checksum: flipped literals can still decode
			}
			if !errors.Is(err, savefile.ErrDamaged) || !strings.Contains(err.Error(), format) {
				t.Fatalf("scan error %v", err)
			}
		})
	}
	// A gzip header that does not parse fails at open with the same error.
	b := testkit.Compress("gzip", []byte("<savegame/>"))
	b[3] = 0xe0 // reserved flag bits
	_, err := savefile.Open(write(t, "hdr.rws", b), 0)
	if !errors.Is(err, savefile.ErrDamaged) {
		t.Fatalf("gzip header: %v", err)
	}
}

// zstd frames are walked by their block headers: several frames and a skippable frame are
// complete; a missing last block or a stray byte after the frames is not.
func TestZstdFrames(t *testing.T) {
	t.Parallel()
	x := testkit.SaveXML(bigSpec())
	half := strings.Index(x, "<game>")
	skippable := []byte{0x50, 0x2a, 0x4d, 0x18, 3, 0, 0, 0, 'a', 'b', 'c'}
	multi := slices.Concat(testkit.Compress("zstd", []byte(x[:half])), skippable, testkit.Compress("zstd", []byte(x[half:])))
	h, _, _, err := savefile.ReadHead(write(t, "multi.rws", multi))
	if err != nil || !h.Complete || h.Compression != savefile.Zstd {
		t.Fatalf("multi-frame head %+v %v", h, err)
	}
	f, _, err := scanFile(t, write(t, "multi2.rws", multi))
	if err != nil || f.Malformed != nil || f.World.Name != "Squeezed" {
		t.Fatalf("multi-frame scan %v %+v", err, f.Malformed)
	}
	if h, _, _, _ := savefile.ReadHead(write(t, "extra.rws", append(slices.Clone(multi), 0))); h == nil || h.Complete {
		t.Fatalf("a byte after the frames: %+v", h)
	}
}

// Plain saves and lists that are not saves stay plain: text never takes the deflate path.
func TestDetectPlain(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"", "<savegame/>", string(bom) + "<?xml version=\"1.0\"?>", "\r\n  <ModsConfigData>",
		"ludeon.rimworld\nbrrainz.harmony\n", "{\"name\":\"x\",\"ids\":[]}", "eJyrVkrOz0vOz0nVK0pNTEnNS1G", "not a save at all"} {
		if got := savefile.Detect([]byte(s)); got != savefile.Plain {
			t.Errorf("%q detected as %q", s, got)
		}
	}
	// A plain save is read through the same buffer it always was.
	br := bufio.NewReader(strings.NewReader("<savegame/>"))
	r, err := savefile.NewReader(br)
	if err != nil || r.Reader != io.Reader(br) {
		t.Fatalf("plain reader %T %v", r.Reader, err)
	}
	if b, _ := io.ReadAll(r); !bytes.Equal(b, []byte("<savegame/>")) {
		t.Fatalf("plain read %q", b)
	}
}
