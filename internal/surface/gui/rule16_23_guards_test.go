//go:build windows || cgo

package gui

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.3: applying a pack on Launch keeps it in ui.gui.home.pack as its Game Config, pack
// name and the plan current then; it writes no game file; applying a list clears it.
func TestRule1623PackPickKeptNoGameWrite(t *testing.T) {
	t.Parallel()
	e, api, events := fixture(t)
	board := api.Board()
	before := e.ReadModsConfig()
	if !api.HomeApply(1, view.RowPack, "main", 0, "Raid") {
		t.Fatal("apply did not start")
	}
	if r := environmentResult(t, events, 1); r.Error != "" || r.Stale {
		t.Fatalf("apply: %+v", r)
	}
	if got, want := e.App.Store.Meta(view.FeaturedKey), view.FeaturedValue("main", "Raid", board.St.Plan.ID); got != want {
		t.Fatalf("pack setting %q, want %q", got, want)
	}
	if e.ReadModsConfig() != before {
		t.Fatal("applying a pack wrote ModsConfig.xml")
	}
	if !api.HomeApply(2, view.RowPlan, "main", board.St.Plan.ID, "") {
		t.Fatal("apply did not start")
	}
	if r := environmentResult(t, events, 2); r.Error != "" {
		t.Fatalf("apply: %+v", r)
	}
	if got := e.App.Store.Meta(view.FeaturedKey); got != "" {
		t.Fatalf("a list applied keeps the pack: %q", got)
	}
}

// 16 §2.3, §10: Launch's picture is the cached JPEG at /bg ("w=full", app.BgFull = 1920
// wide at most), never the original file's path.
func TestRule1623BackdropIsTheCachedJPEG(t *testing.T) {
	u := bgURL(app.Background{Key: "game:core", Src: `C:\Game\Data\Core\Textures\Menu.png`}, false)
	if !strings.HasPrefix(u, "/bg?w=full&k=") || strings.Contains(u, "Menu.png") || strings.Contains(u, "Textures") {
		t.Fatalf("backdrop url %q", u)
	}
	if app.BgFull != 1920 {
		t.Fatalf("BgFull = %d, want 1920", app.BgFull)
	}
}
