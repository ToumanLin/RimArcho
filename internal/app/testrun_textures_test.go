package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// gameZip is a zip of the game's texture cache for the content folder path.
func gameZip(t *testing.T, path, content string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	f, err := w.Create("Textures/A.png.lz4")
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte(content))
	w.SetComment(path)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestRule20TestRunCopiesPlayersTextures: an offline 1.7 test run starts with copies of the
// cache zips the player's game made for the Mods it loads and for the game's own content, each
// under the name and path the Mod has in the run (20 §2). It takes only the version and
// settings the game uses, keeps a zip the run already has, and goes past one it cannot read.
// The player's cache is never changed, also when the run's cache folder leads to it; with
// little free space nothing is copied, and a stopped run leaves no partial zip.
func TestRule20TestRunCopiesPlayersTextures(t *testing.T) {
	t.Parallel()
	e := offlineEnv(t, true)
	e.App.FreeSpace = func(string) int64 { return 1 << 50 }
	envs, err := e.App.Store.Envs()
	if err != nil || len(envs) != 1 {
		t.Fatal(envs, err)
	}
	player := filepath.Join(e.UserData, "TextureCache", "v47", "bc7")
	put := func(name string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	add := func(path, content string) {
		put(filepath.Join(player, textures.GameZipName(path)), gameZip(t, path, content))
	}
	// the Workshop Mod "a", the Mod "B" of Mods/, the game's own content, a Mod not in the list
	var modA string
	mods, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mods.Ix.Mods {
		if m.PackageID == "tester.a" {
			modA = mods.Ix.ModDir(m)
		}
	}
	add(modA, "a")
	add(filepath.Join(e.Game, "Mods", "B"), "b")
	add(filepath.Join(e.Game, "Data", "Core"), "core")
	other := filepath.Join(t.TempDir(), "Other Mod")
	add(other, "other")
	put(filepath.Join(player, "Broken-0000000000000000.zip"), []byte("no zip"))
	old := filepath.Join(e.UserData, "TextureCache", "v46", "bc7", "Core-1.zip")
	put(old, gameZip(t, filepath.Join(e.Game, "Data", "Core"), "old"))
	before := treeBytes(t, filepath.Join(e.UserData, "TextureCache"))

	base := filepath.Join(e.Home, "tests", envs[0].ID)
	cache := filepath.Join(base, "userdata", "TextureCache")
	run := func(o app.TestRunOptions) (*app.TestRunReport, error) {
		o.Timeout, o.Settle = 10*time.Second, time.Millisecond
		return e.App.TestRun(context.Background(), o)
	}
	var atStart map[string]string
	e.App.TestGameStart, e.App.TestGameStartHidden = hookedGame(t, func(*exec.Cmd) { atStart = treeBytes(t, cache) })

	r, err := run(app.TestRunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Textures == nil || r.Textures.Copied != 3 || r.Textures.Skipped != 1 || r.Textures.Note != "" {
		t.Fatalf("copied: %+v", r.Textures)
	}
	want := map[string]string{filepath.Join(e.Game, "Data", "Core"): "core"}
	for _, l := range r.Linked {
		switch p := filepath.Join(base, "mods", l); {
		case strings.HasSuffix(l, "_1001"):
			want[p] = "a"
		case strings.HasSuffix(l, "_B"):
			want[p] = "b"
		}
	}
	if len(want) != 3 || len(atStart) != 3 {
		t.Fatalf("when the game started: %d zips of %d (links %v)", len(atStart), len(want), r.Linked)
	}
	for path, content := range want {
		rel := filepath.Join("v47", "bc7", textures.GameZipName(path))
		b, ok := atStart[rel]
		z, err := zip.NewReader(strings.NewReader(b), int64(len(b)))
		if !ok || err != nil || z.Comment != path {
			t.Fatalf("%s: there %v, %v", rel, ok, err)
		}
		if f, err := z.Open("Textures/A.png.lz4"); err != nil {
			t.Error(err)
		} else {
			var got bytes.Buffer
			got.ReadFrom(f)
			if got.String() != content {
				t.Errorf("%s holds %q, want %q", rel, got.String(), content)
			}
		}
	}

	// the run's own zips stay, a missing one is copied again
	coreZip := filepath.Join(cache, "v47", "bc7", textures.GameZipName(filepath.Join(e.Game, "Data", "Core")))
	put(coreZip, []byte("the test game's"))
	for path := range want {
		if want[path] == "a" {
			os.Remove(filepath.Join(cache, "v47", "bc7", textures.GameZipName(path)))
		}
	}
	if r, err = run(app.TestRunOptions{}); err != nil || r.Textures == nil || r.Textures.Copied != 1 {
		t.Fatalf("second run: %+v %v", r.Textures, err)
	}
	if b, _ := os.ReadFile(coreZip); string(b) != "the test game's" {
		t.Error("a zip of the run was replaced")
	}

	// too little space
	os.RemoveAll(cache)
	e.App.FreeSpace = func(string) int64 { return 1 << 20 }
	if r, err = run(app.TestRunOptions{}); err != nil || r.Textures == nil || r.Textures.Copied != 0 || r.Textures.Note == "" || len(atStart) != 0 {
		t.Fatalf("with 1 MB free: %+v %v, %d files", r.Textures, err, len(atStart))
	}
	e.App.FreeSpace = func(string) int64 { return 1 << 50 }

	// stopped while it copies: no game, no partial zip
	ctx, cancel := context.WithCancel(context.Background())
	atStart = nil
	_, err = e.App.TestRun(ctx, app.TestRunOptions{Timeout: 10 * time.Second, Settle: time.Millisecond, Progress: func(s string) {
		if strings.HasPrefix(s, "copying the textures") {
			cancel()
		}
	}})
	if !errors.Is(err, context.Canceled) || atStart != nil || len(treeBytes(t, cache)) != 0 {
		t.Fatalf("stopped: %v, started %v, left %v", err, atStart != nil, treeBytes(t, cache))
	}

	// the run's cache folder is a link to the player's: nothing is written there
	os.RemoveAll(cache)
	e.Junction(cache, filepath.Join(e.UserData, "TextureCache"))
	if r, err = run(app.TestRunOptions{}); err != nil || r.Textures != nil {
		t.Fatalf("through a link: %+v %v", r.Textures, err)
	}
	after := treeBytes(t, filepath.Join(e.UserData, "TextureCache"))
	if len(after) != len(before) {
		t.Fatalf("the player's cache has %d files, had %d", len(after), len(before))
	}
	for p, b := range before {
		if after[p] != b {
			t.Errorf("the player's %s changed", p)
		}
	}
}

// treeBytes are the files under dir by relative path.
func treeBytes(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}
