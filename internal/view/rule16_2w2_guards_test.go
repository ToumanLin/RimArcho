package view

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 16 §2.10 "Pattern card": when the GUI or TUI draws the pattern card, the CLI text's
// indented pattern: (and known-error:) block is left out with everything under it; other
// lines stay.
func TestRule162W2PatternBlockLeftOut(t *testing.T) {
	in := []string{
		"log:E1 harmony-stack x3",
		"  message: boom",
		"  pattern: Harmony patch failed",
		"    severity: severe",
		"    try first: update the Mod",
		"  known-error: KE-12",
		"    note: seen before",
		"  attribution: tester.a",
	}
	want := []string{"log:E1 harmony-stack x3", "  message: boom", "  attribution: tester.a"}
	if got := WithoutPatternBlock(in); !slices.Equal(got, want) {
		t.Fatalf("without the pattern block:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := WithoutPatternBlock(want); !slices.Equal(got, want) {
		t.Errorf("text without a pattern block changed: %q", got)
	}
}

// 16 §2.10 "Companion area": a Monitor log with a newer schema shows the "Monitor is newer
// than RimArcho…" line instead of its entries' meaning (MonitorLog.TooNew); the fact line
// marks the 32 MiB limit when the Monitor stopped adding entries, and an unfinished run
// says "since <time>" while live, else "no exit line".
func TestRule162W2MonitorTooNewAndFull(t *testing.T) {
	a := &app.App{Loc: time.UTC}
	start := time.Date(2026, 12, 1, 17, 51, 0, 0, time.UTC)
	m := MonitorOf(a, nil, &logs.Companion{Path: "x/Monitor.log", TooNew: 9, Monitor: true}, nil, false)
	if m.TooNew != logs.TooNewText {
		t.Errorf("newer schema: TooNew %q, want %q", m.TooNew, logs.TooNewText)
	}
	m = MonitorOf(a, nil, &logs.Companion{Path: "x/Monitor.log", Monitor: true, Full: true, Started: start}, nil, true)
	if m.TooNew != "" || !strings.Contains(m.Facts, "32 MiB") || !strings.Contains(m.Facts, "since 17:51") {
		t.Errorf("live full log: TooNew %q, facts %q", m.TooNew, m.Facts)
	}
	m = MonitorOf(a, nil, &logs.Companion{Path: "x/Monitor.log", Monitor: true, Started: start}, nil, false)
	if strings.Contains(m.Facts, "32 MiB") || !strings.Contains(m.Facts, "no exit line") {
		t.Errorf("ended without exit record: facts %q", m.Facts)
	}
	m = MonitorOf(a, nil, &logs.Companion{Path: "x/Monitor.log", Monitor: true, Started: start, Ended: start.Add(time.Hour)}, nil, false)
	if m.Facts != "17:51–18:51" {
		t.Errorf("finished run: facts %q", m.Facts)
	}
}

// 16 §2.10: a cluster's kind reads in plain words (LogRow.Class); the parser's class code
// (harmony-stack, xref-missing…) is never the shown kind.
func TestRule162W2LogClassInPlainWords(t *testing.T) {
	for _, c := range []string{logs.ClassHarmony, logs.ClassXrefMissing, logs.ClassPatchFailed, logs.ClassException, logs.ClassXMLLoad,
		logs.ClassTexture, logs.ClassMaterial, logs.ClassSave, logs.ClassGameError, logs.ClassModReport, logs.ClassNoise} {
		if got := logClassTitle(c); got == c || got == "" || strings.Contains(got, "-") {
			t.Errorf("class %s shown as %q", c, got)
		}
	}
}

// rule162W2Colony is a colony with one save in the Saves folder used by the named configs.
func rule162W2Colony(key string, configs ...string) *app.Colony {
	f := &app.SaveFolder{Dir: "saves-" + key}
	for _, c := range configs {
		f.Envs = append(f.Envs, &env.Environment{Name: c})
	}
	return &app.Colony{Key: key, Name: key, Saves: []*app.Save{{Name: key, Folder: f}}}
}

// 16 §2.11 "Colonies": every Game Config's colonies are listed; with saves in two or more
// Saves folders a colony line ends, after two spaces, with whose folder it is; with one
// folder it does not.
func TestRule162W2ReviewColonyNamesItsFolder(t *testing.T) {
	two := ReviewPageOf(&app.SaveReview{}, []*app.Colony{rule162W2Colony("Fort", "Main"), rule162W2Colony("Camp", "Modded")}, "*", nil)
	if len(two.Colonies) != 2 || !strings.HasSuffix(two.Colonies[0].Line, "  Main") || !strings.HasSuffix(two.Colonies[1].Line, "  Modded") {
		t.Errorf("two Saves folders: %+v", two.Colonies)
	}
	one := ReviewPageOf(&app.SaveReview{}, []*app.Colony{rule162W2Colony("Fort", "Main"), {Key: "B", Name: "B", Saves: []*app.Save{{Name: "B", Folder: rule162W2Colony("Fort", "Main").Saves[0].Folder}}}}, "*", nil)
	for _, c := range one.Colonies {
		if strings.Contains(c.Line, "Main") {
			t.Errorf("one Saves folder (one owner) names it: %q", c.Line)
		}
	}
}

// 16 §2.11 "Details": at most 200 names (ReviewNames) per category and of the only-set-up
// section are carried to the page; the rest is counted (More, SetMore).
func TestRule162W2ReviewNamesCapped(t *testing.T) {
	names := func(n int) []string {
		var s []string
		for i := range n {
			s = append(s, fmt.Sprintf("Thing %d", i))
		}
		return s
	}
	r := &app.SaveReview{Mods: []app.ReviewMod{{Name: "Big", PackageID: "tester.big", Library: "big", Adds: 300, Configured: names(230),
		Cats: []app.ReviewCat{{Key: "buildings", Adds: 300, NotSeen: names(250)}}}}}
	p := ReviewPageOf(r, nil, "*", nil)
	var m *ReviewModView
	for i := range p.Groups {
		if len(p.Groups[i].Mods) > 0 {
			m = &p.Groups[i].Mods[0]
		}
	}
	if m == nil {
		t.Fatalf("no Mod on the map: %+v", p.Groups)
	}
	if ReviewNames != 200 || len(m.Set) != 200 || m.SetMore != 30 {
		t.Errorf("only set up: %d names, %d more", len(m.Set), m.SetMore)
	}
	if len(m.Cats) != 1 || len(m.Cats[0].Names) != 200 || m.Cats[0].More != 50 {
		t.Errorf("category names: %+v", m.Cats)
	}
}
