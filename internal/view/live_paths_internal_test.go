package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
)

// 16 §2.3: a game running from an installation no Game Config owns is named by its folder,
// and the folder comes as a path of its own, so the window copies the folder and not the
// words after it ("C:\Games\RimSim running, Game Config unknown", VM round V2 2026-12-03).
func TestRunningOwnerGivesTheFolderAsAPath(t *testing.T) {
	root := `C:\Games\RimSim Moved`
	g := &app.RunningGame{Env: &env.Environment{GameRoot: root}, UnknownEnv: true}
	owner, paths := runningOwner(g), runningPaths(g)
	if !strings.Contains(owner, root) {
		t.Fatalf("the sentence names the installation: %q", owner)
	}
	if len(paths) != 1 || paths[0].Text != root || paths[0].Path != root {
		t.Fatalf("the installation is the sentence's one path, alone: %+v", paths)
	}
	known := &app.RunningGame{Env: &env.Environment{Name: "1.6", GameRoot: root}}
	if p := runningPaths(known); p != nil {
		t.Fatalf("a known Game Config is named, not its folder: %+v", p)
	}
}
