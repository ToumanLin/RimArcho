package env

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Detection suggests the folder that can start the game (03 §3.2, #62): a RimWorld folder
// with only Data/Core (a stray copy of the game's data in the first Steam library, what an
// uninstall or a broken copy leaves) used to win because it came first, and the first-run
// guide made it the current Game Config, which could not start. gameRank puts a folder with
// the game's program and Version.txt first, then the Steam library Steam's appmanifest names,
// in Detect and in DetectAll's order; a full copy of the usual folders beats a Steam stray.
func TestDetectPrefersStartableGame(t *testing.T) {
	root := resolvedTemp(t)
	steam := filepath.Join(root, "Steam")
	lib := filepath.Join(root, "Lib2")
	stray := filepath.Join(steam, "steamapps", "common", "RimWorld")
	os.MkdirAll(filepath.Join(stray, "Data", "Core"), 0o755)
	game := filepath.Join(lib, "steamapps", "common", "RimWorld")
	write(t, filepath.Join(game, "RimWorld.exe"), "")
	write(t, filepath.Join(game, "Version.txt"), "1.7.5028 rev1300\n")
	os.MkdirAll(filepath.Join(lib, "steamapps", "workshop", "content", "294100"), 0o755)
	write(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"libraryfolders" { "0" { "path" "`+
		strings.ReplaceAll(steam, `\`, `\`)+`" } "1" { "path" "`+strings.ReplaceAll(lib, `\`, `\`)+`" } }`)
	home := filepath.Join(root, "home")
	o := DetectOptions{SteamRoots: []string{steam}, ManualRoots: []string{}, Home: home, GOOS: "windows", SkipRegistry: true}

	if d := Detect(o); d.GameRoot != game || d.SteamLibrary != lib || d.WorkshopRoot == "" || d.GameVersion != "1.7.5028 rev1300" {
		t.Fatalf("Detect took %+v, want %s", d, game)
	}
	all := DetectAll(o)
	if len(all) != 2 || all[0].GameRoot != game || all[1].GameRoot != stray {
		t.Fatalf("DetectAll order %+v", all)
	}
	if CanStart(stray) || !CanStart(game) {
		t.Fatal("CanStart")
	}

	// both can start: the library Steam's manifest names wins over the first one
	write(t, filepath.Join(stray, "RimWorld.exe"), "")
	write(t, filepath.Join(stray, "Version.txt"), "1.6.4633 rev1261\n")
	if d := Detect(o); d.GameRoot != stray {
		t.Fatalf("equal folders: Detect took %s, want the first, %s", d.GameRoot, stray)
	}
	write(t, filepath.Join(lib, "steamapps", "appmanifest_294100.acf"), `"AppState" { "appid" "294100" "installdir" "RimWorld" }`)
	if d := Detect(o); d.GameRoot != game {
		t.Fatalf("Detect took %s, want the one Steam's manifest names, %s", d.GameRoot, game)
	}

	// a Steam stray against a full copy in the usual folders: the copy, started directly
	os.Remove(filepath.Join(stray, "RimWorld.exe"))
	os.Remove(filepath.Join(stray, "Version.txt"))
	manual := filepath.Join(root, "Games", "RimWorld")
	write(t, filepath.Join(manual, "RimWorldWin64.exe"), "")
	write(t, filepath.Join(manual, "Version.txt"), "1.6.4633 rev1261\n")
	o.SteamRoots, o.ManualRoots = []string{steam}, []string{manual}
	os.Remove(filepath.Join(steam, "steamapps", "libraryfolders.vdf"))
	if d := Detect(o); d.GameRoot != manual || d.Launch != "direct" || d.WorkshopRoot != "" {
		t.Fatalf("Detect took %+v, want %s", d, manual)
	}
}
