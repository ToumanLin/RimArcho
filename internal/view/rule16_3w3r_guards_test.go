package view

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// Prune wave 3 guards for 16 §3 (interaction rules) that no older test pinned.

// 16 §3.5: the command panel finds a command by its English alias too, whatever the
// interface language (view.CommandEntries).
func TestRule1635w3rPaletteEnglishAlias(t *testing.T) {
	SetLang("zh")
	defer SetLang("en")
	r := PalRank("preview the sort", CommandEntries())
	if len(r) == 0 || r[0].Kind != PalCommand || r[0].ID != "preview-sort" {
		t.Fatalf("zh: \"preview the sort\" ranks %+v first, want the command preview-sort", r)
	}
}

// 16 §3.7: source: takes a directory role (official, workshop, local, steamcmd, locked,
// other) or a custom directory's alias; local takes every game's local-<game> directory.
func TestRule1637w3rSourceRoles(t *testing.T) {
	ws, cmd := &Item{Kind: "workshop"}, &Item{Kind: "local", SteamCMD: true}
	alias := &Item{Kind: "local", Sources: []string{"local-main", "MyMods"}}
	for _, c := range []struct {
		v    string
		it   *Item
		want bool
	}{
		{"workshop", ws, true}, {"local", ws, false}, {"steamcmd", ws, false},
		{"steamcmd", cmd, true},
		{"mymods", alias, true}, {"local", alias, true}, {"other", alias, false},
	} {
		if got := sourceMatch(c.v, c.it); got != c.want {
			t.Errorf("source:%s on %+v: %v, want %v", c.v, *c.it, got, c.want)
		}
	}
}

// 16 §3.8: tag candidates list the tags every selected Mod has before those only some have,
// even when the partial one is used more.
func TestRule1638w3rTagCandidatesAllBeforeSome(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("6100", testkit.Sample("tester.a", "Alpha"))
	e.AddWorkshop("6200", testkit.Sample("tester.b", "Beta"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("tag", "add", "pkg:tester.a", "arts", "zoo")
	e.MustRun("tag", "add", "pkg:tester.b", "arts")
	var got []string
	for _, c := range TagCandidates(e.App, "main", [][]string{{"zoo", "arts"}, {"zoo"}}) {
		got = append(got, c.Tag)
	}
	if len(got) < 2 || got[0] != "zoo" || got[1] != "arts" {
		t.Fatalf("candidates %v: want zoo (on every selected Mod) before arts (on some, used more)", got)
	}
}

// 16 §3.5: in the command panel equal matches of one kind rank the shorter name first.
func TestRule1635w3rPaletteShorterNameFirst(t *testing.T) {
	all := []PalEntry{{Kind: PalMod, ID: "b", Name: "Alpha Extended"}, {Kind: PalMod, ID: "a", Name: "Alpha"}}
	r := PalRankPage("alpha", "", all)
	if len(r) != 2 || r[0].ID != "a" {
		t.Fatalf("alpha: %+v, want the shorter name Alpha first", r)
	}
}
