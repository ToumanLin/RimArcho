package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// Even when two processes have already cloned the same pin, only one
// checkout can be published in the shared subscription directory (11 §1).
func TestRule11GitPublishAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	rec := &subscribe.Record{Kind: "git", URL: "https://example.invalid/team/mod.git", RefType: "commit", Ref: strings.Repeat("a", 40)}
	rec.Installed = rec.Ref
	for _, name := range []string{"first", "second"} {
		tmp := filepath.Join(dir, ".archo-tmp-"+name)
		if err := os.Mkdir(tmp, 0755); err != nil {
			t.Fatal(err)
		}
		if err := subscribe.Write(tmp, rec); err != nil {
			t.Fatal(err)
		}
	}
	root, err := source.RealPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	unlock, err := lockGameLinks(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestGitPublishHelper$", "-test.count=1"))
	cmd.Env = append(os.Environ(), "RIMARCHO_TEST_GIT_PUBLISH="+dir)
	done := make(chan string, 1)
	go func() {
		out, err := cmd.CombinedOutput()
		if err != nil {
			done <- err.Error() + ": " + string(out)
			return
		}
		done <- ""
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		select {
		case msg := <-done:
			t.Fatalf("publisher exited before barrier: %s", msg)
		case <-time.After(10 * time.Millisecond):
			if time.Now().After(deadline) {
				t.Fatal("publisher did not reach barrier")
			}
		}
	}
	if err := os.Rename(filepath.Join(dir, ".archo-tmp-first"), filepath.Join(dir, "mod")); err != nil {
		t.Fatal(err)
	}
	unlock()
	unlock = nil
	if msg := <-done; msg != "" {
		t.Fatal(msg)
	}
	entries, _, err := source.List(dir)
	if err != nil || len(entries) != 1 || entries[0].Name != "mod" {
		t.Fatalf("published %+v: %v", entries, err)
	}
}

func TestGitPublishHelper(t *testing.T) {
	dir := os.Getenv("RIMARCHO_TEST_GIT_PUBLISH")
	if dir == "" {
		return
	}
	tmp := filepath.Join(dir, ".archo-tmp-second")
	r, err := subscribe.Read(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkGitSubscription(dir, r.GitURL(), r.RefType, r.Ref); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ready"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	_, err = publishGitSubscription(dir, "mod", tmp, r)
	var existing *existingGitSubscription
	if !errors.As(err, &existing) || existing.path != filepath.Join(dir, "mod") {
		t.Fatalf("expected existing checkout, got %v", err)
	}
}
