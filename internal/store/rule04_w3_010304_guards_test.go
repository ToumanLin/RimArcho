package store_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 04 §4: tombstone cleanup (gc) prunes the fact cache in the same transaction: the fact
// sets only an expired tombstone used are gone, a live Instance's stay.
func TestRule04TombstoneGCPrunesFacts(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	s := e.App.Store
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	game := st.Ix.Env.GameID
	if _, err := s.DB.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen,tombstone_at) VALUES
 ('rule04gone',?,'l1','x','gone','tombstone',1,1,1),('rule04live',?,'l2','x','live','live',1,1,NULL)`, game, game); err != nil {
		t.Fatal(err)
	}
	o := &analyze.Output{Content: map[string]*analyze.ContentState{}, NewDefs: map[string][]analyze.DefFact{}}
	for _, inst := range []string{"rule04gone", "rule04live"} {
		o.Content[inst] = &analyze.ContentState{Key: inst}
		o.NewDefs[inst] = []analyze.DefFact{{Type: "ThingDef", DefName: inst, File: "A.xml", Line: 1}}
	}
	now := e.App.Now()
	if _, err := s.SaveAnalysis(st.Ix.Env.ID, "set", "set", "1.6", []string{"set"}, o, now, now); err != nil {
		t.Fatal(err)
	}
	sets := func() int {
		t.Helper()
		var n int
		if err := s.DB.QueryRow(`SELECT count(*) FROM fact_set`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := sets()
	if before < 2 {
		t.Fatalf("fact sets before gc: %d", before)
	}
	r, err := s.GC(game, now.Add(time.Hour), false)
	if err != nil || len(r.Instances) != 1 {
		t.Fatalf("gc: %+v %v", r, err)
	}
	if after := sets(); after != before-1 {
		t.Fatalf("fact sets after gc: %d, want %d", after, before-1)
	}
}
