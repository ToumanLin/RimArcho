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
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 20 §2 "Offline": a run in which a Mod asked for Steam in vain names that Mod, says that it
// may behave differently here, and keeps the errors of the refusal itself apart: they are in
// steam_errors, in no count, no list of the player's own errors and no comparison. Other
// errors stay counted; one of a refused Mod notes that it may follow from the refusal.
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
		os.WriteFile(filepath.Join(dir, "steam-refused.json"), []byte(`{"count":3,"callers":[{"library":"steam_api64","folder":"`+folder+`","assembly":"A","method":"A.Ask","count":3}]}`), 0o644)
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

// 20 §2 "Offline": a run stopped because Steam's library loaded says that, names the Mods
// whose code has the library's name (as an import or a string) and what to do; a run whose
// hook failed says something else. Neither names a field of the report.
func TestRule20SteamTouchedSaysWhichMods(t *testing.T) {
	t.Parallel()
	e := offlineEnv(t, true)
	wide := "MZ" + strings.Join(strings.Split("steam_api64", ""), "\x00") + "\x00"
	e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.imports", Name: "Imports", Files: map[string]string{"Assemblies/I.dll": "MZ\x00steam_api64\x00"}})
	e.AddWorkshop("1003", testkit.Mod{PackageID: "tester.loads", Name: "Loads", Files: map[string]string{"Assemblies/L.dll": wide}})
	e.AddWorkshop("1004", testkit.Mod{PackageID: "tester.other", Name: "Other", Files: map[string]string{"Assemblies/O.dll": "MZ Steamworks"}})
	e.WriteModsConfig("1.7.5028 rev893", "ludeon.rimworld", "brrainz.harmony", "tester.imports", "tester.loads", "tester.other")
	scanNow(t, e)
	run := func(ev gametest.OfflineEvidence, status string) string {
		t.Helper()
		text := app.OfflineStopText(t, e.App, status, &ev)
		if strings.Contains(text, "evidence") {
			t.Errorf("%s names a field: %q", status, text)
		}
		return text
	}
	touched := run(gametest.OfflineEvidence{Hook: "patched", SteamLibrary: "steam_api64.dll"}, "steam-touched")
	if !strings.Contains(touched, "names that library: Imports, Loads. Turn them off") {
		t.Errorf("steam-touched: %q", touched)
	}
	if failed := run(gametest.OfflineEvidence{Error: "x"}, "offline-failed"); failed == touched || strings.Contains(failed, "a Mod in the list") {
		t.Errorf("offline-failed: %q", failed)
	}
}
