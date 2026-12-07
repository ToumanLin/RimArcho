package modchanges_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule162W2Rows is every row of the Changes page, newest days included.
func rule162W2Rows(t *testing.T, e *testkit.Env) []modchanges.Row {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	p, err := modchanges.Build(e.App, st, modchanges.Opts{Library: true}, modchanges.English(time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	rows := append([]modchanges.Row{}, p.Rows...)
	if p.Arrivals != nil {
		rows = append(rows, p.Arrivals.Rows...)
	}
	for _, d := range p.Older {
		rows = append(rows, d.Rows...)
	}
	return rows
}

// 16 §2.9 "Changes": an Archo Monitor update whose files differ only under Corpus/ is left
// out of Changes; one that changes any other file is listed.
func TestRule162W2MonitorCorpusOnlyLeftOut(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	mon := testkit.Mod{PackageID: app.MonitorPackage, Name: "Archo Monitor", Files: map[string]string{
		"Assemblies/ArchoMonitor.dll": "dll1", "Corpus/patterns.json": "v1"}}
	e.AddWorkshop("2001", mon)
	other := testkit.Mod{PackageID: "tester.other", Name: "Other", Files: map[string]string{"Defs/A.xml": "<Defs/>\n"}}
	e.AddWorkshop("2002", other)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", app.MonitorPackage, "tester.other")
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.RecordLaunch(e.Now())
	e.Advance(time.Hour)
	mon.Files["Corpus/patterns.json"] = "v2 with more"
	e.WriteMod(filepath.Join(e.Workshop, "2001"), mon)
	other.Files["Defs/B.xml"] = "<Defs/>\n"
	e.WriteMod(filepath.Join(e.Workshop, "2002"), other)
	e.MustRun("scan")
	seenOther := false
	for _, r := range rule162W2Rows(t, e) {
		if r.Mod == "Archo Monitor" {
			t.Errorf("a Corpus-only Monitor update is listed: %s", r.Text)
		}
		seenOther = seenOther || r.Mod == "Other"
	}
	if !seenOther {
		t.Fatal("fixture: the other Mod's change is not listed")
	}
	e.Advance(time.Hour)
	mon.Files["Assemblies/ArchoMonitor.dll"] = "dll2 longer"
	e.WriteMod(filepath.Join(e.Workshop, "2001"), mon)
	e.MustRun("scan")
	listed := false
	for _, r := range rule162W2Rows(t, e) {
		listed = listed || r.Mod == "Archo Monitor"
	}
	if !listed {
		t.Error("a Monitor update changing its assembly is not listed")
	}
}
