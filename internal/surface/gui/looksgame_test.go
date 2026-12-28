//go:build windows || cgo

package gui

import (
	"archive/zip"
	"bytes"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

func gameArchive(t *testing.T, path string, entries map[string]string) {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, data := range entries {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(data))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// 21 §2: the looks view compares a Mod's textures with the game's own. looks:game keeps the
// looks that replace one, each with the game's picture first; a look's detail names the
// game's texture and where it is from; /looktex/ serves it (p=-1) and nothing the index does
// not name. The game's textures are no provider: chains, counts of Mods and what is in game
// stay as without them. They are found once per index, and again after a game update.
func TestRule21LooksCompareWithTheGame(t *testing.T) {
	e, api := looksFixture(t)
	archive := filepath.Join(e.Game, "Assets.zip")
	gameArchive(t, archive, map[string]string{
		"Resources/Textures/Things/Item/Gun_south.png.dds": looksDDS("DXT1"),
		"Resources/Textures/Things/Item/Unused.png.dds":    looksDDS("DXT1"),
		"textures.info": "Resources/Textures/Things/Big/Wall.png 300 150\n",
	})
	g, err := api.LooksGallery("1", view.LooksGame, "")
	if err != nil || g.Rows != 2 || g.Counts[view.LooksGame] != 2 || g.GameStamp == "" || g.GameProblem {
		t.Fatalf("gallery %+v %v", g, err)
	}
	for _, grp := range g.Groups {
		for _, r := range grp.Rows {
			first := r.Thumbs[0]
			if !first.Game || first.Pos != view.LookGamePos || len(r.Thumbs) < 2 || r.Thumbs[1].Game || (first.NoPreview != "") != (r.ID == "things/big/wall") {
				t.Fatalf("row %s: %+v", r.ID, r.Thumbs)
			}
		}
	}
	if g, _ := api.LooksGallery("1", "", ""); g.Groups[0].Rows[0].Thumbs[0].Game {
		t.Fatal("without the filter the gallery is as before")
	}
	d, err := api.LookDetail("things/item/gun", 1, "plan")
	if err != nil || len(d.Providers) != 3 || len(d.Slots[0].Chain) != 3 {
		t.Fatalf("detail %+v %v", d, err)
	}
	if o := d.Slots[0].Game; o == nil || o.From != "Core" || o.Path != "Textures/Things/Item/Gun_south.png" || o.W != 8 || o.H != 4 || o.Format != "BC1" || !o.Preview {
		t.Fatalf("the game's texture %+v", o)
	}
	if d.Slots[1].Game != nil {
		t.Fatal("the north texture is not the game's")
	}
	if wall, _ := api.LookDetail("things/big/wall", 1, "plan"); wall.Slots[0].Game == nil || wall.Slots[0].Game.Preview {
		t.Fatalf("a texture the archive only lists: %+v", wall.Slots[0].Game)
	}
	get := func(url string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		api.serveLookTex(w, httptest.NewRequest("GET", url, nil))
		return w
	}
	w := get("/looktex/things/item/gun?p=-1&s=south&w=0&v=" + d.Stamp)
	img, err := png.Decode(w.Body)
	if w.Code != 200 || err != nil || img.Bounds().Dx() != 8 || color.NRGBAModel.Convert(img.At(0, 0)) != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("picture %d %v", w.Code, err)
	}
	for _, url := range []string{"/looktex/things/item/gun?p=-1&s=north&w=0", "/looktex/things/item/unused?p=-1&s=single&w=0",
		"/looktex/things/big/wall?p=-1&s=single&w=0", "/looktex/things/item/gun?p=-1&s=south&w=77", "/looktex/things/item/gun?p=-1&s=south&w=0&v=old"} {
		if c := get(url).Code; c != 404 {
			t.Errorf("%s: %d", url, c)
		}
	}
	flight := "LooksGame|" + d.Stamp
	if n := api.flight.started(flight); n != 1 {
		t.Fatalf("%d reads of the game's archives", n)
	}
	gameArchive(t, archive, map[string]string{"Resources/Textures/Things/Item/Gun_north.png.dds": looksDDS("DXT5"), "x": "another size"})
	d2, err := api.LookDetail("things/item/gun", 1, "plan")
	if err != nil || d2.Slots[0].Game != nil || d2.Slots[1].Game == nil || d2.GameStamp == d.GameStamp || d2.Stamp != d.Stamp || api.flight.started(flight) != 2 {
		t.Fatalf("after a game update %+v %v", d2, err)
	}
	// a game whose archives cannot be read: the view works, and says so
	os.WriteFile(archive, []byte("damaged"), 0o644)
	if g, err := api.LooksGallery("1", "", ""); err != nil || g.Rows == 0 || !g.GameProblem {
		t.Fatalf("damaged archive: %+v %v", g, err)
	}
}
