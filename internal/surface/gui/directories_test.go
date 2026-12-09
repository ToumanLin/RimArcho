//go:build windows || cgo

package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestDirectoryAPIRecoversMovedWorkshop(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	dirs, err := api.Directories()
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, d := range dirs {
		if d.Kind == "workshop" {
			id = d.ID
		}
	}
	if id == "" {
		t.Fatal("workshop not listed")
	}
	api.Board() // warm the board before the files move
	moved := filepath.Join(e.Root, "moved-workshop")
	if err := os.Rename(e.Workshop, moved); err != nil {
		t.Fatal(err)
	}
	dirs, err = api.Directories()
	if err != nil {
		t.Fatal(err)
	}
	missing := false
	for _, d := range dirs {
		missing = missing || d.ID == id && d.Status == "missing"
	}
	if !missing {
		t.Fatal("directory check relied on the database cache")
	}
	n := api.Needs()
	found := false
	for _, item := range n.Items {
		for _, action := range item.Actions {
			found = found || action.Kind == view.ActLocateDirectory && action.Refs[0] == id
		}
	}
	if !found {
		t.Fatal("readiness page omitted missing directory")
	}
	if _, err := api.Inspect([]string{"folder", "check"}); err != nil {
		t.Fatal(err)
	}
	if _, err := api.Inspect([]string{"folder", "remove", "src:workshop"}); err == nil {
		t.Fatal("folder details permitted a write command")
	}
	if _, err := api.ApplySetting([]string{"folder", "set", id, "{}"}, moved); err != nil {
		t.Fatal(err)
	}
	dirs, err = api.Directories()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.ID == id && (d.Path != moved || d.Status != "ok") {
			t.Fatalf("relocation: %+v", d)
		}
	}
}

// Settings › Folders: "locate" on a game folder row given another game (the old folder still
// holds one) asks GameFolderLocate first, which names the Game Config and what the change does,
// and applies it as the Game Config page does (env set --game --yes), not folder set (#62).
func TestGameFolderLocateAnotherGame(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	cur, _ := e.App.Env()
	other := e.OtherGame("RimWorld 1.7", "1.7.5028 rev1300")
	g, err := api.GameFolderLocate("game:"+cur.ID, other)
	if err != nil || g.Env != cur.Name {
		t.Fatalf("GameFolderLocate = %+v, %v", g, err)
	}
	if _, err := api.ApplySetting([]string{"folder", "set", "game:" + cur.ID, "{}"}, other); err == nil {
		t.Fatal("folder set took another game as the game folder moved")
	}
	if _, err := api.ApplySetting([]string{"env", "set", g.Env, "--game", "{}", "--yes"}, other); err != nil {
		t.Fatal(err)
	}
	if cur, _ = e.App.Env(); cur.GameRoot != other {
		t.Fatalf("game folder %s, want %s", cur.GameRoot, other)
	}
	// its own place: a plain locate
	if g, err := api.GameFolderLocate("game:"+cur.ID, other); err != nil || g.Env != "" {
		t.Fatalf("own folder: %+v, %v", g, err)
	}
}

// Settings › Folders: RimArcho's local folder's heading offers "move to…" for the whole
// folder (FolderFold.Move = local, 17 §3); its preview says which folders move with it and
// which stay, and the move runs through ApplySetting as a folder's does.
func TestLocalFolderMovesFromItsHeading(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.App.SameVolume = func(string, string) bool { return true }
	var fold *view.FolderFold
	for _, g := range api.Settings() {
		for _, sec := range g.Sections {
			for i, f := range sec.Folds {
				if f.Move != "" {
					if fold != nil || f.Key != "local" {
						t.Fatalf("a second fold moves as a whole: %+v", f)
					}
					fold = &sec.Folds[i]
				}
			}
		}
	}
	if fold == nil || fold.Move != app.LocalRootID || fold.Root != e.App.LocalDir() {
		t.Fatalf("local fold: %+v", fold)
	}
	e.MkdirAll(e.App.LocalDir())
	to := filepath.Join(e.Root, "Elsewhere")
	e.MkdirAll(to) // the empty folder the player chose becomes it
	target, err := api.DirectoryMoveTarget(fold.Move, to)
	if err != nil || target != to {
		t.Fatalf("target %s %v", target, err)
	}
	lines, err := api.DirectoryMovePreview(fold.Move, target)
	if err != nil || len(lines) < 2 || lines[0] != "these move with it:" || !strings.Contains(lines[1], "source library") {
		t.Fatalf("preview %q %v", lines, err)
	}
	if _, err := api.ApplySetting([]string{"folder", "move", fold.Move, "{}"}, target); err != nil {
		t.Fatal(err)
	}
	if e.App.LocalDir() != to || !strings.HasPrefix(e.App.SourceDir(), to) {
		t.Fatalf("after the move: local %s, source %s", e.App.LocalDir(), e.App.SourceDir())
	}
}
