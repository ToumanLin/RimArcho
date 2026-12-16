package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// gameDrives acts out games on volumes of their own: a path through a folder <name> for a
// name in games is on volume <Root>/Drive-<name>; everything else (the local folder, the
// data directory) is on the test's own volume. Matching the folder name, not <Root>, also
// holds when a path comes back in Windows' long form.
func gameDrives(e *testkit.Env, games ...string) {
	sep := string(filepath.Separator)
	volume := func(p string) string {
		for _, g := range games {
			if strings.Contains(strings.ToLower(p)+sep, sep+strings.ToLower(g)+sep) {
				return filepath.Join(e.Root, "Drive-"+g)
			}
		}
		return ""
	}
	e.App.SameVolume = func(a, b string) bool { return volume(a) == volume(b) }
	e.App.VolumeRoot = func(p string) string {
		if v := volume(p); v != "" {
			return v
		}
		return filepath.VolumeName(p) + string(filepath.Separator)
	}
}

// stubSteamCMD makes SteamCMD a fake that "downloads" each item as a sample Mod.
func stubDownloadSteamCMD(t *testing.T, e *testkit.Env) {
	t.Helper()
	exe := filepath.Join(e.Root, "tools", deps.SteamCMDExecutable())
	e.MkdirAll(filepath.Dir(exe))
	e.App.FindTool = func(name string) (string, bool) { return exe, name == "steamcmd" }
	e.App.SteamWorker = func(string, []string) (string, error) { t.Fatal("forced SteamCMD called Steam"); return "", nil }
	e.App.SteamCMDRun = func(_ string, args []string) (string, error) {
		var out []string
		for _, id := range workshopScriptIDs(t, exe, args) {
			e.WriteMod(filepath.Join(args[1], "steamapps", "workshop", "content", "294100", id), testkit.Sample("drive.workshop"+id, "Drive "+id))
			out = append(out, "Success. Downloaded item "+id)
		}
		return strings.Join(out, "\n"), nil
	}
}

func notes(op *app.SubscribeOp) string {
	if op == nil {
		return ""
	}
	return strings.Join(op.Notes, "\n")
}

// 11 §1 item 3: with the game on another volume, the download folders default to
// <volume root>/RimArcho/<name> there; the first download stores the choice, which then
// stays put when the player switches to a game on a third volume. With games on several
// volumes, "the game" is the RimWorld in Steam's folder (09 §3).
func TestDownloadDirsOnGameDrive(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	gameDrives(e, "Steam", "Other")
	stubDownloadSteamCMD(t, e)
	drive := filepath.Join(e.Root, "Drive-Steam", "RimArcho")
	if got := e.App.SteamCMDModsDir(); got != filepath.Join(drive, "steamcmd-mods") {
		t.Fatalf("SteamCMD default: %s", got)
	}
	if got := e.App.SubscribedDir(); got != filepath.Join(drive, "subscribed") {
		t.Fatalf("subscriptions default: %s", got)
	}
	// Both rows are on the folders page before anything is downloaded, not used yet.
	for _, id := range []string{app.SteamCMDModsID, app.SubscribedLabel} {
		if d := directory(t, e.App, id); d.Status != "unused" || !strings.HasPrefix(d.Path, drive) {
			t.Fatalf("%s before the first download: %+v", id, d)
		}
	}
	// A preview chooses nothing.
	if _, err := e.App.SubscribeWorkshop([]string{"8100"}, true, true); err != nil {
		t.Fatal(err)
	}
	if e.App.Store.Meta("cfg:steamcmd-mods.dir") != "" {
		t.Fatal("the preview stored the folder")
	}
	op, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(drive, "steamcmd-mods")
	if e.App.Store.Meta("cfg:steamcmd-mods.dir") != want || !strings.Contains(notes(op), want) || !strings.Contains(notes(op), "game's drive") {
		t.Fatalf("stored %q, notes %q", e.App.Store.Meta("cfg:steamcmd-mods.dir"), notes(op))
	}
	if _, err := os.Stat(filepath.Join(want, "steamapps", "workshop", "content", "294100", "8100", "About", "About.xml")); err != nil {
		t.Fatal(err)
	}
	// The registered source is the download folder's row, not a row of its own.
	d := directory(t, e.App, app.SteamCMDModsID)
	if d.Status != "ok" || d.Path != want {
		t.Fatalf("after the download: %+v", d)
	}
	ds, _ := e.App.ManagedDirectories()
	for _, x := range ds {
		if x.Kind == "steamcmd" {
			t.Fatalf("the download folder's source has its own row: %+v", x)
		}
	}
	// Another Game Config on a third volume, a copy outside Steam's folder: the stored
	// folder stays, and so does the unused subscription folder, beside the RimWorld in
	// Steam's folder (09 §3: the folders are shared by every Game Config).
	game := e.OtherGame("Other", "1.6.4633 rev1261")
	e.MustRun("env", "add", "other", "--game", game, "--saves", "own")
	e.MustRun("env", "use", "other")
	if got := e.App.SteamCMDModsDir(); got != want {
		t.Fatalf("SteamCMD folder moved with the Game Config: %s", got)
	}
	if got := e.App.SubscribedDir(); got != filepath.Join(drive, "subscribed") {
		t.Fatalf("unused subscription folder: %s", got)
	}
	if _, err := e.App.SubscribeWorkshop([]string{"8200"}, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(want, "steamapps", "workshop", "content", "294100", "8200")); err != nil {
		t.Fatal(err)
	}
}

