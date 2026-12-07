package scan

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 04 §1.3: outside Workshop folders the Workshop ID comes from About/PublishedFileId.txt with
// a UTF-8 BOM and surrounding whitespace stripped.
func TestRule04PublishedFileIDStripsBOMAndSpace(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rule04Write(t, dir, "About/About.xml", "<ModMetaData><packageId>a.b</packageId><name>B</name></ModMetaData>")
	rule04Write(t, dir, "About/PublishedFileId.txt", "\xEF\xBB\xBF 123456\r\n")
	if got := ReadDecl(dir, false).PublishedFileID; got != "123456" {
		t.Fatalf("PublishedFileID = %q, want 123456", got)
	}
}

// 04 §1.1: an incremental scan reuses a semantic file's hash only when size AND mtime are
// unchanged; a same-size edit with a new mtime is hashed again.
func TestRule04IncrementalRehashesOnMTime(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rule04Write(t, dir, "About/About.xml", "<ModMetaData/>")
	rule04Write(t, dir, "Defs/a.xml", "<Defs>aa</Defs>")
	fp, err := Compute(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	prev := map[string]File{}
	for _, f := range fp.Files {
		prev[lower(f.Rel)] = f
	}
	p := filepath.Join(dir, "Defs", "a.xml")
	rule04Write(t, dir, "Defs/a.xml", "<Defs>bb</Defs>")
	later := time.Unix(0, prev["defs/a.xml"].MTime).Add(time.Hour)
	if err := os.Chtimes(p, later, later); err != nil {
		t.Fatal(err)
	}
	fp2, err := Compute(dir, prev)
	if err != nil {
		t.Fatal(err)
	}
	if fp2.Hashed != 1 || fp2.Reused != 1 || fp2.SnapshotHash == fp.SnapshotHash {
		t.Fatalf("same-size edit with a new mtime: hashed %d reused %d, hash changed %v", fp2.Hashed, fp2.Reused, fp2.SnapshotHash != fp.SnapshotHash)
	}
}

// 04 §1.4: similarity counts content hashes as a multiset (a hash shared once matches once),
// and two sets without semantic files have similarity 0.
func TestRule04SimilarityMultisetAndEmpty(t *testing.T) {
	t.Parallel()
	h := func(b byte) Hash { return Hash{b} }
	a := SemanticSet{"x/1.xml": h(1), "x/2.xml": h(1), "x/3.xml": h(1)}
	b := SemanticSet{"y/1.xml": h(1)}
	if got := Similarity(b, a); got < 1.0/3-1e-9 || got > 1.0/3+1e-9 {
		t.Errorf("one shared hash against three copies: %v, want 1/3", got)
	}
	if got := Similarity(SemanticSet{}, SemanticSet{}); got != 0 {
		t.Errorf("two empty sets: %v, want 0", got)
	}
}
