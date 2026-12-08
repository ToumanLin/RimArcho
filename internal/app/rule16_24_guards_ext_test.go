package app_test

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/logs"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.4: the checked line's "checked all N mods" counts the list's Mods other than Core and
// the DLCs (SecurityCoverage), whose code the security scan never reads.
func TestRule1624SecurityCoverageSkipsOfficial(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	want, official := 0, 0
	for _, en := range st.List {
		if m := st.Ix.ByID[en.Instance]; m != nil {
			if m.Kind == source.Official {
				official++
			} else {
				want++
			}
		}
	}
	if official == 0 || want == 0 {
		t.Fatalf("fixture: %d official, %d other", official, want)
	}
	if _, mods := e.App.SecurityCoverage(st); mods != want {
		t.Fatalf("coverage counts %d Mods, want %d (official left out)", mods, want)
	}
}

// 16 §2.4 "Your last save": the card is the save the newest run of this Game Config loaded;
// a run started as a pack has no card (its saves are the pack's).
func TestRule1624LastSaveNotForPackRun(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.WriteSave("Colony1.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, ModTime: e.Now().Add(-2 * time.Hour)})
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	run := &app.LogRun{ModTime: e.Now(), Marks: []*logs.Phase{{Name: "save", Save: "Colony1"}}}
	c, got, err := e.App.LastLoadedSave(st, []*app.LogRun{run})
	if err != nil || got != run || c == nil || c.Save.Name != "Colony1" {
		t.Fatalf("the list's run: save %+v run %v err %v", c, got, err)
	}
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: st.Ix.Env.ID, Started: e.Now().Add(-time.Minute), Method: "pack:Raid"}); err != nil {
		t.Fatal(err)
	}
	if c, got, err := e.App.LastLoadedSave(st, []*app.LogRun{run}); err != nil || c != nil || got != nil {
		t.Fatalf("a pack's run has a card: %+v %v %v", c, got, err)
	}
}
