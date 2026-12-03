package store_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestSaveManyModsScale is opt-in (RIMARCHO_SAVE_BENCH=1): the save of a check of a small
// list in a large library, as in a #34 report (36 enabled of 5,375 Mods, 678 read again,
// the others' facts unchanged): one set per Mod, almost all of them already stored.
func TestSaveManyModsScale(t *testing.T) {
	if os.Getenv("RIMARCHO_SAVE_BENCH") == "" {
		t.Skip("set RIMARCHO_SAVE_BENCH=1 for the 5,375-Mod synthetic save")
	}
	const mods, changed, defsPerMod = 5375, 678, 40
	e := testkit.New(t)
	e.MustRun("env", "add", "bench", "--game", e.Game, "--user-data", e.UserData)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	s := e.App.Store
	s.MM = "1.7"
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO source(id,game_id,kind,label,root,status) VALUES('bench-src','','extra','bench',?,'ok')`, e.Root); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, mods)
	for i := range ids {
		ids[i] = fmt.Sprintf("synthetic-instance-%08d", i)
		if _, err := tx.Exec(`INSERT INTO instance(id,game_id,lineage_id,source_id,rel_path,status,first_seen,last_seen) VALUES(?,'',?,'bench-src',?,'live',1,1)`, ids[i], ids[i], fmt.Sprintf("mod-%04d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	output := func(round int, rebuilt func(i int) bool) *analyze.Output {
		out := &analyze.Output{Content: map[string]*analyze.ContentState{}, NewDefs: map[string][]analyze.DefFact{}}
		for i, id := range ids {
			key := "k0"
			if i < changed {
				key = fmt.Sprintf("k%d", round)
			}
			out.Content[id] = &analyze.ContentState{Key: key, Folders: []string{"/mods/" + id}, DefFiles: 20}
			if !rebuilt(i) {
				continue
			}
			fs := make([]analyze.DefFact, defsPerMod)
			for j := range fs {
				fs[j] = analyze.DefFact{Type: "ThingDef", DefName: fmt.Sprintf("Def_%d_%d_%d", round, i, j), File: fmt.Sprintf("Defs/F%d.xml", j%20), Line: j + 2}
			}
			out.NewDefs[id] = fs
		}
		return out
	}
	save := func(round int, out *analyze.Output) time.Duration {
		begin := time.Now()
		if _, err := s.SaveAnalysis(st.Ix.Env.ID, "bench", fmt.Sprintf("bench-%d", round), "1.7", []string{"bench"}, out, e.App.Now(), e.App.Now()); err != nil {
			t.Fatal(err)
		}
		return time.Since(begin)
	}
	t.Logf("SAVE first, every Mod new: %v", save(0, output(0, func(int) bool { return true })))
	for round := 1; round <= 3; round++ {
		t.Logf("SAVE round %d, %d of %d Mods new: %v", round, changed, mods, save(round, output(round, func(i int) bool { return i < changed })))
	}
}
