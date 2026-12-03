package cmds_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// VM round 2026-12-02 (V2 #4): a reference that matches two copies suggested
// "archo harmony #x", which answers "wrong number of arguments": the hint dropped the flag the
// reference came in. Each suggested line is the same command with the reference replaced,
// and it runs (05 I3).
func TestAmbiguousHintRuns(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Dup"), testkit.Mod{PackageID: "tester.dup", Name: "Dup"})
	e.WriteMod(filepath.Join(e.Game, "Mods", "Dup2"), testkit.Mod{PackageID: "tester.dup", Name: "Dup"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	for _, argv := range [][]string{
		{"harmony", "--mod", "tester.dup"},
		{"harmony", "--mod=tester.dup"},
		{"mod", "tester.dup"},
	} {
		out, code := e.Run(argv...)
		if code != cmds.ExitAmbiguous {
			t.Fatalf("%v: exit %d, want ambiguous\n%s", argv, code, out)
		}
		var hints []string
		for _, l := range strings.Split(out, "\n") {
			if i := strings.Index(l, "archo "); i >= 0 && strings.HasPrefix(strings.TrimSpace(l[:i]), "next") || strings.HasPrefix(strings.TrimSpace(l), "archo ") {
				hints = append(hints, strings.TrimSpace(l[strings.Index(l, "archo "):]))
			}
		}
		if len(hints) != 2 {
			t.Fatalf("%v: hints %q\n%s", argv, hints, out)
		}
		for _, h := range hints {
			words := strings.Fields(h)[1:]
			if words[0] != argv[0] {
				t.Errorf("%v: hint %q is another command", argv, h)
			}
			if out, code := e.Run(words...); code == cmds.ExitUsage || code == cmds.ExitAmbiguous {
				t.Errorf("%v: hint %q exits %d:\n%s", argv, h, code, out)
			}
		}
	}
}

// Over MCP the same hint is a tool call (V2 #4: get_harmony printed the archo lines).
func TestAmbiguousHintMCP(t *testing.T) {
	t.Parallel()
	got := cmds.MCPHints("next: archo harmony --mod #hnyg")
	if strings.Contains(got, "archo harmony") || !strings.Contains(got, "get_harmony") {
		t.Fatalf("MCP hint %q", got)
	}
}
