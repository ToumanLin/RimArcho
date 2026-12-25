package gametest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 20 §2 "Offline": a Mod that asks for Steam's library, through the game's Steamworks.NET or an
// import of its own, gets a DllNotFoundException that says why, and the game goes on; the hook
// lists who asked and how often, and leaves every other library alone. The committed hook runs
// here in a small .NET game (testhook/testgame), built when the .NET 10 SDK is on this machine.
func TestRule20HookRefusesSteamsLibrary(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("-short: builds a .NET project")
	}
	dotnet, err := exec.LookPath("dotnet")
	if err != nil {
		t.Skip("no dotnet on PATH")
	}
	if sdks, _ := hide.Cmd(exec.Command(dotnet, "--list-sdks")).Output(); !strings.Contains("\n"+string(sdks), "\n10.") {
		t.Skip("no .NET 10 SDK")
	}
	src, err := filepath.Abs(filepath.Join("testhook", "testgame"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "src"), os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	game, mods, run := filepath.Join(root, "game"), filepath.Join(root, "mods"), filepath.Join(root, "run")
	for project, out := range map[string]string{"RimWorld": game, "Harmony": filepath.Join(mods, "harmony"), "Mod": filepath.Join(root, "mod")} {
		cmd := hide.Cmd(exec.Command(dotnet, "build", project+".csproj", "-o", out, "--nologo", "-v", "q"))
		cmd.Dir = filepath.Join(root, "src")
		cmd.Env = append(os.Environ(), "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dotnet build %s: %v\n%s", project, err, b)
		}
	}
	// Only the Mod's own assembly: the game has the Steamworks.NET it uses.
	b, err := os.ReadFile(filepath.Join(root, "mod", "TestMod.dll"))
	if err != nil {
		t.Fatal(err)
	}
	mod := filepath.Join(mods, "asker", "1.7", "Assemblies", "TestMod.dll")
	writeTestFile(t, mod, string(b))
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(game, "RimWorld")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	harmony := filepath.Join(mods, "harmony", "0Harmony.dll")
	cmd := hide.Cmd(exec.CommandContext(context.Background(), exe, mod, harmony))
	if err := offlineHook(cmd, run, &Offline{Mods: mods, Harmony: harmony}); err != nil {
		t.Fatal(err)
	}
	// The fake game's own launcher looks for .NET only in the default folder and DOTNET_ROOT;
	// a CI Mac has it elsewhere, where only the dotnet command finds it.
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	runtimes, _ := hide.Cmd(exec.Command(dotnet, "--list-runtimes")).Output()
	for line := range strings.Lines(string(runtimes)) {
		if rest, ok := strings.CutPrefix(line, "Microsoft.NETCore.App 10."); ok {
			if _, dir, ok := strings.Cut(rest, "["); ok {
				shared := filepath.Dir(strings.TrimSuffix(strings.TrimSpace(dir), "]"))
				cmd.Env = append(cmd.Env, "DOTNET_ROOT="+filepath.Dir(shared))
			}
		}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the game ended: %v\n%s", err, out)
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(out)), "\r\n", "\n"), "\n")
	if len(lines) != 4 || lines[3] != "AskOther: ok" {
		t.Fatalf("calls: %q", lines)
	}
	for _, l := range lines[:3] {
		if !strings.Contains(l, ": DllNotFoundException: "+SteamRefusedMark) {
			t.Errorf("not refused: %q", l)
		}
	}
	r := ReadSteamRefused(run)
	if r == nil || r.Count != 3 || len(r.Callers) != 2 {
		t.Fatalf("refusals %+v", r)
	}
	for i, want := range []SteamCaller{
		{Library: "steam_api64", Folder: "asker", Assembly: "TestMod", Method: "TestMod.AskGame", Count: 2},
		{Library: "steamclient64.dll", Folder: "asker", Assembly: "TestMod", Method: "TestMod.CreateInterface", Count: 1},
	} {
		if r.Callers[i] != want {
			t.Errorf("caller %+v, want %+v", r.Callers[i], want)
		}
	}
}
