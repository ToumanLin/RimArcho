package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// `archo scan --progress` writes its progress to Progress (stderr), never to its output (16 §8.4).
func TestScanWritesProgress(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(true)
	var lines []string
	old := cmds.Progress
	cmds.Progress = func(l string) { lines = append(lines, l) } // scanProgress serialises calls
	defer func() { cmds.Progress = old }()
	e.MustRun("scan")
	if len(lines) != 0 {
		t.Fatalf("progress without --progress: %q", lines)
	}
	out := e.MustRun("scan", "--progress", "--full")
	if strings.Contains(out, "progress:") {
		t.Fatalf("progress in the output:\n%s", out)
	}
	if len(lines) < 3 {
		t.Fatalf("progress = %q", lines)
	}
	if p, ok := app.ParseScanProgress(lines[0]); !ok || !p.Listing {
		t.Fatalf("listing = %q", lines[0])
	}
	// after the scan, the security read of the Mods without a report (05 §5.7)
	for len(lines) > 0 {
		if p, _ := app.ParseScanProgress(lines[len(lines)-1]); !p.Security {
			break
		}
		lines = lines[:len(lines)-1]
	}
	lines = lines[1:]
	first, ok := app.ParseScanProgress(lines[0])
	if !ok || first.Saving || first.Done != 0 || first.Total == 0 {
		t.Fatalf("first = %q", lines[0])
	}
	last, ok := app.ParseScanProgress(lines[len(lines)-1])
	if !ok || !last.Saving || last.Total != first.Total {
		t.Fatalf("last = %q", lines[len(lines)-1])
	}
	if done, _ := app.ParseScanProgress(lines[len(lines)-2]); done.Done != first.Total {
		t.Fatalf("the last folder is not reported: %q", lines)
	}
}

// 05 §5.7: `archo scan` reads the Mods without a security report after the scan and says
// how many of how many on its progress; `--no-security` leaves them to
// `archo security --scan --library`, which reads them with the same progress (the window's
// background task after its scans).
func TestScanLeavesSecurityToTheLibraryRead(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(true)
	var lines []string
	old := cmds.Progress
	cmds.Progress = func(l string) { lines = append(lines, l) }
	defer func() { cmds.Progress = old }()
	security := func() (reads []app.ScanProgress) {
		for _, l := range lines {
			if p, ok := app.ParseScanProgress(l); ok && p.Security {
				reads = append(reads, p)
			}
		}
		lines = nil
		return reads
	}
	e.MustRun("scan", "--progress", "--no-security")
	if r := security(); len(r) != 0 {
		t.Fatalf("scan --no-security read: %+v", r)
	}
	if out := e.MustRun("security", "--scan", "--library", "--progress"); strings.Contains(out, "progress:") || !strings.Contains(out, "mods read for what they can do") {
		t.Fatalf("security --scan --library:\n%s", out)
	}
	r := security()
	if len(r) < 2 || r[0].Done != 0 || r[len(r)-1].Done != r[0].Total {
		t.Fatalf("security progress %+v", r)
	}
	e.MustRun("security", "--scan", "--library", "--progress")
	if r := security(); len(r) != 0 {
		t.Fatalf("a second read read again: %+v", r)
	}
	if _, code := e.Run("security", "--library"); code == 0 {
		t.Error("--library without --scan")
	}
}

// A failed security index read does not undo the scan or disappear from its summary.
func TestScanSecurityIndexFailure(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(true)
	old := cmds.Progress
	defer func() { cmds.Progress = old }()
	cmds.Progress = func(line string) {
		if p, ok := app.ParseScanProgress(line); ok && p.Saving {
			e.App.EnvName = "missing"
		}
	}
	if out := e.MustRun("scan", "--progress"); !strings.Contains(out, "security: error:") || !strings.Contains(out, "archo security --scan --library") {
		t.Fatal(out)
	}
}
