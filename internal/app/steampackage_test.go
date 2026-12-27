package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestRule17SteamPackages: only a verified archive can leave the private
// install root. Missing checksums, wrong bytes and cancellation fail closed (17 §5).
func TestRule17SteamPackages(t *testing.T) {
	dir := t.TempDir()
	launcher := filepath.Join(t.TempDir(), "steamcmd.exe")
	if err := os.WriteFile(launcher, []byte("fake"), 0600); err != nil {
		t.Fatal(err)
	}
	name := "archo-1.3.3-windows-amd64.zip"
	calls := 0
	src := packageSource{launcher, func(ctx context.Context, root, id string) error {
		calls++
		if id != clientPackage || filepath.Dir(root) != dir {
			t.Fatal(id, root)
		}
		out := filepath.Join(root, "out", "steamapps", "workshop", "content", "294100", id)
		if err := os.MkdirAll(out, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, name), []byte("app"), 0600)
	}}
	sum := []byte(fmt.Sprintf("%x", sha256.Sum256([]byte("app"))))
	ctx := context.Background()
	if _, e := src.archive(ctx, dir, "1.3.3", nil, 3); e == nil || calls != 0 {
		t.Fatal(e, calls)
	}
	if _, e := src.archive(ctx, dir, "1.3.3", sum, 4); e == nil {
		t.Fatal("size")
	}
	bad := []byte(fmt.Sprintf("%x", sha256.Sum256([]byte("bad"))))
	if _, e := src.archive(ctx, dir, "1.3.3", bad, 3); e == nil {
		t.Fatal("hash")
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := src.archive(stopped, dir, "1.3.3", sum, 3); e == nil {
		t.Fatal("cancel")
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	if got, e := src.archive(ctx, dir, "1.3.3", sum, 3); e != nil || got != filepath.Join(dir, name) {
		t.Fatal(got, e)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

// TestRule17SteamComponentFallback: a first RSC install can recover after
// GitHub fails, without a running connector or an account (17 §5).
func TestRule17SteamComponentFallback(t *testing.T) {
	srv := &connectorServer{t: t, body: "new component", cuts: []int{-1, -1, -1}}
	a, name := connectorDownloadApp(t, srv)
	j := a.connectorJob(name)
	if j.steam.launcher != "" {
		t.Fatal("GitHub only")
	}
	j.steam = packageSource{os.Args[0], func(ctx context.Context, root, id string) error {
		if id != connectorPackage {
			t.Fatal(id)
		}
		out := filepath.Join(root, "out", "steamapps", "workshop", "content", "294100", id)
		if err := os.MkdirAll(out, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, workshopAsset), []byte(srv.body), 0600)
	}}
	if err := j.run(); err != nil || !checkedConnector(name, j.digest) || len(srv.ranges) == 0 {
		t.Fatal(err, srv.ranges)
	}
}
