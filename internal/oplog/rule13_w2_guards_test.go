package oplog_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// 13 §1.3 "scan": a row per scan; only the newest 20 scan rows are kept, and capping them
// never removes another operation's row.
func TestRule13ScanRowsCapped(t *testing.T) {
	_, l, _ := open(t)
	l.Add(oplog.Row{Op: oplog.Trash, Subject: "Mod A"})
	var last int64
	for i := 0; i < 25; i++ {
		last = l.Add(oplog.Row{Op: oplog.Scan, Subject: "main"})
	}
	scans, _ := l.Recent(oplog.Query{Op: oplog.Scan})
	all, _ := l.Recent(oplog.Query{})
	if len(scans) != 20 || len(all) != 21 || scans[0].ID != last {
		t.Fatalf("%d scan rows, %d rows (want 20, 21, newest kept)", len(scans), len(all))
	}
}
