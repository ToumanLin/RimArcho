package store_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/harmony"
)

// A Mod whose load folders follow the list keeps its previous Def set (05 §3 "Set
// cleanup", #34): the next check that gives the old folders back takes it from the cache
// and writes nothing; a new snapshot drops it, and of the earlier sets of one size only the
// newest written is kept (TestRule05WidestFoldersSetKept: the widest too).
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

// 05 §3 "Set cleanup": of a Mod's earlier Def and DLL sets the one of the most files is kept
// beside the newest: what the Mod has with the list that loads the most of it, which the
// saves of that list need however many other lists are checked after it. A new snapshot
// drops both. The lookups for saves read the kept sets, TypeDefiners only the version view.
func TestRule05WidestFoldersSetKept(t *testing.T) {
	s, reader, game := analysisWriteFixture(t)
	if _, err := s.DB.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen)
		VALUES('mod','','l','synthetic','mod','live',1,1)`); err != nil {
		t.Fatal(err)
	}
	run := 0
	save := func(snap string, folders, files int) {
		t.Helper()
		key := fmt.Sprintf("%s|f%02d|a1|c1", snap, folders)
		out := &analyze.Output{Content: map[string]*analyze.ContentState{"mod": {Key: key, AssemblyKey: fmt.Sprintf("%s|dll%02d|a1", snap, folders)}},
			NewDefs: map[string][]analyze.DefFact{"mod": {}}}
		for i := range files {
			out.NewDefs["mod"] = append(out.NewDefs["mod"], analyze.DefFact{Type: "ThingDef", DefName: fmt.Sprintf("%s%dD%d", snap, folders, i), File: fmt.Sprintf("Defs/%d.xml", i)})
			out.Assemblies = append(out.Assemblies, &analyze.AssemblyFacts{Instance: "mod", File: fmt.Sprintf("Assemblies/%d.dll", i),
				Assembly: &harmony.Assembly{Types: []string{fmt.Sprintf("%s%d.T%d", snap, folders, i)}}})
		}
		run++
		now := time.Now()
		if _, err := s.SaveAnalysis(game, "plan", fmt.Sprint(run), "1.6", []string{"plan"}, out, now, now); err != nil {
			t.Fatal(err)
		}
	}
	save("0a", 1, 3) // the widest
	for f := 2; f <= 5; f++ {
		save("0a", f, 1)
	}
	for _, kind := range []string{"def", "dll"} {
		if n := factCount(t, s, `SELECT count(*) FROM fact_set WHERE instance_id='mod' AND kind='`+kind+`'`); n != 3 {
			t.Errorf("%s sets: %d, want the view's, the newest other and the widest", kind, n)
		}
	}
	reader.MM = "1.6"
	defs, err := reader.DefDefiners([]string{"0a1D2", "0a2D0", "0a4D0", "0a5D0"})
	if err != nil || len(defs) != 3 || len(defs["0a2D0"]) != 0 {
		t.Errorf("DefDefiners: %v, %v", defs, err)
	}
	types, err := reader.SaveTypeDefiners([]string{"0a1.T2", "0a2.T0", "0a4.T0", "0a5.T0"})
	if err != nil || len(types) != 3 || len(types["0a2.T0"]) != 0 {
		t.Errorf("SaveTypeDefiners: %v, %v", types, err)
	}
	if types, err = reader.TypeDefiners([]string{"0a1.T2", "0a5.T0"}); err != nil || len(types) != 1 {
		t.Errorf("TypeDefiners: %v, %v, want the version view's only", types, err)
	}
	save("0b", 1, 1)
	if n := factCount(t, s, `SELECT count(*) FROM fact_set WHERE instance_id='mod'`); n != 2 {
		t.Errorf("after an update: %d sets, want 2", n)
	}
}

// A Def set that another game version's view uses is one of a Mod's kept sets when both
// views load the same version folders (VM round 13, V1: 1.6 and 1.7 share a Mod's Ideology
// folder, and 1.7's saves lost its precepts once a list without Ideology was checked); the
// Defs of another version's own folder are not.
func TestRule05KeptSetOfAnotherVersion(t *testing.T) {
	s, reader, game := analysisWriteFixture(t)
	if _, err := s.DB.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen)
		VALUES('shared','','l','synthetic','shared','live',1,1),('own','','l','synthetic','own','live',1,1)`); err != nil {
		t.Fatal(err)
	}
	run := 0
	save := func(mm string, folders map[string][]string) {
		t.Helper()
		out := &analyze.Output{Content: map[string]*analyze.ContentState{}, NewDefs: map[string][]analyze.DefFact{}}
		for inst, fs := range folders {
			out.Content[inst] = &analyze.ContentState{Key: fmt.Sprintf("0a|f%x|a1|c1", fmt.Sprint(fs)), Folders: fs}
			for _, f := range fs {
				out.NewDefs[inst] = append(out.NewDefs[inst], analyze.DefFact{Type: "ThingDef", DefName: inst + f, File: f + "/Defs/A.xml"})
			}
		}
		run++
		now := time.Now()
		if _, err := s.SaveAnalysis(game, mm, fmt.Sprint(run), mm, []string{"1.6", "1.7"}, out, now, now); err != nil {
			t.Fatal(err)
		}
	}
	save("1.6", map[string][]string{"shared": {`1.6\Ideology`, "1.6"}, "own": {"1.6"}})
	save("1.7", map[string][]string{"shared": {`1.6\Ideology`, "1.6"}, "own": {"1.7"}})
	save("1.7", map[string][]string{"shared": {"1.6"}, "own": {"1.7"}})
	reader.MM = "1.7"
	got, err := reader.DefDefiners([]string{`shared1.6\Ideology`, "shared1.6", "own1.6", "own1.7"})
	if err != nil || len(got) != 3 || len(got["own1.6"]) != 0 {
		t.Errorf("DefDefiners: %v, %v", got, err)
	}
	if fs, err := reader.ContentDefsAll([]string{"shared", "own"}); err != nil || len(fs) != 3 {
		t.Errorf("ContentDefsAll: %+v, %v", fs, err)
	}
}
