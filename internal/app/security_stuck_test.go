package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// stuckLimit is how long a call may take before it counts as held by a read that never
// ends: the reads below block until the test is over, so any larger number works (17 §4).
const stuckLimit = 60 * time.Second

// gate blocks every caller of wait until the test ends (a read stuck in the OS).
type gate struct {
	ch   chan struct{}
	once sync.Once
}

func newGate(t *testing.T) *gate {
	g := &gate{ch: make(chan struct{})}
	t.Cleanup(g.open)
	return g
}

func (g *gate) wait() { <-g.ch }

// open lets the blocked reads go.
func (g *gate) open() { g.once.Do(func() { close(g.ch) }) }

// within runs f and fails when it does not return: what it waits for never ends.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	t0 := time.Now()
	go func() { defer close(done); f() }()
	select {
	case <-done:
	case <-time.After(stuckLimit):
		t.Fatalf("%s did not return in %v: the security scan held it", what, stuckLimit)
	}
	t.Logf("%s took %v", what, time.Since(t0))
}

// stuckHome is an environment with n enabled Mods of two DLLs each (A.dll, then B.dll),
// indexed but with no security reports.
func stuckHome(t *testing.T, n int) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	base, err := os.ReadFile(filepath.Join(testkit.DotnetBin(), "sec", "SecBenign.dll"))
	if err != nil {
		t.Fatal(err)
	}
	active := []string{"ludeon.rimworld"}
	for i := 0; i < n; i++ {
		pkg := fmt.Sprintf("tester.k%02d", i)
		e.AddWorkshop(fmt.Sprint(3200000+i), testkit.Mod{PackageID: pkg, Name: pkg, Files: map[string]string{
			"Assemblies/A.dll": string(base) + fmt.Sprint(i, "a"), "Assemblies/B.dll": string(base) + fmt.Sprint(i, "b")}})
		active = append(active, pkg)
	}
	e.WriteModsConfig("1.6.4633 rev1261", active...)
	e.AddEnv(false)
	e.MustRun("scan")
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "security")); err != nil {
		t.Fatal(err)
	}
	return e
}

// readHook sets the hook of the Mods' file reads for the test.
func readHook(t *testing.T, f func(p string)) {
	modsec.ReadHook.Store(&f)
	t.Cleanup(func() { modsec.ReadHook.Store(nil) })
}

func cacheHook(t *testing.T, f func(what string)) {
	app.SetSecurityCacheHook(f)
	t.Cleanup(func() { app.SetSecurityCacheHook(nil) })
}

func checkWait(t *testing.T, d time.Duration) {
	old := app.SecurityCheckWait
	app.SecurityCheckWait = d
	t.Cleanup(func() { app.SecurityCheckWait = old })
}

func modByPkg(t *testing.T, e *testkit.Env, pkg string) *store.Mod {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.PackageID == pkg {
			return m
		}
	}
	t.Fatal("no " + pkg)
	return nil
}

// Issue #34: a Mod being read when the wait ended was always finished first (waits of up to
// 129 s after the analysis were reported). A read that never returns cannot be cancelled:
// the check goes on without it, the Mod stays "not read yet", and the next check goes on
// from the files already read.
func TestSecurityStuckReadDoesNotHoldTheCheck(t *testing.T) {
	e := stuckHome(t, 3)
	checkWait(t, 2*time.Second)
	g := newGate(t)
	var mu sync.Mutex
	reads := map[string]int{}
	slow := filepath.Join("3200000", "Assemblies", "B.dll")
	readHook(t, func(p string) {
		mu.Lock()
		reads[filepath.Base(filepath.Dir(filepath.Dir(p)))+"/"+filepath.Base(p)]++
		mu.Unlock()
		if strings.HasSuffix(p, slow) {
			g.wait()
		}
	})
	var lines []string
	within(t, "the check", func() {
		if _, err := e.App.Analyze(func(s string) { lines = append(lines, s) }); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(strings.Join(lines, "\n"), "1 enabled mods not read yet") {
		t.Errorf("progress:\n%s", strings.Join(lines, "\n"))
	}
	m := modByPkg(t, e, "tester.k00")
	if s := e.App.Security(m); s.Scanned || s.Level != modsec.None {
		t.Fatalf("a Mod whose read was cut short has a report: %+v", s)
	}
	g.open()
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	e.Open()
	if s := e.App.Security(modByPkg(t, e, "tester.k00")); !s.Scanned {
		t.Fatal("the next check did not finish the Mod")
	}
	mu.Lock()
	defer mu.Unlock()
	if n := reads["3200000/A.dll"]; n != 1 {
		t.Errorf("A.dll read %d times: the next check started the Mod over", n)
	}
	if n := reads["3200000/B.dll"]; n != 2 {
		t.Errorf("B.dll read %d times, want 2 (stuck, then read)", n)
	}
}

// A failed analysis waited for the Mods being read too: the scan now starts after the
// analysis, and only when there is one.
func TestSecurityStuckReadDoesNotHoldAFailedCheck(t *testing.T) {
	e := stuckHome(t, 2)
	checkWait(t, 2*time.Second)
	t.Cleanup(app.FailAnalysis(500 * time.Millisecond)) // long enough for a scan beside it to start
	g := newGate(t)
	readHook(t, func(string) { g.wait() })
	within(t, "the failed check", func() {
		if _, err := e.App.Analyze(nil); err == nil {
			t.Error("the analysis did not fail")
		}
	})
}

// The pass over the stored reports and the stamp at the end are inside the limit too.
func TestSecuritySlowCacheDoesNotHoldTheCheck(t *testing.T) {
	for _, what := range []string{"mod", "stamp"} {
		t.Run(what, func(t *testing.T) {
			e := stuckHome(t, 3)
			checkWait(t, 2*time.Second)
			if what == "mod" { // stored reports, from before the level index
				if _, left, err := e.App.SecurityScanLibrary(0); err != nil || left != 0 {
					t.Fatal(left, err)
				}
				l, _ := filepath.Glob(filepath.Join(e.Home, "cache", "security", "levels-v*.json"))
				if len(l) != 1 || os.Remove(l[0]) != nil {
					t.Fatalf("level index %v", l)
				}
			}
			g := newGate(t)
			cacheHook(t, func(w string) {
				if w == what {
					g.wait()
				}
			})
			within(t, "the check", func() {
				if _, err := e.App.Analyze(nil); err != nil {
					t.Error(err)
				}
			})
		})
	}
}

// SecurityScanBudget bounds `archo scan` the same way: a stuck Mod, and the stored reports
// read after the new ones.
func TestSecurityScanBudgetHolds(t *testing.T) {
	e := stuckHome(t, 3)
	g := newGate(t)
	slow := filepath.Join("3200001", "Assemblies", "B.dll")
	readHook(t, func(p string) {
		if strings.HasSuffix(p, slow) {
			g.wait()
		}
	})
	within(t, "the scan", func() {
		n, left, err := e.App.SecurityScanLibrary(3 * time.Second)
		if err != nil || left != 1 || n == 0 {
			t.Errorf("read %d, left %d, %v", n, left, err)
		}
	})
	g.open()
	if n, left, err := e.App.SecurityScanLibrary(0); err != nil || n != 1 || left != 0 {
		t.Fatalf("read %d, left %d, %v", n, left, err)
	}
	h := newGate(t)
	cacheHook(t, func(w string) {
		if w == "mod" {
			h.wait()
		}
	})
	within(t, "the scan of stored reports", func() {
		if n, _, err := e.App.SecurityScanLibrary(time.Second); err != nil || n != 0 {
			t.Errorf("read %d, %v", n, err)
		}
	})
}
