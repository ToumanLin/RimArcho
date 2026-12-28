package main

import (
	"bytes"
	"crypto/sha256"
	"filippo.io/age"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/samplebox"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineInspection(t *testing.T) {
	k, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	b := []byte("synthetic sample only")
	f := feedback.SuspectFile{Path: "../escape.exe", Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}
	sealed, err := samplebox.Seal(k.Recipient().String(), 12, []feedback.SuspectFile{f}, b)
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	in, key, out := filepath.Join(d, "test.age"), filepath.Join(d, "id"), filepath.Join(d, "review")
	if save(in, sealed) != nil || save(key, []byte("# synthetic\n"+k.String()+"\n")) != nil {
		t.Fatal("fixture")
	}
	if inspect(13, in, key, out) == nil {
		t.Fatal("wrong report")
	}
	if err = inspect(12, in, key, out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out, "01.sample"))
	if err != nil || !bytes.Equal(b, got) {
		t.Fatal("bytes mismatch")
	}
	if _, err = os.Stat(filepath.Join(d, "escape.exe")); !os.IsNotExist(err) {
		t.Fatal("used supplied name")
	}
	if inspect(12, in, key, out) == nil {
		t.Fatal("overwrote existing evidence")
	}
}
