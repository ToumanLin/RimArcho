package mcp_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 18 §2 "MCP single query (indexed)": once the library is scanned and checked, each
// indexed MCP query answers in at most 500 ms (baseline ≤ 3 ms each with 1,354 real Mods,
// 2026-10, Ryzen 9 7950X). The test uses 200 synthetic Mods and times the second call of
// each tool, the first having built whatever the session caches.
func TestRule18IndexedMCPQueriesUnder500ms(t *testing.T) {
	e := testkit.New(t)
	for i := range 200 {
		e.AddWorkshop(fmt.Sprint(3000+i), testkit.Mod{PackageID: fmt.Sprintf("rule18.mod%d", i), Name: fmt.Sprintf("Rule18 Mod %d", i),
			Files: map[string]string{"Defs/Things.xml": fmt.Sprintf("<Defs><ThingDef><defName>R18_%d</defName></ThingDef></Defs>", i)}})
	}
	e.AddEnv(false)
	e.MustRun("scan")
	e.App.AnalyzeWait = 2 * time.Minute // the check below is not what is timed: a busy runner took over 10 s
	cs := connect(t, e)
	if out, isErr := call(t, cs, "get_harmony", nil); isErr { // runs the check the queries read
		t.Fatalf("get_harmony: %s", out)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"status", nil},
		{"find_mods", map[string]any{"query": "Rule18 Mod 1"}},
		{"get_mod", map[string]any{"ref": "pkg:rule18.mod7"}},
		{"get_harmony", nil},
		{"list_problems", nil},
	} {
		if out, isErr := call(t, cs, c.tool, c.args); isErr {
			t.Fatalf("%s: %s", c.tool, out)
		}
		start := time.Now()
		out, isErr := call(t, cs, c.tool, c.args)
		took := time.Since(start)
		if isErr {
			t.Fatalf("%s again: %s", c.tool, out)
		}
		if took > 500*time.Millisecond {
			t.Errorf("%s took %v, the target is 500 ms", c.tool, took)
		}
	}
}
