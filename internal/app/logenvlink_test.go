package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A log stays attributed against its own run's list (06 §4). When that run linked another
// game's Mod into Mods/ as _Archo_env_<ID>, the next scan reads the link as this game's own
// Mod and the list moves to it; the kept report then names the Mod through that instance,
// not by the other game's raw ID (VM 2026-12-14: "rfsg3dwayxl5xx2lqci3cobej4 (source)").
func TestLogNamesEnvLinkedModsAfterScan(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	g2 := secondGame(e, "Game15")
	mod := testkit.Sample("tester.oldonly", "Old Only")
	mod.Files = map[string]string{"Defs/Bad.xml": "<Defs><ThingDef><defName>OldOnlyThing</defName><oldField>7</oldField></ThingDef></Defs>"}
	e.WriteMod(filepath.Join(g2, "Mods", "OldOnly"), mod)
	e.MustRun("env", "add", "old", "--game", g2, "--saves", "own")
	e.MustRun("env", "use", "old")
	scanNow(t, e)
	oldOnly := refID(t, e, "Old Only", "")
	e.MustRun("env", "use", "main")
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("enable", "#"+oldOnly[:6])
	e.Advance(time.Minute)
	e.MustRun("launch")

	e.Advance(time.Minute)
	p := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(p, "RimWorld 1.6.4633 rev1261\nXML error: <oldField>7</oldField> doesn't correspond to any field in type ThingDef. Context: <ThingDef><defName>OldOnlyThing</defName><oldField>7</oldField></ThingDef>\n\n")
	os.Chtimes(p, e.Now(), e.Now())
	attributed := func(when string) {
		t.Helper()
		rep, err := e.App.AnalyzeLog(p)
		if err != nil {
			t.Fatal(err)
		}
		ix, err := e.App.Index()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range rep.Clusters {
			for _, at := range c.Attr {
				m := ix.ByID[at.Instance]
				if m == nil {
					t.Fatalf("%s: the log names %s, which this game's index does not hold", when, at.Instance)
				}
				got = append(got, m.Name)
			}
		}
		if !strings.Contains(strings.Join(got, ","), "Old Only") {
			t.Fatalf("%s: the log does not name Old Only: %v", when, got)
		}
	}
	attributed("right after the run")
	scanNow(t, e) // reads Mods/_Archo_env_<ID> as this game's own Mod
	attributed("after a scan")
	e.MustRun("analyze")
	attributed("after analyze")
	if out := e.MustRun("log"); strings.Contains(out, "#"+oldOnly[:8]) {
		t.Fatalf("archo log names the other game's raw ID:\n%s", out)
	}
}
