package app

import (
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

// TestRule11RepairLateEdit: 11 §1. If a local edit lands between the last
// inspection and Windows replacing the file, preserve the displaced bytes
// and stop the batch instead of reporting a clean repair.
func TestRule11RepairLateEdit(t *testing.T) {
	dir, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	c := connectorEvent{Kind: "modified", Before: fmt.Sprintf("%x", sha256.Sum256([]byte("before"))), Expected: fmt.Sprintf("%x", sha1.Sum([]byte("good"))), Bytes: 4}
	for name, data := range map[string]string{"mod.xml": "before", "stage": "good"} {
		if err := dir.WriteFile(name, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := checkSteamOriginal(dir, "mod.xml", c); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteFile("mod.xml", []byte("late edit"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := replaceSteamFile(dir, "stage", "mod.xml", c); err == nil {
		t.Fatal("edit was silently lost")
	}
	if b, err := dir.ReadFile("stage.previous"); err != nil || string(b) != "late edit" {
		t.Fatalf("lost edit: %q %v", b, err)
	}
}
