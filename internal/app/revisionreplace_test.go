package app_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func revisionFixture(t *testing.T) (*testkit.Env, string, string, string) {
	t.Helper()
	e := testkit.New(t)
	e.AddEnv(true)
	dir := filepath.Join(e.SteamCMD, "5100")
	e.WriteMod(dir, testkit.Sample("tester.cmd", "History"))
	if err := subscribe.Write(dir, &subscribe.Record{Kind: "steamcmd", WorkshopID: "5100", ConnectorManifest: "91", Installed: "original", InstalledAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	ref := refOf(t, e, "History", source.SteamCMD)
	id := refID(t, e, "History", source.SteamCMD)
	if _, err := e.App.FixtureWorkshopVersion(ref, false); err != nil {
		t.Fatal(err)
	}
	return e, ref, id, dir
}

// TestRule11RevisionReplace: a managed copy keeps its ID, notes and list
// references. Reuse requires exact local content; only this copy pauses (11 §1).
func TestRule11RevisionReplace(t *testing.T) {
	e, ref, id, dir := revisionFixture(t)
	e.MustRun("enable", ref)
	if _, err := e.App.SetCopyNote(ref, "my note"); err != nil {
		t.Fatal(err)
	}
	if err := e.App.SetNote(ref, "shared"); err != nil {
		t.Fatal(err)
	}
	ctx := app.WithWorkshopLatest(context.Background(), "91")
	res, err := e.App.ReplaceWorkshopVersion(ctx, ref, "87")
	if err != nil {
		t.Fatal(err)
	}
	if res.CopyMod.ID != id || !inPlan(t, e, id) || res.Swap != nil || !e.App.WorkshopUpdatesPaused(id) {
		t.Fatal("identity, pause or plan changed", res)
	}
	st := mustLoadout(t, e.App)
	notes, err := e.App.Store.CopyNotes(st.Ix.Env.GameID, id)
	if err != nil || notes[id] == nil || notes[id].Text != "my note" || st.Ix.Ref(id) != ref {
		t.Fatal(notes, err)
	}
	if item, pin := e.App.WorkshopBase(st.Ix, id); item != "5100" || pin != "87" {
		t.Fatal(item, pin)
	}
	if r, err := subscribe.Read(dir); err != nil || r.ConnectorManifest != "87" || r.Previous != "original" {
		t.Fatal(r, err)
	}
	if _, err = e.App.ReplaceWorkshopVersion(ctx, ref, "87"); err == nil {
		t.Fatal("replaced Current")
	}
	rows, err := e.App.Operations(oplog.Query{Op: "workshop"})
	if err != nil || len(rows) == 0 || rows[0].Target != app.WorkshopActivityTarget("5100", id) || !strings.Contains(rows[0].Detail, "91 -> 87 (local ") {
		t.Fatal(rows, err)
	}
	op, err := e.App.UpdateSubscriptions(nil, true)
	if err != nil || len(op.Items) != 0 {
		t.Fatal(op, err)
	}
	e.WriteMod(filepath.Join(e.SteamCMD, "5200"), testkit.Sample("tester.other", "Other"))
	e.MustRun("scan")
	other := refOf(t, e, "Other", source.SteamCMD)
	op, err = e.App.UpdateSubscriptions([]string{ref, other}, true)
	if err != nil || len(op.Items) != 1 || op.Items[0].Ref != other {
		t.Fatal("batch included paused copy", op, err)
	}
	for _, auto := range []bool{true, false} {
		if ids, err := e.App.FixtureRevisionChecks(auto); err != nil || slices.Contains(ids, "5100") == auto || !slices.Contains(ids, "5200") {
			t.Fatal("pause must only suppress automatic checks", auto, ids, err)
		}
	}
	if err = e.App.ResumeWorkshopUpdates(ref); err != nil || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal(err)
	}
	if ids, err := e.App.FixtureRevisionChecks(true); err != nil || !slices.Contains(ids, "5100") {
		t.Fatal("automatic check not resumed", ids, err)
	}
	op, err = e.App.UpdateSubscriptions(nil, true)
	if err != nil || len(op.Items) != 2 {
		t.Fatal(op, err)
	}
}

// TestRule11RevisionChosenAgain: after a rollback and Resume, the installed old version can
// be chosen again: the copy's automatic updates pause and nothing is downloaded or replaced.
// The latest version, a version already paused and a copy that RimArcho does not update by
// itself are still refused (11 §1; pre-release run of 2026-12-23).
func TestRule11RevisionChosenAgain(t *testing.T) {
	e, ref, id, dir := revisionFixture(t)
	ctx := app.WithWorkshopLatest(context.Background(), "91")
	if _, err := e.App.ReplaceWorkshopVersion(ctx, ref, "87"); err != nil {
		t.Fatal(err)
	}
	if err := e.App.ResumeWorkshopUpdates(ref); err != nil {
		t.Fatal(err)
	}
	before, err := subscribe.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.App.ReplaceWorkshopVersion(ctx, ref, "87")
	if err != nil {
		t.Fatal("the same old version was refused after Resume: ", err)
	}
	if !res.OnlyPaused || res.CopyMod == nil || res.CopyMod.ID != id || !e.App.WorkshopUpdatesPaused(id) {
		t.Fatalf("only paused %v, copy %+v, paused %v", res.OnlyPaused, res.CopyMod, e.App.WorkshopUpdatesPaused(id))
	}
	if after, err := subscribe.Read(dir); err != nil || after.ConnectorManifest != "87" || after.Previous != before.Previous || !after.InstalledAt.Equal(before.InstalledAt) {
		t.Fatalf("the copy was replaced: %+v, was %+v (%v)", after, before, err)
	}
	if op, err := e.App.UpdateSubscriptions(nil, true); err != nil || len(op.Items) != 0 {
		t.Fatal("a paused copy is updated", op, err)
	}
	if _, err := e.App.ReplaceWorkshopVersion(ctx, ref, "87"); err == nil {
		t.Fatal("accepted a version already chosen")
	}
	if err := e.App.ResumeWorkshopUpdates(ref); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.ReplaceWorkshopVersion(app.WithWorkshopLatest(context.Background(), "87"), ref, "87"); err == nil || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal("paused the latest version", err)
	}
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 1, Started: e.Now()} }
	if _, err := e.App.ReplaceWorkshopVersion(ctx, ref, "87"); err == nil || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal("paused while the game runs", err)
	}
}

