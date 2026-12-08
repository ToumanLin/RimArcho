package modchanges_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modchanges"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 19 §6 "Corpus data": an Archo Monitor update that touched only its Corpus/ folder is not
// listed under Updates > Changes; one that touched anything else is.
func TestRule19MonitorCorpusOnlyIsNoChange(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	monitor := func(corpus, code string) testkit.Mod {
		return testkit.Mod{PackageID: app.MonitorPackage, Name: "Archo Monitor", Files: map[string]string{
			"Corpus/corpus.json": corpus, "1.6/Assemblies/ArchoMonitor.dll": code}}
	}
	e.AddWorkshop("1001", monitor("week 1", "code 1"))
	e.AddWorkshop("1002", testkit.Sample("rule19.other", "Other"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", app.MonitorPackage, "rule19.other")
	e.MustRun("scan")
	e.Advance(time.Hour)
	e.RecordLaunch(e.Now())
	e.Advance(time.Hour)
	listed := func(what string) bool {
		t.Helper()
		e.MustRun("scan")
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
		seenOther, seenMonitor := false, false
		for _, r := range rows {
			seenOther = seenOther || r.Mod == "Other"
			seenMonitor = seenMonitor || r.Mod == "Archo Monitor"
		}
		if !seenOther {
			t.Fatalf("%s: fixture: Other's change is not listed: %+v", what, rows)
		}
		return seenMonitor
	}
	other := testkit.Sample("rule19.other", "Other")
	other.Files["Defs/New.xml"] = "<Defs><ThingDef><defName>R19_New</defName></ThingDef></Defs>\n"
	e.WriteMod(filepath.Join(e.Workshop, "1002"), other)
	e.WriteMod(filepath.Join(e.Workshop, "1001"), monitor("week 2, longer", "code 1"))
	if listed("a corpus-only update") {
		t.Error("Changes lists Archo Monitor for a corpus-only update")
	}
	e.WriteMod(filepath.Join(e.Workshop, "1001"), monitor("week 2, longer", "code 2, longer"))
	if !listed("a code update") {
		t.Error("Changes does not list Archo Monitor for a code update")
	}
}
