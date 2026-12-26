package store_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func idleWorkspace(t testing.TB) (*store.Store, int64, string) {
	t.Helper()
	e := testkit.New(t)
	e.MustRun("env", "add", "bench", "--game", e.Game, "--user-data", e.UserData)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	id := st.Plan.ID
	entries := strings.Repeat("synthetic-entry-000000000000000000000001\n", 2000)
	if _, err = e.App.Store.DB.Exec("UPDATE workspace SET entries=? WHERE plan_id=?", entries, id); err != nil {
		t.Fatal(err)
	}
	return e.App.Store, id, entries
}

func BenchmarkIdleWorkspace(b *testing.B) {
	s, id, entries := idleWorkspace(b)
	if _, moved := s.WorkspaceMoved(id, "different", ""); !moved {
		b.Fatal("fixture missing")
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, moved := s.WorkspaceMoved(id, entries, ""); moved {
			b.Fatal("unchanged workspace moved")
		}
	}
}

// 16 §9.1: another process may edit a list without changing its length or timestamp.
func TestIdleWorkspaceDetectsEqualLengthEdit(t *testing.T) {
	s, id, entries := idleWorkspace(t)
	if _, changed := s.WorkspaceMoved(id, entries, ""); changed {
		t.Fatal("unchanged workspace")
	}
	newer := "X" + entries[1:]
	if _, err := s.DB.Exec("UPDATE workspace SET entries=? WHERE plan_id=?", newer, id); err != nil {
		t.Fatal(err)
	}
	if key, changed := s.WorkspaceMoved(id, entries, ""); !changed || key == "" {
		t.Fatal("edit missed")
	}
	if _, changed := s.WorkspaceMoved(id, newer, ""); changed {
		t.Fatal("fresh list needs no reload")
	}
}
