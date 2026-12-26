package mcp_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 14 §3: a result speaks of tools and arguments, never of a shell or the command line, and a
// long list goes on from a row. The cases are those models ran into (Pi, 2026-12-24).
func TestRule14ResultsFitTheClient(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for i := range 420 {
		e.AddWorkshop(fmt.Sprint(3100000000+i), testkit.Mod{PackageID: fmt.Sprintf("tester.long%03d", i), Name: fmt.Sprintf("Long list Mod number %03d", i)})
	}
	e.AddEnv(false)
	e.MustRun("scan")
	cs := connect(t, e)

	// Every Mod of a clipped list is reached through the offsets the results name.
	seen := map[string]bool{}
	args := map[string]any{"all": true}
	for n := 0; ; n++ {
		out, isErr := call(t, cs, "find_mods", args)
		if isErr || n > 10 {
			t.Fatalf("call %d: %s", n, out)
		}
		for _, w := range strings.Fields(out) {
			if strings.HasPrefix(w, "#") {
				seen[w] = true
			}
		}
		_, after, clipped := strings.Cut(out, "call it again with offset=")
		if !clipped {
			if n == 0 {
				t.Fatal("the list was not long enough to be clipped")
			}
			break
		}
		var next int
		fmt.Sscan(after, &next)
		args["offset"] = next
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if !seen[ix.Ref(m.ID)] {
			t.Fatalf("%s was not listed (%d of %d)", m.Name, len(seen), len(ix.Mods))
		}
	}

	out, _ := call(t, cs, "get_mod", map[string]any{"ref": ""})
	if strings.Contains(out, "usage: archo") || strings.Contains(out, "PowerShell") {
		t.Errorf("a missing argument is explained for a shell: %s", out)
	}
	lref := ix.LRef(ix.Mods[0].LineageID)
	if out, isErr := call(t, cs, "get_mod", map[string]any{"ref": strings.TrimPrefix(lref, "L")}); !isErr || !strings.Contains(out, "write "+lref) {
		t.Errorf("a lineage without its L: %s", out)
	}
	if out, _ := call(t, cs, "list_problems", map[string]any{"ref": "p:zzzzzz"}); strings.Contains(out, "archo problems") {
		t.Errorf("a command in the hint: %s", out)
	}
}

// 14 §3: find_mods says that it filters by tag, so a model need not read Mods one by one.
func TestRule14FindModsNamesTagFilter(t *testing.T) {
	t.Parallel()
	for _, d := range mcp.Catalog() {
		if d.Name != "find_mods" {
			continue
		}
		for _, p := range d.Params {
			if p.Name == "filter" && strings.Contains(p.Help, "autotag:") && strings.Contains(p.Help, " tag:") {
				return
			}
		}
	}
	t.Error("find_mods' filter does not name autotag: and tag:")
}
