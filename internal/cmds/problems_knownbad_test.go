package cmds_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A Mod on the known-bad list cannot be ignored (05 §5.7): archo problems ignore (MCP
// ignore_problem) refuses and says why, and an ignore 1.1.8 recorded hides nothing (VM round
// 1.1.9 V1 bug 2).
func TestKnownBadCannotBeIgnored(t *testing.T) {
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
	out, code := e.Run("problems", "ignore", p.Ref)
	if code == 0 || !strings.Contains(out, "cannot be ignored: the Mod is on the known-bad list") {
		t.Fatalf("ignore accepted (%d):\n%s", code, out)
	}
	if known() == nil {
		t.Fatal("the finding left the list")
	}
	if out := e.MustRun("problems", "--ignored"); strings.Contains(out, "security.known-bad") {
		t.Fatalf("listed as ignored:\n%s", out)
	}
	// an ignore recorded by 1.1.8 hides nothing
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m := ix.ByID[p.SubjectInstance()]
	if err := e.App.Store.SetIgnores(ix.Env.ID, []*store.Ignore{{Code: p.Code, Key: p.Key, LineageID: m.LineageID, SnapshotID: m.SnapID, CreatedAt: e.Now()}}); err != nil {
		t.Fatal(err)
	}
	if known() == nil {
		t.Fatal("a stored ignore hid the finding")
	}
}
