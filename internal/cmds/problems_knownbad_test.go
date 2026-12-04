package cmds_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A Mod on the known-bad list can be ignored, like every other problem (the player's choice,
// 16 §2.4): archo problems ignore (MCP ignore_problem) accepts it and says plainly that the
// Mod is on the list and that ignoring does not make it safe; the finding leaves the list and
// shows under --ignored. (1.1.9 refused it for a while; the maintainer reversed that on
// 2026-12-04.)
func TestKnownBadCanBeIgnored(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("3000000501", testkit.Mod{PackageID: "tester.bad", Name: "Bad"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.bad")
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.Home, app.KnownBadFile), `{"entries":[{"workshop":"3000000501","reason":"steals saves","source":"manual"}]}`)
	e.MustRun("scan")
	known := func() *app.Problem {
		t.Helper()
		ps, err := e.App.Problems(false, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ps.List {
			if p.Code == app.CodeSecurityKnownBad {
				return p
			}
		}
		return nil
	}
	p := known()
	if p == nil {
		t.Fatal("no security.known-bad problem")
	}
	out := e.MustRun("problems", "ignore", p.Ref)
	if !strings.Contains(out, "on the known-bad list") || !strings.Contains(out, "does not make the Mod safe") {
		t.Fatalf("ignore did not say what it ignores:\n%s", out)
	}
	if known() != nil {
		t.Fatal("the ignored finding is still listed")
	}
	if out := e.MustRun("problems", "--ignored"); !strings.Contains(out, "security.known-bad") {
		t.Fatalf("not listed as ignored:\n%s", out)
	}
}
