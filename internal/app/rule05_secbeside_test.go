package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// TestRule05CheckReadsSecurityBesideAnalysis: a check reads its enabled Mods for the
// security scan from the start of its analysis, not after it (05 §5.7, 18 §2): once the
// analysis ends it waits only for what is left, at most app.SecurityCheckWait. From 1.1.10
// to 1.1.11 the scan began after the analysis, and every check with many Mods to read (a new
// reports version, a new home) waited its whole 9 s and still left most of them unread (#34:
// p50 9,000 ms of 47 s). Here six new Mods take 600 ms each to read and the analysis goes on
// until 2 s after the last of them began (at most 30 s, which a scan that waits for the
// analysis reaches), so the check waits for none and every Mod has its report.
func TestRule05CheckReadsSecurityBesideAnalysis(t *testing.T) {
	e := stuckHome(t, 6)
	checkWait(t, 3*time.Second)
	var begun atomic.Int32
	app.SetSecurityScanHook(func() { time.Sleep(600 * time.Millisecond); begun.Add(1) })
	t.Cleanup(func() { app.SetSecurityScanHook(nil) })
	t.Cleanup(app.HoldAnalysis(func() {
		for end := time.Now().Add(30 * time.Second); begun.Load() < 6 && time.Now().Before(end); {
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(2 * time.Second)
	}))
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
		if len(l) > 9 && l[:9] == "security:" && l != "Security: reading what the enabled mods can do" {
			t.Errorf("progress %q", l)
		}
	}
	for i := 0; i < 6; i++ {
		if m := modByPkg(t, e, fmt.Sprintf("tester.k%02d", i)); e.App.SecurityReport(m) == nil {
			t.Errorf("%s not read", m.PackageID)
		}
	}
}

// TestRule05CheckSecurityReadsThroughTheDLLPhase: the security scan beside a check's
// analysis keeps reading while the analysis reads DLLs (the Harmony layer, the game API
// check, the disabled Mods' facts: analyze.Input.BeforeDLLs to the end of the analysis).
// On a cold disk its first opens of the DLLs pay the antivirus's scan ahead of the Harmony
// layer; stopping it for that phase made a laptop's cold checks 5 s slower (#34, 14 runs
// each, 2026-12-11). Every Mod is read.
func TestRule05CheckSecurityReadsThroughTheDLLPhase(t *testing.T) {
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
	during := 0
	for _, s := range starts {
		if s.After(dlls) && s.Before(dlls.Add(hold)) {
			during++
		}
	}
	if during == 0 {
		t.Errorf("no Mod's read began during the analysis's %v DLL phase (reads began %v after it began)", hold, offsets(starts, dlls))
	}
	for i := 0; i < 6; i++ {
		if m := modByPkg(t, e, fmt.Sprintf("tester.k%02d", i)); e.App.SecurityReport(m) == nil {
			t.Errorf("%s not read", m.PackageID)
		}
	}
}

// TestRule05LibraryReadsTheListFirst: the library's security read (after a scan) reads the
// open list's enabled Mods before the others, so within its budget it clears what the next
// check would wait for (05 §5.7, #34: after a new reports version a 480-Mod list among 1,400
// Mods still waited 9 s on its second check). Here the list enables the two Mods the library
// lists last. Four workers read for a second each: the budget of 2.5 s ends the second wave,
// with room for a loaded CI runner, while the Mods listed last would come in the third.
func TestRule05LibraryReadsTheListFirst(t *testing.T) {
	e := stuckHome(t, 12)
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	var last []string
	for i := len(ix.Mods) - 1; i >= 0 && len(last) < 2; i-- {
		if m := ix.Mods[i]; m.PackageID != "" && m.Kind != "official" && m.PackageID[:7] == "tester." {
			last = append(last, m.PackageID)
		}
	}
	if len(last) != 2 {
		t.Fatalf("library order: %d Mods", len(ix.Mods))
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", last[1], last[0])
	e.MustRun("scan")
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "security")); err != nil { // that scan read them
		t.Fatal(err)
	}
	e.Open()
	t.Cleanup(app.SlowSecurityScan(time.Second, time.Second))
	if _, _, err := e.App.SecurityScanLibrary(2500 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	e.Open()
	for _, p := range last {
		if e.App.SecurityReport(modByPkg(t, e, p)) == nil {
			t.Errorf("%s, enabled, not read first", p)
		}
	}
}

func offsets(ts []time.Time, from time.Time) []time.Duration {
	var d []time.Duration
	for _, x := range ts {
		d = append(d, x.Sub(from).Round(time.Millisecond))
	}
	return d
}

// TestRule05CheckLeavesSecurityToTheWindow: a check whose caller reads the rest itself
// (App.SecurityLater, the window) waits for its security scan about a second, not the whole
// SecurityCheckWait, and says how many Mods it left (05 §5.7, #34: 35 of 136 slow checks of
// 1.2.1 ended with that wait). The Mods left have no report until they are read.
func TestRule05CheckLeavesSecurityToTheWindow(t *testing.T) {
	e := stuckHome(t, 12)
	checkWait(t, 20*time.Second)
	t.Cleanup(app.SlowSecurityScan(2500*time.Millisecond, 3*time.Second))
	e.App.SecurityLater = true
	left := 0
	if _, err := e.App.Analyze(func(s string) {
		if n, ok := app.SecurityLeft("progress: " + s); ok {
			left = n
		}
	}); err != nil {
		t.Fatal(err)
	}
	if left == 0 {
		t.Error("the check did not say that it left Mods unread")
	}
	c := findOp(opRows(t, e), oplog.Check, oplog.OK)
	if c == nil {
		t.Fatal("no check row")
	}
	if p, _ := app.ParseCheckPhases(c.Detail); p.Ms("security") > 5000 {
		t.Errorf("waited %d ms for the security scan", p.Ms("security"))
	}
}
