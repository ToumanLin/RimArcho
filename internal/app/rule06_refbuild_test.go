package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// refEnv is a list whose newest log misses a def that the Mod Asker's file asks for: reading
// that log needs the reference index (06 §5).
func refEnv(t *testing.T) (e *testkit.Env, log string) {
	t.Helper()
	e = testkit.New(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Asker"), testkit.Mod{PackageID: "tester.asker", Name: "Asker", Author: "Tester", Files: map[string]string{
		"Defs/A.xml": "<Defs><ThingDef><defName>Asker_Bench</defName><costList><Gone_Steel>5</Gone_Steel></costList></ThingDef></Defs>"}})
	for i := range 3 {
		e.WriteMod(filepath.Join(e.Game, "Mods", fmt.Sprint("Other", i)), testkit.Mod{PackageID: fmt.Sprint("tester.other", i), Name: fmt.Sprint("Other", i), Author: "Tester", Files: map[string]string{
			"Defs/O.xml": fmt.Sprintf("<Defs><ThingDef><defName>Other_%d</defName></ThingDef></Defs>", i)}})
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.asker", "tester.other0", "tester.other1", "tester.other2")
	// a file changed a moment ago is not packed (analyze.filePacks)
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := filepath.WalkDir(e.Game, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return os.Chtimes(p, old, old)
	}); err != nil {
		t.Fatal(err)
	}
	e.AddEnv(false)
	e.MustRun("scan")
	log = filepath.Join(e.UserData, "Player.log")
	writeLogAt(t, e, log, "Mono path[0] = '"+filepath.ToSlash(filepath.Join(e.Game, "RimWorldWin64_Data", "Managed"))+"'\nRimWorld 1.6.4633 rev1261\n\n"+
		"Could not resolve cross-reference: No Verse.ThingDef named Gone_Steel found to give to Verse.ThingDefCountClass Verse.ThingDefCountClass\n\n", e.Now())
	return e, log
}

func refIndexes(t *testing.T, e *testkit.Env) int {
	t.Helper()
	fs, err := filepath.Glob(filepath.Join(e.Home, "cache", "refindex", "*.idx"))
	if err != nil {
		t.Fatal(err)
	}
	return len(fs)
}

func namesAsker(rep *app.LogReport) bool {
	b, _ := json.Marshal(rep)
	return strings.Contains(string(b), "A.xml")
}

// 06 §5, 18 §2: a check gives its result without the log's reference index, and its row has
// no phase for it. A one-shot command builds none after a check; the log query that needs it
// does, once, from what the check packed: it opens no Mod file the check has read.
func TestRule06CheckLeavesTheReferenceIndexOut(t *testing.T) {
	e, log := refEnv(t)
	var opened atomic.Int64
	defer app.HookRefRead(func(string) { opened.Add(1) })()
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	if n := refIndexes(t, e); n != 0 || opened.Load() != 0 {
		t.Fatalf("the check built %d reference indexes and opened %d files for them, want none", n, opened.Load())
	}
	c := findOp(opRows(t, e), oplog.Check, oplog.OK)
	if c == nil {
		t.Fatal("no check row")
	}
	if p, ok := app.ParseCheckPhases(c.Detail); !ok || p.Phases[len(p.Phases)-1].Name != "save" {
		t.Fatalf("phases %q, want the save last", c.Detail)
	}
	rep, err := e.App.AnalyzeLog(log)
	if err != nil || !namesAsker(rep) {
		t.Fatalf("the log does not name the file that asks for the def: %v\n%+v", err, rep)
	}
	if n := refIndexes(t, e); n != 1 {
		t.Fatalf("%d indexes after the query, want 1", n)
	}
	if n := opened.Load(); n != 0 {
		t.Fatalf("the build opened %d files that the check had packed", n)
	}
}

