package store_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
)

// A Mod whose load folders follow the list keeps its previous Def set (05 §3 "Set
// cleanup", #34): the next check that gives the old folders back takes it from the cache
// and writes nothing; a new snapshot drops it, and of the earlier sets only the newest written is kept.
func TestPreviousFoldersSetKept(t *testing.T) {
	s, reader, game := analysisWriteFixture(t)
	if _, err := s.DB.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen)
		VALUES('mod','','l','synthetic','mod','live',1,1)`); err != nil {
		t.Fatal(err)
	}
	run := 0
	save := func(key string, rebuilt bool) {
		t.Helper()
		out := &analyze.Output{Content: map[string]*analyze.ContentState{"mod": {Key: key}}, NewDefs: map[string][]analyze.DefFact{}}
		if rebuilt {
			out.NewDefs["mod"] = []analyze.DefFact{{Type: "ThingDef", DefName: "D" + key, File: "Defs/Things.xml"}}
		}
		run++
		now := time.Now()
		if _, err := s.SaveAnalysis(game, "plan", string(rune('a'+run)), "1.6", []string{"plan"}, out, now, now); err != nil {
			t.Fatalf("save %s: %v", key, err)
		}
	}
	keys := func() []string {
		t.Helper()
		rows, err := reader.DB.Query(`SELECT content_key FROM fact_set WHERE instance_id='mod' AND kind='def' ORDER BY content_key`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var k string
			rows.Scan(&k)
			out = append(out, k)
		}
		return out
	}
	const (
		a  = "0a|f01|a1|c1"
		b  = "0a|f02|a1|c1"
		c  = "0a|f03|a1|c1"
		up = "0b|f01|a1|c1"
	)
	save(a, true)
	save(b, true)
	if got := keys(); !slices.Equal(got, []string{a, b}) {
		t.Fatalf("after the folders changed: sets %v, want the previous one kept", got)
	}
	fs, ok := reader.CachedDefs("mod", a)
	if !ok || len(fs) != 1 || fs[0].DefName != "D"+a {
		t.Fatalf("CachedDefs(previous) = %+v, %v", fs, ok)
	}
	// CachedDefsMany answers as CachedDefs does: the current set, the kept one, and no
	// set for a key never written
	for _, k := range []string{a, b, c} {
		want, wok := reader.CachedDefs("mod", k)
		got, gok := reader.CachedDefsMany(map[string]string{"mod": k, "nothing": k})["mod"]
		if wok != gok || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("CachedDefsMany(%s) = %+v, %v; CachedDefs %+v, %v", k, got, gok, want, wok)
		}
	}
	// back to a: nothing rebuilt, the kept set is used again and b is kept in its place
	save(a, false)
	if got := keys(); !slices.Equal(got, []string{a, b}) {
		t.Fatalf("back to the old folders: sets %v", got)
	}
	if defs, err := reader.DefsOf("mod"); err != nil || len(defs) != 1 || defs[0].DefName != "D"+a {
		t.Fatalf("DefsOf = %+v, %v", defs, err)
	}
	// a third set of folders: only the newest written of the others stays
	save(c, true)
	if got := keys(); !slices.Equal(got, []string{b, c}) {
		t.Fatalf("third folders: sets %v, want %v", got, []string{b, c})
	}
	// a Mod update: nothing of the old snapshot stays
	save(up, true)
	if got := keys(); !slices.Equal(got, []string{up}) {
		t.Fatalf("after an update: sets %v", got)
	}
	if _, ok := reader.CachedDefs("mod", b); ok {
		t.Fatal("an old snapshot's set is still in the cache")
	}
}