// TestRule11RevisionRecovery: a scan after either interrupted folder rename
// restores the old identity, version and pause before listing the source (11 §1).
func TestRule11RevisionRecovery(t *testing.T) {
	for _, published := range []bool{false, true} {
		e, ref, id, dir := revisionFixture(t)
		if err := e.App.FixtureInterruptRevision(ref, published); err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.Scan(false); err != nil {
			t.Fatal(published, err)
		}
		ix := mustLoadout(t, e.App).Ix
		if _, pin := e.App.WorkshopBase(ix, id); pin != "91" || e.App.WorkshopUpdatesPaused(id) || ix.ModAt(dir).ID != id {
			t.Fatal(published, pin)
		}
	}
}

// TestRule11RevisionEditedRollback: an edit after publication survives
// rollback alongside the restored original, even across a new scan (11 §1).
func TestRule11RevisionEditedRollback(t *testing.T) {
	e, ref, id, dir := revisionFixture(t)
	e.App.ScanProgress = func(app.ScanProgress) {
		e.App.ScanProgress = nil
		e.WriteFile(filepath.Join(dir, "revision.txt"), "player edit")
	}
	_, err := e.App.ReplaceWorkshopVersion(context.Background(), ref, "87")
	if err == nil || !strings.Contains(err.Error(), "Workshop files changed") {
		t.Fatal(err)
	}
	if _, err := e.App.Scan(false); err != nil {
		t.Fatal(err)
	}
	if _, pin := e.App.WorkshopBase(mustLoadout(t, e.App).Ix, id); pin != "91" || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal(pin)
	}
	if _, err := os.Stat(filepath.Join(dir, "revision.txt")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	stages, globErr := filepath.Glob(filepath.Join(e.SteamCMD, ".archo-revision-*"))
	if globErr != nil || len(stages) != 1 || !strings.Contains(err.Error(), filepath.Base(stages[0])) {
		t.Fatal(stages, globErr, err)
	}
	if b, err := os.ReadFile(filepath.Join(stages[0], "revision.txt")); err != nil || string(b) != "player edit" {
		t.Fatal(string(b), err)
	}
}

