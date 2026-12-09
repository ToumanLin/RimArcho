package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §4.3: a handoff that resumes after an interruption checks each user data folder it
// writes like any read of the list does. A ModsConfig.xml changed in the game or another
// tool since RimArcho last saw it is first recorded as an outside change of the list that
// wrote it (loaded when that list is unedited); only then is the Workshop copy swapped in.
// The outside change is never taken for RimArcho's own write, so a later save keeps it.
func TestRule07CreditResumeRecordsOutsideChange(t *testing.T) {
	e, batch, items := creditEnv(t, "8100")
	e.App.TrashFunc = func(path string) error { return creditRecycle(e, path) }
	e.AddWorkshop("8300", testkit.Sample("extra.mod8300", "Extra 8300"))
	creditStart(t, e, batch, items)
	creditClient(t, e, items)
	e.MustRun("env", "add", "sibling", "--game", e.Game, "--saves", "own")
	e.MustRun("env", "use", "sibling")
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("plan", "use", "other")
	e.MustRun("enable", items[0].InstanceID)
	e.MustRun("save")
	sibling, _ := e.App.Env()
	plan := e.App.Store.CurrentPlanID(sibling.ID)
	e.MustRun("scan")
	target := refID(t, e, "Credit 8100", source.Workshop)
	if err := e.App.Store.AddCreditDeployment(items[0], sibling.ID, plan); err != nil {
		t.Fatal(err)
	}
	it := items[0]
	it.State, it.TargetID = "switching", target
	if err := e.App.Store.SaveCreditItem(it); err != nil {
		t.Fatal(err)
	}
	e.MustRun("env", "use", "main")
	// The player adds a Mod in the game while the handoff waits; RimArcho has not read it.
	file := filepath.Join(sibling.UserDataRoot, "Config", "ModsConfig.xml")
	e.WriteFile(file, strings.Replace(mustRead(t, file), "<li>credit.mod8100</li>", "<li>credit.mod8100</li>\n    <li>extra.mod8300</li>", 1))
	versions, _ := e.App.Store.Versions(plan)

	if err := e.App.CreditStep(nil); err != nil {
		t.Fatal(err)
	}
	if it = creditItem(t, e, batch); it.State == "switching" {
		t.Fatalf("handoff did not go on: %+v", it)
	}
	now, _ := e.App.Store.Versions(plan)
	extra, external := refID(t, e, "Extra 8300", source.Workshop), false
	for _, v := range now[:len(now)-len(versions)] { // newest first
		external = external || v.Source == "external" && strings.Contains(v.Entries, extra)
	}
	if !external {
		t.Fatalf("the outside change was not recorded: %d → %d versions", len(versions), len(now))
	}
	if ws, _ := e.App.Store.Workspace(plan); !strings.Contains(ws.Entries, extra) || ws.Conflict != 0 {
		t.Fatalf("the outside change was not loaded into the unedited list: %+v", ws)
	}
	if got := mustRead(t, file); !strings.Contains(got, "extra.mod8300") {
		t.Fatalf("the handoff dropped the outside change:\n%s", got)
	}
	// A later save from RimArcho keeps the Mod the player added.
	e.MustRun("env", "use", "sibling")
	e.MustRun("save")
	if got := mustRead(t, file); !strings.Contains(got, "extra.mod8300") {
		t.Fatalf("a later save overwrote the outside change:\n%s", got)
	}
}
