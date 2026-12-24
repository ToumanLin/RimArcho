package env_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
)

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 05 §5.4 "Reference directories" on macOS (real install, 2026-12-08): 1.7's managed
// assemblies are in RimWorld.app/Contents/MacOS beside its program, 1.6's in Unity's
// RimWorldMac.app/Contents/Resources/Data/Managed. A folder with only the bundle (Data/
// aside) is a game folder; the bundle's program is the Info.plist's CFBundleExecutable.
func TestRule05MacBundleLayout(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	app17 := filepath.Join(root, "RimWorld.app")
	macos := filepath.Join(app17, "Contents", "MacOS")
	if env.LooksLikeGameRoot(root) || env.MacBundle(root, "") != "" || env.ManagedDir(root) != "" {
		t.Fatal("empty folder taken for a game")
	}
	writeFile(t, filepath.Join(app17, "Contents", "Info.plist"), `<plist><dict><key>CFBundleExecutable</key>
		<string>RimWorld</string></dict></plist>`)
	writeFile(t, filepath.Join(macos, "RimWorld"), "")
	writeFile(t, filepath.Join(macos, "Assembly-CSharp.dll"), "synthetic")
	writeFile(t, filepath.Join(macos, "Waylith.dll"), "synthetic")
	if !env.LooksLikeGameRoot(root) {
		t.Fatal("RimWorld.app alone is a game folder")
	}
	if d := env.ManagedDir(root); d != macos {
		t.Fatalf("1.7 Managed %q, want %q", d, macos)
	}
	if d := env.ProgramDir(root); d != macos {
		t.Fatalf("program folder %q", d)
	}
	if b := env.MacBundle(root, "1.7.5028 rev893"); b != app17 {
		t.Fatalf("bundle %q", b)
	}
	if p := env.BundleExecutable(app17); p != filepath.Join(macos, "RimWorld") {
		t.Fatalf("program %q", p)
	}
	// 1.6: Unity's bundle, chosen first for a 1.6 game; its plist is binary here, so the
	// program is the bundle's name.
	app16 := filepath.Join(root, "RimWorldMac.app")
	managed16 := filepath.Join(app16, "Contents", "Resources", "Data", "Managed")
	writeFile(t, filepath.Join(app16, "Contents", "Info.plist"), "bplist00 binary")
	writeFile(t, filepath.Join(app16, "Contents", "MacOS", "RimWorldMac"), "")
	writeFile(t, filepath.Join(managed16, "Assembly-CSharp.dll"), "synthetic")
	if d := env.ManagedDir(root); d != managed16 {
		t.Fatalf("1.6 Managed %q, want %q", d, managed16)
	}
	if b := env.MacBundle(root, "1.6.4633 rev1261"); b != app16 {
		t.Fatalf("1.6 bundle %q", b)
	}
	if b := env.MacBundle(root, ""); b != app17 {
		t.Fatalf("unknown version: %q, want RimWorld.app first", b)
	}
	if p := env.BundleExecutable(app16); p != filepath.Join(app16, "Contents", "MacOS", "RimWorldMac") {
		t.Fatalf("1.6 program %q", p)
	}
	if err := os.Remove(filepath.Join(macos, "RimWorld")); err != nil {
		t.Fatal(err)
	}
	if p := env.BundleExecutable(app17); p != "" {
		t.Fatalf("missing program: %q", p)
	}
	// A log names files inside the bundle; the game folder is the one around it.
	for _, p := range []string{filepath.Join(macos, "RimWorld.dll"), managed16, app17} {
		if got := env.BundleGameRoot(p); got != root {
			t.Errorf("BundleGameRoot(%q) = %q", p, got)
		}
	}
	if p := filepath.Join(root, "Other.app", "Contents"); env.BundleGameRoot(p) != p {
		t.Error("another bundle taken for the game's")
	}
}

// 05 §5.4 on macOS (real update, 2026-12-24): 1.7.5041 keeps Data/, Mods/ and Version.txt
// inside RimWorld.app; 1.7.5028 kept them beside it. RimArcho reads either, the bundle first,
// since that is where the game looks. Other systems keep them in the game folder.
func TestRule05MacGameKeepsDataInTheBundle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	app := filepath.Join(root, "RimWorld.app")
	writeFile(t, filepath.Join(app, "Contents", "Info.plist"), "")
	writeFile(t, filepath.Join(root, "Version.txt"), "1.7.5028 rev893\r\n")
	writeFile(t, filepath.Join(root, "Data", "Core", "About", "About.xml"), "")
	check := func(dir, version string) {
		t.Helper()
		if d := env.DataDir(root); d != filepath.Join(dir, "Data") {
			t.Errorf("Data %q, want it in %q", d, dir)
		}
		if d := env.ModsDir(root); d != filepath.Join(dir, "Mods") {
			t.Errorf("Mods %q, want it in %q", d, dir)
		}
		if v := env.ReadGameVersion(root); v != version {
			t.Errorf("version %q, want %q", v, version)
		}
	}
	check(root, "1.7.5028 rev893")
	writeFile(t, filepath.Join(app, "Version.txt"), "1.7.5041 rev1065\n")
	writeFile(t, filepath.Join(app, "Data", "Core", "About", "About.xml"), "")
	check(app, "1.7.5041 rev1065")
	for _, dir := range []string{root, app, filepath.Join(root, "RimWorldMac.app")} {
		if !env.InGameLayout(filepath.Join(dir, "Mods"), root, "Mods") {
			t.Errorf("%s/Mods is one of the game's places", dir)
		}
	}
	if env.InGameLayout(filepath.Join(root, "Other", "Mods"), root, "Mods") {
		t.Error("another folder taken for the game's Mods")
	}
}

// 03 §6.3 on macOS (real install, 2026-12-08): 1.7 writes Player.log to Application
// Support/Ludeon Studios/RimWorld by Ludeon Studios/Logs whatever its data folder, while
// the default data folder is Application Support/RimWorld; 1.6 logs to ~/Library/Logs.
// Other systems log inside the data folder.
func TestRule03MacLogFolder(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	mac := env.DetectOptions{GOOS: "darwin", Home: home}
	support := filepath.Join(home, "Library", "Application Support")
	if got, want := env.GameLogDir(mac, true), filepath.Join(support, "Ludeon Studios", "RimWorld by Ludeon Studios", "Logs"); got != want {
		t.Errorf("1.7 log folder %q, want %q", got, want)
	}
	if got, want := env.GameLogDir(mac, false), filepath.Join(home, "Library", "Logs", "Ludeon Studios", "RimWorld by Ludeon Studios"); got != want {
		t.Errorf("1.6 log folder %q, want %q", got, want)
	}
	if got := env.DefaultUserDataFor(mac); got != filepath.Join(support, "RimWorld") {
		t.Errorf("default data folder %q", got)
	}
	for _, goos := range []string{"windows", "linux"} {
		if d := env.GameLogDir(env.DetectOptions{GOOS: goos, Home: home}, true); d != "" {
			t.Errorf("%s: %q, want the data folder's own", goos, d)
		}
	}
}
