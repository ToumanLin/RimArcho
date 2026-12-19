package app

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRule11VersionPages: 11 §1 history is paged by Steam change offset,
// not deduplicated manifest IDs. Only confirmed pages are cached for 15 minutes.
func TestRule11VersionPages(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1700000000, 0).UTC()
	calls := 0
	read := func(offset uint32, refresh bool) WorkshopHistoryPage {
		t.Helper()
		p, err := historyPage(context.Background(), root, "42", offset, refresh, now, func(ctx context.Context, emit func(connectorEvent)) error {
			calls++
			if ctx.Value(historyOffsetKey{}) != offset {
				t.Fatal("offset")
			}
			for n := offset; n < offset+30 && n < 633; n++ {
				emit(connectorEvent{Stage: "revision", ID: 42, Version: uint64(n), Manifest: 87, Notes: "note"})
			}
			emit(connectorEvent{Stage: "history", ID: 42, Manifest: 99, Total: 633})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := read(0, false); p.Cached || len(p.Rows) != 30 || p.Next != 30 || p.Total != 633 {
		t.Fatal(p)
	}
	if p := read(0, false); !p.Cached || calls != 1 || p.Rows[0].Notes != "note" {
		t.Fatal(p)
	}
	if p := read(630, false); p.Cached || len(p.Rows) != 3 || p.Next != 0 || p.Rows[0].Current {
		t.Fatal(p)
	}
	if read(0, true).Cached || calls != 3 {
		t.Fatal("refresh")
	}
	now = now.Add(15 * time.Minute)
	if read(0, false).Cached || calls != 4 {
		t.Fatal("stale")
	}
	if err := os.WriteFile(filepath.Join(root, "42", "0.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if read(0, false).Cached || calls != 5 {
		t.Fatal("corrupt")
	}
	_, err := historyPage(context.Background(), root, "42", 30, false, now, func(ctx context.Context, emit func(connectorEvent)) error {
		emit(connectorEvent{Stage: "revision", ID: 42, Manifest: 99})
		return nil
	})
	if err == nil {
		t.Fatal("accepted partial page")
	}
}

// TestRule11SessionIsolation: 11 §1 anonymous batch jobs stop at their own
// receipt. A failed item cannot consume or authorize the next item's writes.
func TestRule11SessionIsolation(t *testing.T) {
	ctx, closeBatch := withVerifySession(context.Background(), 2)
	defer closeBatch()
	nested, closeNested := withVerifySession(ctx, 1)
	defer closeNested()
	if ctx.Value(verifySessionKey{}) == nil || nested != ctx {
		t.Fatal("lost shared session")
	}
	var rows []connectorEvent
	read := func(s *bufio.Scanner, id uint64) (int, bool) {
		return readVerifyReceipt(s, id, func(e connectorEvent) { rows = append(rows, e) }, func() {})
	}
	events := "{\"stage\":\"login\"}\n{\"stage\":\"end\",\"id\":7,\"code\":3}\n{\"stage\":\"verified\",\"id\":8}\n{\"stage\":\"end\",\"id\":8,\"code\":0}\n"
	s := bufio.NewScanner(strings.NewReader(events))
	if code, ok := read(s, 7); !ok || code != 3 || len(rows) != 0 {
		t.Fatal(rows)
	}
	if code, ok := read(s, 8); !ok || code != 0 || len(rows) != 1 || rows[0].ID != 8 {
		t.Fatal(rows)
	}
	for _, bad := range []string{"", "not json", "{\"stage\":\"end\",\"id\":7}", "{\"stage\":\"verified\",\"id\":8}"} {
		if _, ok := read(bufio.NewScanner(strings.NewReader(bad)), 8); ok {
			t.Fatal(bad)
		}
	}
}

// TestRule11WorkshopSearchIndex accepts complete Steam history across page boundaries,
// never another item's rows or incomplete results (11 §2.4).
func TestRule11WorkshopSearchIndex(t *testing.T) {
	const pin = 4748309606693150493
	read := func(item uint64, count uint32) (WorkshopHistoryPage, error) {
		return readWorkshopIndex(42, func(emit func(connectorEvent)) error {
			emit(connectorEvent{Stage: "login"})
			for i := 0; i < 632; i++ {
				emit(connectorEvent{Stage: "revision", ID: item, Version: uint64(1700000000 - i), Manifest: pin, Notes: "Winter"})
			}
			emit(connectorEvent{Stage: "history", ID: 42, Manifest: pin, Total: count})
			return nil
		})
	}
	p, err := read(42, 632)
	if err != nil || len(p.Rows) != 632 || p.Rows[631].Manifest != "4748309606693150493" || p.Rows[631].Notes != "Winter" {
		t.Fatal(err, len(p.Rows))
	}
	if _, err := read(42, 633); err == nil {
		t.Fatal("partial history")
	}
	if _, err := read(43, 632); err == nil {
		t.Fatal("wrong item")
	}
}
