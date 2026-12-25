package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/gametest"
)

// 20 §2 "Offline": a run in which a Mod asked for Steam in vain names that Mod, says that it
// may behave differently here, and keeps the errors of the refusal itself apart: they are in
// steam_errors, in no count, no list of the player's own errors and no comparison. Other
// errors stay counted; one of a refused Mod notes that it may follow from the refusal. The
// game's own assembly, which a Mod's inlined call seems to come from, is not named as a Mod.
func TestRule20RefusedSteamIsNotThePlayersError(t *testing.T) {
	t.Parallel()
	e := offlineEnv(t, true)
	log := "2026-12-25 03:36:12.000  ERROR [Console] System.DllNotFoundException: " + gametest.SteamRefusedMark + ", so steam_api64 was not loaded\n" +
		"   at Steamworks.SteamAPI.Init()\n   at A.Ask()\n" +
		"2026-12-25 03:36:13.000  ERROR [Console] System.NullReferenceException: Object reference not set to an instance of an object\n   at Verse.Thing.Tick()\n" +
		"2026-12-25 03:36:14.000  ERROR [Console] [A] Patch operation Verse.PatchOperationAdd(xpath=Defs/ThingDef[defName=\"a\"]) failed\nfile: " + filepath.Join(e.Workshop, "1001", "Patches", "a.xml") + "\n"
	start := fakeTestGame(t, "menu", log)
	e.App.TestGameStartHidden = func(cmd *exec.Cmd) (gametest.Process, string, error) {
		var dir, mods string
		for _, kv := range cmd.Environ() {
			if v, ok := strings.CutPrefix(kv, "ARCHO_TESTRUN_DIR="); ok {
				dir = v
			}
			if v, ok := strings.CutPrefix(kv, "ARCHO_TESTRUN_MODS="); ok {
				mods = v
			}
		}
		folder := ""
		for _, n := range dirNames(t, mods) {
			if strings.Contains(n, "1001") {
				folder = n
			}
		}
		if folder == "" {
			t.Errorf("no link of A in %v", dirNames(t, mods))
		}
		os.WriteFile(filepath.Join(dir, "hook-ready.json"), []byte(`{"status":"patched"}`), 0o644)
		os.WriteFile(filepath.Join(dir, "steam-refused.json"), []byte(`{"count":3,"callers":[{"library":"steam_api64","folder":"`+folder+`","assembly":"A","method":"A.Ask","count":2},{"library":"steam_api64","assembly":"Assembly-CSharp","method":"Verse.GameComponentUtility.GameComponentTick","count":1}]}`), 0o644)
		go answerHook(dir)
		if err := start(cmd); err != nil {
			return nil, "", err
		}
		return gametest.CmdProcess(cmd), "ArchoTestRun-test", nil
	}
	r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: 10 * time.Second, Settle: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	ref := r.Evidence.Offline.SteamRefused
	if r.Status != "menu" || ref == nil || ref.Callers[0].Mod != "A" || ref.Callers[0].PackageID != "tester.a" {
		t.Fatalf("status %s, refused %+v", r.Status, ref)
	}
	if len(r.SteamErrors) != 1 || !strings.Contains(r.SteamErrors[0].Message, gametest.SteamRefusedMark) {
		t.Fatalf("steam errors %+v", r.SteamErrors)
	}
	// what follows from the refusal cannot be told from the Mod's own errors: those say so
	if len(r.Clusters) != 2 || !strings.Contains(r.Clusters[0].Message, "NullReference") || r.Clusters[0].Note != "" ||
		!strings.Contains(r.Clusters[1].Message, "Patch operation") || !strings.Contains(r.Clusters[1].Note, "this Mod asked for Steam") {
		t.Fatalf("clusters %+v, counts %v", r.Clusters, r.Counts)
	}
	n := 0
	for _, c := range r.Counts {
		n += c
	}
	if n != 2 {
		t.Fatalf("counts %v", r.Counts)
	}
	if v := r.Verdict(); !strings.Contains(v, "asked for Steam") || !strings.Contains(v, "may behave differently here") || !strings.HasSuffix(strings.Split(v, ";")[1], ": A") {
		t.Fatalf("verdict %q", v)
	}
}

// answerHook answers the run's one request as the hook in a game would, so it need not wait
// for an answer until its limit.
func answerHook(dir string) {
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(filepath.Join(dir, "request.txt")); err == nil && len(b) > 0 {
			os.WriteFile(filepath.Join(dir, "response.json"), []byte(`{"steam_initialized":false}`), 0o644)
			return
		}
	}
}
