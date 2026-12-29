package env

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// resolvedTemp is t.TempDir() with links resolved off Windows: Detect follows Steam
// libraries to their real folders, and macOS temp folders sit behind /var -> /private/var.
// (testkit.TempDir, which this package's tests cannot import.)
func resolvedTemp(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if runtime.GOOS != "windows" {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
	}
	return root
}

func write(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestRule03GameReceipt: files in an RSC install count as a game only after
// the receipt matches the checkpoint, even if the executable arrived (03 §3.1).
func TestRule03GameReceipt(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Data", "Core", "file"), "")
	marker := filepath.Join(dir, ".rimarcho", "game-294100")
	write(t, marker, "1:2")
	if LooksLikeGameRoot(dir) {
		t.Fatal("unfinished data registered")
	}
	write(t, filepath.Join(dir, "RimWorldWin64.exe"), "")
	for _, receipt := range []string{"", "1:3", "1:2"} {
		write(t, marker+".ready", receipt)
		if LooksLikeGameRoot(dir) != (receipt == "1:2") {
			t.Fatalf("receipt %q", receipt)
		}
	}
}

func TestDetect(t *testing.T) {
	root := resolvedTemp(t)
	steam := filepath.Join(root, "Steam")
	lib := filepath.Join(root, "Lib2")
	game := filepath.Join(lib, "steamapps", "common", "RimWorld")
	write(t, filepath.Join(game, "RimWorld.exe"), "") // 1.7 executable name
	write(t, filepath.Join(game, "Version.txt"), "\xef\xbb\xbf1.7.4982 rev1280\r\n")
	os.MkdirAll(filepath.Join(lib, "steamapps", "workshop", "content", "294100"), 0o755)
	write(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"libraryfolders" { "0" { "path" "`+
		strings.ReplaceAll(steam, `\`, `\\`)+`" } "1" { "path" "`+strings.ReplaceAll(lib, `\`, `\\`)+`" } }`)
	home := filepath.Join(root, "home")
	ud := filepath.Join(home, "AppData", "LocalLow", "Ludeon Studios", "RimWorld by Ludeon Studios")
	os.MkdirAll(ud, 0o755)

	d := Detect(DetectOptions{SteamRoots: []string{steam}, ManualRoots: []string{}, Home: home, GOOS: "windows", SkipRegistry: true})
	if d.GameRoot != game || d.Launch != "steam" || d.GameVersion != "1.7.4982 rev1280" || d.UserDataRoot != ud {
		t.Fatalf("detected %+v", d)
	}
	if d.WorkshopRoot != filepath.Join(lib, "steamapps", "workshop", "content", "294100") {
		t.Fatalf("workshop %q", d.WorkshopRoot)
	}
	// Manual install fallback.
	manual := filepath.Join(root, "Games", "RimWorld")
	write(t, filepath.Join(manual, "RimWorldWin64.exe"), "")
	d = Detect(DetectOptions{SteamRoots: []string{}, ManualRoots: []string{manual}, Home: home, GOOS: "windows", SkipRegistry: true})
	if d.GameRoot != manual || d.Launch != "direct" {
		t.Fatalf("manual %+v", d)
	}
}

func TestMajorMinorAndPlayerLog(t *testing.T) {
	if MajorMinor("1.6.4633 rev1261") != "1.6" || MajorMinor("") != "" {
		t.Fatal("MajorMinor")
	}
	if !VersionLess("1.9", "1.10") || VersionLess("1.7", "1.6") {
		t.Fatal("VersionLess")
	}
	ud := t.TempDir()
	write(t, filepath.Join(ud, "Player.log"), "old")
	write(t, filepath.Join(ud, "Logs", "Player.log"), "new")
	if got := PlayerLog(ud, "1.6.1"); got != filepath.Join(ud, "Player.log") {
		t.Fatalf("1.6: %s", got)
	}
	if got := PlayerLog(ud, "1.7.1"); got != filepath.Join(ud, "Logs", "Player.log") {
		t.Fatalf("1.7: %s", got)
	}
	future := time.Now().Add(time.Hour)
	os.Chtimes(filepath.Join(ud, "Player.log"), future, future)
	if got := PlayerLog(ud, ""); got != filepath.Join(ud, "Player.log") {
		t.Fatalf("unknown version should pick newest: %s", got)
	}
	// A 1.7 launch with its own user data folder writes <root>/Player.log (-logfile).
	own := t.TempDir()
	write(t, filepath.Join(own, "Player.log"), "redirected")
	if got := PlayerLog(own, "1.7.1"); got != filepath.Join(own, "Player.log") {
		t.Fatalf("1.7 redirected log: %q", got)
	}
}

func TestParseVersion(t *testing.T) {
	for _, tt := range []struct {
		input, full, short       string
		major, minor, build, rev int
	}{
		{"1.6.4633 rev1261", "1.6.4633 rev1261", "1.6", 1, 6, 4633, 1261},
		{"1.7.4985 rev1269", "1.7.4985 rev1269", "1.7", 1, 7, 4985, 1269},
		{" 1.6.4871 rev590 ", "1.6.4871 rev590", "1.6", 1, 6, 4871, 590},
		{"1.6", "1.6", "1.6", 1, 6, -1, -1},
		{"1.6.4871", "1.6.4871", "1.6", 1, 6, 4871, -1},
		{"", "", "", -1, -1, -1, -1},
		{"garbage", "garbage", "", -1, -1, -1, -1},
		{"1", "1", "", -1, -1, -1, -1},
		{"1.nope", "1.nope", "", -1, -1, -1, -1},
		{"1.6.4871 rev590 extra", "1.6.4871 rev590 extra", "1.6", 1, 6, -1, -1},
		{"1.6.x", "1.6.x", "1.6", 1, 6, -1, -1},
	} {
		t.Run(tt.input, func(t *testing.T) {
			v := ParseVersion(tt.input)
			want := Version{Full: tt.full, Major: tt.major, Minor: tt.minor, Build: tt.build, Rev: tt.rev}
			if v != want || v.String() != tt.full || v.Short() != tt.short || MajorMinor(tt.input) != tt.short || v.HasBuild() != (tt.build >= 0) {
				t.Fatalf("ParseVersion(%q) = %+v, want %+v (short %q)", tt.input, v, want, tt.short)
			}
		})
	}
}

func TestSameBuild(t *testing.T) {
	for _, tt := range []struct {
		a, b        string
		same, known bool
	}{
		{"1.6.4871 rev590", "1.6.4871 rev590", true, true},
		{"1.6.4871 rev590", "1.6.4871 rev591", false, true},
		{"1.6.4871 rev590", "1.7.4985 rev1269", false, true},
		{"1.6", "1.6.4871 rev590", false, false},
		{"1.6.4871 rev590", "1.6", false, false},
		{"", "garbage", false, false},
	} {
		if same, known := ParseVersion(tt.a).SameBuild(ParseVersion(tt.b)); same != tt.same || known != tt.known {
			t.Errorf("SameBuild(%q, %q) = (%v, %v), want (%v, %v)", tt.a, tt.b, same, known, tt.same, tt.known)
		}
	}
}

func TestReadModsConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ModsConfig.xml")
	write(t, p, "\xef\xbb\xbf<?xml version=\"1.0\" encoding=\"utf-8\"?><ModsConfigData><version>1.6.4871 rev591</version><activeMods><li>Ludeon.RimWorld</li><li>brrainz.harmony</li></activeMods></ModsConfigData>")
	mc, err := ReadModsConfig(p)
	if err != nil || mc.Version != "1.6.4871 rev591" || len(mc.ActiveMods) != 2 || mc.ActiveMods[0] != "ludeon.rimworld" {
		t.Fatalf("%+v %v", mc, err)
	}
}

// V3 bug 6 (1.1.9 VM round): 1.7 ships RimWorld.exe, not RimWorldWin64.exe. A folder with
// either is a game folder, and a Steam library game with either and a Proton prefix is a
// Proton game.
func TestGameRootWithRimWorldExe(t *testing.T) {
	for _, exe := range []string{"RimWorldWin64.exe", "RimWorld.exe"} {
		lib := t.TempDir()
		game := filepath.Join(lib, "steamapps", "common", "RimWorld")
		write(t, filepath.Join(game, exe), "")
		if !LooksLikeGameRoot(game) {
			t.Fatalf("%s: not a game folder", exe)
		}
		if IsProtonGame(game) {
			t.Fatalf("%s: a Proton game without a prefix", exe)
		}
		if err := os.MkdirAll(filepath.Join(lib, "steamapps", "compatdata", WorkshopAppID, "pfx"), 0o755); err != nil {
			t.Fatal(err)
		}
		if !IsProtonGame(game) {
			t.Fatalf("%s: not a Proton game with its prefix", exe)
		}
	}
}