// TestRule11RevisionEqualContent: the original pause is restored only if
// the original manifest is back, even with byte-identical payloads (11 §1).
func TestRule11RevisionEqualContent(t *testing.T) {
	for _, committed := range []bool{false, true} {
		e, ref, id, dir := revisionFixture(t)
		e.WriteFile(filepath.Join(dir, "revision.txt"), "87")
		if err := e.App.FixtureInterruptRevision(ref, true); err != nil {
			t.Fatal(err)
		}
		old, err := filepath.Glob(filepath.Join(e.SteamCMD, ".archo-revision-*.archo-old"))
		if err != nil || len(old) != 1 {
			t.Fatal(old, err)
		}
		want := "87"
		if committed {
			if err := e.Recycle(old[0]); err != nil {
				t.Fatal(err)
			}
		} else {
			want = "91"
			if err := os.Rename(dir, strings.TrimSuffix(old[0], ".archo-old")); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(old[0], dir); err != nil {
				t.Fatal(err)
			}
		}
		if !e.App.WorkshopUpdatesPaused(id) {
			t.Fatal("fixture did not interrupt before restoring pause")
		}
		if _, err := e.App.Scan(false); err != nil {
			t.Fatal(err)
		}
		if _, pin := e.App.WorkshopBase(mustLoadout(t, e.App).Ix, id); pin != want || e.App.WorkshopUpdatesPaused(id) != committed {
			t.Fatal(committed, pin, e.App.WorkshopUpdatesPaused(id))
		}
	}
}

// TestRule11RevisionLiveWriter: a second session cannot treat a live swap
// as an interrupted one while the writer is scanning its publication (11 §1).
func TestRule11RevisionLiveWriter(t *testing.T) {
	e, ref, id, _ := revisionFixture(t)
	reader, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var blocked error
	e.App.ScanProgress = func(app.ScanProgress) {
		e.App.ScanProgress = nil
		_, blocked = reader.Scan(false)
	}
	if _, err = e.App.ReplaceWorkshopVersion(context.Background(), ref, "87"); err != nil {
		t.Fatal(err)
	}
	if blocked == nil {
		t.Fatal("second scan did not refuse an in-progress replacement")
	}
	if _, err = reader.Scan(false); err != nil {
		t.Fatal(err)
	}
	if _, pin := reader.WorkshopBase(mustLoadout(t, reader).Ix, id); pin != "87" || !reader.WorkshopUpdatesPaused(id) {
		t.Fatal(pin)
	}
}

// TestRule11RevisionProviderBarrier: a second session recovering a journal
// waits for the SteamCMD provider and rechecks the bytes it left (11 §1).
func TestRule11RevisionProviderBarrier(t *testing.T) {
	e, ref, _, dir := revisionFixture(t)
	if err := e.App.FixtureInterruptRevision(ref, true); err != nil {
		t.Fatal(err)
	}
	reader, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(e.Root, "fixture-steamcmd")
	waiting, done := make(chan struct{}, 1), make(chan error, 1)
	reader.FindTool = func(string) (string, bool) {
		select {
		case waiting <- struct{}{}:
		default:
		}
		return tool, true
	}
	unlock := accounts.Lock(tool)
	defer func() {
		if unlock != nil {
			unlock()
		}
	}()
	go func() {
		_, err := reader.Scan(false)
		reader.Close()
		done <- err
	}()
	select {
	case <-waiting:
	case err := <-done:
		t.Fatal("recovery bypassed provider", err)
	case <-time.After(5 * time.Second):
		t.Fatal("recovery never reached provider")
	}
	e.WriteFile(filepath.Join(dir, "revision.txt"), "provider edit")
	unlock()
	unlock = nil
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "recovery target changed") {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("recovery did not release the workspace")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "revision.txt")); err != nil || string(b) != "provider edit" {
		t.Fatal(string(b), err)
	}
}

// TestRule11RevisionChangedFolder: same path, metadata and bytes do not
// authorize replacing a different directory after a concurrent swap (11 §1).
func TestRule11RevisionChangedFolder(t *testing.T) {
	e, ref, _, dir := revisionFixture(t)
	err := e.App.FixtureRevisionChanged(ref, func() {
		if err := os.Rename(dir, dir+".archo-old"); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(dir, os.DirFS(dir+".archo-old")); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "copy changed") {
		t.Fatal(err)
	}
}

// TestRule11RevisionCancelledScan: cancellation while indexing the staged
// version rolls back both the directory and the pause (11 §1).
func TestRule11RevisionCancelledScan(t *testing.T) {
	e, ref, id, dir := revisionFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.App.ScanProgress = func(app.ScanProgress) { cancel() }
	if _, err := e.App.ReplaceWorkshopVersion(ctx, ref, "87"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "revision.txt")); !os.IsNotExist(err) || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal(err)
	}
	if _, pin := e.App.WorkshopBase(mustLoadout(t, e.App).Ix, id); pin != "91" {
		t.Fatal(pin)
	}
}

