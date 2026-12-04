package store_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// ChoicesStamp changes with every change of the player's choices, also those a count or a
// sum of ids cannot see (16 §2.4: Can it run's cache key).
func TestChoicesStampSeesEveryChange(t *testing.T) {
	t.Parallel()
	s, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Unix(1_800_000_000, 0)
	step := func(name string, change func() error) {
		t.Helper()
		before := s.ChoicesStamp()
		if err := change(); err != nil {
			t.Fatal(err)
		}
		if s.ChoicesStamp() == before {
			t.Fatalf("%s left the stamp the same", name)
		}
	}
	ignore := func(lin string, snap int64) func() error {
		return func() error {
			return s.SetIgnore("env", &store.Ignore{LineageID: lin, Code: "dep.missing", Key: "x", SnapshotID: snap, CreatedAt: now})
		}
	}
	step("ignore A", ignore("A", 1))
	// re-ignored after the Mod changed: the same record, a new snapshot
	step("re-ignore A after a change", ignore("A", 2))
	// restore A, ignore B: B may get A's id back
	step("restore A", func() error { _, err := s.RemoveIgnore("env", "A", "dep.missing", "x"); return err })
	step("ignore B", ignore("B", 1))
	step("mute aaaa", func() error { return s.SetVersionMutes([]string{"pkg:tester.aaaa"}, "1.6", true) })
	// one mute swapped for another of the same name length
	step("swap the mute", func() error {
		if err := s.SetVersionMutes([]string{"pkg:tester.aaaa"}, "1.6", false); err != nil {
			return err
		}
		return s.SetVersionMutes([]string{"pkg:tester.bbbb"}, "1.6", true)
	})
	step("hide an item", func() error { return s.SetMeta("needs.dismissed", `[{"id":"need:1"}]`) })
}
