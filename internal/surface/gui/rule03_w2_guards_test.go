//go:build windows || cgo

package gui_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/surface/gui"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 03 §6.4: the window's RimCrow import checks the source database and its WAL again before
// applying a preview; a change since the preview is refused and registers nothing.
func TestRule03RimCrowPreviewSeesWALChange(t *testing.T) {
	e := testkit.New(t)
	root := filepath.Join(e.Root, "profile")
	e.WriteFile(filepath.Join(root, "Config", "ModsConfig.xml"), `<ModsConfigData><version>1.6</version><activeMods><li>ludeon.rimworld</li></activeMods></ModsConfigData>`)
	db := filepath.Join(e.Root, "crow.db")
	testkit.RimCrowProfiles(t, db, testkit.CrowProfile{ID: "p", Name: "profile", Game: e.Game, UserData: root})
	api := gui.NewAPI(e.App, nil)
	defer api.Close()
	p, err := api.PreviewManagerImport("rimcrow", db)
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(db+"-wal", "not a write-ahead log RimCrow made")
	if _, err := api.ApplyManagerImport(p.Request); err == nil {
		t.Fatal("applied a preview whose database WAL changed since")
	}
	if env, _ := e.App.Store.EnvByName("profile"); env != nil {
		t.Fatal("a stale preview registered a Game Config")
	}
}
