package store_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// 03 §2: ModsConfig.xml write records are kept per user data folder: two folders keep
// their own records, and environments sharing a folder share its record.
func TestRule03WriteRecordPerUserDataFolder(t *testing.T) {
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a, b := filepath.Join(dir, "UserA"), filepath.Join(dir, "UserB")
	if err := s.SetModsConfigStateAt(a, &store.ModsConfigState{Written: []byte("ha"), Seen: []byte("ha"), WriterPlan: 1, WriterEnv: "envA"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetModsConfigStateAt(b, &store.ModsConfigState{Written: []byte("hb"), Seen: []byte("hb"), WriterPlan: 2, WriterEnv: "envB"}); err != nil {
		t.Fatal(err)
	}
	for root, want := range map[string]string{a: "ha", b: "hb", filepath.Join(a, ".", "x", ".."): "ha"} {
		got, err := s.ModsConfigStateAt(root)
		if err != nil || string(got.Written) != want {
			t.Fatalf("%s: %+v %v, want written %s", root, got, err, want)
		}
	}
	if got, _ := s.ModsConfigStateAt(filepath.Join(dir, "UserC")); len(got.Written) != 0 || got.WriterPlan != 0 {
		t.Fatalf("a folder never written has a record: %+v", got)
	}
}
