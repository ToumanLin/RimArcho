package store_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.16.1 A11: an analysis slot of a non-current game version expires 30 days after its last
// analysis, not sooner; the current version's slot never expires.
func TestRule162161ForeignSlotsExpireAfter30Days(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	s := e.App.Store
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	now := e.App.Now()
	for _, mm := range []string{"1.6", "1.5"} {
		o := &analyze.Output{Content: map[string]*analyze.ContentState{}, NewDefs: map[string][]analyze.DefFact{}}
		if _, err := s.SaveAnalysis(st.Ix.Env.ID, "set", "set", mm, []string{"set"}, o, now, now); err != nil {
			t.Fatal(err)
		}
	}
	slots := func(mm string) int {
		return factCount(t, s, `SELECT count(*) FROM analysis WHERE game_mm=? AND publication>0`, mm)
	}
	if err := s.PruneFacts(now.Add(29 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if slots("1.5") != 1 {
		t.Fatal("a non-current version's slot expired before 30 days")
	}
	if err := s.PruneFacts(now.Add(30*24*time.Hour + time.Minute)); err != nil {
		t.Fatal(err)
	}
	if slots("1.5") != 0 {
		t.Fatal("a non-current version's slot outlived 30 days")
	}
	if slots("1.6") != 1 {
		t.Fatal("the current version's slot expired")
	}
}