// A first download that installs nothing chooses nothing: the setting stays unset, no
// source is registered and the empty folder it made is gone, so the next download chooses
// again (11 §1 item 3). Git and SteamCMD alike.
func TestDownloadDirsFailedFirstDownload(t *testing.T) {
	e := setup(t, false)
	gameDrives(e, "Steam")
	drive := filepath.Join(e.Root, "Drive-Steam", "RimArcho")
	fail := true
	newFakeWorkshopSteamCMD(t, e, func(_, _ string) string {
		if fail {
			return "Timeout"
		}
		return ""
	})
	op, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false)
	if err == nil {
		t.Fatal("the failed download was not reported")
	}
	if got := e.App.Store.Meta("cfg:steamcmd-mods.dir"); got != "" || strings.Contains(notes(op), "Mods are downloaded to") {
		t.Fatalf("a failed download stored %q, notes %q", got, notes(op))
	}
	if d := directory(t, e.App, app.SteamCMDModsID); d.Status != "unused" {
		t.Fatalf("SteamCMD row after a failed download: %+v", d)
	}
	bad := testkit.NewGitRepo(t, "Mod") // the root is not a Mod
	if _, err := e.App.SubscribeGit(bad.Bare, "branch", "", false); err == nil {
		t.Fatal("a repository without a Mod at its root was installed")
	}
	if got := e.App.Store.Meta("cfg:subscribed.dir"); got != "" {
		t.Fatalf("a failed install stored %q", got)
	}
	if d := directory(t, e.App, app.SubscribedLabel); d.Status != "unused" || d.Path != filepath.Join(drive, "subscribed") {
		t.Fatalf("subscription row after a failed install: %+v", d)
	}
	if _, err := os.Stat(filepath.Join(drive, "subscribed")); !os.IsNotExist(err) {
		t.Fatalf("the failed install left its folder: %v", err)
	}
	// Then one that goes stores the folder and says where it is.
	fail = false
	op, err = e.App.SubscribeWorkshop([]string{"8100"}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(drive, "steamcmd-mods"); e.App.Store.Meta("cfg:steamcmd-mods.dir") != want || !strings.Contains(notes(op), want) {
		t.Fatalf("stored %q, notes %q", e.App.Store.Meta("cfg:steamcmd-mods.dir"), notes(op))
	}
}

// An update of a SteamCMD folder the player added under a name of its own downloads
// through staging in the download folder, but chooses no folder: updates never do.
func TestDownloadDirsUpdateDoesNotChoose(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	content := filepath.Join(e.Root, "Mine", "content")
	e.WriteMod(filepath.Join(content, "8100"), testkit.Sample("old.workshop", "Old"))
	e.MustRun("folder", "add", "steamcmd", content)
	scanNow(t, e)
	gameDrives(e, "Steam")
	stubDownloadSteamCMD(t, e)
	ss, err := e.App.Subscriptions()
	if err != nil || len(ss) != 1 {
		t.Fatalf("subscriptions %+v %v", ss, err)
	}
	op, err := e.App.UpdateSubscriptions([]string{ss[0].Ref}, false)
	if err != nil || op.Items[0].Result != "downloaded with SteamCMD" {
		t.Fatalf("update %+v %v", op, err)
	}
	if got := e.App.Store.Meta("cfg:steamcmd-mods.dir"); got != "" {
		t.Fatalf("an update stored %q", got)
	}
}

