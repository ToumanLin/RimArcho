//go:build windows && !v118

package main

import (
	"fmt"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// background makes the process background work, as `archo scan --background` does.
func background(a *app.App) { a.SetBackground() }

// opts is the scan: unchanged keeps the folders that did not change (04 §1.6).
func opts(full, unchanged bool) app.ScanOptions {
	return app.ScanOptions{Full: full, Unchanged: unchanged, Trigger: "rescan49"}
}

// lastRow is the scan's operation-log row.
func lastRow(a *app.App) string {
	rows, _ := a.Ops.Recent(oplog.Query{Op: oplog.Scan, Limit: 1})
	if len(rows) == 0 {
		return ""
	}
	return fmt.Sprintf("%s (%d ms)", rows[0].Detail, rows[0].Ms)
}
