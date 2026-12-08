package steamworks

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"strings"
	"testing"
	"time"
)

// rule162161s216Watch runs watchDownloads on one item on a fake clock and reports the sleeps it
// took and the time until the item ended with result.
func rule162161s216Watch(t *testing.T, moves bool, result string) ([]time.Duration, time.Duration) {
	t.Helper()
	start := time.Unix(0, 0)
	now := start
	var got int64
	var sleeps []time.Duration
	var out bytes.Buffer
	watchDownloads([]uint64{1}, &out, downloadAPI{
		request: func(uint64) bool { return true }, callbacks: func() {},
		sample: func(uint64) (Progress, string) { return Progress{ID: 1, Got: got, State: ItemDownloadPending}, "" },
	}, watchClock{now: func() time.Time { return now }, sleep: func(d time.Duration) {
		sleeps = append(sleeps, d)
		now = now.Add(d)
		if moves {
			got++
		}
	}})
	if !strings.Contains(out.String(), "ITEM 1 "+result) {
		t.Fatalf("want %s: %s", result, out.String()[max(0, out.Len()-300):])
	}
	return sleeps, now.Sub(start)
}

// 16 §2.16.1 S08: Workshop downloads are checked every 500 ms; 2 minutes without progress is
// stalled; 6 hours in all is the limit.
func TestRule162161DownloadWatchTimings(t *testing.T) {
	t.Parallel()
	sleeps, took := rule162161s216Watch(t, false, "failed:download-stalled")
	for _, d := range sleeps {
		if d != 500*time.Millisecond {
			t.Fatalf("checked after %v, want every 500 ms", d)
		}
	}
	if took != 2*time.Minute {
		t.Fatalf("stalled after %v, want 2 min without progress", took)
	}
	if _, took := rule162161s216Watch(t, true, "failed:download-limit"); took != 6*time.Hour {
		t.Fatalf("limit after %v, want 6 h", took)
	}
}

// 16 §2.16.1 S05: the Steam worker waits for Steam's replies min(max(2 s, IDs x 500 ms), 15 s)
// (the wait is inside the Windows and Linux worker, which needs the Steam client, so the expression is
// read from the source).
func TestRule162161WorkerReplyWait(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "worker_flat.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		a, ok := n.(*ast.AssignStmt)
		if !ok || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
			return true
		}
		if id, ok := a.Lhs[0].(*ast.Ident); ok && id.Name == "wait" {
			var b bytes.Buffer
			printer.Fprint(&b, fset, a.Rhs[0])
			found = append(found, b.String())
		}
		return true
	})
	want := "min(max(2*time.Second, time.Duration(len(ids))*500*time.Millisecond), 15*time.Second)"
	if len(found) != 1 || found[0] != want {
		t.Fatalf("reply wait %q, want %q", found, want)
	}
}