// 06 §5: sessions that need the same index at once build it once; the others wait for it.
func TestRule06ReferenceIndexBuiltOnce(t *testing.T) {
	e, log := refEnv(t)
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "xml")); err != nil { // no packs: every file is opened
		t.Fatal(err)
	}
	var mu sync.Mutex
	opened := map[string]int{}
	defer app.HookRefRead(func(p string) {
		mu.Lock()
		opened[p]++
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	})()
	var wg sync.WaitGroup
	for range 4 {
		r, err := e.App.ReadSession()
		if err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			defer r.Close()
			st, err := r.Loadout()
			if err == nil {
				_, err = r.RefIndex(st)
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(opened) == 0 {
		t.Fatal("no file opened")
	}
	for p, n := range opened {
		if n != 1 {
			t.Errorf("%s opened %d times", p, n)
		}
	}
	if rep, err := e.App.AnalyzeLog(log); err != nil || !namesAsker(rep) {
		t.Fatal(err)
	}
}

// 06 §5: while the index is built after a check, a reader that does not wait leaves the log
// out as not read yet (Pending) and keeps no report without its referrers; one that waits
// gets the index that build made. Closing the program ends both the build and the waiting.
func TestRule06LogWaitsForTheIndexBeingBuilt(t *testing.T) {
	e, log := refEnv(t)
	if _, err := e.App.Analyze(nil); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	e.App.Refs = &app.RefBuilds{}
	e.App.RefIndexRunner = func(ctx context.Context, from *app.App) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
		}
		r, err := from.ReadSession()
		if err != nil {
			return err
		}
		defer r.Close()
		r.Refs = nil // the child's own App
		_, err = r.BuildRefIndex()
		return err
	}
	done := make(chan struct{})
	e.App.Refs.Start(e.App.AnalyzeFrom(""), "", func() { close(done) })

	e.App.RefIndexWait = app.NoRefIndexWait
	if _, err := e.App.AnalyzeLog(log); !errors.Is(err, app.ErrRefIndexBuilding) {
		t.Fatalf("a reader that does not wait: %v", err)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil || len(ps.Logs) == 0 || !ps.Logs[0].Pending {
		t.Fatalf("the problems do not say that the log is not read yet: %v %+v", err, ps)
	}
	if n := refIndexes(t, e); n != 0 {
		t.Fatalf("%d indexes built beside the running build", n)
	}

	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.RefIndexWait = 0
	got := make(chan error, 1)
	go func() {
		rep, err := r.AnalyzeLog(log)
		if err == nil && !namesAsker(rep) {
			err = errors.New("no referrer")
		}
		got <- err
	}()
	select {
	case err := <-got:
		t.Fatalf("the log query did not wait: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	<-done
	if err := <-got; err != nil {
		t.Fatal(err)
	}

	// closing: no build is left and nobody waits
	if err := os.RemoveAll(filepath.Join(e.Home, "cache", "refindex")); err != nil {
		t.Fatal(err)
	}
	release = make(chan struct{})
	e.App.Refs.Start(e.App.AnalyzeFrom(""), "", nil)
	st, err := r.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, err := r.RefIndex(st); got <- err }()
	e.App.Refs.Close()
	if err := <-got; !errors.Is(err, app.ErrRefIndexBuilding) {
		t.Fatalf("waiting after the program closed: %v", err)
	}
	if n := refIndexes(t, e); n != 0 {
		t.Fatalf("%d indexes after closing", n)
	}
}

// 06 §5: a new check stops the index build of the one before, and a build takes the place of
// the one still running; each end is heard once.
func TestRule06OneReferenceIndexBuildAtATime(t *testing.T) {
	t.Parallel()
	var running, most, ended atomic.Int64
	a := &app.App{}
	a.RefIndexRunner = func(ctx context.Context, _ *app.App) error {
		if n := running.Add(1); n > most.Load() {
			most.Store(n)
		}
		<-ctx.Done()
		running.Add(-1)
		return ctx.Err()
	}
	refs := &app.RefBuilds{}
	for range 3 {
		refs.Start(a, "", func() { ended.Add(1) })
		if !refs.Busy() {
			t.Fatal("no build runs after Start")
		}
		refs.Stop()
		if refs.Busy() {
			t.Fatal("a build still counts as running after Stop")
		}
	}
	refs.Start(a, "", func() { ended.Add(1) })
	refs.Close()
	if running.Load() != 0 || ended.Load() != 4 {
		t.Fatalf("%d builds still run, %d ends heard, want 0 and 4", running.Load(), ended.Load())
	}
	refs.Start(a, "", nil)
	if refs.Busy() {
		t.Fatal("a build started after Close")
	}
}

// 06 §5, 14 §1: in a program that stays open (MCP) the analysis a call waited for is answered
// first and its reference index built behind it; a command line App, without Refs, starts none.
func TestRule06IndexBuiltBehindAnAnsweredAnalysis(t *testing.T) {
	t.Parallel()
	e, _ := refEnv(t)
	builds, release := make(chan string, 4), make(chan struct{})
	e.App.RefIndexRunner = func(ctx context.Context, from *app.App) error {
		builds <- from.EnvName
		select {
		case <-ctx.Done():
		case <-release:
		}
		return nil
	}
	e.App.Refs, e.App.AnalyzeWait = &app.RefBuilds{}, time.Minute
	s, err := e.App.EnsureAnalysis(nil)
	if err != nil || !s.Fresh {
		t.Fatalf("the analysis waited for the index: %+v %v", s, err)
	}
	if env := <-builds; env == "" {
		t.Fatal("the build names no Game Config")
	}
	close(release)
	e.App.Refs.Close()

	e.App.Refs, e.App.AnalyzeWait = nil, 0
	e.MustRun("disable", "pkg:tester.other0")
	if s, err := e.App.EnsureAnalysis(nil); err != nil || !s.Fresh {
		t.Fatalf("%+v %v", s, err)
	}
	if len(builds) != 0 {
		t.Fatal("a one-shot command started an index build")
	}
}
