package view

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule04GoneQuestionNotOnEveryList: an identity question about two copies that are both
// removed from disk and in no list no longer counts on Can it run of every list (04 §2.4
// "Identity questions"; 16 §2.4): answering it changes nothing a list loads, and it stays in
// archo identity list. A question with a copy still on disk, or a removed copy the list
// still holds, is asked as before.
func TestRule04GoneQuestionNotOnEveryList(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	for _, n := range []string{"Gone1", "Gone2", "Here", "Listed"} {
		e.WriteMod(filepath.Join(e.Game, "Mods", n), testkit.Mod{PackageID: "tester." + n, Name: n})
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.Listed")
	e.AddEnv(false)
	e.MustRun("scan")
	for _, n := range []string{"Gone1", "Gone2", "Listed"} {
		e.Remove(filepath.Join(e.Game, "Mods", n))
	}
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	id := map[string]string{}
	for _, m := range st.Ix.Mods {
		id[m.Name] = m.ID
		if (m.Name == "Gone1" || m.Name == "Gone2" || m.Name == "Listed") && m.Status == identity.Live {
			t.Fatalf("%s is still live", m.Name)
		}
	}
	if st.Position(id["Listed"]) == 0 {
		t.Fatal("the list lost its removed Mod")
	}
	count := func(x, y string) int {
		t.Helper()
		if _, err := e.App.Store.DB.Exec(`DELETE FROM identity_question`); err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.Store.DB.Exec(`INSERT INTO identity_question(game_id,scan_id,instance_id,observation_snapshot_id,candidate_instance_id,score,summary) VALUES(?,1,?,?,?,1,'{"Available":true,"Common":4,"NewFiles":4,"PreviousFiles":4,"Differences":7}')`,
			st.Ix.Env.ID, id[x], st.Ix.ByID[id[x]].SnapID, id[y]); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, it := range BuildNeeds(e.App, st, &app.ProblemSet{}).Items {
			if it.Group == GroupConfirm && it.Counted && len(it.Actions) > 0 && it.Actions[0].Kind == ActAnswer {
				n++
			}
		}
		return n
	}
	if n := count("Gone1", "Gone2"); n != 0 {
		t.Errorf("two removed copies in no list: %d questions", n)
	}
	if n := count("Gone1", "Here"); n != 1 {
		t.Errorf("a copy still on disk: %d questions, want 1", n)
	}
	if n := count("Gone1", "Listed"); n != 1 {
		t.Errorf("a removed copy the list holds: %d questions, want 1", n)
	}
}
