package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRule11SnapshotIdentity: only a confirmed item and exact Steam
// manifest can be exported. Failed requests leave no half-copy (11 §1).
func TestRule11SnapshotIdentity(t *testing.T) {
	base := t.TempDir()
	for _, mode := range []string{"wrong item", "different manifest", "incomplete", "early complete", "valid", "valid"} {
		run := func(ctx context.Context, helper, dir string, ids []string, op string, gid uint64, emit func(connectorEvent)) error {
			if op != "snapshot" || gid != 87 || len(ids) != 1 || ids[0] != "42" {
				t.Fatal(op, gid, ids)
			}
			id, manifest := uint64(42), gid
			if mode == "wrong item" {
				id++
			}
			if mode == "different manifest" {
				manifest++
			}
			emit(connectorEvent{Stage: "details", ID: id, Manifest: manifest})
			if mode != "early complete" {
				emit(connectorEvent{Stage: "manifest", ID: id})
			}
			root := filepath.Join(dir, "42", "About")
			if err := os.MkdirAll(root, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "About.xml"), []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
			if mode != "incomplete" {
				emit(connectorEvent{Stage: "complete", ID: id})
			}
			return nil
		}
		_, dest, err := workshopVersionRequest(context.Background(), run, "", base, "42", 87, "snapshot")
		if mode != "valid" {
			if err == nil || dest != "" {
				t.Fatal(mode, dest, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dest, "About", "About.xml")); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(base)
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
}

// TestRule11History: missing manifests stay unavailable, and 64-bit
// Steam manifest IDs round-trip without numeric precision loss (11 §1).
func TestRule11History(t *testing.T) {
	run := func(ctx context.Context, helper, dir string, ids []string, op string, gid uint64, emit func(connectorEvent)) error {
		if op != "history" || gid != 0 {
			t.Fatal(op, gid)
		}
		emit(connectorEvent{Stage: "revision", ID: 42, Version: 123, Notes: "Fixed loading"})
		emit(connectorEvent{Stage: "history", ID: 42, Manifest: 18446744073709551614, Version: 500})
		return nil
	}
	rows, path, err := workshopVersionRequest(context.Background(), run, "", t.TempDir(), "42", 0, "history")
	if err != nil || path != "" || len(rows) != 2 || rows[0].Notes != "Fixed loading" || rows[0].Manifest != "" || !rows[1].Current || rows[1].Manifest != "18446744073709551614" {
		t.Fatal(rows, path, err)
	}
}

// TestRule11AccountDownloadIsolation: a canceled login or denied item never
// falls back to an anonymous transfer, nor to a saved SteamCMD login (11 §1).
func TestRule11AccountDownloadIsolation(t *testing.T) {
	calls := 0
	run := func(ctx context.Context, helper, dir string, ids []string, op string, gid uint64, emit func(connectorEvent)) error {
		calls++
		if op != "account-download" || gid != 0 {
			t.Fatal(op, gid)
		}
		return context.Canceled
	}
	_, dest, err := workshopVersionRequest(context.Background(), run, "", t.TempDir(), "42", 0, "account-download")
	if err == nil || calls != 1 || dest != "" {
		t.Fatal(err, calls, dest)
	}
}

// TestRule11AccountMessages: tell an expired approval from a rejected login
// or item without echoing any authentication data (11 §1).
func TestRule11AccountMessages(t *testing.T) {
	seen := map[string]bool{}
	for _, phase := range []string{"approval", "sign-in", "remember", "access", "private-token"} {
		msg := connectorAccountError(phase).Error()
		if seen[msg] || strings.Contains(msg, "private-token") {
			t.Fatal(msg)
		}
		seen[msg] = true
	}
}
