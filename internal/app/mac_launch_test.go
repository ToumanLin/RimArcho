package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// macBundle writes a synthetic game bundle into the game folder: Info.plist naming program,
// and program in Contents/MacOS.
func macBundle(e *testkit.Env, name, program string) string {
	b := filepath.Join(e.Game, name)
	e.WriteFile(filepath.Join(b, "Contents", "Info.plist"), `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
	<key>CFBundleExecutable</key>
	<string>`+program+`</string>
	<key>CFBundleIdentifier</key><string>synthetic.game</string>
</dict></plist>`)
	e.WriteFile(filepath.Join(b, "Contents", "MacOS", program), "never executed")
	return filepath.Join(b, "Contents", "MacOS", program)
}

// A direct launch on macOS names RimWorld to Steam in the environment when the bundle's own
// steam_appid.txt names another app (999999999 in 1.7.5028 and 1.7.5041, real Mac,
// 2026-12-24): without it the game had no Steam and loaded no Workshop Mod. The file stays.
func TestRule09MacDirectLaunchNamesTheApp(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]bool{"999999999": true, env.WorkshopAppID + "\n": false} {
		e := loadoutEnv(t)
		e.App.Detect = env.DetectOptions{GOOS: "darwin", Home: e.Root, SteamRoots: []string{e.Steam}, ManualRoots: []string{}, SkipRegistry: true}
		e.App.SteamRunning = func() bool { return true }
		file := filepath.Join(filepath.Dir(macBundle(e, "RimWorld.app", "RimWorld")), "steam_appid.txt")
		e.WriteFile(file, id)
		e.MustRun("env", "set", "main", "--launch", "direct")
		scanNow(t, e)
		out := e.MustRun("launch", "--dry-run")
		if got := strings.Contains(out, "SteamAppId=294100"); got != want {
			t.Errorf("steam_appid.txt %q: environment named %v, want %v\n%s", id, got, want, out)
		}
		if b, err := os.ReadFile(file); err != nil || string(b) != id {
			t.Errorf("the game's file changed: %q %v", b, err)
		}
	}
}

// 09 §2 on macOS: the game is an application bundle, a folder; a direct launch starts the
// bundle's program (Contents/MacOS/<CFBundleExecutable>) with the arguments, own data
// folders as -savedatafolder (real Mac, 1.7.5028, 2026-12-08: "Save data folder overridden").
// A Steam launch runs Steam.app's steam_osx with -applaunch. Steam's default macOS entry
// starts RimWorld.app; a 1.6-branch folder (RimWorldMac.app only) starts directly instead.
func TestMacLaunch(t *testing.T) {
	for _, mode := range []string{"direct", "own", "steam", "steam on 1.6", "no program"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			e := loadoutEnv(t)
			e.App.Detect = env.DetectOptions{GOOS: "darwin", Home: e.Root, SteamRoots: []string{e.Steam}, ManualRoots: []string{}, SkipRegistry: true}
			e.App.SteamRunning = func() bool { return true }
			steamApp := filepath.Join(e.Root, "Applications", "Steam.app", "Contents", "MacOS", "steam_osx")
			e.WriteFile(steamApp, "never executed")
			var program string
			switch mode {
			case "steam on 1.6":
				program = macBundle(e, "RimWorldMac.app", "RimWorldMac")
			case "no program":
				e.WriteFile(filepath.Join(e.Game, "RimWorld.app", "Contents", "Info.plist"), "")
			default:
				program = macBundle(e, "RimWorld.app", "RimWorld")
				// 1.7's bundle ships steam_appid.txt beside its program
				e.WriteFile(filepath.Join(filepath.Dir(program), "steam_appid.txt"), env.WorkshopAppID)
			}
			if err := os.Remove(filepath.Join(e.Game, "RimWorld.exe")); err != nil {
				t.Fatal(err)
			}
			ud := env.DefaultUserDataForGame(e.App.Detect, e.Game)
			if want := filepath.Join(e.Root, "Library", "Application Support", "RimWorld"); ud != want {
				t.Fatalf("default user data %q, want %q", ud, want)
			}
			e.WriteFile(filepath.Join(ud, "Config", "ModsConfig.xml"), e.ReadModsConfig())
			e.MustRun("env", "set", "main", "--saves", "shared", "--launch", "steam")
			if mode == "direct" || mode == "own" || mode == "no program" {
				e.MustRun("env", "set", "main", "--launch", "direct")
			}
			if mode == "own" {
				e.MustRun("env", "set", "main", "--saves", "own")
			}
			scanNow(t, e)
			out, code := e.Run("launch")
			if mode == "no program" {
				if code == 0 || !strings.Contains(out, "has no program in Contents/MacOS") || len(e.Launched) != 0 {
					t.Fatalf("launch without a program: %d %s %v", code, out, e.Launched)
				}
				return
			}
			if code != 0 || len(e.Launched) != 1 {
				t.Fatalf("launch: %d %s %v", code, out, e.Launched)
			}
			got := e.Launched[0]
			switch mode {
			case "steam":
				// the real Mac's /Applications/Steam.app comes first
				if !strings.Contains(got, filepath.Join("Steam.app", "Contents", "MacOS", "steam_osx")+" -applaunch 294100") {
					t.Fatalf("Steam launch %q", got)
				}
			default:
				if !strings.HasPrefix(got, program) || strings.Contains(got, "-applaunch") {
					t.Fatalf("direct launch %q, want %s", got, program)
				}
			}
			if mode == "steam on 1.6" && !strings.Contains(out, "Steam would look for RimWorld.app") {
				t.Fatalf("1.6 branch without Steam's entry: %s", out)
			}
			// the bundle's own steam_appid.txt serves; only 1.6's bundle needs the game folder's
			if written := fileExists(filepath.Join(e.Game, "steam_appid.txt")); written != (mode == "steam on 1.6") {
				t.Fatalf("steam_appid.txt in the game folder: %v", written)
			}
			cur, _ := e.App.Store.EnvByName("main")
			if hasData := strings.Contains(got, "-savedatafolder="+cur.UserDataRoot); hasData != (mode == "own") {
				t.Fatalf("data folder argument in %q (own: %v)", got, mode == "own")
			}
		})
	}
}