// The game on the local folder's volume keeps the folders under the local root.
func TestDownloadDirsSameVolume(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	stubDownloadSteamCMD(t, e)
	local := filepath.Join(e.Root, "LocalAppData", "RimArcho")
	if e.App.SteamCMDModsDir() != filepath.Join(local, "steamcmd-mods") || e.App.SubscribedDir() != filepath.Join(local, "subscribed") {
		t.Fatalf("same volume: %s %s", e.App.SteamCMDModsDir(), e.App.SubscribedDir())
	}
	op, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if e.App.Store.Meta("cfg:steamcmd-mods.dir") != filepath.Join(local, "steamcmd-mods") || notes(op) != "" {
		t.Fatalf("stored %q, notes %q", e.App.Store.Meta("cfg:steamcmd-mods.dir"), notes(op))
	}
}

// Downloads from before the setting was stored stay in the local folder: no automatic
// move, whatever drive the game is on.
func TestDownloadDirsKeepExistingDownloads(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	local := filepath.Join(e.Root, "LocalAppData", "RimArcho")
	content := filepath.Join(local, "steamcmd-mods", "steamapps", "workshop", "content", "294100")
	e.WriteMod(filepath.Join(content, "8100"), testkit.Sample("old.workshop", "Old"))
	e.MustRun("folder", "add", "steamcmd", content)
	e.MkdirAll(filepath.Join(local, "subscribed"))
	gameDrives(e, "Steam")
	stubDownloadSteamCMD(t, e)
	if e.App.SteamCMDModsDir() != filepath.Join(local, "steamcmd-mods") || e.App.SubscribedDir() != filepath.Join(local, "subscribed") {
		t.Fatalf("existing downloads moved: %s %s", e.App.SteamCMDModsDir(), e.App.SubscribedDir())
	}
	if _, err := e.App.SubscribeWorkshop([]string{"8200"}, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(content, "8200")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(e.Root, "Drive-Steam")); !os.IsNotExist(err) {
		t.Fatal("a folder was made on the game's drive")
	}
	if d := directory(t, e.App, app.SteamCMDModsID); d.Status != "ok" || d.Path != filepath.Join(local, "steamcmd-mods") {
		t.Fatalf("row: %+v", d)
	}
}

// A default on the game's drive that cannot be made (here a file is in the way; in use: no
// permission, a read-only or removable drive) falls back to the local folder and says so.
func TestDownloadDirsFallback(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	gameDrives(e, "Steam")
	e.WriteFile(filepath.Join(e.Root, "Drive-Steam", "RimArcho"), "a file where the folder would be")
	stubDownloadSteamCMD(t, e)
	op, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(e.Root, "LocalAppData", "RimArcho", "steamcmd-mods")
	if e.App.SteamCMDModsDir() != local || !strings.Contains(notes(op), "Could not use") || !strings.Contains(notes(op), local) {
		t.Fatalf("fallback: %s %q", e.App.SteamCMDModsDir(), notes(op))
	}
	// A drive that is not fixed (removable, network) is not used either.
	e2 := setup(t, false)
	gameDrives(e2, "Steam")
	e2.App.FixedVolume = func(string) bool { return false }
	stubDownloadSteamCMD(t, e2)
	op, err = e2.App.SubscribeWorkshop([]string{"8100"}, true, false)
	if err != nil || e2.App.SteamCMDModsDir() != filepath.Join(e2.Root, "LocalAppData", "RimArcho", "steamcmd-mods") || !strings.Contains(notes(op), "not a fixed drive") {
		t.Fatalf("removable: %v %s %q", err, e2.App.SteamCMDModsDir(), notes(op))
	}
	// A game at the root of its drive: the default would be inside the game folder.
	e3 := setup(t, false)
	gameDrives(e3, "Steam")
	e3.App.VolumeRoot = func(string) string { return e3.Game }
	stubDownloadSteamCMD(t, e3)
	op, err = e3.App.SubscribeWorkshop([]string{"8100"}, true, false)
	if err != nil || e3.App.SteamCMDModsDir() != filepath.Join(e3.Root, "LocalAppData", "RimArcho", "steamcmd-mods") || !strings.Contains(notes(op), "game folder") {
		t.Fatalf("game at the drive root: %v %s %q", err, e3.App.SteamCMDModsDir(), notes(op))
	}
}

