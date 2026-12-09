package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// TestRule10Game17ConvertsNothing: on RimWorld 1.7 the game encodes PNG textures itself and
// re-encodes a DDS, so RimArcho converts nothing: optimising textures (not its dry run) and a
// pack build with texture conversion are refused with ErrGame17Textures, and a pack built
// without it still builds. A pack whose data folder has no texture cache yet is reported as a
// first launch that encodes every texture, and no longer once the cache exists (10 §2).
func TestRule10Game17ConvertsNothing(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("enable", "pkg:tester.versions")
	e.MustRun("save")
	a := e.App
	if err := os.WriteFile(filepath.Join(e.Game, "Waylith.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.GameEncodesTextures() {
		t.Fatal("a game with Waylith.dll is not taken for 1.7")
	}
	if _, err := a.OptimizeTextures(app.TextureRun{Scope: "all"}); !errors.Is(err, app.ErrGame17Textures) {
		t.Fatalf("optimize on 1.7: %v", err)
	}
	if _, err := a.OptimizeTextures(app.TextureRun{Scope: "all", DryRun: true}); errors.Is(err, app.ErrGame17Textures) {
		t.Fatal("the dry run is refused too")
	}
	if _, err := a.BuildPackWith("tex", app.BuildOptions{Textures: &textures.Options{}}); !errors.Is(err, app.ErrGame17Textures) {
		t.Fatalf("pack build converting textures on 1.7: %v", err)
	}
	if _, err := a.BuildPack("plain", false); err != nil {
		t.Fatalf("pack build without conversion: %v", err)
	}
	r, err := a.LaunchPackWith("plain", true, false)
	if err != nil || !r.FirstBake {
		t.Fatalf("first launch of a new pack: %+v %v", r, err)
	}
	zip := filepath.Join(a.PacksDir(), "plain", "userdata", "TextureCache", "v47", "bc7f", "Core-1.zip")
	if err := os.MkdirAll(filepath.Dir(zip), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(zip, make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	if r, err := a.LaunchPackWith("plain", true, false); err != nil || r.FirstBake {
		t.Fatalf("launch with a cache: %+v %v", r, err)
	}
}
