package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestLogCorePrefixNamesNoSource (06 §2): Core and the DLCs never become sources through a
// text match; a "[Core] …" message names no source, while "[Compat] …" names Compat.
func TestLogCorePrefixNamesNoSource(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	log := e.HarmonyLogFixture()
	p := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(p, log+"[Core] Patch operation Verse.PatchOperationRemove(Defs/ThingDef[defName=\"Nothing\"]) failed\n\n")
	os.Chtimes(p, e.Now(), e.Now())
	rep, err := e.App.AnalyzeLog(p)
	if err != nil {
		t.Fatal(err)
	}
	ix, _ := e.App.Index()
	sources := func(prefix string) []string {
		for _, lc := range rep.Clusters {
			if strings.HasPrefix(lc.First.Message, prefix) {
				var out []string
				for _, a := range lc.Attr {
					if m := ix.ByID[a.Instance]; a.Role == app.RoleSource && m != nil {
						out = append(out, m.Name)
					}
				}
				return out
			}
		}
		t.Fatalf("no cluster for %q", prefix)
		return nil
	}
	if got := sources("[Core]"); len(got) != 0 {
		t.Fatalf("[Core] prefix named sources %v", got)
	}
	if got := sources("[Compat]"); !strings.Contains(strings.Join(got, ","), "Compat") {
		t.Fatalf("[Compat] prefix named sources %v, want Compat", got)
	}
}
