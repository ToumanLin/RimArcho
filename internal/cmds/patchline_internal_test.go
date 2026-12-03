package cmds

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/analyze"
)

// VM round 2026-12-02 (V1 #3): `archo patches` called a built-in PatchOperationAdd that was
// too slow to simulate "(mod-defined class: not simulated)". It says why it was not simulated.
func TestPatchLineTooSlow(t *testing.T) {
	slow := &analyze.PatchFact{File: "Patches/Slow.xml", Line: 2, Class: "PatchOperationAdd", Desc: "PatchOperationAdd(Defs/*[last()])",
		Result: analyze.ResultUnknown, Detail: "not simulated: evaluating Defs/*[last()] went past the step budget (05 §5.2)"}
	if l := patchLine(nil, slow, false); !strings.Contains(l, "(too slow to simulate: patch.too-slow)") || strings.Contains(l, "mod-defined") {
		t.Fatalf("too slow: %q", l)
	}
	own := &analyze.PatchFact{File: "Patches/Own.xml", Line: 2, Class: "Ns.MyOperation", Desc: "Ns.MyOperation", Result: analyze.ResultUnknown}
	if l := patchLine(nil, own, false); !strings.Contains(l, "(mod-defined class: not simulated)") {
		t.Fatalf("own class: %q", l)
	}
}

// A replayed hint never carries a confirmation (main-session review of V2 #4): an ambiguous
// reference given to a destructive command with --yes or --force comes back as the dry run,
// so an agent that runs the hint confirms nothing it did not see.
func TestWithRefDropsConfirmation(t *testing.T) {
	cmd := &Command{Name: "uninstall"}
	for argv, want := range map[string]string{
		"dup --yes":              "archo uninstall #a",
		"--yes=true dup --force": "archo uninstall #a",
		"--mod=dup --json":       "archo uninstall --mod=#a --json",
		"--mod dup":              "archo uninstall --mod #a",
	} {
		if got := withRef(cmd, strings.Fields(argv), "dup", "#a"); got != want {
			t.Errorf("%q: %q, want %q", argv, got, want)
		}
	}
}
