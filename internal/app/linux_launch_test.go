package app_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestLinuxLaunch: 09 §2, 03 §3.2. On Linux a native game starts directly from its own
// program: 1.6's RimWorldLinux or 1.7's RimWorld (an ELF file with no extension and no
// *_Data folder; Steam's native 1.7, VM 2026-12-10), never from a Windows .exe beside it.
func TestLinuxLaunch(t *testing.T) {
	for _, mode := range []string{"steam", "direct", "own", "custom", "argument", "missing steam", "native", "native 1.7", "flatpak direct", "flatpak native", "flatpak proton"} {
		t.Run(mode, func(t *testing.T) {
			e := loadoutEnv(t)
			bin := filepath.Join(e.Root, "empty-path")
			e.MkdirAll(bin)
			t.Setenv("PATH", bin)
			t.Setenv("DISPLAY", ":0") // a desktop session: test runs need one (testRunDisplay)
			e.App.Detect = env.DetectOptions{GOOS: "linux", Home: e.Root, SteamRoots: []string{e.Steam}, ManualRoots: []string{}, SkipRegistry: true}
			e.MkdirAll(filepath.Join(e.Steam, "steamapps", "compatdata", env.WorkshopAppID, "pfx"))
			if mode == "native" || mode == "flatpak direct" || mode == "flatpak native" {
				e.WriteFile(filepath.Join(e.Game, "RimWorldLinux"), "")
			}
			if mode == "native 1.7" {
				e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
				e.WriteFile(filepath.Join(e.Game, "RimWorld"), "")
				if env.IsProtonGame(e.Game) || env.LinuxProgram(e.Game) != filepath.Join(e.Game, "RimWorld") || !env.CanStart(e.Game) {
					t.Fatal("Linux 1.7's RimWorld program is not taken for a native game")
				}
			}
			if strings.HasPrefix(mode, "flatpak") {
				flatRoot := filepath.Join(e.Root, ".var", "app", "com.valvesoftware.Steam", "data", "Steam")
				e.WriteFile(filepath.Join(flatRoot, "steamapps", "libraryfolders.vdf"), fmt.Sprintf(`"libraryfolders" { "1" { "path" %q } }`, e.Steam))
				e.App.Detect.SteamRoots = []string{flatRoot}
				if mode != "flatpak direct" {
					name := "flatpak"
					if runtime.GOOS == "windows" {
						name += ".exe"
					}
					t.Setenv("PATHEXT", ".EXE")
					if err := os.WriteFile(filepath.Join(bin, name), []byte("never executed"), 0o755); err != nil {
						t.Fatal(err)
					}
				}
			}
			ud := env.DefaultUserDataForGame(e.App.Detect, e.Game)
			e.WriteFile(filepath.Join(ud, "Config", "ModsConfig.xml"), e.ReadModsConfig())
			e.MustRun("env", "set", "main", "--saves", "shared", "--launch", "steam")
			current, _ := e.App.Store.EnvByName("main")
			if current.UserDataRoot != ud || e.App.Saves(current) != app.SavesShared {
				t.Fatalf("shared default: %+v", current)
			}
			if mode == "own" {
				// Proton games keep own saves too: the data folder reaches Wine as a Z: path
				if _, _, err := e.App.EnvSet("main", app.EnvSpec{Saves: app.SavesOwn}); err != nil {
					t.Fatalf("own saves: %v", err)
				}
			}
			if mode != "missing steam" {
				e.WriteFile(filepath.Join(e.Steam, "steam.sh"), "never executed")
			}
			if mode == "direct" { // refused when it is set; one set before 1.3.4 is refused at the launch
				if out, code := e.Run("env", "set", "main", "--launch", "direct"); code == 0 || !strings.Contains(out, "Proton") {
					t.Fatalf("a direct start of a Proton game was set: %d %s", code, out)
				}
				current.Launch = "direct"
				if err := e.App.Store.UpdateEnv(current); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "native" || mode == "native 1.7" || mode == "flatpak direct" {
				e.MustRun("env", "set", "main", "--launch", "direct")
			}
			if mode == "custom" {
				e.MustRun("env", "set", "main", "--user-data", e.UserData)
			}
			if mode == "argument" {
				if err := e.App.Store.SetMeta("env:"+current.ID+":launch_args", "-savedatafolder=elsewhere"); err != nil {
					t.Fatal(err)
				}
			}
			scanNow(t, e)
			config := filepath.Join(ud, "Config", "ModsConfig.xml")
			before, err := os.ReadFile(config)
			if err != nil {
				t.Fatal(err)
			}
			after, _ := e.App.Store.EnvByName("main")
			out, code := e.Run("launch", "--dry-run")
			if mode != "direct" && mode != "missing steam" && mode != "argument" {
				want := "-applaunch 294100"
				if mode == "native" || mode == "flatpak direct" {
					want = "RimWorldLinux"
				}
				if mode == "native 1.7" {
					want = filepath.Join(e.Game, "RimWorld")
					if strings.Contains(out, "RimWorldLinux") || strings.Contains(out, ".exe") {
						t.Fatalf("1.7 started another program: %s", out)
					}
				}
				if mode == "flatpak native" || mode == "flatpak proton" {
					want = "run com.valvesoftware.Steam -applaunch 294100"
				}
				data := map[string]string{"flatpak direct": ud, "own": winePathFor(after.UserDataRoot), "custom": winePathFor(e.UserData)}[mode]
				if code != 0 || !strings.Contains(out, want) || strings.Contains(out, "-savedatafolder") != (data != "") {
					t.Fatalf("launch preview: %d %s", code, out)
				}
				if data != "" && !strings.Contains(out, "-savedatafolder="+data) {
					t.Fatalf("data argument %q: %s", data, out)
				}
				e.MustRun("launch")
				if len(e.Launched) != 1 || !strings.Contains(e.Launched[0], want) {
					t.Fatalf("launch: %v", e.Launched)
				}
			} else {
				if code == 0 || (mode != "argument" && !strings.Contains(out, "Proton")) {
					t.Fatalf("refusal: %d %s", code, out)
				}
				if _, err := e.App.Launch(false); err == nil {
					t.Fatal("real launch was allowed")
				}
				after, _ := os.ReadFile(config)
				if string(after) != string(before) || len(e.Launched) != 0 {
					t.Fatal("refused launch wrote or started a game")
				}
			}
			if mode == "steam" {
				if _, err := e.App.TestRun(context.Background(), app.TestRunOptions{}); err == nil || !strings.Contains(err.Error(), "Proton") {
					t.Fatalf("isolated run: %v", err)
				}
				if _, err := os.Stat(filepath.Join(e.Home, "tests")); !os.IsNotExist(err) {
					t.Fatal("test run created data")
				}
				e.MustRun("disable", "pkg:gone.mod")
				e.MustRun("pack", "build", "proton-test")
				// a pack's own data folder reaches the Proton game as a Z: path
				plan, err := e.App.LaunchPack("proton-test", true)
				if err != nil {
					t.Fatalf("pack launch: %v", err)
				}
				if want := "-savedatafolder=" + winePathFor(plan.UserData); !strings.Contains(strings.Join(plan.Plan.Args, " "), want) {
					t.Fatalf("pack launch arguments %q, want %s", plan.Plan.Args, want)
				}
			}
		})
	}
}

// winePathFor is how a Linux host path reaches a Proton game (09 §2); on Windows, where these
// tests also run with GOOS linux, paths are not Linux paths and stay as they are.
func winePathFor(p string) string {
	if !strings.HasPrefix(p, "/") {
		return p
	}
	return "Z:" + strings.ReplaceAll(filepath.Clean(p), "/", `\`)
}

// TestProtonRegistrationUserData: a Proton game takes own and custom saves like any game
// (09 §2: the data folder reaches Wine as a Z: path).
func TestProtonRegistrationUserData(t *testing.T) {
	for _, mode := range []string{"own", "custom", "default"} {
		t.Run(mode, func(t *testing.T) {
			e := testkit.New(t)
			e.App.Detect = env.DetectOptions{GOOS: "linux", Home: e.Root, SteamRoots: []string{e.Steam}, ManualRoots: []string{}, SkipRegistry: true}
			e.MkdirAll(filepath.Join(e.Steam, "steamapps", "compatdata", env.WorkshopAppID, "pfx"))
			spec := app.EnvSpec{GameRoot: e.Game}
			want := e.App.DefaultUserData(e.Game)
			switch mode {
			case "own":
				spec.Saves = app.SavesOwn
			case "custom":
				spec.UserDataRoot = filepath.Join(e.Root, "custom-data")
				want = spec.UserDataRoot
			case "default":
				spec.UserDataRoot = want
			}
			if _, _, err := e.App.EnvAdd("proton", spec); err != nil {
				t.Fatal(err)
			}
			added, err := e.App.Store.EnvByName("proton")
			if err != nil || added == nil {
				t.Fatalf("added: %+v, %v", added, err)
			}
			if mode == "own" {
				if e.App.Saves(added) != app.SavesOwn {
					t.Fatalf("own saves: %+v", added)
				}
				if _, err := os.Stat(added.UserDataRoot); err != nil {
					t.Fatal(err)
				}
			} else if added.UserDataRoot != want {
				t.Fatalf("user data %q, want %q", added.UserDataRoot, want)
			}
		})
	}
}
