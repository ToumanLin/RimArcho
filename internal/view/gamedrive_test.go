package view

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// oldHomeGameOnD makes a home of an older RimArcho: the lock library (a locked copy linked
// into Mods/), a pack, the Monitor folder and the subscription downloads under the local
// folder; then the game is taken to be on a drive of its own (<Root>/Drive-D).
func oldHomeGameOnD(t *testing.T) (*testkit.Env, string) {
	t.Helper()
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.drive", "Drive Mod"))
	e.AddEnv(false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.App.SameVolume = func(string, string) bool { return true }
	e.MustRun("scan")
	e.MustRun("enable", "ws:5100")
	e.MustRun("pin", "ws:5100")
	e.MustRun("save")
	if _, err := e.App.BuildPack("Old", false); err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(e.App.LocalDir(), "subscribed", "Some Mod", "About", "About.xml"), "<ModMetaData/>")
	drive := filepath.Join(e.Root, "Drive-D")
	sep := string(filepath.Separator)
	onD := func(p string) bool {
		p = strings.ToLower(p) + sep
		return strings.Contains(p, strings.ToLower(e.Game)+sep) || strings.Contains(p, strings.ToLower(drive)+sep)
	}
	e.App.SameVolume = func(x, y string) bool { return onD(x) == onD(y) }
	e.App.VolumeRoot = func(p string) string {
		if onD(p) {
			return drive
		}
		return filepath.VolumeName(p) + sep
	}
	return e, drive
}

// TestRule09ModFoldersBesideGame: Mods belong on the game's drive (links between drives are
// slower, and a wiped system drive leaves them pointing at nothing, RimWorld started from
// Steam on a black screen). The Mod folders an older RimArcho kept inside its local folder
// while the game is on another drive — backup library, packs, Archo Monitor, downloads — are
// offered as one move to RimArcho\ on the game's drive: RimArcho's old place, never a folder
// the player put elsewhere. The notice asks once per start, not again on the day of a
// "later", never again for these drives after "keep"; nothing moves unless the player says
// so. The move takes one folder at a time with its links; stopped after a folder, it keeps
// what moved, and running it again moves the rest (09 §3, 02 §1).
func TestRule09ModFoldersBesideGame(t *testing.T) {
	t.Parallel()
	e, drive := oldHomeGameOnD(t)
	local := e.App.LocalDir()
	// a Monitor folder the player chose stays where it is
	mine := filepath.Join(e.Root, "MyMonitor")
	e.MkdirAll(mine)
	e.MustRun("config", "set", "monitor.dir", mine)

	p, err := e.App.GameDriveMovePlan(true)
	if err != nil || p == nil {
		t.Fatalf("plan %+v %v", p, err)
	}
	if got := strings.Join(p.IDs(), ","); got != "lock,packs,subscribed" {
		t.Fatalf("folders offered: %s", got)
	}
	root := filepath.Join(drive, "RimArcho")
	o := BuildDriveOffer(p)
	if o.Root != root || o.Warn != "" || o.Size == "" || !o.Room || len(o.Folders) != 3 || o.Folders[0].Name != "Backup library" || o.Folders[2].Name != "Subscription downloads" {
		t.Fatalf("offer %+v", o)
	}
	wantDrive := string(filepath.Separator) // The fixture's local volume root on Unix.
	if volume := filepath.VolumeName(local); len(volume) == 2 && volume[1] == ':' {
		wantDrive = strings.ToUpper(volume[:1])
	}
	if o.Keep != "Keep them on drive "+wantDrive || !strings.HasPrefix(o.Text, "Earlier versions of RimArcho") || !strings.Contains(o.Text, "on drive "+wantDrive+",") {
		t.Fatalf("offer words %+v", o)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("something was made on the game's drive before the move: %v", err)
	}

	// later: not asked again today, still undecided (the start page's line); keep: never
	if !e.App.DriveMoveDue(p) {
		t.Fatal("not due")
	}
	if err := e.App.DriveMoveLater(); err != nil {
		t.Fatal(err)
	}
	if e.App.DriveMoveDue(p) || !e.App.DriveMoveUndecided(p) {
		t.Fatal("later: asked again today, or gone from the start page")
	}
	if err := e.App.KeepOffGameDrive(p); err != nil {
		t.Fatal(err)
	}
	if e.App.DriveMoveUndecided(p) {
		t.Fatal("keep: still offered")
	}

	// Stopped after the first folder: it stays moved, with its link; the rest stays put.
	ctx, stop := context.WithCancel(context.Background())
	moved, err := e.App.MoveToGameDrive(ctx, "", func(x app.DriveMoveProgress) {
		if x.Folder == "lock" {
			stop()
		}
	})
	if err == nil || moved == nil || strings.Join(moved.IDs(), ",") != "lock" {
		t.Fatalf("stopped move: %+v %v", moved, err)
	}
	if got := lockedLinkTarget(t, e); !source.Within(got, realOrSelf(filepath.Join(root, "locked"))) {
		t.Fatalf("the locked copy's link points at %s", got)
	}
	if left, _ := e.App.GameDriveMovePlan(false); left == nil || strings.Join(left.IDs(), ",") != "packs,subscribed" {
		t.Fatalf("left after the stop: %+v", left)
	}
	// Run again (Background tasks' resume): the rest goes.
	if moved, err = e.App.MoveToGameDrive(context.Background(), "", nil); err != nil || strings.Join(moved.IDs(), ",") != "packs,subscribed" {
		t.Fatalf("move: %+v %v", moved, err)
	}
	for _, id := range []string{"lock", "packs", app.SubscribedLabel} {
		if d := dirOf(t, e, id); filepath.Dir(d.Path) != root || d.Status != "ok" {
			t.Fatalf("%s after the move: %+v", id, d)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "packs", "Old", "pack.json")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"locked", "packs", "subscribed"} {
		if _, err := os.Stat(filepath.Join(local, name)); !os.IsNotExist(err) {
			t.Fatalf("%s is still under the local folder: %v", name, err)
		}
	}
	if d := dirOf(t, e, "monitor"); d.Path != mine {
		t.Fatalf("the player's Monitor folder moved: %+v", d)
	}
	if left, _ := e.App.GameDriveMovePlan(false); left != nil {
		t.Fatalf("still offered after the move: %+v", left)
	}
}

