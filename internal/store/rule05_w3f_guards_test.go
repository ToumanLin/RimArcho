package store_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 05 §3 "Set cleanup": the previous Def set of the same snapshot is kept only while it has the
// same analyzer version as the set in use; a new analyzer version drops it.
func TestRule05W3FNewAnalyzerDropsPreviousSet(t *testing.T) {
	s, reader, game := analysisWriteFixture(t)
	if _, err := s.DB.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen)
		VALUES('mod','','l','synthetic','mod','live',1,1)`); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"0a|f01|a1|c1", "0a|f02|a2|c1"} {
		out := &analyze.Output{Content: map[string]*analyze.ContentState{"mod": {Key: key}},
			NewDefs: map[string][]analyze.DefFact{"mod": {{Type: "ThingDef", DefName: "D" + key, File: "Defs/Things.xml"}}}}
		now := time.Now()
		if _, err := s.SaveAnalysis(game, "plan", string(rune('a'+i)), "1.6", []string{"plan"}, out, now, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := reader.CachedDefs("mod", "0a|f01|a1|c1"); ok {
		t.Fatal("the set of the old analyzer version was kept")
	}
	if n := factCount(t, s, `SELECT count(*) FROM fact_set WHERE instance_id='mod' AND kind='def'`); n != 1 {
		t.Fatal("def sets", n)
	}
}

// 05 §3 "Version view cleanup": an Instance private to an installation whose game version is
// unknown keeps its version views (every major.minor) until the version is known.
func TestRule05W3FUnknownGameVersionKeepsViews(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	s := e.App.Store
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO game(id,name,game_root,game_root_key,game_version,created_at) VALUES('unk','unk','unk','unk','',1); INSERT INTO environment(id,name,game_id,created_at) VALUES('unk','unk','unk',1);
 INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen) VALUES ('unkinst','unk','l','x','unkinst','live',1,1)`); err != nil {
		t.Fatal(err)
	}
	out := &analyze.Output{Content: map[string]*analyze.ContentState{"unkinst": {Key: "unkinst-1.4"}},
		NewDefs: map[string][]analyze.DefFact{"unkinst": {{Type: "ThingDef", DefName: "U", File: "A.xml", Line: 1}}}}
	now := e.App.Now()
	if _, err := s.SaveAnalysis(st.Ix.Env.ID, "set", "set", "1.4", []string{"set"}, out, now, now); err != nil {
		t.Fatal(err)
	}
	if err := s.PruneFacts(now); err != nil {
		t.Fatal(err)
	}
	if n := factCount(t, s, `SELECT count(*) FROM content_state WHERE instance_id='unkinst' AND game_mm='1.4'`); n != 1 {
		t.Fatal("a view of an installation with an unknown game version was removed", n)
	}
}
