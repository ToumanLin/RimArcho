package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/savefile"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Saves the Save File Compression Mod wrote (issue #52) are listed, read in full, checked
// and imported like plain ones; a cut-off one is cut off, a damaged one says so; copies
// and backups keep the compressed bytes as they are (12 §1.3).
func TestCompressedSaves(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	now := e.Now()
	mods := []string{"ludeon.rimworld", "tester.alpha", "tester.beta"}
	spec := func(format, world string, at time.Duration) testkit.SaveSpec {
		return testkit.SaveSpec{Mods: mods, Compress: format, World: world, Seed: world, Faction: world + " Colony",
			Ticks: 600000, ModTime: now.Add(-at)}
	}
	for i, f := range []string{"zstd", "gzip", "deflate"} {
		e.WriteSave("Squeeze-"+f+".rws", spec(f, "World-"+f, time.Duration(5+i)*time.Hour))
	}
	cut := spec("gzip", "Cut", 4*time.Hour)
	cut.CutOff = true
	e.WriteSave("Cut-gzip.rws", cut)
	bad := spec("gzip", "Bad", 4*time.Hour)
	bad.Damaged = true
	e.WriteSave("Bad-gzip.rws", bad)

	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.App.IndexSaves(l.Saves(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Errs) != 1 || !strings.Contains(r.Errs[0], "damaged") || !strings.Contains(r.Errs[0], "gzip") {
		t.Fatalf("index errors %q", r.Errs)
	}
	if l, err = e.App.ListSaves(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"zstd", "gzip", "deflate"} {
		s, err := l.Find("Squeeze-" + f)
		if err != nil {
			t.Fatal(err)
		}
		if s.Head == nil || s.Head.Compression != savefile.Compression(f) || !s.Head.Complete || !slices.Equal(s.Head.ModIDs, mods) {
			t.Fatalf("%s head %+v (%s)", f, s.Head, s.HeadErr)
		}
		if s.Summary == nil || s.Summary.Malformed || s.Colony == nil || s.Colony.Name != "World-"+f+" Colony" {
			t.Fatalf("%s summary %+v colony %+v", f, s.Summary, s.Colony)
		}
		c, err := e.App.CheckSave(s)
		if err != nil {
			t.Fatal(err)
		}
		if c.Has(app.IssueCutOff) || c.Has(app.IssueMalformed) || c.Has(app.IssueUnreadable) || len(c.Mods) != len(mods) {
			t.Fatalf("%s check: level %q issues %+v mods %d", f, c.Level, c.Issues, len(c.Mods))
		}
	}

	s, err := l.Find("Cut-gzip")
	if err != nil {
		t.Fatal(err)
	}
	c, err := e.App.CheckSave(s)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Has(app.IssueCutOff) || c.Has(app.IssueMalformed) || c.Level != app.LevelError {
		t.Fatalf("cut-off gzip: level %q issues %+v", c.Level, c.Issues)
	}
	if s, err = l.Find("Bad-gzip"); err != nil || !s.ReadFailed {
		t.Fatalf("damaged: %v failed %v", err, s != nil && s.ReadFailed)
	}
	if why, _ := e.App.SaveReadFailure(s); !strings.Contains(why, "damaged") {
		t.Fatalf("damaged reason %q", why)
	}

	// The Mod list imports from the compressed file, whatever its name.
	src, err := l.Find("Squeeze-zstd")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(src.Path)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "list.txt")
	if err := os.WriteFile(other, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{src.Path, other} {
		il, err := app.ReadLoadoutFile(p)
		if err != nil || il.Format != app.FormatSave || !slices.Equal(il.Tokens, mods) {
			t.Fatalf("import %s: %+v %v", p, il, err)
		}
	}
	if il, err := app.ParseList(raw); err != nil || il.Format != app.FormatSave || !slices.Equal(il.Tokens, mods) {
		t.Fatalf("parse: %+v %v", il, err)
	}

	// Copies and backups are the same compressed bytes.
	to, err := e.App.CopySave(src)
	if err != nil {
		t.Fatal(err)
	}
	br, err := e.App.BackupSaves([]*app.Save{src}, true, "")
	if err != nil || len(br.Saves) != 1 {
		t.Fatalf("backup %+v %v", br, err)
	}
	for _, p := range []string{to, filepath.Join(br.Dir, src.File)} {
		if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, raw) {
			t.Fatalf("%s is not the compressed save as it was: %v", p, err)
		}
	}
}
