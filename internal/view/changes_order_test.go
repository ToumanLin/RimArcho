package view_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Changes lists each Mod by its newest observed change, including inside
// earlier days. Ties retain tier/name order; unknown times come last (16 §2.9).
func TestRule16ChangesNewestFirst(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	names := map[string]string{"1001": "Alpha", "1002": "Zulu", "1003": "Delta", "1004": "Beta"}
	for id, name := range names {
		e.AddWorkshop(id, testkit.Sample("tester."+id, name))
	}
	e.AddEnv(false)
	e.MustRun("scan")
	change := func(id, path, data string) {
		m := testkit.Sample("tester."+id, names[id])
		m.Files[path] = data
		e.WriteMod(filepath.Join(e.Workshop, id), m)
	}
	scan := func() int64 {
		e.Advance(time.Minute)
		report, err := e.App.Scan(false)
		if err != nil {
			t.Fatal(err)
		}
		return report.ScanID
	}
	change("1002", "Textures/z.png", "first")
	start := scan()
	change("1003", "Defs/d.xml", "<Defs/>")
	change("1004", "Defs/b.xml", "<Defs/>")
	scan()
	change("1002", "Textures/z.png", "second change")
	scan()
	change("1001", "Defs/a.xml", "<Defs/>")
	unknown := scan()
	if _, err := e.App.Store.DB.Exec("UPDATE scan SET started_at=0 WHERE id=?", unknown); err != nil {
		t.Fatal(err)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	history := func(from int64) *modchanges.Page {
		t.Helper()
		p, err := view.BuildSubscriptions(e.App, st, modchanges.Opts{Library: true, MinScan: from})
		if err != nil {
			t.Fatal(err)
		}
		return p.History
	}
	check := func(rows []modchanges.Row, want ...string) {
		t.Helper()
		var got []string
		for _, r := range rows {
			got = append(got, r.Mod)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %s, want %v", strings.Join(got, ", "), want)
		}
	}
	for range 2 {
		check(history(start).Rows, "Zulu", "Beta", "Delta", "Alpha")
	}
	older := history(unknown + 1).Older
	if len(older) != 2 {
		t.Fatalf("earlier days: %+v", older)
	}
	check(older[0].Rows, "Zulu", "Beta", "Delta")
	check(older[1].Rows, "Alpha")
}
