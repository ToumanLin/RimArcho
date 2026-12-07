package app_test

import (
	"os"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// TestRule11PCreditUnbuildableRootKeepsObligation: 11 §1: when a deployed game cannot load
// the Workshop copy, that user data root keeps its obligation while the others switch; the
// item is retained with the reason and the SteamCMD copy is not recycled.
func TestRule11PCreditUnbuildableRootKeepsObligation(t *testing.T) {
	t.Parallel()
	e, batch, items := creditEnv(t, "8101")
	e.App.TrashFunc = func(path string) error { return creditRecycle(e, path) }
	creditStart(t, e, batch, items)
	creditClient(t, e, items)
	e.MustRun("enable", items[0].InstanceID)
	e.MustRun("save")
	main, _ := e.App.Env()
	e.MustRun("env", "add", "blocked", "--game", secondGame(e, "CreditBlocked"), "--saves", "own")
	e.MustRun("env", "use", "blocked")
	e.MustRun("enable", items[0].InstanceID)
	e.MustRun("save")
	blocked, _ := e.App.Env()
	e.MustRun("env", "use", "main")
	e.MustRun("scan")
	old := mustCreditMod(t, e, items[0].InstanceID)
	target := refID(t, e, "Credit 8101", source.Workshop)
	tm := mustCreditMod(t, e, target)
	// Only main's game sees either copy: the other game, whose list was deployed with the old
	// copy, cannot load the Workshop copy now.
	for _, m := range [][2]string{{tm.SourceID, target}, {old.SourceID, old.ID}} {
		if _, err := e.App.Store.DB.Exec(`UPDATE source SET game_id=? WHERE id=?`, main.ID, m[0]); err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.Store.DB.Exec(`UPDATE instance SET game_id=? WHERE id=?`, main.ID, m[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, en := range []*env.Environment{main, blocked} {
		if err := e.App.Store.AddCreditDeployment(items[0], en.ID, e.App.Store.CurrentPlanID(en.ID)); err != nil {
			t.Fatal(err)
		}
	}
	it := items[0]
	it.State, it.TargetID = "switching", target
	if err := e.App.Store.SaveCreditItem(it); err != nil {
		t.Fatal(err)
	}
	if err := e.App.CreditStep(nil); err != nil {
		t.Fatal(err)
	}
	it = creditItem(t, e, batch)
	if it.State != "retained" || !strings.Contains(it.Result, "cannot be loaded") {
		t.Fatalf("unbuildable root: %+v", it)
	}
	ds, err := e.App.Store.CreditDeployments(it)
	if err != nil || len(ds) != 1 {
		t.Fatalf("obligations left: %+v %v", ds, err)
	}
	if _, err := os.Stat(old.RealPath); err != nil {
		t.Fatal("SteamCMD copy recycled with an obligation left:", err)
	}
}
