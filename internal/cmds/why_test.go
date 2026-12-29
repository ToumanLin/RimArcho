package cmds_test

import (
	"strings"
	"testing"
)

// A comparison with unreadable analysis data must not look like a clean comparison.
func TestWhyAnalysisReadFailure(t *testing.T) {
	for _, table := range []string{"analysis", "def_fact", "patch_fact", "harmony_fact", "finding"} {
		t.Run(table, func(t *testing.T) {
			e := problemsFixture(t)
			e.MustRun("analyze")
			args := []string{"why", "pkg:tester.over1", "pkg:tester.over2"}
			if out := e.MustRun(args...); !strings.Contains(out, "both-define") {
				t.Fatal(out)
			}
			if _, err := e.App.Store.DB.Exec("ALTER TABLE " + table + " RENAME TO unavailable"); err != nil {
				t.Fatal(err)
			}
			if out, code := e.Run(args...); code == 0 || !strings.Contains(out, table) || strings.Contains(out, "not analysed") {
				t.Fatalf("exit %d: %s", code, out)
			}
		})
	}
}
