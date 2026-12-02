package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A list edit's incremental read (16 §8.7) checks each log's owner once, not once per
// problem from that log: a long game log brings thousands, and on a 5,375-copy home each
// check (the log's head, real paths) took about 5 ms, so one edit held the window's lock
// for 10 s and a sort or the details pane pressed meanwhile waited for it (18 §2 "Sort and list edits").
func TestIncrementalProblemsOneOwnerCheckPerLog(t *testing.T) {
	e := testkit.New(t)
	e.HarmonyLogFixture()
	before := problems(t, e)
	var logged *app.Problem
	for _, p := range before.List {
		if strings.HasPrefix(p.Code, "log.") && p.Log != nil {
			logged = p
			break
		}
	}
	if logged == nil {
		t.Fatal("the fixture log gave no log problem")
	}
	many := *before
	many.List = append([]*app.Problem{}, before.List...)
	for i := 0; i < 4000; i++ {
		p := *logged
		many.List = append(many.List, &p)
	}
	e.MustRun("disable", "pkg:tester.manual")
	timed := func(prev *app.ProblemSet) time.Duration {
		best := time.Hour
		for i := 0; i < 3; i++ {
			start := time.Now()
			if _, err := e.App.IncrementalProblems(prev); err != nil {
				t.Fatal(err)
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	one, all := timed(before), timed(&many)
	t.Logf("incremental read: %d log problems %v, %d %v", len(before.List), one, len(many.List), all)
	if all > 4*one+100*time.Millisecond {
		t.Fatalf("4,000 more problems from one log made the edit's read %v instead of %v: the owner is checked per problem", all, one)
	}
}
