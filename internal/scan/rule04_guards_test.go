package scan

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

// 04 §1.3: authors split like the game's ModMetaData.Authors, on " and ", "&" and ",",
// trimming whitespace.
func TestRule04AuthorsSplit(t *testing.T) {
	if got := splitAuthors(" Ann & Bob,Cy and  Dee ,, "); !slices.Equal(got, []string{"Ann", "Bob", "Cy", "Dee"}) {
		t.Fatalf("splitAuthors = %q", got)
	}
}

// 04 §1.5: official content without a packageId is ludeon.rimworld for Core and
// ludeon.rimworld.<lowercase folder> for the others, not derived.
func TestRule04OfficialDerivedIDs(t *testing.T) {
	root := t.TempDir()
	for folder, want := range map[string]string{"Core": "ludeon.rimworld", "Royalty": "ludeon.rimworld.royalty"} {
		dir := filepath.Join(root, folder)
		if err := os.MkdirAll(filepath.Join(dir, "About"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "About", "About.xml"), []byte("<ModMetaData><name>"+folder+"</name></ModMetaData>"), 0o644); err != nil {
			t.Fatal(err)
		}
		if d := ReadDecl(dir, true); d.PackageID != want {
			t.Errorf("%s: %q, want %q", folder, d.PackageID, want)
		}
	}
}

// rule04Hash3 is hash3 of 04 §1.5 written from the spec: GenText.StableStringHash (23,
// n = n*31 + c over UTF-16 code units, int32 wraparound), decimal, minus dropped, first 3 digits.
func rule04Hash3(s string) string {
	n := int32(23)
	for _, c := range utf16.Encode([]rune(s)) {
		n = n*31 + int32(c)
	}
	d := strings.TrimPrefix(strconv.Itoa(int(n)), "-")
	return d[:min(3, len(d))]
}

// 04 §1.5: the derived packageId is ConvertToASCII(author + hash3(description)) + "." +
// ConvertToASCII(name); ConvertToASCII keeps letters and digits per UTF-16 code unit and
// maps any other c to c % 25 + 65.
func TestRule04DerivedIDHashAndASCII(t *testing.T) {
	for _, desc := range []string{"A long description that overflows int32 many times over.", "b", "Ünïcödé — αβγ 𝄞"} {
		h := rule04Hash3(desc)
		if len(h) == 0 || strings.HasPrefix(h, "-") {
			t.Fatalf("bad reference hash %q", h)
		}
		if got, want := DerivePackageID("Au", "N", desc), "Au"+h+".N"; got != want {
			t.Errorf("description %q: %q, want %q", desc, got, want)
		}
	}
	// 'é' is U+00E9 = 233 → 233 % 25 + 65 = 73 'I'; ' ' is 32 → 72 'H'; '.' is 46 → 86 'V'.
	if got := DerivePackageID("A", "é .x", ""); got != "Anone.IHVx" {
		t.Errorf("ConvertToASCII: %q", got)
	}
}

// 04 §1.4: .git, .svn and .rimarcho are left out of the fingerprint, so a locked version
// and its original fingerprint the same.
func TestRule04FingerprintSkipsVCSAndMarker(t *testing.T) {
	plain, marked := t.TempDir(), t.TempDir()
	for _, dir := range []string{plain, marked} {
		if err := os.MkdirAll(filepath.Join(dir, "About"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "About", "About.xml"), []byte("<ModMetaData/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{".git/HEAD", ".svn/entries", ".rimarcho/origin.json"} {
		f := filepath.Join(marked, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := Compute(plain, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Compute(marked, nil)
	if err != nil {
		t.Fatal(err)
	}
	if a.SnapshotHash != b.SnapshotHash || len(b.Files) != len(a.Files) {
		t.Fatalf("fingerprints differ: %d files vs %d", len(a.Files), len(b.Files))
	}
}
