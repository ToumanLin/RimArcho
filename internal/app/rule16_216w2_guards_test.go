package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.16 and §2.16.1 (Not scheduled): the automatic self check only checks: it downloads and
// replaces nothing; the new version shows in Settings › About and as "RimArcho X available
// (sources)" on the status's automatic-checks line, and on the launch page.
func TestRule16216SelfCheckOnlyChecksAndShows(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	f := newSelfRelease(t)
	f.use(e.App)
	before := f.files(t)
	if ran, err := e.App.RunAutomatic(context.Background(), "self", nil); !ran || err != nil {
		t.Fatal(ran, err)
	}
	if n := f.zipHits.Load(); n != 0 || f.files(t) != before {
		t.Fatalf("the automatic check downloaded (%d) or replaced the program: %s", n, f.files(t))
	}
	source := e.App.SelfUpdateInfo().Source
	if source == "" {
		t.Fatal("the check recorded no source")
	}
	if out := e.MustRun("status"); !strings.Contains(out, "RimArcho 0.9.1 available ("+source+")") {
		t.Fatalf("status lacks the version and its sources:\n%s", out)
	}
	if g := view.AboutGroup(e.App); !strings.Contains(strings.Join(g.Summary, " "), "0.9.1") || g.Attention != view.AttentionAccent {
		t.Fatalf("Settings › About: %+v", g.Summary)
	}
	// the launch page's top right (§2.3)
	if h := view.SelfUpdateHome(e.App); h == nil || h.Version != "0.9.1" {
		t.Fatalf("launch page: %+v", h)
	}
}
