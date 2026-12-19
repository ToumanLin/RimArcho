package app

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func exampleHistory(n int) WorkshopHistoryPage {
	p := WorkshopHistoryPage{Item: "42", Current: "81", Total: uint32(n)}
	for i := n; i > 0; i-- {
		p.Rows = append(p.Rows, WorkshopRevision{Manifest: "81", Notes: strconv.Itoa(i), Updated: time.Unix(1700000000+int64(i), 0).UTC()})
	}
	return p
}

// TestRule11SavedHistory survives restart, keeps duplicate manifests and
// never confuses incomplete pages with a searchable index (11 §1).
func TestRule11SavedHistory(t *testing.T) {
	c := historyCache{t.TempDir(), "42", time.Now().UTC(), writeFileAtomic}
	p, err := c.save(exampleHistory(632))
	if err != nil || !p.Indexed {
		t.Fatal(err)
	}
	a := &App{Home: t.TempDir()}
	c.base = a.cacheDir("workshop-history")
	if _, err = c.save(p); err != nil {
		t.Fatal(err)
	}
	b := &App{Home: a.Home, Now: time.Now}
	q, err := b.WorkshopSearchIndex(context.Background(), "42")
	if err != nil || !q.Cached || !reflect.DeepEqual(q.Rows, p.Rows) {
		t.Fatal("offline", err)
	}
	tail, ok := b.CachedWorkshopHistory("42", 630)
	if !ok || len(tail.Rows) != 2 || tail.Rows[1].Notes != "1" || tail.Next != 0 {
		t.Fatal(tail)
	}
	c.now = c.now.Add(time.Hour)
	stale, ok := c.read()
	if !ok || !stale.Stale {
		t.Fatal("expired notes lost")
	}
	raw, err := os.ReadFile(c.path())
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)/2] ^= 1
	if err = os.WriteFile(c.path(), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok = c.read(); ok {
		t.Fatal("accepted corrupt index")
	}
}

// TestRule11IncrementalHistory replaces an index only after a verified seam
// or a complete rebuild. A failed refresh keeps the saved index usable (11 §1).
func TestRule11IncrementalHistory(t *testing.T) {
	for _, n := range []int{632, 633, 662, 663, 631, 800} {
		c := historyCache{t.TempDir(), "42", time.Now().UTC(), writeFileAtomic}
		old, _ := c.save(exampleHistory(632))
		live := exampleHistory(n)
		calls, full := 0, false
		got, err := c.update(context.Background(), old, func(all bool, off uint32) (WorkshopHistoryPage, error) {
			calls++
			if all {
				full = true
				return live, nil
			}
			return historySlice(live, off)
		})
		if err != nil || !got.Indexed || len(got.Rows) != n || !got.Rows[0].Current {
			t.Fatal(n, err)
		}
		if full != (n == 631 || n == 800) || (n == 633 && calls != 1) || (n == 663 && calls != 2) {
			t.Fatal(n, full, calls)
		}
		for i, r := range got.Rows {
			if r.Notes != strconv.Itoa(n-i) || r.Current != (i == 0) {
				t.Fatal(n, i)
			}
		}
	}
	c := historyCache{t.TempDir(), "42", time.Now().UTC(), writeFileAtomic}
	old, _ := c.save(exampleHistory(632))
	changed := exampleHistory(632)
	changed.Rows[18].Notes = "author correction"
	rebuild := false
	_, err := c.update(context.Background(), old, func(all bool, off uint32) (WorkshopHistoryPage, error) {
		if all {
			rebuild = true
			return WorkshopHistoryPage{}, errors.New("offline")
		}
		return historySlice(changed, off)
	})
	after, ok := c.read()
	if err == nil || !rebuild || !ok || !reflect.DeepEqual(after.Rows, old.Rows) {
		t.Fatal("failed refresh changed history")
	}
	c.write = func(string, []byte) error { return errors.New("disk full") }
	failed, _ := c.save(exampleHistory(700))
	after, ok = c.read()
	if failed.Indexed || !ok || len(after.Rows) != 632 {
		t.Fatal("failed save displaced previous history")
	}
}

// TestRule11HistoryWriteFailure: 11 §1 an unsaved refresh must not mix a
// newer first page with the previous offline index or report a saved refresh.
func TestRule11HistoryWriteFailure(t *testing.T) {
	c := historyCache{t.TempDir(), "42", time.Now().UTC(), writeFileAtomic}
	if p, err := c.save(exampleHistory(62)); err != nil || !p.Indexed {
		t.Fatal(err)
	}
	c.now = c.now.Add(time.Hour)
	old, ok := c.read()
	if !ok || !old.Stale {
		t.Fatal("missing stale index")
	}
	c.write = func(string, []byte) error { return errors.New("disk full") }
	live := exampleHistory(63)
	fetch := func(all bool, off uint32) (WorkshopHistoryPage, error) {
		if all {
			return live, nil
		}
		return historySlice(live, off)
	}
	for _, off := range []uint32{0, 30, 60} {
		got, err := c.refreshHistory(t.Context(), old, off, false, false, fetch)
		want, _ := historySlice(old, off)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("mixed index generations", off, err)
		}
	}
	for _, full := range []bool{false, true} {
		if _, err := c.refreshHistory(t.Context(), old, 0, full, true, fetch); err == nil {
			t.Fatal("unsaved explicit refresh succeeded", full)
		}
	}
	if saved, ok := c.read(); !ok || !reflect.DeepEqual(saved, old) {
		t.Fatal("offline index changed")
	}
	first, err := c.refreshHistory(t.Context(), WorkshopHistoryPage{}, 0, true, false, fetch)
	if err != nil || first.Indexed || len(first.Rows) != 63 {
		t.Fatal("lost first in-memory search", err)
	}
}
