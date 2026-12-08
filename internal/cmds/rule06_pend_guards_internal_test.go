package cmds

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/patterns"
)

// TestRule06PErrorsChecklistFrequencyOrder: 06 §8: the errors checklist (guide topic=errors)
// follows the corpus frequency order: each kind's stated share is its patterns' share of the
// error clusters in the embedded library, and the kinds come most frequent first.
func TestRule06PErrorsChecklistFrequencyOrder(t *testing.T) {
	d := patterns.Embedded()
	share := func(ids []string) float64 {
		s := 0.0
		for _, id := range ids {
			id = strings.TrimPrefix(strings.TrimSpace(id), "pattern:")
			if !strings.HasPrefix(id, "g:") {
				id = "g:" + id
			}
			n := 0
			for _, p := range d.Rules {
				if p.ID == id || strings.HasSuffix(id, "*") && strings.HasPrefix(p.ID, strings.TrimSuffix(id, "*")) {
					s += d.Share(p)
					n++
				}
			}
			if n == 0 {
				t.Errorf("checklist names %s, no pattern in the library", id)
			}
		}
		return s
	}
	re := regexp.MustCompile(`^- [^(]+\((\d+)%; ([^)]*)\)`)
	last, seen, unstated := 101.0, 0, false
	for _, line := range strings.Split(patternChecklist, "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		m := re.FindStringSubmatch(line)
		if m == nil {
			unstated = true // kinds without a share (noise, notes) come after the counted ones
			continue
		}
		if unstated {
			t.Errorf("a counted kind after an uncounted one: %s", line)
		}
		stated, _ := strconv.Atoi(m[1])
		got := share(strings.Split(m[2], ","))
		if math.Round(got) != float64(stated) {
			t.Errorf("%.30q states %d%%, the library has %.1f%%", line, stated, got)
		}
		if got > last {
			t.Errorf("%.30q (%.1f%%) after a less frequent kind (%.1f%%)", line, got, last)
		}
		last = got
		seen++
	}
	if seen < 4 {
		t.Fatalf("only %d counted kinds in the checklist", seen)
	}
}

// TestRule06PLogHeadingStaleExpand: 06 §4: a log's heading shows its filename, version, write
// time, current or stale with the reason, and the counts; a stale log adds `not counted` and
// the expand command in its CLI and MCP forms (`archo problems --code log --all; MCP:
// list_problems code=log`), a current one neither.
func TestRule06PLogHeadingStaleExpand(t *testing.T) {
	c := &Ctx{App: &app.App{Loc: time.UTC}}
	at := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	ps := []*app.Problem{{Finding: &finding.Finding{Severity: finding.Error}}, {Finding: &finding.Finding{Severity: finding.Error}}, {Finding: &finding.Finding{Severity: finding.Warning}}}
	stale := &app.LogRun{Label: "Player.log", Version: "1.6.4633 rev1261", ModTime: at, MM: "1.6", EnvMM: "1.7", OtherGame: true}
	got := logRunLine(c, stale, ps, true)
	for _, want := range []string{"Player.log", "1.6.4633", "2026-12-01 10:30", "stale log (written by 1.6, the game is 1.7)", "2 error, 1 warning", ", not counted", "archo problems --code log --all; MCP: list_problems code=log"} {
		if !strings.Contains(got, want) {
			t.Errorf("stale heading lacks %q:\n%s", want, got)
		}
	}
	cur := &app.LogRun{Label: "Player.log", Version: "1.7.5028", ModTime: at, MM: "1.7", EnvMM: "1.7"}
	got = logRunLine(c, cur, ps, true)
	if !strings.Contains(got, ", current") || strings.Contains(got, "not counted") || strings.Contains(got, "--all") {
		t.Errorf("current heading:\n%s", got)
	}
}
