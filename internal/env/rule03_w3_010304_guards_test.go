package env

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// 03 §3.2: Searched reports how many Steam libraries were looked in (for the guide's
// "looked in" line), counting each library once.
func TestRule03SearchedCountsSteamLibraries(t *testing.T) {
	root := resolvedTemp(t)
	a, b := filepath.Join(root, "SteamA"), filepath.Join(root, "SteamB")
	for _, d := range []string{a, b} {
		if err := os.MkdirAll(filepath.Join(d, "steamapps"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	libs, _ := Searched(DetectOptions{SteamRoots: []string{a, b, a}, ManualRoots: []string{}, Home: root, GOOS: "windows", SkipRegistry: true})
	if libs != 2 {
		t.Fatalf("libraries %d, want 2", libs)
	}
}

// 03 §3.2: when the Workshop folder cannot be inferred from the game, the Steam libraries
// are searched with the library holding the game first.
func TestRule03WorkshopFoldersGameLibraryFirst(t *testing.T) {
	root := resolvedTemp(t)
	steam, lib := filepath.Join(root, "Steam"), filepath.Join(root, "Lib2")
	for _, d := range []string{
		filepath.Join(steam, "steamapps", "workshop", "content", WorkshopAppID),
		filepath.Join(lib, "steamapps", "workshop", "content", WorkshopAppID),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(lib, "steamapps", "common", "RimWorld", "RimWorldWin64.exe"), "")
	write(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"libraryfolders" { "0" { "path" "`+
		strings.ReplaceAll(steam, `\`, `\\`)+`" } "1" { "path" "`+strings.ReplaceAll(lib, `\`, `\\`)+`" } }`)
	got := WorkshopFolders(DetectOptions{SteamRoots: []string{steam}, ManualRoots: []string{}, Home: root, GOOS: "windows", SkipRegistry: true})
	want := []string{
		filepath.Join(lib, "steamapps", "workshop", "content", WorkshopAppID),
		filepath.Join(steam, "steamapps", "workshop", "content", WorkshopAppID),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("workshop folders %q, want %q", got, want)
	}
}
