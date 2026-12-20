package app

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A historical check or repair must prove the same item and exact manifest
// at every step, even when the helper exits successfully after a failure (11 §1).
func TestRule11HistoricalVerifyReceipt(t *testing.T) {
	const pin = ^uint64(0) - 1
	details := connectorEvent{ID: 42, Stage: "details", Manifest: pin}
	diff := connectorEvent{ID: 42, Stage: "difference", Manifest: pin, Kind: "missing", Name: "Defs/a.xml", Bytes: 5}
	report := connectorEvent{ID: 42, Stage: "verified", Manifest: pin, Files: 3, Bytes: 15, Reused: 10, Damaged: 1}
	end := connectorEvent{ID: 42, Stage: "complete", Manifest: pin, Bytes: 5}
	check := func(inspect bool, events ...connectorEvent) error {
		_, err := pinnedReceipt(t.Context(), "42", pin, inspect, func(emit func(connectorEvent)) error {
			for _, event := range events {
				emit(event)
			}
			return nil
		})
		return err
	}
	if err := check(true, details, diff, report); err != nil {
		t.Fatal(err)
	}
	if err := check(false, details, diff, report, end); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		events := []connectorEvent{details, diff, report, end}
		events[i].Manifest = 99
		if check(false, events...) == nil {
			t.Errorf("accepted latest at step %d", i)
		}
		events[i].Manifest, events[i].ID = pin, 43
		if check(false, events...) == nil {
			t.Errorf("accepted sibling at step %d", i)
		}
	}
	short := end
	short.Bytes--
	if check(false, details, diff, report) == nil || check(true, details, diff, report, end) == nil ||
		check(true, details, report) == nil || check(true, details, diff, report, report) == nil ||
		check(false, details, diff, report, short) == nil || check(false, details, diff, report, end, connectorEvent{ID: 42, Stage: "failed"}) == nil {
		t.Fatal("accepted incomplete or contradictory receipt")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := pinnedReceipt(ctx, "42", pin, true, func(emit func(connectorEvent)) error {
		emit(details)
		emit(diff)
		emit(report)
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

// Replacing a copy or changing its recorded revision invalidates a pending
// check even if a replacement uses the same directory and Workshop ID (11 §1).
func TestRule11VerifyCopyIdentity(t *testing.T) {
	root := filepath.Join(t.TempDir(), "copy")
	write := func(manifest string) {
		if err := os.MkdirAll(filepath.Join(root, ".rimarcho"), 0755); err != nil {
			t.Fatal(err)
		}
		data := fmt.Sprintf(`{"workshop_id":"42","workshop_manifest":%q}`, manifest)
		if err := os.WriteFile(filepath.Join(root, ".rimarcho", "origin.json"), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	if _, _, err := recordedCopyRevision(root); err == nil {
		t.Fatal("inferred a missing pin")
	}
	write("87")
	id, read, err := recordedCopyRevision(root)
	if err != nil || id != "42" {
		t.Fatal(id, err)
	}
	guard, err := verificationGuard(t.Context(), root, func() error { _, err := read(); return err })
	if err != nil || guard() != nil {
		t.Fatal(err)
	}
	write("99")
	if guard() == nil {
		t.Fatal("accepted changed manifest")
	}
	write("87")
	unprimed, err := verificationGuard(t.Context(), root, func() error { _, err := read(); return err })
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(root, root+"-old"); err != nil {
		t.Fatal(err)
	}
	write("87")
	if unprimed() == nil {
		t.Fatal("accepted replacement during the first helper request")
	}
	if guard() == nil {
		t.Fatal("accepted replaced directory")
	}
}

// Interruption is atomic per file: preserve earlier verified files, discard
// unpublished staging and allow a fresh check to finish the remainder (11 §1).
func TestRule11VerifyInterruptedCommit(t *testing.T) {
	for _, fault := range []string{"cancel", "disk", "revision"} {
		t.Run(fault, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			stage := t.TempDir()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var events []connectorEvent
			for _, name := range []string{"a.xml", "b.xml"} {
				if err := os.WriteFile(filepath.Join(stage, name), []byte("new"), 0644); err != nil {
					t.Fatal(err)
				}
				events = append(events, connectorEvent{Kind: "missing", Name: name, Bytes: 3, Expected: fmt.Sprintf("%x", sha1.Sum([]byte("new")))})
			}
			commits := 0
			failure := errors.New("revision changed")
			err = applyGuardedSteamFiles(ctx, root, stage, events, func() error {
				commits++
				if commits == 2 && fault == "disk" {
					// Lose the second staged payload after preflight.
					return os.Remove(filepath.Join(stage, "b.xml"))
				}
				if commits == 3 {
					if fault == "cancel" {
						cancel()
						return nil
					}
					return failure
				}
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "1 files restored") || fault == "cancel" && !errors.Is(err, context.Canceled) || fault == "revision" && !errors.Is(err, failure) {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 || entries[0].Name() != "a.xml" {
				t.Fatal(entries, err)
			}
			if err := os.WriteFile(filepath.Join(stage, "b.xml"), []byte("new"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := applySteamFiles(t.Context(), root, stage, events[1:]); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// A concurrent edit during the last manifest check wins over the staged
// replacement. Cancellation also stops pre-publication hashing (11 §1).
func TestRule11VerifyLateMutation(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stage := t.TempDir()
	c := connectorEvent{Kind: "modified", Name: "a.xml", Bytes: 3,
		Before: fmt.Sprintf("%x", sha256.Sum256([]byte("old"))), Expected: fmt.Sprintf("%x", sha1.Sum([]byte("new")))}
	path := filepath.Join(root, c.Name)
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, c.Name), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := checkSteamOriginalContext(ctx, dir, c.Name, c); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	calls := 0
	err = applyGuardedSteamFiles(t.Context(), root, stage, []connectorEvent{c}, func() error {
		calls++
		if calls == 2 {
			return os.WriteFile(path, []byte("edit"), 0644)
		}
		return nil
	})
	if got, readErr := os.ReadFile(path); err == nil || readErr != nil || string(got) != "edit" {
		t.Fatal(err, readErr, string(got))
	}
}

// A successful write is not a successful repair until a second inspection
// confirms every file in the same installed manifest, not just the patch (11 §1).
func TestRule11VerifyAfterRepair(t *testing.T) {
	before := connectorEvent{ID: 42, Manifest: 87, Files: 2, Bytes: 20, Damaged: 1, Reused: 10}
	after := before
	after.Damaged, after.Reused = 0, 20
	run := func() error {
		return confirmRepair(t.Context(), before, t.Context().Err, func() (verifyReceipt, error) { return verifyReceipt{report: after}, nil })
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	after.Damaged = 1
	if run() == nil {
		t.Fatal("missed a concurrent edit outside the patch")
	}
	after.Damaged, after.Manifest = 0, 99
	if run() == nil {
		t.Fatal("accepted latest instead of historical manifest")
	}
}
