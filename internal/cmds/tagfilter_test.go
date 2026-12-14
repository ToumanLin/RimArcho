package cmds_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A tag with spaces is found the way archo tag list hints it (list --filter tag:"<tag>"):
// the shell takes the quotes away and the words after tag: that make a known tag belong to
// it; with the quotes kept they bound it too, and words that make no tag stay search words
// (VM V1 2026-12-14: tag:"I Dont Need It" listed 0 Mods).
func TestListFilterTagWithSpaces(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("6201", testkit.Sample("tester.a", "Alpha"))
	e.AddWorkshop("6202", testkit.Sample("tester.b", "Beta"))
	e.AddWorkshop("6203", testkit.Sample("tester.c", "Gamma"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("tag", "add", "ws:6201", "I Dont Need It")
	e.MustRun("tag", "add", "ws:6202", "I Dont Need It")
	e.MustRun("tag", "add", "ws:6203", "I")

	hint := e.MustRun("tag", "list")
	if !strings.Contains(hint, "I Dont Need It  2 mods") || !strings.Contains(hint, "archo list --filter tag:") {
		t.Fatalf("tag list hint:\n%s", hint)
	}
	for _, expr := range []string{`tag:I Dont Need It`, `tag:"I Dont Need It"`, `TAG:i dont need it`} {
		out := e.MustRun("list", "--filter", expr)
		if !strings.Contains(out, "mods: 2 ") || !strings.Contains(out, "Alpha") || !strings.Contains(out, "Beta") || strings.Contains(out, "Gamma") {
			t.Fatalf("--filter %s:\n%s", expr, out)
		}
	}
	// the tag "I" alone, then a search word
	if out := e.MustRun("list", "--filter", `tag:I gamma`); !strings.Contains(out, "mods: 1 ") || !strings.Contains(out, "Gamma") {
		t.Fatalf("tag:I gamma:\n%s", out)
	}
	if out := e.MustRun("list", "--filter", `tag:"I" Dont`); !strings.Contains(out, "mods: 0 ") {
		t.Fatalf(`tag:"I" Dont:\n%s`, out)
	}
}
