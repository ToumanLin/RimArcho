package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 20 §2 "Logs": each run gets runs/<UTC 20060102-150405>/; when that second's folder exists
// the run takes the next second, never an earlier run's folder.
func TestRule20RunDirAdvancesASecond(t *testing.T) {
	runs := t.TempDir()
	stamp := time.Date(2026, 12, 7, 10, 0, 59, 0, time.UTC)
	if err := os.Mkdir(filepath.Join(runs, "20261207-100059"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := newTestRunDir(runs, stamp)
	if err != nil || filepath.Base(got) != "20261207-100100" {
		t.Fatalf("run dir %q, %v", got, err)
	}
}

// 20 §2 "Logs": only the latest 10 run folders are kept; the current run stays even when it
// is not among the newest (the clock moved backwards), and other folders are left alone.
func TestRule20PruneKeepsCurrentRun(t *testing.T) {
	runs := t.TempDir()
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	var names []string
	for i := range 12 {
		name := base.Add(time.Duration(i) * time.Second).Format("20060102-150405")
		names = append(names, name)
		if err := os.Mkdir(filepath.Join(runs, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(runs, "userdata-like"), 0o755); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(runs, names[0]) // the oldest name
	if err := pruneTestRuns(runs, current); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(runs)
	have := map[string]bool{}
	for _, e := range ents {
		have[e.Name()] = true
	}
	if len(ents) != 11 || !have[names[0]] || !have["userdata-like"] || !have[names[11]] || !have[names[3]] || have[names[2]] {
		t.Fatalf("kept %v", have)
	}
}

// 20 §2 "Report": the messages in info, fixed, gone and a folded entry's examples are the
// first line cut to 100 characters (shortMessage).
func TestRule20ShortMessage(t *testing.T) {
	if got := shortMessage("first line\r\nsecond"); got != "first line" {
		t.Fatalf("%q", got)
	}
	long := strings.Repeat("é", 110)
	got := shortMessage(long + "\nnext")
	if r := []rune(got); len(r) != 100 || !strings.HasSuffix(got, "...") {
		t.Fatalf("%q (%d runes)", got, len(r))
	}
	if s := strings.Repeat("a", 100); shortMessage(s) != s {
		t.Fatal("a 100-character line was cut")
	}
	var list []TestRunCluster
	for range 4 {
		list = append(list, TestRunCluster{Class: "texture-missing", Message: long, Count: 1, Note: "n"})
	}
	f := FoldClusters(list)
	if len(f) != 1 || f[0].Folded != 4 || f[0].Count != 4 || len(f[0].Examples) != 3 || len([]rune(f[0].Examples[0])) != 100 {
		t.Fatalf("folded %+v", f)
	}
}

// 20 §2 "Report": listed clusters rank exceptions and Harmony first, then game, save-load,
// XML-load and cross-reference errors, then failed patches and preference errors, then the
// rest, then missing materials and textures.
func TestRule20SeverityOrder(t *testing.T) {
	ranks := [][]string{
		{logs.ClassException, logs.ClassHarmony},
		{logs.ClassGameError, logs.ClassSave, logs.ClassXMLLoad, logs.ClassXrefMissing},
		{logs.ClassPatchFailed, "settings"},
		{"some-other-class"},
		{logs.ClassMaterial, logs.ClassTexture},
	}
	prev := -1
	for i, group := range ranks {
		r := testRunSeverity(group[0])
		for _, c := range group {
			if testRunSeverity(c) != r {
				t.Errorf("%s ranks %d, want %d like %s", c, testRunSeverity(c), r, group[0])
			}
		}
		if r <= prev {
			t.Errorf("group %d (%v) ranks %d, not after %d", i, group, r, prev)
		}
		prev = r
	}
}

// 20 §3 "Report": result and exception are cut to 2,000 characters, the exception keeps up
// to 8 following stack lines, and only the first RESULT or EXCEPTION line counts.
func TestRule20ProbeResultAndStackLimits(t *testing.T) {
	dir := t.TempDir()
	rule20Probe := func(log string) *TestRunProbe {
		t.Helper()
		path := filepath.Join(dir, "Player.log")
		if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
			t.Fatal(err)
		}
		p := &TestRunProbe{Outcome: "none"}
		if _, err := readProbeLines(p, path); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := rule20Probe("[Probe] RESULT " + strings.Repeat("r", 2500) + "\n[Probe] EXCEPTION later\n")
	if p.Outcome != "result" || len([]rune(p.Result)) != 2000 || p.Exception != "" {
		t.Fatalf("result %d runes, outcome %s, exception %q", len([]rune(p.Result)), p.Outcome, p.Exception)
	}
	var stack strings.Builder
	for i := range 10 {
		stack.WriteString("  at Frame" + string(rune('A'+i)) + " ()\n")
	}
	p = rule20Probe("[Probe] EXCEPTION boom\n" + stack.String())
	if lines := strings.Split(p.Exception, "\n"); p.Outcome != "exception" || len(lines) != 9 || lines[0] != "boom" || lines[8] != "at FrameH ()" {
		t.Fatalf("exception %q", p.Exception)
	}
}

// 20 §2 "Not tested": a run that exited early says "the game exited before it reached" its
// target, with the phase it got to and the log's last line.
func TestRule20NotTestedExited(t *testing.T) {
	r := &TestRunReport{Status: "exited", Phase: "new", Ticks: 600, LastLogLine: "Crash"}
	want := "the game exited before it reached 600 ticks on the map (it got to a new game); last log line: Crash"
	if got := testRunNotTested(r, "map"); got != want {
		t.Fatalf("not tested %q", got)
	}
}

// 20 §2 "Report size": the verdict says NOT TESTED first, whether a probe's RESULT arrived,
// and the error clusters with how many are new, or that the target was reached cleanly.
func TestRule20Verdict(t *testing.T) {
	clean := &TestRunReport{Status: "menu"}
	if v := clean.Verdict(); v != "reached menu with no error clusters" {
		t.Fatalf("clean %q", v)
	}
	r := &TestRunReport{Status: "incomplete", NotTested: "these Mods were not loaded: A (a.a)", ClustersTotal: 4,
		Probe: &TestRunProbe{Outcome: "exception"}, Baseline: &TestRunBaseline{New: 2}}
	want := "NOT TESTED: these Mods were not loaded: A (a.a); probe EXCEPTION (probe.exception); 4 error clusters (2 new since the previous run)"
	if v := r.Verdict(); v != want {
		t.Fatalf("verdict %q", v)
	}
}
