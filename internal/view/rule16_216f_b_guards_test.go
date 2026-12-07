package view

import (
	"fmt"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.16: on a queued task K moves it one place sooner and J one place later.
func TestRule16216FBQueuedTaskMoveKeys(t *testing.T) {
	keys := map[string]string{}
	for _, a := range taskActs(&app.Task{ID: "q", Kind: "delete", Lane: app.LaneFiles, State: app.TaskQueued}, nil) {
		keys[a.ID] = a.Key
	}
	if keys["up"] != "K" || keys["down"] != "J" {
		t.Fatalf("queued task: sooner on %q, later on %q; want K and J", keys["up"], keys["down"])
	}
}

// 16 §2.16: the operation log page (W) shows the newest 500 rows.
func TestRule16216FBOperationsNewest500(t *testing.T) {
	e := testkit.New(t)
	for i := range 505 {
		e.App.Ops.Add(oplog.Row{Op: oplog.Trash, Subject: fmt.Sprint("Mod ", i)})
	}
	p, err := Operations(e.App)
	if err != nil {
		t.Fatal(err)
	}
	if p.Count != 500 || len(p.Rows) != 500 {
		t.Fatalf("count %d, rows %d; want the newest 500", p.Count, len(p.Rows))
	}
	seen := map[string]bool{}
	for _, r := range p.Rows {
		seen[r.Subject] = true
	}
	if !seen["Mod 504"] || seen["Mod 4"] {
		t.Fatal("not the newest 500 rows")
	}
}
