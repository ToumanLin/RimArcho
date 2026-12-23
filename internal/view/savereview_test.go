package view_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/autotag"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func TestReviewPageOf(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteSave("Fort.rws", testkit.SaveSpec{Faction: "Fort", Seed: "alpha", PRV: 1, Ticks: 12 * 60000})
	l, err := e.App.ListSaves()
	if err != nil || len(l.Colonies) != 1 {
		t.Fatalf("colonies: %+v, %v", l, err)
	}
	if _, err := e.App.SaveFacts(l.Colonies[0].Latest(), true); err != nil {
		t.Fatal(err)
	}
	l, err = e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	r := &app.SaveReview{Colonies: 1, Saves: 1, Done: 3, Total: 7, Mods: []app.ReviewMod{
		{Name: "Quests and buildings", PackageID: "tester.mixed", Library: "mixed-copy", Colonies: 1, Saves: 1, Adds: 8, Seen: 5,
			Cats: []app.ReviewCat{
				{Key: "quests", Adds: 2, Seen: 1, Under: true, NotSeen: []string{"Quest B"}},
				{Key: "buildings", Adds: 6, Seen: 4, NotSeen: []string{"Bench", "Lamp"}},
			}},
		{Name: "Buildings", PackageID: "tester.buildings", Library: "building-copy", Colonies: 1, Saves: 1, Adds: 3,
			Cats: []app.ReviewCat{{Key: "buildings", Adds: 3, NotSeen: []string{"Wall", "Door", "Table"}}}},
		{Name: "Menus", PackageID: "tester.menus", Library: "menu-copy", Functional: true},
	}}
	tags := []string{"Adventure", "Favourites"}
	p := view.ReviewPageOf(r, l.Colonies, l.Colonies[0].Key, map[string][]string{"mixed-copy": tags})
	if p.Done != 3 || p.Total != 7 || p.Colony != l.Colonies[0].Key || len(p.Colonies) != 1 || p.Colonies[0].Key != p.Colony ||
		p.Colonies[0].Name != "Fort" || p.Colonies[0].Line != "Day 12, 1 save" || p.All != "1 colony, 1 save" {
		t.Fatalf("colony cards: %+v", p)
	}
	if len(p.Groups) != 2 || p.Groups[0].Key != "meet" || p.Groups[1].Key != "rest" ||
		len(p.Groups[0].Mods) != 1 || len(p.Groups[1].Mods) != 1 {
		t.Fatalf("map groups: %+v", p.Groups)
	}
	m := p.Groups[0].Mods[0]
	if m.PackageID != "tester.mixed" || m.Size != 2 || m.Part != 1 || m.Adds != 8 || m.Seen != 5 ||
		m.Sum != "5 of 8 seen" || m.Where != "1 colony, 1 save" || m.Tip != "Quests 1/2" || m.Main != "Buildings" ||
		!reflect.DeepEqual(m.Tags, tags) {
		t.Errorf("mixed Mod: %+v", m)
	}
	if len(m.Cats) != 2 || m.Cats[0].Label != "Buildings" || m.Cats[1].Label != "Quests" ||
		!m.Cats[1].Under || !reflect.DeepEqual(m.Cats[1].Names, []string{"Quest B"}) {
		t.Errorf("categories by amount added: %+v", m.Cats)
	}
	b := p.Groups[1].Mods[0]
	if b.PackageID != "tester.buildings" || b.Size != 3 || b.Part != 0 || b.Tip != "0 of 3 seen" {
		t.Errorf("buildings Mod: %+v", b)
	}
	if !strings.HasPrefix(p.Foot, "1 interface, performance or fix mod") || strings.Contains(p.Foot, "Menus") {
		t.Errorf("functional count: %q", p.Foot)
	}
	if empty := view.ReviewPageOf(&app.SaveReview{}, nil, "", nil); len(empty.Groups) != 0 || empty.Foot != "" || len(empty.Colonies) != 0 {
		t.Errorf("empty review: %+v", empty)
	}
}

// 16 §2.11 By kind of content: the page carries the groups in the order shown, named as the
// suggested tags are, with the game's own and Other last, and for each Mod's hover how its
// kind was found: its AI tag, or automatically and from what. Functional Mods have no group.
func TestRule16ReviewKindsOnPage(t *testing.T) {
	cat := []app.ReviewCat{{Key: "buildings", Adds: 1}}
	r := &app.SaveReview{Mods: []app.ReviewMod{
		{Name: "None", Library: "none", Adds: 1, Cats: cat},
		{Name: "Core", Library: "core", Adds: 1, Cats: cat, Kind: app.ReviewKind{ID: app.ReviewKindGame}},
		{Name: "Quests", Library: "content", Adds: 1, Cats: cat, Kind: app.ReviewKind{ID: "events", From: app.ReviewKindContent, Cat: "quests"}},
		{Name: "Guns", Library: "table", Adds: 1, Cats: cat, Kind: app.ReviewKind{ID: "weapons", From: app.ReviewKindTable, Why: autotag.Why{From: "ember"}}},
		{Name: "Bows", Library: "rules", Adds: 1, Cats: cat, Kind: app.ReviewKind{ID: "weapons", From: app.ReviewKindRules, Why: autotag.Why{From: "defs", N: 3, Kinds: []string{"ThingDef"}}}},
		{Name: "Menus", Library: "menus", Functional: true, Kind: app.ReviewKind{ID: "ui", From: app.ReviewKindTable}},
	}}
	p := view.ReviewPageOf(r, nil, "*", nil)
	want := []view.ReviewKindView{{Key: "weapons", Label: "Weapons & combat"}, {Key: "events", Label: "Events & quests"}, {Key: app.ReviewKindGame, Label: "Core and DLC"}, {Key: "", Label: "Other"}}
	if !reflect.DeepEqual(p.Kinds, want) {
		t.Errorf("kinds %+v, want %+v", p.Kinds, want)
	}
	why := map[string]string{"none": "", "core": "", "content": "Kind: automatic (most content: Quests)", "table": "Kind: from its AI tag", "rules": "Kind: automatic (3 Defs: ThingDef)"}
	for _, g := range p.Groups {
		for _, m := range g.Mods {
			if w, ok := why[m.Library]; !ok || m.KindWhy != w {
				t.Errorf("%s: %q, want %q", m.Library, m.KindWhy, w)
			}
			delete(why, m.Library)
		}
	}
	if len(why) > 0 {
		t.Errorf("not on the map: %v", why)
	}
}
