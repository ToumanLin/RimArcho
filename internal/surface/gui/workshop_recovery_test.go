//go:build windows || cgo

package gui

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// A stale source never starts recovery. Missing revision data fails in Background
// tasks before Steam or the verification helper is needed.
func TestWorkshopRecoveryTask(t *testing.T) {
	e, s, _ := fixture(t)
	e.WriteFile(scan.ACFPathFor(e.Workshop), `"AppWorkshop" { "appid" "294100" "WorkshopItemsInstalled" {} "WorkshopItemDetails" { "1001" {} } }`)
	act := view.Action{Kind: view.TaskRecovery, Refs: []string{"stale"}}
	if _, err := s.DoAction(act, 0); err == nil {
		t.Fatal("accepted stale source")
	}
	act.Refs[0] = e.App.WorkshopRecoverySource()
	if _, err := s.DoAction(act, 0); err != nil {
		t.Fatal(err)
	}
	s.needsJobs.Wait()
	for _, r := range s.Tasks().Rows {
		if r.Kind == view.TaskRecovery && r.State == app.TaskFailed && r.Line != "" {
			return
		}
	}
	t.Fatalf("missing failure: %+v", s.Tasks().Rows)
}
