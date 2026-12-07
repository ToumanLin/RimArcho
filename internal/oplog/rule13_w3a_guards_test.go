package oplog_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// 13 §1.3 "Where it is shown": a row prints as a head line, then at: (the target), detail:
// and back: (where to get it back), each on its own line.
func TestRule13RowTextLines(t *testing.T) {
	r := oplog.Row{ID: 7, At: time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC), Origin: oplog.CLI, Op: oplog.Trash,
		Result: oplog.OK, Subject: "Mod A", Target: `C:\Mods\A`, Detail: "moved"}
	head, more := oplog.Text(r, time.UTC)
	if !strings.HasPrefix(head, "#7 2026-11-21 12:00:00 cli") || !strings.HasSuffix(head, "Mod A") {
		t.Fatalf("head %q", head)
	}
	want := []string{`at: C:\Mods\A`, "detail: moved", "back: the recycle bin"}
	if strings.Join(more, "|") != strings.Join(want, "|") {
		t.Fatalf("lines %q", more)
	}
}

// 13 §1.3 retention: a row older than 90 days is pruned even when it is among the newest
// 500; one just under 90 days old stays.
func TestRule13PruneDropsRowsOlderThan90Days(t *testing.T) {
	_, l, now := open(t)
	start := *now
	*now = start.Add(-91 * 24 * time.Hour)
	l.Add(oplog.Row{Op: oplog.Trash, Subject: "old"})
	*now = start.Add(-89 * 24 * time.Hour)
	l.Add(oplog.Row{Op: oplog.Trash, Subject: "recent"})
	*now = start
	if n, err := l.Prune(); err != nil || n != 1 {
		t.Fatalf("pruned %d (%v)", n, err)
	}
	rows, _ := l.Recent(oplog.Query{})
	if len(rows) != 1 || rows[0].Subject != "recent" {
		t.Fatalf("rows %+v", rows)
	}
}