// The folders page can move the SteamCMD download folder before the first download: the
// new folder is made and recorded, and the first download goes there.
func TestMoveDownloadDirBeforeFirstDownload(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	stubDownloadSteamCMD(t, e)
	to := filepath.Join(e.Root, "Elsewhere", "steamcmd-mods")
	e.MkdirAll(filepath.Dir(to))
	if _, err := e.App.PlanDirectoryMove(app.SteamCMDModsID, to); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.MoveDirectory(app.SteamCMDModsID, to); err != nil {
		t.Fatal(err)
	}
	if e.App.SteamCMDModsDir() != to || directory(t, e.App, app.SteamCMDModsID).Status != "ok" {
		t.Fatalf("moved: %s %+v", e.App.SteamCMDModsDir(), directory(t, e.App, app.SteamCMDModsID))
	}
	if _, err := e.App.SubscribeWorkshop([]string{"8100"}, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(to, "steamapps", "workshop", "content", "294100", "8100")); err != nil {
		t.Fatal(err)
	}
	// Moved again with its download: the source follows, and no row of its own appears.
	again := filepath.Join(e.Root, "Again")
	if _, err := e.App.MoveDirectory(app.SteamCMDModsID, again); err != nil {
		t.Fatal(err)
	}
	ss, err := e.App.Subscriptions()
	if err != nil || len(ss) != 1 || !strings.Contains(ss[0].Folder, filepath.Join("Again", "steamapps")) {
		t.Fatalf("after the move: %+v %v", ss, err)
	}
	ds, _ := e.App.ManagedDirectories()
	for _, x := range ds {
		if x.Kind == "steamcmd" {
			t.Fatalf("own row after the move: %+v", x)
		}
	}
}

