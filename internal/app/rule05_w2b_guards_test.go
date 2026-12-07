package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 05 §5.4 "Scan": a source search matches a literal in any case, ASCII or not, and lists the
// matching lines in file order.
func TestRule05SourceSearchAnyCase(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "A.cs")
	if err := os.WriteFile(p, []byte("class A {\r\n  void x() { allcomps.REMOVE(this); }\n  // Größe\n  void y() { AllComps.Remove(that); }\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for pattern, want := range map[string][]int{"AllComps.Remove(": {2, 4}, "GRÖSSE": nil, "größe": {3}, "GRÖßE": {3}} {
		got := newLineMatcher(pattern, nil).file(p, 0)
		var lines []int
		for _, h := range got.hits {
			lines = append(lines, h.line)
		}
		if len(lines) != len(want) || got.total != len(want) {
			t.Errorf("%q: lines %v, want %v", pattern, lines, want)
			continue
		}
		for i := range want {
			if lines[i] != want[i] {
				t.Errorf("%q: lines %v, want %v", pattern, lines, want)
			}
		}
	}
}

// 05 §5.4 "Scan": a project is searched by 8 workers and the matches are merged in file order,
// whatever order the workers finish in.
func TestRule05SourceScanMergesInFileOrder(t *testing.T) {
	t.Parallel()
	if searchWorkers != 8 {
		t.Errorf("%d search workers, want 8", searchWorkers)
	}
	dir := t.TempDir()
	var want []string
	for i := range 30 {
		name := fmt.Sprintf("F%02d.cs", i)
		want = append(want, "X.dll/"+name)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("parent.AllComps.Remove(this);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res := &SourceSearchResult{}
	searchSourceDLL(context.Background(), &SourceDLL{Instance: "i", File: "X.dll", Dir: dir}, newLineMatcher("AllComps.Remove(", nil), 0, res)
	var got []string
	for _, h := range res.Hits {
		got = append(got, h.File)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("hits in order %v", got)
	}
}

// 05 §5.8: the game's language is langFolderName in Prefs.xml, English when unknown.
func TestRule05GameLanguageFallsBackToEnglish(t *testing.T) {
	t.Parallel()
	ud := t.TempDir()
	if got := gameLanguage(ud); got != "English" {
		t.Errorf("no Prefs.xml: %q", got)
	}
	os.MkdirAll(filepath.Join(ud, "Config"), 0o755)
	os.WriteFile(filepath.Join(ud, "Config", "Prefs.xml"), []byte("<PlayerPrefs><volumeGame>0.8</volumeGame></PlayerPrefs>"), 0o644)
	if got := gameLanguage(ud); got != "English" {
		t.Errorf("no langFolderName: %q", got)
	}
	os.WriteFile(filepath.Join(ud, "Config", "Prefs.xml"), []byte("<PlayerPrefs><langFolderName>Japanese (Nihongo)</langFolderName></PlayerPrefs>"), 0o644)
	if got := gameLanguage(ud); got != "Japanese (Nihongo)" {
		t.Errorf("langFolderName: %q", got)
	}
}

// 05 §5.7 "Storage": archo scan reads Mods without a report for at most 60 s; security reports
// nothing used for 90 days are removed; a used one and a newer one stay.
func TestRule05SecurityReportsUnused90Days(t *testing.T) {
	t.Parallel()
	if SecurityScanBudget != 60*time.Second {
		t.Errorf("archo scan reads for %s, want 60 s", SecurityScanBudget)
	}
	dir := t.TempDir()
	c := &secCache{dir: dir, used: map[string]bool{}}
	write := func(name string, age time.Duration) string {
		t.Helper()
		p := filepath.Join(dir, "mod", name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		os.Chtimes(p, at, at)
		return p
	}
	old := write("old-v1.json", 91*24*time.Hour)
	recent := write("recent-v1.json", 89*24*time.Hour)
	used := write("used-v1.json", 120*24*time.Hour)
	c.used[used] = true
	c.prune()
	for p, keep := range map[string]bool{old: false, recent: true, used: true} {
		if _, err := os.Stat(p); (err == nil) != keep {
			t.Errorf("%s: kept %v, want %v", filepath.Base(p), err == nil, keep)
		}
	}
}

// 05 §4.3 "Link findings": a link target is compared with the scanned real path of the
// Instance recorded there first (and confirmed on disk); every Instance path is resolved again
// only when that does not match.
func TestRule05LinkTargetRecordedPathFirst(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a, b, moved := filepath.Join(root, "A"), filepath.Join(root, "B"), filepath.Join(root, "Moved")
	for _, d := range []string{a, b, moved} {
		os.MkdirAll(d, 0o755)
	}
	ma := &store.LinkMod{ID: "a", RealPath: a}
	mb := &store.LinkMod{ID: "b", RealPath: b}
	in := &linkInspection{real: realPaths{}, li: &linkInstances{
		recorded: map[string]*store.LinkMod{env.PathKey(realOrAbs(a)): ma, env.PathKey(realOrAbs(moved)): mb},
		live:     []*store.LinkMod{ma, mb},
	}}
	if m := in.liveTarget(a); m != ma || in.resolved != nil {
		t.Fatalf("a recorded match: %v, resolved again %v", m, in.resolved != nil)
	}
	// recorded at Moved, but its scanned path is B now: the miss resolves every Instance
	if m := in.liveTarget(b); m != mb || in.resolved == nil {
		t.Errorf("a recorded miss: %v, resolved again %v", m, in.resolved != nil)
	}
	if m := in.liveTarget(moved); m != nil {
		t.Errorf("a recorded path the Instance no longer resolves to: %v", m)
	}
}
