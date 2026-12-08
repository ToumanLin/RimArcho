package view_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/corpus"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.1, §2.3: the Launch page's RimArcho line and the navigation's update button
// (view.SelfUpdateHome) exist only while a newer RimArcho than the running one waits, and
// never in a development build; the line says "X can be updated" and carries the version.
// Not parallel: the interface language is the process's.
func TestRule1621SelfUpdateLine(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	rec, _ := json.Marshal(app.SelfUpdate{Release: &selfupdate.Release{Version: "0.9.1"}, State: "new version available"})
	if err := e.App.Store.SetMeta("self-update", string(rec)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		running string
		want    bool
	}{{"0.9.0", true}, {"0.9.1", false}, {"0.9.2", false}, {"dev", false}} {
		e.App.SelfVersion = c.running
		l := view.SelfUpdateHome(e.App)
		if (l != nil) != c.want {
			t.Fatalf("running %s: line %+v, want shown %v", c.running, l, c.want)
		}
		if l == nil {
			continue
		}
		if l.Version != "0.9.1" || l.Title != "RimArcho" {
			t.Fatalf("line %+v", l)
		}
		if e.App.SelfUpdateInstallable() && l.Text != "0.9.1 can be updated" {
			t.Fatalf("text %q", l.Text)
		}
	}
}

// 16 §2.2: "N unsaved" counts the entries that differ from the last saved list and marks
// them; the edits stay out of ModsConfig.xml until the list is saved (or launched).
func TestRule1622UnsavedCountsUnwrittenEdits(t *testing.T) {
	e, b, _ := shellEnv(t)
	if b.Unsaved != 0 {
		t.Fatalf("fresh board: %d unsaved", b.Unsaved)
	}
	before := e.ReadModsConfig()
	e.MustRun("disable", "pkg:tester.a")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	if b.Unsaved != 1 {
		t.Fatalf("one edit: %d unsaved", b.Unsaved)
	}
	if e.ReadModsConfig() != before {
		t.Fatal("an edit was written to ModsConfig.xml before saving")
	}
	e.MustRun("save")
	if b, err = view.BuildBoard(e.App); err != nil || b.Unsaved != 0 {
		t.Fatalf("after save: %d unsaved, %v", b.Unsaved, err)
	}
	if strings.Contains(e.ReadModsConfig(), "<li>tester.a</li>") {
		t.Fatal("save did not write the edit")
	}
}

// 16 §2.2: work that ends on its own names itself on the status line, as its task row does:
// "create a pack  <name>: <reason>" (view.TaskStatus, sent when a task ends).
func TestRule1622EndedTaskNamesTheJob(t *testing.T) {
	view.SetLang("en")
	if s := view.TaskStatus(view.TaskRow{Title: "create a pack", Obj: "Raid", Line: "the disk is full"}); s != "create a pack  Raid: the disk is full" {
		t.Fatalf("status %q", s)
	}
	if s := view.TaskStatus(view.TaskRow{Title: "rescan", Line: "failed"}); !strings.HasPrefix(s, "rescan") {
		t.Fatalf("status %q", s)
	}
}

// 16 §2.2 hint line: Can it run is not among the GUI's hints (its count is in the sidebar);
// the help lists shift+1–8, which opens it.
func TestRule1622HelpListsPageKeys(t *testing.T) {
	view.SetLang("en")
	found := false
	for _, r := range view.KeyHelp(view.PageNeeds, false) {
		found = found || r.Keys == "shift+1–8"
	}
	if !found {
		t.Fatal("the help has no shift+1–8")
	}
}

// 16 §2.4: Can it run's shared-log source (Needs.Corpus): the week and game of the corpus in
// use, its tooltip naming where it comes from and how many logs it holds.
func TestRule1624CorpusChipFromChoice(t *testing.T) {
	_, _, n := shellEnv(t)
	c := n.Corpus
	if c == nil || c.Week != corpus.ShortWeek(corpus.EmbeddedData) || c.Game != "1.6" || c.Newer {
		t.Fatalf("chip %+v", c)
	}
	if !strings.Contains(c.Tip, "built in") || !strings.Contains(c.Tip, c.Week) || !strings.Contains(c.Tip, " logs") {
		t.Fatalf("tooltip %q", c.Tip)
	}
}

// 16 §2.4 "Errors from last run": API.Live sends the first items only (view.Live.Cap: 50 in
// the GUI), counting the rest in More and MoreCounted; Errors stays the whole run's count.
func TestRule1621LiveCapKeepsCounts(t *testing.T) {
	l := &view.Live{Errors: 70}
	for i := 0; i < 70; i++ {
		l.Items = append(l.Items, view.Need{Counted: i%2 == 0})
	}
	l.Cap(50)
	if len(l.Items) != 50 || l.More != 20 || l.MoreCounted != 10 || l.Errors != 70 {
		t.Fatalf("items %d more %d counted %d errors %d", len(l.Items), l.More, l.MoreCounted, l.Errors)
	}
	short := &view.Live{Items: make([]view.Need, 3)}
	short.Cap(50)
	if len(short.Items) != 3 || short.More != 0 {
		t.Fatalf("a short run is left whole: %+v", short)
	}
}
