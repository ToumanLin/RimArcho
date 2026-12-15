package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	rule19hide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 19 §7 "Tests": Archo Monitor's game-independent checks (monitor/test, C#: the 19 §3, §4
// and §9 writer, normalising and classifying rules) pass. They run here whenever the .NET
// SDK and the 1.7 build's NuGet packages are already on this machine (no download), and are
// skipped otherwise; scripts/preflight.ps1 runs them too and fails without dotnet, so they
// are never skipped silently before a push.
func TestRule19MonitorDotnetTests(t *testing.T) {
	t.Parallel() // a separate dotnet process in its own folder: no state shared with other tests
	if testing.Short() {
		t.Skip("-short: the Monitor's C# tests build a .NET project")
	}
	dotnet, err := exec.LookPath("dotnet")
	if err != nil {
		t.Skip("no dotnet on PATH: monitor/test is not run (scripts/preflight.ps1 runs it)")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if missing := rule19MissingPackages(t, root); missing != "" {
		t.Skipf("NuGet package %s is not cached: monitor/test is not run (scripts/preflight.ps1 runs it)", missing)
	}
	cmd := rule19hide.Cmd(exec.Command(dotnet, "run", "-c", "Release", "-p:GameVersion=1.7"))
	cmd.Dir = filepath.Join(root, "monitor", "test")
	cmd.Env = append(os.Environ(), "DOTNET_CLI_TELEMETRY_OPTOUT=1", "DOTNET_NOLOGO=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "ok") {
		t.Fatalf("dotnet run in monitor/test: %v\n%s", err, out)
	}
}

// rule19MissingPackages names the first package the 1.7 build references
// (monitor/ArchoMonitor.csproj) that is not in the NuGet package folder, or "".
func rule19MissingPackages(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "monitor", "ArchoMonitor.csproj"))
	if err != nil {
		t.Fatal(err)
	}
	group := regexp.MustCompile(`(?s)<PropertyGroup Condition="'\$\(GameVersion\)' == '1\.7'">(.*?)</PropertyGroup>`).FindSubmatch(b)
	if group == nil {
		t.Fatal("monitor/ArchoMonitor.csproj: no 1.7 property group")
	}
	cache := os.Getenv("NUGET_PACKAGES")
	if cache == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "folder"
		}
		cache = filepath.Join(home, ".nuget", "packages")
	}
	for pkg, prop := range map[string]string{"krafs.rimworld.ref": "KrafsVersion", "lib.harmony": "HarmonyVersion"} {
		m := regexp.MustCompile(`<` + prop + `>([^<]+)</` + prop + `>`).FindSubmatch(group[1])
		if m == nil {
			t.Fatalf("monitor/ArchoMonitor.csproj: no %s for 1.7", prop)
		}
		v := strings.ToLower(strings.TrimSpace(string(m[1])))
		if _, err := os.Stat(filepath.Join(cache, pkg, v)); err != nil {
			return pkg + " " + v
		}
	}
	return ""
}
