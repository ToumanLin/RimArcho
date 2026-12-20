package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRule17DevelopmentConnector: only go run can build RSC from the checkout.
// Both fresh and cached go run paths work; neither release nor synthetic
// builds may substitute a local component for a release pin (17 §5).
func TestRule17DevelopmentConnector(t *testing.T) {
	key := strings.Repeat("ef", 32)
	for _, p := range []string{"go-build123/b001/exe/archo.exe", "cache/ef/" + key + "-d/archo.exe"} {
		if !isGoRun(filepath.FromSlash(p)) {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"dist/archo.exe", "cache/aa/" + key + "-d/archo.exe", "tools/exe/archo.exe"} {
		if isGoRun(filepath.FromSlash(p)) {
			t.Fatal(p)
		}
	}
	old := runProject
	defer func() { runProject = old }()
	runProject = func() string { return "checkout" }
	a := &App{SelfVersion: "1.2.3"}
	if a.connectorProject() != "" {
		t.Fatal("release accepted local project")
	}
	t.Setenv("RIMARCHO_MEMPROBE", "host")
	a.SelfVersion = "dev"
	if a.connectorProject() != "" {
		t.Fatal("synthetic host accepted project")
	}
}

func TestConnectorDevelopmentCache(t *testing.T) {
	project := t.TempDir()
	a := &App{Home: t.TempDir()}
	dir := a.cacheDir("workshop-connector-dev")
	put := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	source := filepath.Join(project, "Program.cs")
	put(source, "initial")
	key, err := connectorInputs(project)
	if err != nil {
		t.Fatal(err)
	}
	put(filepath.Join(project, "obj", "Generated.cs"), "ignored")
	put(filepath.Join(project, "bin", "output.json"), "ignored")
	put(filepath.Join(project, "README.md"), "ignored")
	put(filepath.Join(dir, "original"), "fixture")
	sum := connectorChecksum(filepath.Join(dir, "original"))
	name := filepath.Join(dir, sum+".exe")
	put(name, "fixture")
	put(filepath.Join(dir, key+".sha256"), sum)
	if got, err := a.localConnector(context.Background(), project, false); err != nil || got != name {
		t.Fatal(got, err)
	}
	miss := func() {
		t.Helper()
		if _, err := a.localConnector(context.Background(), project, false); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("expected a cache miss without compilation", err)
		}
	}
	put(source, "new")
	miss()
	put(source, "initial")
	put(name, "corrupted")
	miss()
	put(name, "fixture")
	put(filepath.Join(project, "packages.lock.json"), "updated")
	miss()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := a.localConnector(ctx, project, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
