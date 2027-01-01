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
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRefIndexScale (opt-in: RIMARCHO_REFS_BENCH=1) measures 18 §2 "Reference index after a
// check": a list of 300 Mods with 7,200 Def files that an earlier check packed, one Mod
// disabled and no index yet (the slow reports of #34 after an update). RIMARCHO_REFS_DELAY is
// what opening one Mod file for the index takes more (a hard disk or an antivirus), such as 10ms.
func TestRefIndexScale(t *testing.T) {
	if os.Getenv("RIMARCHO_REFS_BENCH") == "" {
		t.Skip("set RIMARCHO_REFS_BENCH=1")
	}
	delay, _ := time.ParseDuration(os.Getenv("RIMARCHO_REFS_DELAY"))
	e := testkit.New(t)
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ids := []string{"ludeon.rimworld"}
	for m := range 300 {
		files := map[string]string{}
		for f := range 24 {
			var b strings.Builder
			b.WriteString("<Defs>")
			for d := range 12 {
				fmt.Fprintf(&b, "<ThingDef><defName>M%d_F%d_D%d</defName><label>thing</label><description>Some words about this thing, as long as most are in a Mod.</description><costList><Steel>%d</Steel><M%d_F%d_D%d>1</M%d_F%d_D%d></costList><statBases><Mass>1</Mass><MarketValue>20</MarketValue></statBases></ThingDef>", m, f, d, d, m, f, d, m, f, d)
			}
			b.WriteString("</Defs>")
			files[fmt.Sprintf("Defs/F%d.xml", f)] = b.String()
		}
		dir := filepath.Join(e.Game, "Mods", fmt.Sprint("M", m))
		id := fmt.Sprint("tester.m", m)
		ids = append(ids, id)
		e.WriteMod(dir, testkit.Mod{PackageID: id, Name: fmt.Sprint("M", m), Files: files})
		for f := range files {
			os.Chtimes(filepath.Join(dir, filepath.FromSlash(f)), old, old)
		}
	}
	e.WriteModsConfig("1.6.4633 rev1261", ids...)
	e.AddEnv(false)
	e.MustRun("scan")
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	var opened atomic.Int64
	defer app.HookRefRead(func(string) { opened.Add(1); time.Sleep(delay) })()
	for i := range 3 {
		os.RemoveAll(filepath.Join(e.Home, "cache", "refindex"))
		e.MustRun("disable", fmt.Sprint("pkg:tester.m", i))
		opened.Store(0)
		start := time.Now()
		if _, err := e.App.Analyze(nil); err != nil {
			t.Fatal(err)
		}
		result := time.Since(start)
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		start = time.Now()
		if _, err := e.App.RefIndex(st); err != nil {
			t.Fatal(err)
		}
		t.Logf("delay %v: result after %v, index there %v later, %d files opened for it", delay, result.Round(time.Millisecond), time.Since(start).Round(time.Millisecond), opened.Load())
	}
}
