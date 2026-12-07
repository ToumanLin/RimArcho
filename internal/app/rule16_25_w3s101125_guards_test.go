package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 16 §2.5 "Staging": staging is kept by RimArcho, per plan, in the meta row stage:<plan ID>,
// and never written to the game's files.
func TestRule1625StagingKeptInMetaPerPlan(t *testing.T) {
	t.Parallel()
	e := stageEnv(t)
	e.MustRun("stage", "add", "pkg:tester.m31") // a Mod that is not enabled: staging only
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	m31 := ids(t, e, "pkg:tester.m31")[0]
	raw := e.App.Store.Meta(fmt.Sprintf("stage:%d", st.Plan.ID))
	if !strings.Contains(raw, m31) {
		t.Fatalf("meta stage:%d holds %q, not the staged Mod", st.Plan.ID, raw)
	}
	en, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	filepath.WalkDir(en.UserDataRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if b, _ := os.ReadFile(path); strings.Contains(string(b), m31) || strings.Contains(strings.ToLower(string(b)), "tester.m31") {
			t.Errorf("the game's file %s names the staged Mod", path)
		}
		return nil
	})
}
