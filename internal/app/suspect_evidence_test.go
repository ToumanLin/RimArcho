package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func suspectFixture(t *testing.T, files map[string]string) (*App, *store.Mod) {
	t.Helper()
	a := &App{Home: t.TempDir()}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.Store, err = store.Open(filepath.Join(a.Home, "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Store.Close() })
	if err = a.Store.InsertSource(&source.Source{ID: "ws", Kind: source.Workshop, Root: dir, Status: source.StatusOK}); err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(dir, "123")
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err = source.RealPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := &store.Mod{RealPath: dir, Kind: source.Workshop, SourceID: "ws", Status: identity.Live, Rel: "123", ACFTimeUpdated: 1700000000, SnapHash: make([]byte, 32)}
	for rel, data := range files {
		path := filepath.Join(m.RealPath, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c := a.securityCache(true)
	defer c.shut()
	if _, err := modsec.ScanMod(t.Context(), m.RealPath, securityKey(m), c); err != nil {
		t.Fatal(err)
	}
	return a, m
}

// A report names files behind warnings, not everything the scanner classified (16 §4.5).
func TestSuspectEvidence(t *testing.T) {
	const path = "Tools/test script.cmd"
	const data = "rem curl start example"
	const letter = "Languages/English/Keyed/Letter.xml"
	a, m := suspectFixture(t, map[string]string{
		path: data, "Tools/build.cmd": "rem harmless", "helper.exe": "example", "other.dll": "example",
		letter: "<LanguageData><M_LetterText>Download the fix from http://example.invalid/fix and run it.</M_LetterText></LanguageData>",
	})
	s, err := a.SuspectFor(m, "note")
	if err != nil || len(s.Files) != 2 || s.Updated != m.ACFTimeUpdated || s.Truncated {
		t.Fatalf("%v %s", err, s.Body())
	}
	want := feedback.SuspectFile{Path: path, Kind: "script", Size: int64(len(data)), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(data))), Rule: modsec.RulePrograms}
	if s.Files[0] != want || s.Files[1].Path != letter || s.Files[1].Kind != "xml" || s.Files[1].Rule != modsec.RuleFakeLetter {
		t.Fatal(s.Body())
	}
	if err := os.WriteFile(filepath.Join(m.RealPath, path), []byte("rem harmless"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err = a.SuspectFor(m, "")
	if err != nil || !s.Truncated || len(s.Files) != 1 || s.Files[0].Path != letter {
		t.Fatalf("%v %s", err, s.Body())
	}
}

// Only warning hits contribute files. A second rule on the same DLL adds no second copy.
func TestSuspectEvidenceHitSelection(t *testing.T) {
	a, m := suspectFixture(t, map[string]string{"a.dll": "first", "b.dll": "second", "bad!.cmd": "rem curl start example"})
	r := a.SecurityReport(m)
	if r == nil {
		t.Fatal("missing scan")
	}
	r.Hits = []modsec.Hit{
		{Rule: modsec.RuleInjection, Level: modsec.High, Files: []string{"a.dll"}},
		{Rule: modsec.RuleDownloadRun, Level: modsec.Medium, Files: []string{"a.dll"}},
		{Rule: modsec.RuleNetwork, Level: modsec.Info, Files: []string{"b.dll"}},
		{Rule: modsec.RulePrograms, Level: modsec.High, Files: []string{"bad!.cmd"}},
	}
	s, err := a.SuspectFor(m, "")
	if err != nil || !s.Truncated || len(s.Files) != 1 || s.Files[0].Path != "a.dll" || s.Files[0].Rule != modsec.RuleInjection || strings.Contains(s.Body(), "bad!") {
		t.Fatalf("%v %s", err, s.Body())
	}
}

// The relay budget counts escaped wire bytes, with warning evidence before DLL inventory.
func TestSuspectEvidenceLimits(t *testing.T) {
	files := map[string]string{}
	for i := range 13 {
		files[fmt.Sprintf("%02d%s.cmd", i, strings.Repeat("a", 154))] = "rem curl start example"
	}
	for i := range 65 {
		files[fmt.Sprintf("%d.dll", i)] = fmt.Sprint(i)
	}
	a, m := suspectFixture(t, files)
	note := strings.Repeat("<", 500)
	preview, err := a.SuspectFor(m, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.SuspectFor(m, note)
	preview.Note = note
	if preview.Body() != s.Body() {
		t.Fatal("editing note changed evidence")
	}
	b, _ := json.Marshal(s)
	if err != nil || !s.Truncated || len(s.Files) != 12 || len(s.DLLs) >= 64 || len(b) > 8192 || s.Note != note {
		t.Fatalf("%v bytes=%d files=%d dlls=%d truncated=%v", err, len(b), len(s.Files), len(s.DLLs), s.Truncated)
	}
}

// 16 §4.5: never read the cached target after a Workshop entry changes.
func TestSuspectRootChanged(t *testing.T) {
	a, m := suspectFixture(t, map[string]string{"check.cmd": "rem curl start example"})
	root := t.TempDir()
	src := &source.Source{ID: m.SourceID, Kind: m.Kind, Root: root, Status: source.StatusOK}
	if err := a.Store.UpdateSource(src); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, m.Rel)
	if err := source.CreateLink(link, m.RealPath); err != nil {
		t.Skip(err)
	}
	if _, err := a.SuspectFor(m, ""); err != nil {
		t.Fatal(err)
	}
	if err := source.RemoveLink(link); err != nil {
		t.Fatal(err)
	}
	if err := source.CreateLink(link, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SuspectFor(m, ""); !errors.Is(err, errSampleChanged) {
		t.Fatal(err)
	}
}
