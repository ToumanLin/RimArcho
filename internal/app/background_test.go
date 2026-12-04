package app_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §10: background work never takes more than half the processor's threads, and leaves
// one free even on the smallest computer.
func TestBackgroundWorkersLeaveThreadsFree(t *testing.T) {
	for threads := 1; threads <= 64; threads++ {
		for _, game := range []bool{false, true} {
			n := app.BackgroundWorkers(threads, game)
			if n < 1 || n > 4 || (threads >= 2 && n > threads/2) {
				t.Errorf("BackgroundWorkers(%d, %v) = %d", threads, game, n)
			}
		}
	}
}

type backgroundReport struct {
	Threads, MaxProcs, Background int
	Game                          bool
	Priority                      string
	Live                          int
}

// TestSetBackgroundHelper is the child of TestSetBackground: it makes itself background
// work, as `archo scan --background` does, scans and reports.
func TestSetBackgroundHelper(t *testing.T) {
	if os.Getenv("RIMARCHO_TEST_BACKGROUND") == "" {
		return
	}
	e := testkit.New(t)
	e.AddEnv(false)
	e.AddWorkshop("1001", testkit.Mod{Name: "One", PackageID: "t.one"})
	e.AddWorkshop("1002", testkit.Mod{Name: "Two", PackageID: "t.two"})
	n, game := e.App.SetBackground()
	r, err := e.App.Scan(false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(backgroundReport{Threads: n, MaxProcs: runtime.GOMAXPROCS(0), Background: e.App.Background,
		Game: game, Priority: processPriority(), Live: r.Stats.Live})
	os.Stdout.Write(append([]byte("REPORT "), append(b, '\n')...))
}

// 04 §1.6, 16 §10: a background scan's process runs at lowered priority with
// BackgroundWorkers threads and scans as usual; the process that started it (the window)
// keeps its priority.
func TestSetBackground(t *testing.T) {
	before := processPriority()
	cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestSetBackgroundHelper$", "-test.count=1", "-test.v"))
	cmd.Env = append(os.Environ(), "RIMARCHO_TEST_BACKGROUND=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
	_, line, ok := strings.Cut(string(out), "REPORT ")
	if !ok {
		t.Fatalf("no report:\n%s", out)
	}
	var r backgroundReport
	if err := json.Unmarshal([]byte(strings.SplitN(line, "\n", 2)[0]), &r); err != nil {
		t.Fatal(err)
	}
	if want := app.BackgroundWorkers(runtime.NumCPU(), r.Game); r.Threads != want || r.MaxProcs != want || r.Background != want {
		t.Errorf("threads %d, GOMAXPROCS %d, App.Background %d; want %d", r.Threads, r.MaxProcs, r.Background, want)
	}
	if r.Priority != loweredPriority {
		t.Errorf("background priority %q, want %q", r.Priority, loweredPriority)
	}
	if r.Live < 3 { // Core and the two Mods
		t.Errorf("background scan found %d live Mods", r.Live)
	}
	if after := processPriority(); after != before {
		t.Errorf("the starting process's priority went from %q to %q", before, after)
	}
}
