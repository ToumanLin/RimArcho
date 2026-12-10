package gametest

import (
	"os"
	"path/filepath"
	"testing"
)

// 20 §2: an offline 1.7 run on Linux stops when a Steam library is mapped into the game
// (libsteam_api.so, steamclient.so), as on Windows; other libraries and a name that only
// contains one of them do not stop it.
func TestRule20OfflineSteamLibraryOnLinux(t *testing.T) {
	maps := filepath.Join(t.TempDir(), "maps")
	write := func(s string) {
		if err := os.WriteFile(maps, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("55d0e0000000-55d0e0001000 r--p 00000000 08:01 1 /game/RimWorld\n" +
		"7f0000000000-7f0000001000 r-xp 00000000 08:01 2 /game/libWaylith.so\n" +
		"7f0000002000-7f0000003000 r-xp 00000000 08:01 3 /game/not-libsteam_api.so\n" +
		"7f0000004000-7f0000005000 rw-p 00000000 00:00 0 \n" +
		"7ffd00000000-7ffd00001000 rw-p 00000000 00:00 0 [stack]\n")
	if got := steamLibraryIn(maps); got != "" {
		t.Fatalf("no Steam library mapped: got %q", got)
	}
	for _, lib := range []string{"/game/libsteam_api.so", "/home/p/.steam/debian-installation/linux64/steamclient.so"} {
		write("7f0000000000-7f0000001000 r-xp 00000000 08:01 2 " + lib + "\n")
		if got := steamLibraryIn(maps); got != filepath.Base(lib) {
			t.Errorf("%s mapped: got %q", lib, got)
		}
	}
	if got := steamLibraryIn(filepath.Join(t.TempDir(), "gone")); got != "" {
		t.Errorf("no maps file: got %q", got)
	}
}