// 03 §6.3 on macOS (real Mac, 1.7.5028, 2026-12-08): 1.7 writes its log to Application
// Support/Ludeon Studios/RimWorld by Ludeon Studios/Logs for every data folder; the
// header's Command: line names the bundle's RimWorld.dll and the -savedatafolder. The
// default Game Config reads that log when the header names no other data folder; an
// own-folder Game Config reads it when its own launch wrote it. 1.6 (Unity) logs to
// ~/Library/Logs with the bundle's Managed folder in its header.
func TestMacLogFolders(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.App.Detect = env.DetectOptions{GOOS: "darwin", Home: e.Root, SteamRoots: []string{e.Steam}, ManualRoots: []string{}, SkipRegistry: true}
	macBundle(e, "RimWorld.app", "RimWorld")
	macos := filepath.Join(e.Game, "RimWorld.app", "Contents", "MacOS")
	e.WriteFile(filepath.Join(macos, "Waylith.dll"), "MZ")
	if err := os.Remove(filepath.Join(e.Game, "RimWorld.exe")); err != nil {
		t.Fatal(err)
	}
	ud := env.DefaultUserDataForGame(e.App.Detect, e.Game)
	e.WriteFile(filepath.Join(ud, "Config", "ModsConfig.xml"), e.ReadModsConfig())
	e.MustRun("env", "set", "main", "--saves", "shared", "--launch", "direct")
	scanNow(t, e)
	e.MustRun("launch")
	e.Advance(time.Minute)
	logDir := env.GameLogDir(e.App.Detect, true)
	cur := filepath.Join(logDir, "Player.log")
	header := func(args string) string {
		return "=== Waylith log ===\nVersion:   1.7.5028.893\nLog file:  " + cur + "\nCommand:   \"" +
			filepath.Join(macos, "RimWorld.dll") + "\"" + args + "\n\n"
	}
	write := func(body string) {
		e.WriteFile(cur, body)
		if err := os.Chtimes(cur, e.Now(), e.Now()); err != nil {
			t.Fatal(err)
		}
	}
	write(header(""))
	st, _ := e.App.Loadout()
	if got, _ := e.App.LogPaths(st); got != cur {
		t.Fatalf("default folder's log %q, want %q", got, cur)
	}
	if err := e.App.CheckLogOwner(st, cur); err != nil {
		t.Fatalf("owner: %v", err)
	}
	if p := e.App.EnvPlayerLog(st.Ix.Env); p != cur {
		t.Fatalf("env list player-log %q", p)
	}
	if p := e.App.DefaultLogPath(st.Ix.Env); p != cur {
		t.Fatalf("expected log %q", p)
	}

	// An own-folder Game Config's run: the header names its folder.
	e.MustRun("env", "add", "own", "--like", "main", "--saves", "own")
	e.MustRun("env", "use", "own")
	e.Advance(time.Minute)
	e.MustRun("launch")
	own, _ := e.App.Store.EnvByName("own")
	// This stands for a start through Steam, which writes the default log: a direct start's
	// own console log (TestRule03OwnFolder17ConsoleLog) is not there.
	if err := os.Remove(filepath.Join(own.UserDataRoot, "Player.log")); err != nil {
		t.Fatal(err)
	}
	e.Advance(time.Minute)
	write(header(" -savedatafolder=" + own.UserDataRoot))
	st, _ = e.App.Loadout()
	if got, _ := e.App.LogPaths(st); got != cur {
		t.Fatalf("own folder's run log %q, want %q", got, cur)
	}
	e.MustRun("env", "use", "main")
	st, _ = e.App.Loadout()
	if got, _ := e.App.LogPaths(st); got == cur {
		t.Fatal("the default Game Config took the own folder's run")
	}

	// 1.6: Unity's log in ~/Library/Logs names the bundle's Managed folder.
	if err := os.RemoveAll(filepath.Join(e.Game, "RimWorld.app")); err != nil {
		t.Fatal(err)
	}
	macBundle(e, "RimWorldMac.app", "RimWorldMac")
	unity := filepath.Join(env.GameLogDir(e.App.Detect, false), "Player.log")
	e.WriteFile(unity, "Mono path[0] = '"+filepath.Join(e.Game, "RimWorldMac.app", "Contents", "Resources", "Data", "Managed")+"'\nRimWorld 1.6.4633 rev1261\n")
	st, _ = e.App.Loadout()
	st.Ix.Env.GameVersion = "1.6.4633 rev1261"
	if got, _ := e.App.LogPaths(st); got != unity {
		t.Fatalf("1.6 log %q, want %q", got, unity)
	}
	if err := e.App.CheckLogOwner(st, unity); err != nil {
		t.Fatalf("1.6 owner: %v", err)
	}
}
