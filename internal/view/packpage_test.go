package view_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestBuildPackPageCheck(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	game, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	game.GameVersion = "1.6.4871 rev590"
	if err := e.App.Store.UpdateGame(&store.Game{ID: game.GameID, Name: game.Name, GameRoot: game.GameRoot, GameVersion: game.GameVersion}); err != nil {
		t.Fatal(err)
	}
	p := app.Pack{Format: 2, Name: "page", Env: game.Name, Game: "1.6.4633 rev1261", Entries: []app.PackEntry{{PackageID: "ludeon.rimworld", Name: "Core", Official: true}, {PackageID: "test.missing.copy", Name: "Missing Copy", Folder: "missing", Bytes: 100}}}
	write := func() {
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(e.App.PacksDir(), p.Name, "pack.json"), string(b))
	}
	write()
	pg, err := view.BuildPackPage(e.App, p.Name)
	if err != nil {
		t.Fatal(err)
	}
	if pg.Check == nil || !pg.Warns || pg.Check.Blocked() || len(pg.Check.Items) != 1 || pg.Check.Items[0].Level != finding.Warning {
		t.Fatalf("page comparison (must not hash missing copy): %+v", pg)
	}
	if !strings.Contains(pg.Check.Items[0].Text, "1.6.4633 rev1261") {
		t.Fatalf("lost full version: %+v", pg.Check)
	}
	p.Entries = append(p.Entries, app.PackEntry{PackageID: "ludeon.rimworld.biotech", Name: "Biotech", Official: true})
	write()
	view.SetLang("zh")
	pg, err = view.BuildPackPage(e.App, p.Name)
	if err != nil {
		t.Fatal(err)
	}
	// Missing DLC no longer disables Play (09 §2, 10 §3): the page warns, and one press of
	// "Do not warn about this pack again" stops it (16 §2.5).
	if !pg.Warns || !pg.Check.Blocked() || !strings.Contains(strings.Join(pg.Check.Errors(), "; "), "缺 DLC：Biotech") || !strings.Contains(pg.Check.Items[0].Text, "为 1.6.4633 rev1261 创建") {
		t.Fatalf("translated page with errors: %+v", pg)
	}
	if _, err := view.IgnorePack(e.App, p.Name); err != nil {
		t.Fatal(err)
	}
	pg, err = view.BuildPackPage(e.App, p.Name)
	if err != nil {
		t.Fatal(err)
	}
	if pg.Warns || pg.Check.Blocked() {
		t.Fatalf("ignored, still warns: %+v", pg.Check)
	}
	// A game running: the launch's dry run cannot run, and the page says so instead of
	// showing no warnings.
	view.SetLang("en")
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	if pg, err = view.BuildPackPage(e.App, p.Name); err != nil || !strings.Contains(pg.Unchecked, "not known now") {
		t.Fatalf("a running game: %+v %v", pg, err)
	}
}

func TestPackPageEntryIdentitySurvivesReordering(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	p := app.Pack{Format: 2, Name: "identity", Game: "1.6.4633 rev1261", Entries: []app.PackEntry{
		{PackageID: "fixture.a", Name: "Same Mod", Folder: "folder one", Bytes: 100},
		{PackageID: "fixture.b", Name: "Same Mod", Folder: "folder two", Bytes: 200},
	}}
	read := func() *view.PackPage {
		t.Helper()
		data, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		e.WriteFile(filepath.Join(e.App.PacksDir(), p.Name, "pack.json"), string(data))
		page, err := view.BuildPackPage(e.App, p.Name)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	before := read()
	if before.Mods[0].Key == "" || before.Mods[0].Key == before.Mods[1].Key {
		t.Fatalf("duplicate display names need distinct record identities: %+v", before.Mods)
	}
	p.Entries[0], p.Entries[1] = p.Entries[1], p.Entries[0]
	after := read()
	if before.Mods[0].Key != after.Mods[1].Key || before.Mods[1].Key != after.Mods[0].Key {
		t.Fatalf("entry identity changed with load order: before=%+v after=%+v", before.Mods, after.Mods)
	}
}

// 16 §2.6: the game versions a pack says it runs on include the one it was built for, also
// when a Mod does not list it, and none whose folders the pack left out.
func TestPackVersionsFollowTheCopies(t *testing.T) {
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5033 rev1153\n")
	old := testkit.Sample("tester.old", "Old16")
	old.Supported = []string{"1.5", "1.6"}
	old.Files["1.5/Defs/x.xml"], old.Files["1.6/Defs/x.xml"] = "<Defs/>", "<Defs/>"
	e.AddWorkshop("2001", old)
	both := testkit.Sample("tester.new", "New17")
	both.Supported = []string{"1.5", "1.6", "1.7"}
	both.Files["1.6/Defs/z.xml"], both.Files["1.7/Defs/z.xml"] = "<Defs/>", "<Defs/>"
	e.AddWorkshop("2002", both)
	e.WriteModsConfig("1.7.5033 rev1153", "ludeon.rimworld", "tester.old", "tester.new")
	e.AddEnv(true)
	e.MustRun("scan")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"pack", "build", "trimmed"}, "1.7"}, // 1.5 and 1.6 folders left out
		{[]string{"pack", "build", "whole", "--keep-versions"}, "1.5–1.7"},
	} {
		e.MustRun(c.args...)
		p, err := e.App.ReadPack(c.args[2])
		if err != nil {
			t.Fatal(err)
		}
		if got := view.PackVersions(e.App, p); got != c.want {
			t.Errorf("%s runs on %q, want %q", c.args[2], got, c.want)
		}
	}
}
