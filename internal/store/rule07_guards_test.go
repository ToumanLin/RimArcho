package store

// Guards for 07 rules that had no test of their own (docs/prune/rules/07.tsv).

import (
	"fmt"
	"path/filepath"
	"testing"
)

// 07 §1.2, §2.1: each plan's undo and redo stacks keep at most 100 steps, dropping the
// oldest; the newest step is popped first.
func TestRule07UndoStackKeeps100Steps(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.DB.Exec(`INSERT INTO game(id,name,game_root,game_root_key,created_at) VALUES('e','e','g','g',0); INSERT INTO environment(id,name,game_id,user_data_root,created_at) VALUES('e','e','e','u',0)`)
	p, err := s.CreatePlan("e", "a", fixed)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 105; i++ {
		if err := s.PushStep(p.ID, "undo", fmt.Sprint(i), "op"); err != nil {
			t.Fatal(err)
		}
	}
	if n := s.StepCount(p.ID, "undo"); n != 100 {
		t.Fatalf("undo stack holds %d steps, want 100", n)
	}
	if entries, _, ok, err := s.PopStep(p.ID, "undo"); !ok || err != nil || entries != "105" {
		t.Fatalf("newest step %q %v %v", entries, ok, err)
	}
}

// 07 §1.3: deleting a plan that a game uses as its current plan switches that game to the
// oldest other plan.
func TestRule07DeletedCurrentPlanFallsBackToOldest(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "rimarcho.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.DB.Exec(`INSERT INTO game(id,name,game_root,game_root_key,created_at) VALUES('e','e','g','g',0); INSERT INTO environment(id,name,game_id,user_data_root,created_at) VALUES('e','e','e','u',0)`)
	a, _ := s.CreatePlan("e", "a", fixed)
	b, _ := s.CreatePlan("e", "b", fixed)
	c, _ := s.CreatePlan("e", "c", fixed)
	s.SetCurrentPlan("e", c.ID)
	if err := s.DeletePlan(c.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.CurrentPlan("e"); p == nil || p.ID != a.ID {
		t.Fatalf("current after deleting c: %+v, want a (b is %d)", p, b.ID)
	}
}
