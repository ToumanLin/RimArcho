package oplog_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/oplog"
)

// 13 §1.3 "Row": a row's detail keeps at most 400 characters, whether it is written at once
// (Add) or when a parent row ends (Handle.End).
func TestRule13DetailAtMost400Characters(t *testing.T) {
	_, l, _ := open(t)
	long := strings.Repeat("é", 1000)
	l.Add(oplog.Row{Op: oplog.Trash, Subject: "added", Detail: long})
	l.Begin(oplog.Row{Op: oplog.Launch, Subject: "ended"}).End(oplog.Failed, long)
	rows, err := l.Recent(oplog.Query{})
	if err != nil || len(rows) != 2 {
		t.Fatal(len(rows), err)
	}
	for _, r := range rows {
		if n := len([]rune(r.Detail)); n != 400 || !strings.HasSuffix(r.Detail, "…") {
			t.Errorf("%s: detail of %d characters, want 400 ending in …", r.Subject, n)
		}
	}
}
