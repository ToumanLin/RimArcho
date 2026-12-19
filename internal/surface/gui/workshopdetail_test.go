//go:build windows || cgo

package gui

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// TestRule16WorkshopActivity keeps old item-only events shared and separates
// new events by the full instance ID and environment, not the label (16 §4.2).
func TestRule16WorkshopActivity(t *testing.T) {
	rows := []oplog.Row{{Target: "workshop:8100", Detail: "legacy"}, {Target: "workshop:81001"}, {Target: "workshop:8100", EnvID: "other"}}
	ids := []string{"one", "one-more", "three"}
	for _, id := range ids {
		rows = append(rows, oplog.Row{Target: app.WorkshopActivityTarget("8100", id), Detail: id, EnvID: "here", Op: oplog.WorkshopCheck})
	}
	for _, id := range ids {
		got := copyEvents(rows, "here", id, map[string]bool{"8100": true})
		if len(got) != 2 || !got[0].Shared || got[0].Detail != "legacy" || got[1].Shared || got[1].Detail != id {
			t.Fatalf("%s: %+v", id, got)
		}
	}
}
