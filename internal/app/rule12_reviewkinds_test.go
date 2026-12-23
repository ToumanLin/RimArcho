package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 12 §3.1: a Mod of the playthrough review has one kind of content: the tag table's first
// (strongest) tag for its Workshop ID, as its top-level tag; for a Mod the table does not know
// the strongest tag its content facts give; else the kind of the category it adds most in;
// else none. The table also answers for a copy only another game has. The game's own is one
// kind of its own. The player's answers about suggestions (hidden, off, shown under a tag of
// theirs) change no kind. Kinds are listed by how many Mods they have, the game's and the
// unknown last; functional Mods are not counted.
func TestRule12ReviewKinds(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	hat := func(n string) string {
		return "<ThingDef><defName>" + n + "</defName><category>Item</category><apparel><layers><li>Overhead</li></layers></apparel></ThingDef>"
	}
	quest := func(n string) string { return "<QuestScriptDef><defName>" + n + "</defName></QuestScriptDef>" }
	defs := func(s string) map[string]string { return map[string]string{"Defs/D.xml": "<Defs>" + s + "</Defs>\n"} }
	e.AddWorkshop("7001", testkit.Mod{PackageID: "tester.table", Name: "Table", Files: defs(hat("Cap1") + hat("Cap2"))})
	e.AddWorkshop("7002", testkit.Mod{PackageID: "tester.rules", Name: "Rules", Files: defs(hat("Cap3") + hat("Cap4") + quest("Q1"))})
	e.AddWorkshop("7003", testkit.Mod{PackageID: "tester.content", Name: "Content", Files: defs(quest("Q2"))})
	e.AddWorkshop("7004", testkit.Mod{PackageID: "tester.none", Name: "None", Files: defs("<KeyBindingDef><defName>K1</defName></KeyBindingDef>")})
	e.AddWorkshop("7005", testkit.Mod{PackageID: "tester.fn", Name: "Fn", Files: defs("<KeyBindingDef><defName>K2</defName></KeyBindingDef>")})
	e.AddWorkshop("7006", testkit.Mod{PackageID: "tester.table2", Name: "Table2", Files: defs(hat("Cap5"))})
	e.WriteFile(filepath.Join(e.Home, "cache", "ember-tags.txt"), "7001:guns,armor,hats\n7006:turrets\n7009:farming,guns\n")
	e.WriteFile(filepath.Join(e.Game, "Data", "Core", "Defs", "K.xml"), "<Defs><ThingDef><defName>Human</defName><race><intelligence>Humanlike</intelligence></race></ThingDef></Defs>\n")
	mods := []string{"ludeon.rimworld", "tester.table", "tester.rules", "tester.content", "tester.none", "tester.fn", "tester.table2"}
	e.WriteModsConfig("1.6.4633 rev1261", mods...)
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	e.WriteSave("Fort.rws", testkit.SaveSpec{Mods: mods, Faction: "Fort", Seed: "alpha", PRV: 1})
	if _, err := e.App.SetFunctional("tester.none", app.MarkNotFunctional); err != nil {
		t.Fatal(err)
	}

	review := func() (*app.SaveReview, map[string]app.ReviewKind) {
		t.Helper()
		l, err := e.App.ListSaves()
		if err != nil {
			t.Fatal(err)
		}
		r, err := e.App.SaveReview(l.Colonies, app.ReviewOpts{Read: true})
		if err != nil {
			t.Fatal(err)
		}
		by := map[string]app.ReviewKind{}
		for _, m := range r.Mods {
			by[m.PackageID] = m.Kind
		}
		return r, by
	}
	want := map[string][2]string{
		"tester.table":    {"weapons", app.ReviewKindTable},
		"tester.table2":   {"weapons", app.ReviewKindTable},
		"tester.rules":    {"apparel", app.ReviewKindRules},
		"tester.content":  {"events", app.ReviewKindContent},
		"tester.none":     {"", ""},
		"ludeon.rimworld": {app.ReviewKindGame, ""},
	}
	check := func(when string) {
		t.Helper()
		_, by := review()
		for pkg, w := range want {
			if k, ok := by[pkg]; !ok || k.ID != w[0] || k.From != w[1] {
				t.Errorf("%s: %s is %+v (reviewed %v), want %v", when, pkg, k, ok, w)
			}
		}
	}
	check("as installed")
	r, _ := review()
	var order []app.ReviewKindCount
	order = append(order, app.ReviewKindCounts(r.Mods)...)
	wantOrder := []app.ReviewKindCount{{ID: "weapons", N: 2}, {ID: "apparel", N: 1}, {ID: "events", N: 1}, {ID: app.ReviewKindGame, N: 1}, {ID: "", N: 1}}
	if len(order) != len(wantOrder) {
		t.Fatalf("kinds %v, want %v", order, wantOrder)
	}
	for i := range order {
		if order[i] != wantOrder[i] {
			t.Errorf("kinds %v, want %v", order, wantOrder)
			break
		}
	}

	e.MustRun("tag", "hide", "tester.table", "guns")
	e.MustRun("tag", "off", "apparel")
	e.MustRun("tag", "map", "weapons", "My arms")
	check("after the player's answers")
}

// 12 §3.1: a copy only another Game Config's game has gets the table's kind too.
func TestRule12ReviewKindOfAnotherGame(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.Home, "cache", "ember-tags.txt"), "7009:farming,guns\n")
	e.AddEnv(false)
	g := e.OtherGame("Other", "1.6.4633 rev1261")
	e.WriteMod(filepath.Join(g, "Mods", "Hats"), testkit.Mod{PackageID: "tester.there", Name: "There", Workshop: "7009", Files: map[string]string{
		"Defs/D.xml": "<Defs><ThingDef><defName>Cap</defName><category>Item</category><apparel><layers><li>Overhead</li></layers></apparel></ThingDef></Defs>\n"}})
	mods := []string{"ludeon.rimworld", "tester.there"}
	data := filepath.Join(e.Root, "OtherData")
	e.WriteFile(filepath.Join(data, "Config", "ModsConfig.xml"), "<ModsConfigData><version>1.6.4633 rev1261</version><activeMods><li>ludeon.rimworld</li><li>tester.there</li></activeMods></ModsConfigData>\n")
	e.MustRun("env", "add", "other", "--game", g, "--user-data", data)
	e.MustRun("env", "use", "other")
	e.MustRun("scan")
	e.MustRun("analyze")
	src := e.WriteSave("Fort.rws", testkit.SaveSpec{Mods: mods, Faction: "Fort", Seed: "alpha", PRV: 1})
	e.Move(src, filepath.Join(data, "Saves", "Fort.rws"))
	e.MustRun("env", "use", "main")
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.App.SaveReview(l.Colonies, app.ReviewOpts{Read: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range r.Mods {
		if m.PackageID == "tester.there" {
			if m.Kind.ID != "food" || m.Kind.From != app.ReviewKindTable {
				t.Errorf("kind %+v, want food from the table", m.Kind)
			}
			return
		}
	}
	t.Fatalf("the other game's Mod is not reviewed: %+v", r.Mods)
}