// With the game on the local folder's drive there is nothing to offer.
func TestModFoldersSameDriveNoOffer(t *testing.T) {
	t.Parallel()
	e, _ := oldHomeGameOnD(t)
	e.App.SameVolume = func(string, string) bool { return true }
	if p, err := e.App.GameDriveMovePlan(false); err != nil || p != nil {
		t.Fatalf("plan %+v %v", p, err)
	}
}

// TestRule09ModFoldersFollowSteamGame: the backup library, packs and downloads are shared by
// every Game Config, so with games on two drives they follow the RimWorld in Steam's folder
// (the copy most players start), whichever Game Config is in use (09 §3).
func TestRule09ModFoldersFollowSteamGame(t *testing.T) {
	t.Parallel()
	e, drive := oldHomeGameOnD(t)
	other := e.OtherGame("CopyOnC", "1.5.4409 rev1118")
	e.MustRun("env", "add", "copy", "--game", other, "--saves", "own")
	e.MustRun("env", "use", "copy")
	p, err := e.App.GameDriveMovePlan(false)
	if err != nil || p == nil || p.Root != filepath.Join(drive, "RimArcho") {
		t.Fatalf("with the copy on C in use: %+v %v", p, err)
	}
}

// The player may choose where on the drive the folders go; a folder off the game's drive is
// allowed but said.
func TestModFoldersMoveToChosenFolder(t *testing.T) {
	t.Parallel()
	e, drive := oldHomeGameOnD(t)
	to := filepath.Join(drive, "Games", "RimArcho data")
	p, err := e.App.GameDriveMovePlanTo(true, to)
	if err != nil || p == nil || p.Root != to || !p.OnGameDrive || BuildDriveOffer(p).Warn != "" {
		t.Fatalf("chosen folder: %+v %v", p, err)
	}
	if _, err := e.App.MoveToGameDrive(context.Background(), to, nil); err != nil {
		t.Fatal(err)
	}
	if d := dirOf(t, e, "lock"); filepath.Dir(d.Path) != to {
		t.Fatalf("lock after the move: %+v", d)
	}
	off, err := e.App.GameDriveMovePlanTo(false, filepath.Join(e.Root, "Elsewhere"))
	if err != nil {
		t.Fatal(err)
	}
	if off != nil {
		t.Fatalf("nothing is left to move, yet: %+v", off)
	}
}

// lockedLinkTarget is where the locked copy's _Archo_ link in Mods/ points.
func lockedLinkTarget(t *testing.T, e *testkit.Env) string {
	t.Helper()
	ents, _ := os.ReadDir(filepath.Join(e.Game, "Mods"))
	for _, de := range ents {
		if strings.HasPrefix(de.Name(), app.DeployPrefix+app.LockLabel) {
			p, err := source.RealPath(filepath.Join(e.Game, "Mods", de.Name()))
			if err != nil {
				t.Fatalf("the locked copy's link is broken: %v", err)
			}
			return p
		}
	}
	t.Fatal("no link to the locked copy in Mods/")
	return ""
}

func realOrSelf(p string) string {
	if r, err := source.RealPath(p); err == nil {
		return r
	}
	return p
}

func dirOf(t *testing.T, e *testkit.Env, id string) app.ManagedDirectory {
	t.Helper()
	ds, err := e.App.ManagedDirectories()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.ID == id {
			return d
		}
	}
	t.Fatalf("no directory %s", id)
	return app.ManagedDirectory{}
}
