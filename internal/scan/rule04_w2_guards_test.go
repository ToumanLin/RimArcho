package scan

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
)

// rule04Write writes a file under dir, creating its folders.
func rule04Write(t *testing.T, dir, rel, s string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 04 §1.3: a Git HEAD that names a branch is read from the ref file, else from packed-refs.
func TestRule04GitHeadFromPackedRefs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rule04Write(t, dir, ".git/HEAD", "ref: refs/heads/main\n")
	rule04Write(t, dir, ".git/packed-refs", "# pack-refs with: peeled fully-peeled sorted\nfff000 refs/heads/other\ndef456 refs/heads/main\n")
	if got := gitHead(dir); got != "def456" {
		t.Fatalf("gitHead = %q, want def456 from packed-refs", got)
	}
}

// 04 §1.4: the snapshot hash goes over lowercase paths, so a case-only rename is not an
// update; a size change is.
func TestRule04CaseOnlyRenameKeepsSnapshotHash(t *testing.T) {
	t.Parallel()
	a := []File{{Rel: "About/About.xml", Size: 10, HasHash: true, Hash: Hash{1}}, {Rel: "Textures/A.png", Size: 5}}
	b := []File{{Rel: "about/about.XML", Size: 10, HasHash: true, Hash: Hash{1}}, {Rel: "textures/a.png", Size: 5}}
	if SnapshotHash(a) != SnapshotHash(b) {
		t.Fatal("a case-only rename changed the snapshot hash")
	}
	b[1].Size = 6
	if SnapshotHash(a) == SnapshotHash(b) {
		t.Fatal("a size change kept the snapshot hash")
	}
}

// 04 §1.3: a malformed About.xml still gives a declaration, with the parse error recorded.
func TestRule04MalformedAboutRecordsError(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rule04Write(t, dir, "About/About.xml", "<ModMetaData><name>Broken</name><packageId>tester.broken")
	d := ReadDecl(dir, false)
	if d.ParseError == "" {
		t.Fatalf("decl %+v: no parse error recorded", d)
	}
}

// rule04Mod writes a minimal Mod folder.
func rule04Mod(t *testing.T, dir, pkg string) {
	t.Helper()
	rule04Write(t, dir, "About/About.xml", "<ModMetaData><name>"+pkg+"</name><packageId>"+pkg+"</packageId></ModMetaData>")
}

// 04 §2.2: observations come in the order workshop, steamcmd, official, local, extra;
// sources of one kind in the order given, then by lowercase relative path.
func TestRule04ObservationOrder(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var srcs []*source.Source
	add := func(id string, kind source.Kind, mods ...string) {
		dir := filepath.Join(root, id)
		for _, m := range mods {
			rule04Mod(t, filepath.Join(dir, m), "tester."+id+strings.ToLower(m))
		}
		srcs = append(srcs, &source.Source{ID: id, Kind: kind, Label: id, Root: dir, Status: source.StatusOK})
	}
	add("x", source.Extra, "X")
	add("l", source.Local, "L")
	add("o", source.Official, "O")
	add("c2", source.SteamCMD, "C")
	add("c1", source.SteamCMD, "C")
	add("w", source.Workshop, "B", "a")
	obs, _ := Collect(srcs, Options{})
	var got []string
	for _, ob := range obs {
		got = append(got, ob.Loc.SourceID+"/"+ob.Loc.Rel)
	}
	want := []string{"w/a", "w/B", "c2/C", "c1/C", "o/O", "l/L", "x/X"}
	if !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}

// 04 §1.2, §1.1: a Workshop folder without an ACF counts everything as subscribed (no
// residue), and its stats say it has no ACF.
func TestRule04NoACFMeansSubscribed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	rule04Mod(t, filepath.Join(root, "4401"), "tester.noacf")
	obs, stats := Collect([]*source.Source{{ID: "w", Kind: source.Workshop, Label: "workshop", Root: root, Status: source.StatusOK}}, Options{})
	if len(obs) != 1 || obs[0].Residue || obs[0].ResidueUnknown {
		t.Fatalf("observations %+v, want one subscribed Mod", obs)
	}
	if stats["w"].HasACF {
		t.Fatal("stats say there is an ACF")
	}
}

// 04 §1.1: the reconciliation order (which decides the IDs) does not depend on how many
// workers read the folders.
func TestRule04OrderIndependentOfWorkers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var srcs []*source.Source
	for _, id := range []string{"a", "b"} {
		dir := filepath.Join(root, id)
		for i := 0; i < 40; i++ {
			rule04Mod(t, filepath.Join(dir, fmt.Sprintf("Mod%02d", (i*7)%40)), fmt.Sprintf("tester.%s%d", id, i))
		}
		srcs = append(srcs, &source.Source{ID: id, Kind: source.Local, Label: id, Root: dir, Status: source.StatusOK})
	}
	order := func(o Options) []string {
		obs, _ := Collect(srcs, o)
		var out []string
		for _, ob := range obs {
			out = append(out, ob.Loc.SourceID+"/"+ob.Loc.Rel+"/"+ob.Decl.PackageID)
		}
		return out
	}
	one := order(Options{Workers: 1, Readers: 1})
	for i := 0; i < 3; i++ {
		if many := order(Options{Workers: 16}); !slices.Equal(one, many) {
			t.Fatalf("order with 16 workers differs:\n%v\n%v", one, many)
		}
	}
}
