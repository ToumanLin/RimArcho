package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/ToumanLin/RimArcho/internal/buildinfo"
)

// Only the unpinned developer CLI in its own checkout can build code.
// Never discover a project by searching the current directory or its parents.
func (a *App) connectorProject() string {
	if workshopDigest != "" || buildinfo.Version != "dev" || a.SelfVersionNow() != "dev" || os.Getenv("RIMARCHO_MEMPROBE") != "" {
		return ""
	}
	return runProject()
}

// -trimpath strips source locations. Only take the startup checkout of a
// go run executable, not a copied dev binary opened inside another project.
var runProject = sync.OnceValue(func() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Path != "github.com/ToumanLin/RimArcho/cmd/archo" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil || !isGoRun(exe) {
		return ""
	}
	root, err := os.Getwd()
	if err != nil {
		return ""
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || strings.TrimSpace(strings.SplitN(string(mod), "\n", 2)[0]) != "module github.com/ToumanLin/RimArcho" {
		return ""
	}
	if _, err = os.Stat(filepath.Join(root, "cmd", "archo", "main.go")); err != nil {
		return ""
	}
	project := filepath.Join(root, "connector")
	if st, err := os.Stat(filepath.Join(project, "Workshop.csproj")); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return project
})

func isGoRun(exe string) bool {
	dir := filepath.Dir(exe)
	// A warm go run can execute directly from GOCACHE/xx/<hash>-d.
	if key, ok := strings.CutSuffix(filepath.Base(dir), "-d"); ok && len(key) == 64 && filepath.Base(filepath.Dir(dir)) == key[:2] {
		_, err := hex.DecodeString(key)
		return err == nil
	}
	batch := filepath.Dir(dir)
	return filepath.Base(dir) == "exe" && strings.HasPrefix(filepath.Base(batch), "b") && strings.HasPrefix(filepath.Base(filepath.Dir(batch)), "go-build")
}

func connectorInputs(project string) (string, error) {
	h := sha256.New()
	ioErr := filepath.WalkDir(project, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "obj" || d.Name() == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".cs", ".csproj", ".json", ".txt", ".props", ".targets", ".resx":
		default:
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%x\n", path[len(project):], sha256.Sum256(b))
		return nil
	})
	return hex.EncodeToString(h.Sum(nil)), ioErr
}

func (a *App) localConnector(ctx context.Context, project string, build bool) (string, error) {
	dir := a.cacheDir("workshop-connector-dev")
	unlock, err := fillSlot(ctx, dir)
	if err != nil {
		return "", err
	}
	defer unlock()
	key, err := connectorInputs(project)
	if err != nil {
		return "", err
	}
	stamp := filepath.Join(dir, key+".sha256")
	data, _ := os.ReadFile(stamp)
	if b, e := hex.DecodeString(string(data)); e == nil && len(b) == sha256.Size {
		name := filepath.Join(dir, string(data)+".exe")
		if checkedConnector(name, string(data)) {
			return name, nil
		}
	}
	if !build {
		return "", os.ErrNotExist
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(dir, ".build-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	if err = publishConnector(ctx, project, tmp); err != nil {
		return "", err
	}
	if next, e := connectorInputs(project); e != nil || next != key {
		return "", errors.New("RSC sources changed during build; retry")
	}
	src := filepath.Join(tmp, "out", "RimArcho.Workshop.exe")
	digest := connectorChecksum(src)
	if digest == "" {
		return "", errors.New("invalid local RSC build")
	}
	name := filepath.Join(dir, digest+".exe")
	if err = os.Rename(src, name); err != nil && !checkedConnector(name, digest) {
		return "", err
	}
	if !checkedConnector(name, digest) {
		return "", errors.New("local RSC integrity check failed")
	}
	if err = writeFileAtomic(stamp, []byte(digest)); err != nil {
		return "", err
	}
	return name, nil
}

func publishConnector(ctx context.Context, project, tmp string) error {
	dotnet, err := exec.LookPath("dotnet")
	if err != nil {
		return errors.New("RSC development requires the .NET 10 SDK")
	}
	out := filepath.Join(tmp, "out")
	artifacts := filepath.Join(tmp, "artifacts")
	for _, args := range [][]string{
		{dotnet, "restore", "Workshop.csproj", "--locked-mode", "--artifacts-path", artifacts},
		{dotnet, "publish", "Workshop.csproj", "--no-restore", "--artifacts-path", artifacts, "-c", "Release", "-o", out},
		{filepath.Join(out, "RimArcho.Workshop.exe"), "--self-test"},
	} {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = project
		hideWindow(cmd)
		output, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("RSC %s: %w: %.1200s", args[1], err, strings.TrimSpace(string(output)))
		}
	}
	return nil
}