// TestRule11RevisionReuse: even a same-size edit to a non-semantic file
// invalidates local reuse. A cancelled replacement never publishes files (11 §1).
func TestRule11RevisionReuse(t *testing.T) {
	e, ref, id, dir := revisionFixture(t)
	ix := mustLoadout(t, e.App).Ix
	for _, m := range ix.Mods {
		if _, pin := e.App.WorkshopBase(ix, m.ID); pin == "87" {
			e.WriteFile(filepath.Join(ix.ModDir(m), "revision.txt"), "88")
		}
	}
	miss := errors.New("RSC required")
	if err := e.App.FixtureRevisionMiss(context.Background(), ref, miss); !errors.Is(err, miss) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.App.ReplaceWorkshopVersion(ctx, ref, "87"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "revision.txt")); !os.IsNotExist(err) || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal(err)
	}
}

// TestRule11RevisionLocal: a local, disabled copy can be replaced without
// changing the active list or borrowing its enabled sibling's version (11 §1).
func TestRule11RevisionLocal(t *testing.T) {
	e, _ := pinFixture(t)
	ref := refOf(t, e, "Lockable", source.Workshop)
	keep := false
	local, err := e.App.PinWith(ref, app.PinOpts{IntoMods: true, Swap: &keep})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.App.FixtureWorkshopVersion(ref, false); err != nil {
		t.Fatal(err)
	}
	ix := mustLoadout(t, e.App).Ix
	id := local.CopyMod.ID
	ctx := app.WithWorkshopLatest(context.Background(), "87")
	result, err := e.App.ReplaceWorkshopVersion(ctx, ix.Ref(id), "87")
	if err != nil {
		t.Fatal(err)
	}
	if result.CopyMod.ID != id || inPlan(t, e, id) || !inPlan(t, e, local.From.ID) || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal(result)
	}
	if ws, pin := e.App.WorkshopBase(mustLoadout(t, e.App).Ix, id); ws != "5100" || pin != "87" {
		t.Fatal(ws, pin)
	}
}

// TestRule11RevisionRollback: failure after the new version was scanned
// restores the old bytes, metadata, instance and update policy (11 §1).
func TestRule11RevisionRollback(t *testing.T) {
	e, ref, id, dir := revisionFixture(t)
	old, err := os.ReadFile(filepath.Join(dir, subscribe.File))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("simulated recycle failure")
	e.App.TrashFunc = func(string) error { return failure }
	if _, err = e.App.ReplaceWorkshopVersion(context.Background(), ref, "87"); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, subscribe.File)); err != nil || string(got) != string(old) {
		t.Fatal(string(got), err)
	}
	if _, err = os.Stat(filepath.Join(dir, "revision.txt")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	ix := mustLoadout(t, e.App).Ix
	if _, pin := e.App.WorkshopBase(ix, id); pin != "91" || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal(pin)
	}
}

// TestRule11RevisionSteam: only the current list adopts a fresh independent
// copy. The donor, subscription and other lists remain unchanged (11 §1).
func TestRule11RevisionSteam(t *testing.T) {
	e, dir := pinFixture(t)
	ref := refOf(t, e, "Lockable", source.Workshop)
	id := refID(t, e, "Lockable", source.Workshop)
	e.SetManifest("5100", 91)
	donor, err := e.App.FixtureWorkshopVersion(ref, false)
	if err != nil {
		t.Fatal(err)
	}
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("plan", "use", "other")
	res, err := e.App.ReplaceWorkshopVersion(context.Background(), ref, "87")
	if err != nil {
		t.Fatal(err)
	}
	if res.CopyMod.ID == donor.CopyMod.ID || !inPlan(t, e, res.CopyMod.ID) || inPlan(t, e, id) || !e.App.WorkshopUpdatesPaused(res.CopyMod.ID) || e.App.WorkshopUpdatesPaused(id) {
		t.Fatal(res)
	}
	if _, err = os.Stat(filepath.Join(dir, "revision.txt")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(donor.Copy.Dir, "revision.txt")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("plan", "use", "default")
	if !inPlan(t, e, id) || inPlan(t, e, res.CopyMod.ID) {
		t.Fatal("other plan changed")
	}
}
