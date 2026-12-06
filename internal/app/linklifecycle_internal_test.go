package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

func TestLinkLifecycleRacePreflight(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a, err := Open(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.LockBase = filepath.Join(root, "local")
	a.GameProbe = func(string) *GameRun { return nil }
	target := filepath.Join(root, "target")
	other := filepath.Join(root, "other")
	for _, p := range []string{target, other} {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	var paths []string
	var rows []store.ManagedLink
	for _, name := range []string{"one", "two"} {
		game := filepath.Join(root, name)
		mods := filepath.Join(game, "Mods")
		if err := os.MkdirAll(mods, 0755); err != nil {
			t.Fatal(err)
		}
		if err := a.Store.InsertEnv(&env.Environment{ID: name, Name: name, GameRoot: game}); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(mods, "_Archo_env_test")
		if err := source.CreateLink(path, target); err != nil {
			t.Fatal(err)
		}
		info, err := source.ReadLink(path)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
		rows = append(rows, store.ManagedLink{Operation: "fixture", Mods: realOrAbs(mods), Name: filepath.Base(path), Kind: info.Kind, Instance: "test", NextPath: filepath.Join(realOrAbs(mods), filepath.Base(path)), NextTarget: target})
	}
	if err := a.Store.RecordLinkIntent(rows); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.LinkPhase("fixture", "complete"); err != nil {
		t.Fatal(err)
	}
	p, err := a.PlanIncomingLinks(target, filepath.Join(root, "destination"))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Links) != 2 {
		t.Fatalf("links %+v", p.Links)
	}
	if err := source.RemoveLink(paths[1]); err != nil {
		t.Fatal(err)
	}
	if err := source.CreateLink(paths[1], other); err != nil {
		t.Fatal(err)
	}
	if err := a.beginLinkLifecycle(p); err == nil {
		t.Fatal("changed link passed preflight")
	}
	for i, path := range paths {
		info, err := source.ReadLink(path)
		if err != nil || info.State != source.TargetPresent {
			t.Fatalf("link %d changed: %+v %v", i, info, err)
		}
	}
	if !dirExists(target) || !dirExists(other) {
		t.Fatal("race touched target")
	}
	ledger, err := a.Store.ManagedLinks()
	if err != nil || len(ledger) != 2 {
		t.Fatalf("failed preflight journalled intent: %+v %v", ledger, err)
	}
}

// A single link step that fails without touching the disk is closed as rolled back, so it
// reports no recovery and does not block launch (09 §3).
func TestFailedLinkStepRollsBack(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a, err := Open(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.LockBase = filepath.Join(root, "local")
	a.GameProbe = func(string) *GameRun { return nil }
	mods := filepath.Join(root, "game", "Mods")
	target := filepath.Join(root, "target")
	occupied := filepath.Join(mods, "_Archo_env_occupied")
	for _, p := range []string{target, occupied} {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []LinkChange{
		{Op: "add", Name: "_Archo_env_gone", Target: filepath.Join(root, "missing"), Mod: "gone"}, // target missing
		{Op: "add", Name: "_Archo_env_occupied", Target: target, Mod: "occupied"},                 // a folder is in the way
	} {
		if err := a.applyLinks(mods, []LinkChange{c}); err == nil {
			t.Fatalf("%s: want an error", c.Name)
		}
	}
	rows, err := a.Store.ManagedLinks()
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows %+v, %v", rows, err)
	}
	for _, r := range rows {
		if r.Phase != "rolled-back" {
			t.Fatalf("%s: phase %q", r.Name, r.Phase)
		}
	}
	if rec, err := a.linkRecoveries(rows); err != nil || len(rec) != 0 {
		t.Fatalf("recoveries %+v, %v", rec, err)
	}
	if fi, err := os.Lstat(occupied); err != nil || !fi.IsDir() {
		t.Fatal("the folder in the way changed")
	}
}

// Finishing a lifecycle reattaches every link whose target is there; one whose target is
// gone stays pending alone. The first such link stopped the rest, and every link after it
// stayed detached with its operation open (GitHub #56).
func TestFinishReattachesPastAMissingTarget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a, err := Open(filepath.Join(root, "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.LockBase = filepath.Join(root, "local")
	a.GameProbe = func(string) *GameRun { return nil }
	game := filepath.Join(root, "game")
	mods := filepath.Join(game, "Mods")
	if err := a.Store.InsertEnv(&env.Environment{ID: "g", Name: "g", GameRoot: game}); err != nil {
		t.Fatal(err)
	}
	content := filepath.Join(root, "content")
	names := []string{"a", "b", "c"}
	var rows []store.ManagedLink
	for _, n := range names {
		dir := filepath.Join(content, n)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(mods, 0755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(mods, "_Archo_env_"+n)
		if err := source.CreateLink(path, dir); err != nil {
			t.Fatal(err)
		}
		info, err := source.ReadLink(path)
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, store.ManagedLink{Operation: "made", Mods: realOrAbs(mods), Name: filepath.Base(path), Kind: info.Kind, Instance: n, NextPath: filepath.Join(realOrAbs(mods), filepath.Base(path)), NextTarget: dir})
	}
	if err := a.Store.RecordLinkIntent(rows); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.LinkPhase("made", "complete"); err != nil {
		t.Fatal(err)
	}
	var parts []*LinkLifecyclePlan
	for _, n := range names {
		dir := filepath.Join(content, n)
		part, err := a.PlanIncomingLinks(dir, dir)
		if err != nil || len(part.Links) != 1 {
			t.Fatalf("%s: %+v %v", n, part, err)
		}
		parts = append(parts, part)
	}
	p := joinLinkPlans(parts)
	if err := a.beginLinkLifecycle(p); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(content, "a")); err != nil { // sorts first
		t.Fatal(err)
	}
	if err := a.finishLinkLifecycle(p); err == nil || !strings.Contains(err.Error(), "_Archo_env_a") {
		t.Fatalf("want the missing one named: %v", err)
	}
	for _, n := range []string{"b", "c"} {
		if !source.IsLink(filepath.Join(mods, "_Archo_env_"+n)) {
			t.Fatalf("%s not reattached", n)
		}
	}
	ledger, err := a.Store.ManagedLinks()
	if err != nil {
		t.Fatal(err)
	}
	open := 0
	for _, r := range ledger {
		if !store.LinkFinished(r.Phase) {
			open++
			if r.Name != "_Archo_env_a" {
				t.Fatalf("%s left open (%s)", r.Name, r.Phase)
			}
		}
	}
	if open != 1 {
		t.Fatalf("open entries: %d", open)
	}
	rec, err := a.linkRecoveries(ledger)
	if err != nil || len(rec) != 1 || rec[0].Action != "complete recovery" {
		t.Fatalf("the gone one should be closable: %+v %v", rec, err)
	}
}
