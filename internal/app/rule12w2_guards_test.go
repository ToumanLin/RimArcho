package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 12 §1.2: autosaves (Autosave-N.rws) are listed and read like manual saves and marked as
// autosaves (the page labels them "autosave").
func TestRule12AutosavesListedAndMarked(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	auto, plain := 0, 0
	for _, s := range l.Saves() {
		switch {
		case s.Name == "Autosave-1" && s.Auto && s.Head != nil:
			auto++
		case s.Name != "Autosave-1" && !s.Auto:
			plain++
		default:
			t.Errorf("%s: auto %v, head %v", s.Name, s.Auto, s.Head != nil)
		}
	}
	if auto != 1 || plain == 0 {
		t.Fatalf("autosaves %d, others %d", auto, plain)
	}
	s, _, err := e.App.FindSave("Autosave-1")
	if err != nil {
		t.Fatal(err)
	}
	if f, err := e.App.SaveFacts(s, true); err != nil || f == nil {
		t.Fatalf("an autosave is not read in full: %v", err)
	}
}

// 12 §1.5: a Def whose stored content fields do not decode is unclassified; no reader of
// Def facts fails on it.
func TestRule12UndecodableContentUnclassified(t *testing.T) {
	t.Parallel()
	e := contentFixture(t)
	if _, err := e.App.Store.DB.Exec(`UPDATE def_fact SET content_fields='{"v":' WHERE def_name='Table'`); err != nil {
		t.Fatal(err)
	}
	c := contentOf(t, e, `<things><li><def>Table</def></li><li><def>Clothes</def></li></things>`)
	got := contentEntries(c)
	if got["Alpha/other/Table"] != "1" || got["Alpha/apparel/Clothes"] != "1" {
		t.Fatalf("entries %v", got)
	}
	for _, m := range c.Mods {
		for _, cat := range m.Cats {
			for _, n := range cat.Names {
				if n.Name == "Table" && !n.Unclassified {
					t.Error("an undecodable Def is classified")
				}
			}
		}
	}
	if _, err := e.App.Store.DefsLite(nil, "ThingDef", "building"); err != nil {
		t.Fatalf("DefsLite: %v", err)
	}
}

// 12 §1.7: a save whose size or modification time changes while it is read is being
// written: its facts are not stored.
func TestRule12ChangedWhileReadNotStored(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	var body strings.Builder
	for i := range 40000 {
		fmt.Fprintf(&body, "<thing Class=\"ThingWithComps\"><def>Steel</def><id>Steel%d</id></thing>\n", i)
	}
	path := e.WriteSave("Busy.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, Body: body.String(), ModTime: e.Now().Add(-time.Hour)})
	for try := 0; ; try++ {
		if try == 20 {
			t.Fatal("no read saw the file change")
		}
		if _, err := e.App.Store.DB.Exec(`DELETE FROM save_cache`); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(path, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour))
		s, _, err := e.App.FindSave("Busy")
		if err != nil {
			t.Fatal(err)
		}
		var stop atomic.Bool
		done := make(chan struct{})
		go func() { // a writer touching the file all through the read
			defer close(done)
			for i := 1; !stop.Load(); i++ {
				at := e.Now().Add(-time.Hour + time.Duration(i)*time.Second)
				os.Chtimes(path, at, at)
			}
		}()
		f, err := e.App.SaveFacts(s, true)
		stop.Store(true)
		<-done
		if err != nil {
			t.Fatal(err)
		}
		if f != nil {
			continue // the read fell between two changes
		}
		if !s.Writing {
			t.Fatal("no facts, but not being written")
		}
		if row, err := e.App.Store.SaveFacts(env.PathKey(s.Path)); err != nil || row != nil {
			t.Fatalf("facts of a save being written were stored: %v", err)
		}
		return
	}
}

// 12 §4.3 "The last load": the environment's Player.log, then Player-prev.log, are read from
// their stored reports; each log's loads are kept per App while the log and its report are
// unchanged; a pack's save gets no last-load row.
func TestRule12LastLoadFromPrevLogKeptAndNotForPacks(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.WriteSave("Colony1.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "brrainz.harmony", "tester.a"}})
	prev, amPrev := filepath.Join(e.UserData, "Player-prev.log"), filepath.Join(e.UserData, "ArchoMonitor-prev.log")
	msg := "Could not resolve cross-reference to Verse.ThingDef named Gone_Thing"
	comp := sessionLine(t, "bbbbbbbbbbbb") + phaseLine(t, "menu", "") + phaseLine(t, "save", "Colony1") +
		monitorLine(t, "", "ERROR", msg, "", 1, 1, "xref", nil) + phaseLine(t, "play", "")
	log := unityHead + marker("bbbbbbbbbbbb", filepath.Join(e.UserData, "ArchoMonitor.log")) + "[Archo Monitor] phase menu\n[Archo Monitor] phase save\n" + msg + "\n\n[Archo Monitor] phase play\n"
	e.WriteFile(amPrev, comp)
	e.WriteFile(prev, log)
	if _, err := e.App.AnalyzeLog(prev); err != nil {
		t.Fatal(err)
	}
	check := func(pack string) *app.SaveIssue {
		t.Helper()
		s, _, err := e.App.FindSave("Colony1")
		if err != nil {
			t.Fatal(err)
		}
		s.Pack = pack
		c, err := e.App.CheckSave(s)
		if err != nil {
			t.Fatal(err)
		}
		for i := range c.Issues {
			if c.Issues[i].Kind == app.IssueLastLoad {
				return &c.Issues[i]
			}
		}
		return nil
	}
	if is := check(""); is == nil || is.Load.Errors+is.Load.Warnings != 1 || len(is.Fixes) != 1 || is.Fixes[0].Target != prev {
		t.Fatalf("last load from Player-prev.log: %+v", is)
	}
	// The stored report changes under the same log stamp: the loads read before are kept.
	if _, err := e.App.Store.DB.Exec(`UPDATE log_cache SET report=X'00' WHERE path=?`, prev); err != nil {
		t.Fatal(err)
	}
	if is := check(""); is == nil {
		t.Fatal("the loads were read again while the log was unchanged")
	}
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "some-pack")
	if is := check("some-pack"); is != nil {
		t.Fatalf("a pack's save got a last-load row: %+v", is)
	}
}
