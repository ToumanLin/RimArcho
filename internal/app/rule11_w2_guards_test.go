package app_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// 11 §2 "Bounded child process": the worker's folder is RimArcho's own steam folder with
// the game's Steam API library (steamworks.LibName: steam_api64.dll, on Linux
// libsteam_api.so) copied from the game (Unity's plugin folder too) and steam_appid.txt
// 294100; a changed game DLL is copied again; nothing is written to the game folder; the
// steam-worker command is not listed in help.
func TestRule11SteamRuntimeCopiesDLL(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	src := steamworks.LibCandidates(e.Game)[1]
	e.WriteFile(src, "dll one")
	game := rule11Tree(t, e.Game)
	dir, err := e.App.SteamRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(e.App.LocalDir(), "steam") {
		t.Fatalf("runtime folder %s", dir)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "steam_appid.txt")); string(b) != "294100" {
		t.Fatalf("steam_appid.txt: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, steamworks.LibName)); string(b) != "dll one" {
		t.Fatalf("copied DLL: %q", b)
	}
	if after := rule11Tree(t, e.Game); !slices.Equal(after, game) {
		t.Fatalf("the first copy changed the game folder:\n%v\n%v", game, after)
	}
	e.WriteFile(src, "dll two, after a game update")
	if _, err := e.App.SteamRuntime(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, steamworks.LibName)); string(b) != "dll two, after a game update" {
		t.Fatalf("a changed DLL was not copied again: %q", b)
	}
	e.WriteFile(src, "dll one")
	game = rule11Tree(t, e.Game)
	if _, err := e.App.SteamRuntime(); err != nil {
		t.Fatal(err)
	}
	if after := rule11Tree(t, e.Game); !slices.Equal(after, game) {
		t.Fatalf("the game folder changed:\n%v\n%v", game, after)
	}
	if out := e.MustRun("help"); strings.Contains(out, "steam-worker") {
		t.Fatalf("help lists steam-worker:\n%s", out)
	}
}

// rule11Tree lists every file under root with its size and time.
func rule11Tree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		out = append(out, p+" "+fi.ModTime().Format(time.RFC3339Nano)+" "+strings.Repeat("#", int(min(fi.Size(), 64))))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// 11 §1 "Steam credit": cleaning up the task history does not delete the credit batches and
// their deployment obligations.
func TestRule11HistoryCleanupKeepsObligations(t *testing.T) {
	t.Parallel()
	e, batch, items := creditEnv(t, "8100")
	en, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.Store.AddCreditDeployment(items[0], en.ID, 1); err != nil {
		t.Fatal(err)
	}
	e.App.Ops.Now = func() time.Time { return time.Now().AddDate(10, 0, 0) } // every row is old
	if _, err := e.App.Ops.Prune(); err != nil {
		t.Fatal(err)
	}
	if n := e.App.Ops.Count(); n != 0 {
		t.Fatalf("fixture: the history was not cleaned (%d rows)", n)
	}
	if ds, err := e.App.Store.CreditDeployments(items[0]); err != nil || len(ds) != 1 {
		t.Fatalf("obligations after cleaning the history: %+v %v", ds, err)
	}
	if its, err := e.App.Store.CreditItems(batch); err != nil || len(its) != 1 {
		t.Fatalf("batch items after cleaning the history: %+v %v", its, err)
	}
}

// 11 §1 "Steam credit": replacement covers only the batch's recorded Instances: it
// subscribes only those, never unsubscribes, copies nothing into the client's Workshop
// folder and leaves the client's ACF alone.
func TestRule11CreditTouchesOnlyBatch(t *testing.T) {
	t.Parallel()
	e, batch, items := creditEnv(t, "8100")
	// a SteamCMD download outside any batch
	if _, err := e.App.SubscribeWorkshopBatch([]string{"8300"}, true, false, false); err != nil {
		t.Fatal(err)
	}
	creditStart(t, e, batch, items)
	creditClient(t, e, items)
	var calls [][]string
	e.App.SteamWorker = fakeSteamWorker(&calls)
	e.App.TrashFunc = func(path string) error { return creditRecycle(e, path) }
	acf := filepath.Join(e.Steam, "steamapps", "workshop", "appworkshop_294100.acf")
	before, err := os.ReadFile(acf)
	if err != nil {
		t.Fatal(err)
	}
	content := rule11Tree(t, filepath.Join(e.Steam, "steamapps", "workshop", "content"))
	for range 3 {
		if err := e.App.CreditStep(nil); err != nil {
			t.Fatal(err)
		}
		e.Advance(time.Minute)
	}
	its, _ := e.App.Store.CreditItems(batch)
	if len(its) != 1 || its[0].State != "done" {
		t.Fatalf("fixture: the replacement did not finish: %+v", its)
	}
	subscribed := false
	for _, c := range calls {
		switch c[1] {
		case steamworks.Subscribe:
			subscribed = true
			if !slices.Equal(c[2:], []string{"8100"}) {
				t.Errorf("subscribed outside the batch: %v", c)
			}
		case steamworks.State:
		default:
			t.Errorf("a %s call: %v", c[1], c)
		}
	}
	if !subscribed {
		t.Fatalf("fixture: no subscribe call: %v", calls)
	}
	if after, _ := os.ReadFile(acf); string(after) != string(before) {
		t.Fatal("the client's ACF changed")
	}
	if after := rule11Tree(t, filepath.Join(e.Steam, "steamapps", "workshop", "content")); !slices.Equal(after, content) {
		t.Fatalf("the client's Workshop folder changed:\n%v\n%v", content, after)
	}
}
