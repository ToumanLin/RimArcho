package app_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// TestRule05CheckReadsSecurityBesideAnalysis: a check reads its enabled Mods for the
// security scan from the start of its analysis, not after it (05 §5.7, 18 §2): once the
// analysis ends it waits only for what is left, at most app.SecurityCheckWait. From 1.1.10
// to 1.1.12 the scan began after the analysis, and every check with many Mods to read (a new
// reports version, a new home) waited its whole 9 s and still left most of them unread (#34:
// p50 9,000 ms of 47 s). Here six new Mods take 600 ms each to read and the analysis 5 s
// more than its own work: by its end one worker has read them all, so the check waits for
// none and every Mod has its report.
func TestRule05CheckReadsSecurityBesideAnalysis(t *testing.T) {
	e := stuckHome(t, 6)
	t.Cleanup(app.SlowSecurityScan(600*time.Millisecond, 3*time.Second)) // reading all: 3.6 s with one worker, 1.2 s with four
	t.Cleanup(app.SlowAnalysis(5 * time.Second))
	var lines []string
	if _, err := e.App.Analyze(func(s string) { lines = append(lines, s) }); err != nil {
		t.Fatal(err)
	}
	c := findOp(opRows(t, e), oplog.Check, oplog.OK)
	if c == nil {
		t.Fatal("no check row")
	}
	p, ok := app.ParseCheckPhases(c.Detail)
	if !ok {
		t.Fatalf("detail %q", c.Detail)
	}
	if ms := p.Ms("security"); ms > 500 {
		t.Errorf("the check waited %d ms for the security scan after its analysis (detail %q)", ms, c.Detail)
	}
	for _, l := range lines {
		if len(l) > 9 && l[:9] == "security:" && l != "security: reading what the enabled mods can do" {
			t.Errorf("progress %q", l)
		}
	}
	for i := 0; i < 6; i++ {
		if m := modByPkg(t, e, fmt.Sprintf("tester.k%02d", i)); e.App.SecurityReport(m) == nil {
			t.Errorf("%s not read", m.PackageID)
		}
	}
}

// TestRule05CheckSecurityStepsAsideForDLLs: the security scan beside a check's analysis
// starts no Mod while the analysis reads DLLs (the Harmony layer, the game API check, the
// disabled Mods' facts: analyze.Input.BeforeDLLs to the end of the analysis); a Mod under
// way finishes. Both reading the same DLLs for the first time made a cold-disk check 3-8 s
// slower on a laptop (#34, 2026-12-11). After the analysis it reads the rest, every Mod is
// read, and its reports are the same.
func TestRule05CheckSecurityStepsAsideForDLLs(t *testing.T) {
	e := stuckHome(t, 6)
	checkWait(t, 20*time.Second)
	var mu sync.Mutex
	var starts []time.Time
	var dlls time.Time
	app.SetSecurityScanHook(func() {
		mu.Lock()
		starts = append(starts, time.Now())
		mu.Unlock()
		time.Sleep(300 * time.Millisecond)
	})
	t.Cleanup(func() { app.SetSecurityScanHook(nil) })
	const hold = 2 * time.Second
	t.Cleanup(app.HoldDLLPhase(hold, func(at time.Time) { mu.Lock(); dlls = at; mu.Unlock() }))
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if dlls.IsZero() {
		t.Fatal("the analysis never reached its DLLs")
	}
	for _, s := range starts {
		if s.After(dlls) && s.Before(dlls.Add(hold-100*time.Millisecond)) {
			t.Errorf("a Mod's read began %v into the analysis's DLL phase", s.Sub(dlls))
		}
	}
	for i := 0; i < 6; i++ {
		if m := modByPkg(t, e, fmt.Sprintf("tester.k%02d", i)); e.App.SecurityReport(m) == nil {
			t.Errorf("%s not read", m.PackageID)
		}
	}
}
