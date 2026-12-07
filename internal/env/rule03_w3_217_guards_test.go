package env

// Wave-3 guards (w3-03-217-full) for 03 rows whose guard was judged by reading
// (docs/prune/rules/03.tsv).

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// 03 §3.1: a game folder is valid with RimWorldWin64.exe, RimWorld.exe, RimWorldWin.exe,
// RimWorldLinux, RimWorldMac.app or Data/Core; a folder with none of them is not.
func TestRule03GameRootMarkers(t *testing.T) {
	for _, exe := range []string{"RimWorldWin64.exe", "RimWorld.exe", "RimWorldWin.exe", "RimWorldLinux"} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, exe), "")
		if !LooksLikeGameRoot(dir) {
			t.Errorf("%s: not a game folder", exe)
		}
	}
	mac := t.TempDir()
	if err := os.MkdirAll(filepath.Join(mac, "RimWorldMac.app", "Contents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !LooksLikeGameRoot(mac) {
		t.Error("RimWorldMac.app: not a game folder")
	}
	if LooksLikeGameRoot(t.TempDir()) {
		t.Error("an empty folder is a game folder")
	}
}

// 03 §3.1: game_version is Version.txt's first line with a UTF-8 BOM and surrounding
// whitespace stripped, kept whole.
func TestRule03ReadGameVersionFirstLine(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Version.txt"), "\xef\xbb\xbf 1.6.4633 rev1261 \r\nsecond line\n")
	if v := ReadGameVersion(dir); v != "1.6.4633 rev1261" {
		t.Fatalf("version %q", v)
	}
}

// 03 §3.1: a full version is major.minor.build revN; a second field that is not revN
// leaves the build unknown.
func TestRule03FullVersionNeedsRev(t *testing.T) {
	if v := ParseVersion("1.6.4871 590"); v.HasBuild() || v.Short() != "1.6" {
		t.Fatalf("ParseVersion(1.6.4871 590) = %+v", v)
	}
}

// 03 §3.2: user data folders per OS include macOS's Library/Application Support/RimWorld.
func TestRule03MacUserDataFolder(t *testing.T) {
	home := t.TempDir()
	want := []string{filepath.Join(home, "Library", "Application Support", "RimWorld")}
	if got := userDataCandidates("darwin", home); !reflect.DeepEqual(got, want) {
		t.Fatalf("macOS user data %q, want %q", got, want)
	}
}

// 03 §3.2: off Windows the games folders searched for RimWorld* are ~/Games and
// ~/GOG Games.
func TestRule03GameParentsIncludeGOGGames(t *testing.T) {
	home := t.TempDir()
	for _, d := range []string{"Games", "GOG Games"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{filepath.Join(home, "Games"), filepath.Join(home, "GOG Games")}
	if got := GameParents("linux", home); !reflect.DeepEqual(got, want) {
		t.Fatalf("parents %q, want %q", got, want)
	}
}