// A Git subscription chooses the subscription folder the same way: on the game's drive,
// stored at the first install and named in the task's notes.
func TestSubscribedDirOnGameDrive(t *testing.T) {
	e := setup(t, false)
	gameDrives(e, "Steam")
	g := testkit.NewGitRepo(t, "")
	want := filepath.Join(e.Root, "Drive-Steam", "RimArcho", "subscribed")
	op, err := e.App.SubscribeGit(g.Bare, "branch", "", true)
	if err != nil || e.App.Store.Meta("cfg:subscribed.dir") != "" || filepath.Dir(op.Items[0].Folder) != want {
		t.Fatalf("preview: %+v %v", op, err)
	}
	op, err = e.App.SubscribeGit(g.Bare, "branch", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if e.App.Store.Meta("cfg:subscribed.dir") != want || filepath.Dir(op.Items[0].Folder) != want || !strings.Contains(notes(op), want) {
		t.Fatalf("install: %+v %q", op.Items[0], notes(op))
	}
	if d := directory(t, e.App, app.SubscribedLabel); d.Status != "ok" || d.Path != want {
		t.Fatalf("row: %+v", d)
	}
}

// steamCMDLib writes a SteamCMD library at dir with the given Workshop IDs and adds it as a
// SteamCMD folder; it returns the library's content root.
func steamCMDLib(t *testing.T, e *testkit.Env, dir string, ids ...string) string {
	t.Helper()
	content := filepath.Join(dir, "steamapps", "workshop", "content", "294100")
	for _, id := range ids {
		e.WriteMod(filepath.Join(content, id), testkit.Sample("lib.workshop"+id, "Library "+id))
	}
	e.MustRun("folder", "add", "steamcmd", content)
	return content
}

// 11 §1 item 3: with the setting unset, new SteamCMD downloads go into the SteamCMD library
// that already holds the player's SteamCMD Mods, not into a new folder on the game's drive
// (GitHub #56), and the first download stores it, so a later Game Config switch keeps it.
func TestDownloadDirsReuseLibrary(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	lib := filepath.Join(e.Root, "My SteamCMD")
	content := steamCMDLib(t, e, lib, "8100")
	scanNow(t, e)
	gameDrives(e, "Steam", "Other")
	stubDownloadSteamCMD(t, e)
	if got := e.App.SteamCMDModsDir(); !strings.EqualFold(got, lib) {
		t.Fatalf("download folder %s, want the library %s", got, lib)
	}
	if d := directory(t, e.App, app.SteamCMDModsID); !strings.EqualFold(d.Path, lib) {
		t.Fatalf("folders page row: %+v", d)
	}
	op, err := e.App.SubscribeWorkshop([]string{"8200"}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(content, "8200")); err != nil {
		t.Fatalf("not in the library: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.Root, "Drive-Steam")); !os.IsNotExist(err) {
		t.Fatal("a folder was made on the game's drive")
	}
	if n := notes(op); !strings.Contains(n, "already holds your SteamCMD Mods") {
		t.Fatalf("notes: %q", n)
	}
	if got := e.App.Store.Meta("cfg:steamcmd-mods.dir"); !strings.EqualFold(got, lib) {
		t.Fatalf("stored %q", got)
	}
	folders, err := e.App.Folders()
	if err != nil {
		t.Fatal(err)
	}
	steamcmd := 0
	for _, f := range folders {
		if f.Kind == source.SteamCMD && f.Status != source.StatusRetired {
			steamcmd++
		}
	}
	if steamcmd != 1 {
		t.Fatalf("SteamCMD folders: %d, want the one library", steamcmd)
	}
}

// Of several SteamCMD libraries the one holding the most live Mods is the download folder;
// a tie goes to the folder first by path. Adding a Mod elsewhere does not move a choice the
// first download stored.
func TestDownloadDirsLibraryOfSeveral(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	small := filepath.Join(e.Root, "A SteamCMD")
	big := filepath.Join(e.Root, "B SteamCMD")
	steamCMDLib(t, e, small, "8100")
	steamCMDLib(t, e, big, "8200", "8300")
	scanNow(t, e)
	gameDrives(e, "Steam")
	if got := e.App.SteamCMDModsDir(); !strings.EqualFold(got, big) {
		t.Fatalf("most Mods: %s", got)
	}
	tie := setup(t, false)
	steamCMDLib(t, tie, filepath.Join(tie.Root, "Z SteamCMD"), "8100")
	steamCMDLib(t, tie, filepath.Join(tie.Root, "M SteamCMD"), "8200")
	scanNow(t, tie)
	if got := tie.App.SteamCMDModsDir(); !strings.EqualFold(got, filepath.Join(tie.Root, "M SteamCMD")) {
		t.Fatalf("tie: %s", got)
	}
}

// A library that is not there (its drive unplugged) fails the download with its path;
// nothing goes to another folder and nothing is stored.
func TestDownloadDirsLibraryUnavailable(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	lib := filepath.Join(e.Root, "Removable SteamCMD")
	steamCMDLib(t, e, lib, "8100")
	scanNow(t, e)
	gameDrives(e, "Steam")
	stubDownloadSteamCMD(t, e)
	if err := os.Rename(lib, lib+" (unplugged)"); err != nil {
		t.Fatal(err)
	}
	_, err := e.App.SubscribeWorkshop([]string{"8200"}, true, false)
	if err == nil || !strings.Contains(err.Error(), "unavailable") || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(lib)) {
		t.Fatalf("want the library named as unavailable: %v", err)
	}
	if _, err := os.Stat(lib); !os.IsNotExist(err) {
		t.Fatal("the missing library was made again")
	}
	if _, err := os.Stat(filepath.Join(e.Root, "Drive-Steam")); !os.IsNotExist(err) {
		t.Fatal("a folder was made on the game's drive")
	}
	if got := e.App.Store.Meta("cfg:steamcmd-mods.dir"); got != "" {
		t.Fatalf("stored %q", got)
	}
}
