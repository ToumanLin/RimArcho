package app_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.16.1 P01: a pack build writes its heartbeat every 2 s, and one without a heartbeat for
// 15 s is no longer running.
func TestRule162161PackBuildHeartbeat(t *testing.T) {
	t.Parallel()
	running := func(age time.Duration) bool {
		return (&app.BuildProgress{Name: "p", Step: app.StepCopy, Beat: time.Now().Add(-age)}).Running()
	}
	if !running(14 * time.Second) {
		t.Fatal("a build 14 s after its heartbeat is still running")
	}
	if running(15*time.Second + 100*time.Millisecond) {
		t.Fatal("a build 15 s without a heartbeat is no longer running")
	}
	// the heartbeat's period is a ticker inside the build process: read it from the source
	f, err := parser.ParseFile(token.NewFileSet(), "packbuild.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	every := ""
	ast.Inspect(f, func(n ast.Node) bool {
		if v, ok := n.(*ast.ValueSpec); ok && len(v.Names) == 1 && v.Names[0].Name == "beatEvery" && len(v.Values) == 1 {
			if b, ok := v.Values[0].(*ast.BinaryExpr); ok {
				if l, ok := b.X.(*ast.BasicLit); ok {
					if s, ok := b.Y.(*ast.SelectorExpr); ok {
						every = l.Value + "*" + s.Sel.Name
					}
				}
			}
		}
		return true
	})
	if every != "2*Second" {
		t.Fatalf("heartbeat every %q, want 2 s", every)
	}
}

// 16 §2.16.1 A16: the GUI's folder check does not count RimArcho's own links in a game's Mods
// (`_Archo_`, `!ArchoPack_`): RimArcho making them asks for no rescan, while another tool's
// folder does.
func TestRule162161OwnLinksAreNoFolderChange(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	if foldersChanged(t, e) {
		t.Fatal("changed right after a scan")
	}
	mods := filepath.Join(e.Game, "Mods")
	for _, name := range []string{app.DeployPrefix + "Local_X", "!ArchoPack_Raid"} {
		done := e.App.OwnWrite(mods, []string{name})
		e.MkdirAll(filepath.Join(mods, name))
		done()
		if foldersChanged(t, e) {
			t.Fatalf("RimArcho's own %s counted as a Mod folder change", name)
		}
	}
	e.MkdirAll(filepath.Join(mods, "Other tool"))
	if !foldersChanged(t, e) {
		t.Fatal("another tool's folder was not noticed")
	}
}
