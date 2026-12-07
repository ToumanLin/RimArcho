package app_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 06 §8: `archo pattern` lists the generic patterns, `archo pattern <pattern:id>` shows one,
// and `archo pattern --mod <packageId>` lists that Mod's known errors.
func TestRule06W3DPatternCommandForms(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	if out := e.MustRun("pattern"); !strings.Contains(out, "kinds of log errors") || !strings.Contains(out, "pattern:g:xref.def") {
		t.Fatalf("archo pattern:\n%s", out)
	}
	if out := e.MustRun("pattern", "pattern:g:xref.def"); !strings.Contains(out, "pattern:g:xref.def") || strings.Contains(out, "kinds of log errors") {
		t.Fatalf("archo pattern pattern:g:xref.def:\n%s", out)
	}
	if out := e.MustRun("pattern", "--mod", "rule06w3d.nomod"); !strings.Contains(out, "patterns of rule06w3d.nomod: 0 known errors") {
		t.Fatalf("archo pattern --mod:\n%s", out)
	}
}
