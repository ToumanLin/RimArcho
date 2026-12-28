package app_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §3.1: saving a list equal to its newest version makes no other version, as launching it
// does not; a changed list does. SameFile says whether the game already had it: a save that
// only puts the list back into the game is not "no changes".
func TestSaveWithoutChangeMakesNoVersion(t *testing.T) {
	t.Parallel()
	e := groupEnv(t, "a", "b")
	save := func() (int, bool, bool) {
		t.Helper()
		r, err := e.App.Save(false)
		if err != nil {
			t.Fatal(err)
		}
		return r.Version, r.Unchanged, r.SameFile
	}
	if _, err := e.App.Disable(modRefs(t, e, "b")); err != nil {
		t.Fatal(err)
	}
	n, unchanged, _ := save()
	if n == 0 || unchanged {
		t.Fatalf("a changed list: v%d, unchanged %v", n, unchanged)
	}
	if v, unchanged, same := save(); v != 0 || !unchanged || !same {
		t.Fatalf("saved again: v%d, unchanged %v, same file %v", v, unchanged, same)
	}
	if st := state(t, e); st.Latest.N != n || st.WS.OriginVersion != n {
		t.Fatalf("newest v%d, list from v%d, want v%d", st.Latest.N, st.WS.OriginVersion, n)
	}
	if _, err := e.App.Enable(modRefs(t, e, "b"), app.Placement{}); err != nil {
		t.Fatal(err)
	}
	if v, unchanged, _ := save(); v != n+1 || unchanged {
		t.Fatalf("changed again: v%d, unchanged %v", v, unchanged)
	}
}

// 03 §3.4: a new game folder without Mods has nothing to compare; it is not "0/0 matched".
func TestEnvSetGameWithoutMods(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	if out := e.MustRun("env", "set", "main", "--game", e.OtherGame("Second", "1.6.4633 rev1261")); strings.Contains(out, "0/0 matched") || !strings.Contains(out, "no mods in the new folder") {
		t.Fatal(out)
	}
}
