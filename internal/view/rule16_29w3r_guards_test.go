package view_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule1629w3rMovePreviewStartsWithTheFolderLeaving guards 16 §2.9: the preview of a
// move into the backup library starts "the folder of X leaves Mods/ for the backup library".
func TestRule1629w3rMovePreviewStartsWithTheFolderLeaving(t *testing.T) {
	t.Parallel()
	e := libEnv(t)
	cp := libRow(t, libPage(t, e, ""), "Lockable").Insts[1]
	pv, err := view.LibPreview(e.App, view.LibMove, []string{cp.Ref})
	if err != nil || len(pv.Lines) == 0 {
		t.Fatalf("preview: %+v %v", pv, err)
	}
	if !strings.HasPrefix(pv.Lines[0], "the folder of ") || !strings.Contains(pv.Lines[0], "leaves Mods/ for the backup library") {
		t.Fatalf("first line %q, want the folder leaving Mods/", pv.Lines[0])
	}
}

// TestRule1629w3rEmptySearchNamesWhatItLeftOut guards 16 §2.9: an empty file search
// explains the kinds and versions it did not search, and a nonempty mods field says it
// limits the copies.
func TestRule1629w3rEmptySearchNamesWhatItLeftOut(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	run := view.NewFileSearchRun()
	run.Search(context.Background(), e.App, view.FileSearchReq{Pattern: "no-synthetic-match"})
	u := run.Update(0)
	if u.Summary != "not found" || !strings.HasPrefix(u.Hint, "not searched: ") || !strings.Contains(u.Hint, "other game versions") || strings.Contains(u.Hint, "mods field") {
		t.Fatalf("empty search, blank mods field: %+v", u)
	}
	run = view.NewFileSearchRun()
	run.Search(context.Background(), e.App, view.FileSearchReq{Pattern: "no-synthetic-match", ModsQuery: "name:nothing"})
	if u := run.Update(0); !strings.Contains(u.Hint, "the mods field limits copies") {
		t.Fatalf("empty search, mods field set: %+v", u)
	}
}

// TestRule1629w3rEarlierOneRowPerDayNewestFirst guards 16 §2.9: under already updated,
// Earlier has one row per day (two scans on one day are one row), newest day first.
func TestRule1629w3rEarlierOneRowPerDayNewestFirst(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("1001", testkit.Sample("tester.alpha", "Alpha"))
	e.AddEnv(false)
	e.MustRun("scan")
	change := func(v int) time.Time {
		m := testkit.Sample("tester.alpha", "Alpha")
		m.Files["Defs/updated.xml"] = strings.Repeat("x", v)
		e.WriteMod(filepath.Join(e.Workshop, "1001"), m)
		e.MustRun("scan")
		return e.Now()
	}
	e.Advance(time.Hour)
	dayA := change(1)
	e.Advance(time.Hour)
	change(2)
	e.Advance(26 * time.Hour)
	dayB := change(3)
	e.Advance(time.Hour)
	e.RecordLaunch(e.Now())
	e.Advance(time.Hour)
	change(4)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, err := view.BuildChanges(e.App, st, modchanges.Opts{Library: true})
	if err != nil {
		t.Fatal(err)
	}
	label := func(t time.Time) string { return t.In(e.App.Loc).Format("Jan 2") }
	if len(p.Older) != 2 || p.Older[0].Day != label(dayB) || p.Older[1].Day != label(dayA) {
		var got []string
		for _, d := range p.Older {
			got = append(got, d.Day)
		}
		t.Fatalf("earlier days %q, want [%s %s]", got, label(dayB), label(dayA))
	}
}
