package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// TestRule03StartupLocatesOneRowPerFolder: the startup check asks to locate each folder once;
// Game Configs on one moved game folder share one row that names them all, as locating it
// moves them together (03 §6; regression 2026-12-11 W2 bug 4: one row per Game Config).
func TestRule03StartupLocatesOneRowPerFolder(t *testing.T) {
	SetLang("en")
	cfgs := []string{"1.7", "1.7-2", "sib"}
	dirs := []app.ManagedDirectory{
		{ID: "game:1", Kind: "game", Label: "1.7", Path: `C:\Games\RimWorld-1.7`, Status: "missing", Configs: cfgs},
		{ID: "game:2", Kind: "game", Label: "1.7-2", Path: `C:\Games\RimWorld-1.7`, Status: "missing", Configs: cfgs},
		{ID: "game:3", Kind: "game", Label: "1.6", Path: `C:\Games\RimWorld`, Status: "ok"},
		{ID: "game:4", Kind: "game", Label: "sib", Path: `C:\Games\RimWorld-1.7`, Status: "missing", Configs: cfgs},
		{ID: "game:5", Kind: "game", Label: "other", Path: `D:\RimWorld`, Status: "missing"},
		{ID: "workshop", Kind: "workshop", Path: `D:\Steam\workshop\content\294100`, Status: "missing"},
	}
	var got []app.ManagedDirectory
	for _, d := range DirectoriesToLocate(dirs) {
		if DirectoryNeedsLocation(d) {
			got = append(got, d)
		}
	}
	if len(DirectoriesToLocate(dirs)) != 4 {
		t.Errorf("a folder that is fine stays listed: %+v", DirectoriesToLocate(dirs))
	}
	if len(got) != 3 {
		t.Fatalf("rows: %+v", got)
	}
	if got[0].ID != "game:1" || DirectoryLabel(got[0]) != "game folder (1.7, 1.7-2, sib)" {
		t.Errorf("the shared folder's row: %q %q", got[0].ID, DirectoryLabel(got[0]))
	}
	if got[1].Label != "other" || got[2].Kind != "workshop" {
		t.Errorf("other rows: %+v", got[1:])
	}
}
