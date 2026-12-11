package view_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16LiveWarningsAreNotErrors: 16 §2.4: while the game runs, a line RimArcho rates below
// errors (a failed patch, a missing reference: the game goes on without that content) is listed
// in this run's block but counted as a warning, as the last run counts it; Errors, the sidebar
// badge and the TUI's amber number count errors only (1.1.11 V2: "12 errors in this run" became
// "12 warnings last time" once the game exited).
func TestRule16LiveWarningsAreNotErrors(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.GameProbe = func(string) *app.GameRun {
		return &app.GameRun{PID: 42, Started: e.Now().Add(-10 * time.Minute)}
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	path, _ := e.App.LogPaths(st)
	if path == "" {
		path = filepath.Join(e.UserData, "Player.log")
	}
	patch := "[Integrated Implants] Patch operation Verse.PatchOperationAdd(/Defs/HediffDef[defName=\"Coagulator\"]) failed\nfile: C:/Games/RimWorld/Mods/II/Patches/Exclusivity_Patch.xml\n(Filename: C:/buildslave/unity/build/Runtime/Export/Debug/Debug.bindings.h Line: 39)\n\n"
	text := "Mono path[0] = 'C:/Games/RimWorld/RimWorldWin64_Data/Managed'\nRimWorld 1.6.4633 rev1261\n" + patch
	os.WriteFile(path, []byte(text), 0o644)
	var tr view.LiveTracker
	l, err := tr.Update(e.App, st)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Running || len(l.Items) != 1 {
		t.Fatalf("running: %+v", l)
	}
	if l.Errors != 0 || l.Warnings != 1 || l.Items[0].Counted || !strings.Contains(l.Items[0].Text, "Patch operation") {
		t.Fatalf("a failed patch while running: errors %d, warnings %d, counted %v (%q)", l.Errors, l.Warnings, l.Items[0].Counted, l.Items[0].Text)
	}
	// an exception is an error
	os.WriteFile(path, []byte(text+"Exception ticking Pawn1: System.NullReferenceException: Object reference not set to an instance of an object\n  at Foo.Bar.Tick () [0x00000] in <00000000000000000000000000000000>:0\n\n"), 0o644)
	if l, err = tr.Update(e.App, st); err != nil {
		t.Fatal(err)
	}
	if l.Errors != 1 || l.Warnings != 1 {
		t.Fatalf("with an exception: errors %d, warnings %d: %+v", l.Errors, l.Warnings, l.Items)
	}
}

// TestRule16LiveCountsLines: 16 §2.4: a running game's errors and warnings count lines, as the
// last run counts them, so "62 errors in this run" stays "62 errors last time" once the game
// exits; each item's Errors is its lines (VM round W1 2026-12-11: "4 errors this run" for
// 4 clusters became "62 errors last time").
func TestRule16LiveCountsLines(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.GameProbe = func(string) *app.GameRun {
		return &app.GameRun{PID: 42, Started: e.Now().Add(-10 * time.Minute)}
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	path, _ := e.App.LogPaths(st)
	if path == "" {
		path = filepath.Join(e.UserData, "Player.log")
	}
	text := "Mono path[0] = 'C:/Games/RimWorld/RimWorldWin64_Data/Managed'\nRimWorld 1.6.4633 rev1261\n"
	for i := 0; i < 3; i++ {
		text += "Exception ticking Pawn1: System.NullReferenceException: Object reference not set to an instance of an object\n  at Foo.Bar.Tick () [0x00000] in <00000000000000000000000000000000>:0\n\n"
	}
	for i := 0; i < 2; i++ {
		text += "[Integrated Implants] Patch operation Verse.PatchOperationAdd(/Defs/HediffDef[defName=\"Coagulator\"]) failed\nfile: C:/Games/RimWorld/Mods/II/Patches/Exclusivity_Patch.xml\n\n"
	}
	os.WriteFile(path, []byte(text), 0o644)
	var tr view.LiveTracker
	l, err := tr.Update(e.App, st)
	if err != nil {
		t.Fatal(err)
	}
	if l.Errors != 3 || l.Warnings != 2 {
		t.Fatalf("3 exception lines and 2 failed patch lines: errors %d, warnings %d: %+v", l.Errors, l.Warnings, l.Items)
	}
	for _, it := range l.Items {
		if it.Counted && it.Errors != 3 || !it.Counted && it.Errors != 2 {
			t.Errorf("item %q: %d lines", it.Text, it.Errors)
		}
	}
}
