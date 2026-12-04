package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// 06 §4 (review of the V2 bug 4 fix): a Waylith header without -savedatafolder means the
// folder the launch left the game on. On Linux a Flatpak Steam game started directly uses
// the home's default and through Steam the Flatpak one (gamePlan); the log owner agrees.
func TestHeaderDefaultFolderMatchesLaunchOnLinux(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam")
	game := filepath.Join(root, "steamapps", "common", "RimWorld")
	if err := os.MkdirAll(game, 0o755); err != nil {
		t.Fatal(err)
	}
	a := &App{Detect: env.DetectOptions{GOOS: "linux", Home: home, SteamRoots: []string{root}}}
	direct, steam := a.launchDefaultUserData(game, "direct"), a.launchDefaultUserData(game, "steam")
	if direct != a.DefaultUserData() || steam != a.DefaultUserData(game) {
		t.Fatalf("launch defaults: direct %s, steam %s", direct, steam)
	}
	if env.PathKey(direct) == env.PathKey(steam) {
		t.Fatalf("the fixture has one default (%s); it needs a Flatpak game", direct)
	}
	for _, d := range []string{direct, steam} {
		if !a.sameUserData(&env.Environment{GameRoot: game, UserDataRoot: d}, "") {
			t.Fatalf("a Game Config on %s does not own a header without -savedatafolder", d)
		}
	}
	if a.sameUserData(&env.Environment{GameRoot: game, UserDataRoot: filepath.Join(home, "own")}, "") {
		t.Fatal("a Game Config on its own folder owns a header without -savedatafolder")
	}
}
