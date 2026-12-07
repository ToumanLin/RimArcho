package view_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule162W2LibraryPackSubscribe: in the Mod library a copy with a known Workshop
// translation pack has subscribe translation pack; lang:none lists the Mods that lack the
// language, and their refs together give one list of each Mod's best pack, for one
// subscribe task (16 §2.9, 05 §5.8).
func TestRule162W2LibraryPackSubscribe(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>ChineseSimplified</langFolderName></PlayerPrefs>")
	e.WriteFile(filepath.Join(e.App.Home, "cache", "steamDB.json"), `{"version":1,"database":{
		"1001":{"steamName":"Big Content","packageId":"tester.content"},
		"1004":{"steamName":"Plain","packageId":"tester.plain"},
		"2001":{"steamName":"Big Content Chinese pack","dependencies":{"1001":["Big Content","u"]}},
		"2004":{"steamName":"Plain Chinese pack","dependencies":{"1004":["Plain","u"]}}}}`)
	e.AddWorkshop("1001", testkit.Sample("tester.content", "Big Content"))
	e.AddWorkshop("1004", testkit.Sample("tester.plain", "Plain"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.plain")
	e.AddEnv(false)
	e.MustRun("scan")
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	r, err := lib.Filter(app.LibQuery{Include: []string{"lang:none"}})
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, m := range r.Matches {
		for _, i := range m.Shown {
			if ops := view.CopyOps(lib, m.LibLineage, i, view.LibraryPage); !slices.Contains(ops, view.OpPackSub) {
				t.Errorf("%s: ops %v lack %s", m.Name, ops, view.OpPackSub)
			}
			refs = append(refs, i.Ref)
		}
	}
	if len(refs) != 2 {
		t.Fatalf("lang:none lists %d copies, want 2", len(refs))
	}
	ids, err := view.PackSubscribeIDs(e.App, refs)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"2001", "2004"}) {
		t.Errorf("packs to subscribe %v, want 2001 2004", ids)
	}
}

// TestRule162W2LangCountsInstalledPacks: the library's lang: filter counts installed
// translation packs, so a Mod with a pack shows as lang:pack whether or not a list enables
// the pack (16 §2.9, 05 §5.8).
func TestRule162W2LangCountsInstalledPacks(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	for _, enabled := range []bool{false, true} {
		e := testkit.New(t)
		e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>ChineseSimplified</langFolderName></PlayerPrefs>")
		e.AddWorkshop("1001", testkit.Sample("tester.content", "Big Content"))
		e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content Chinese", LoadAfter: []string{"tester.content"},
			Files: map[string]string{"Languages/ChineseSimplified/Keyed/a.xml": "<LanguageData/>"}})
		e.AddWorkshop("1004", testkit.Sample("tester.plain", "Plain"))
		active := []string{"ludeon.rimworld", "tester.content", "tester.plain"}
		if enabled {
			active = append(active, "tester.content.zh")
		}
		e.WriteModsConfig("1.6.4633 rev1261", active...)
		e.AddEnv(false)
		e.MustRun("scan")
		lib, err := e.App.Library()
		if err != nil {
			t.Fatal(err)
		}
		for v, want := range map[string]string{"lang:pack": "Big Content", "lang:none": "Plain"} {
			r, err := lib.Filter(app.LibQuery{Include: []string{v}})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range r.Matches {
				got = append(got, m.Name)
			}
			if !slices.Equal(got, []string{want}) {
				t.Errorf("pack enabled %v: %s lists %v, want %s", enabled, v, got, want)
			}
		}
	}
}

// TestRule162W2SeparateOnlyWithSibling: do not list as a copy is offered on the Mod library
// page only for a copy with a sibling copy, and only for one copy at a time (16 §2.9).
func TestRule162W2SeparateOnlyWithSibling(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	ws := e.AddWorkshop("5100", testkit.Sample("tester.lock", "Lockable"))
	e.AddWorkshop("5200", testkit.Sample("tester.idle", "Idle"))
	e.CopyTree(ws, filepath.Join(e.Game, "Mods", "Lockable Copy"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lock")
	e.AddEnv(false)
	e.MustRun("scan")
	lib, err := e.App.Library()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range lib.Lineages {
		for _, i := range l.Instances {
			has := slices.Contains(view.CopyOps(lib, l, i, view.LibraryPage), view.OpSeparate)
			if want := l.Name == "Lockable"; has != want {
				t.Errorf("%s (%d copies) %s: separate %v, want %v", l.Name, len(l.Instances), i.Ref, has, want)
			}
		}
	}
	for _, o := range view.OpTable() {
		if o.Code == view.OpSeparate && !o.One {
			t.Errorf("separate is offered for several copies at once")
		}
	}
}

// TestRule162W2LockPreviewNamesLinks: the previews of a move to the lock library and of a
// delete list each game that links to the copy, the link's path, its target and whether it
// is detached or rebuilt; opening a preview writes nothing (16 §2.9, 09 §3).
func TestRule162W2LockPreviewNamesLinks(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := libEnv(t)
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	cp := libRow(t, libPage(t, e, ""), "Lockable").Insts[1]
	target := filepath.Join(e.Game, "Mods", "Lockable Copy")
	var links []string
	for _, name := range []string{"IncomingOne", "IncomingTwo"} {
		game := e.OtherGame(name, "1.5.4409 rev1118")
		e.MustRun("env", "add", name, "--game", game)
		path := filepath.Join(game, "Mods", "_Archo_env_"+cp.ID)
		e.Junction(path, target)
		links = append(links, path)
	}
	before, err := e.App.Store.ManagedLinks()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ kind, action string }{{view.LibMove, "detach and reattach"}, {view.LibTrash, "detach link"}} {
		pv, err := view.LibPreview(e.App, c.kind, []string{cp.Ref})
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(pv.Lines, "\n")
		// (the temp folder is spelt long or short (8.3): compare from the game folder on)
		for _, l := range links {
			game := filepath.Base(filepath.Dir(filepath.Dir(l)))
			if !strings.Contains(text, game+": ") || !strings.Contains(text, filepath.Join(game, "Mods", filepath.Base(l))+" -> ") {
				t.Errorf("%s preview lacks the game or link %s:\n%s", c.kind, l, text)
			}
		}
		if !strings.Contains(text, filepath.Join("RimWorld", "Mods", "Lockable Copy")) || strings.Count(text, c.action) < 2 {
			t.Errorf("%s preview lacks the target or %q per link:\n%s", c.kind, c.action, text)
		}
	}
	// an unsubscribe of the Workshop copy another game links to
	ws := libRow(t, libPage(t, e, ""), "Lockable").Insts[0]
	wsLink := filepath.Join(filepath.Dir(links[0]), "_Archo_env_"+ws.ID)
	e.Junction(wsLink, filepath.Join(e.Workshop, "5100"))
	links = append(links, wsLink)
	pv, err := view.LibPreview(e.App, view.LibUnsub, []string{ws.Ref})
	if err != nil {
		t.Fatal(err)
	}
	if text := strings.Join(pv.Lines, "\n"); !strings.Contains(text, filepath.Join("IncomingOne", "Mods", filepath.Base(wsLink))+" -> ") || !strings.Contains(text, "detach link") {
		t.Errorf("unsubscribe preview lacks the incoming link:\n%s", text)
	}
	after, err := e.App.Store.ManagedLinks()
	if err != nil || len(after) != len(before) {
		t.Errorf("a preview wrote link records: %d → %d %v", len(before), len(after), err)
	}
	for _, l := range links {
		if !source.IsLink(l) {
			t.Errorf("a preview detached %s", l)
		}
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("a preview moved the copy: %v", err)
	}
}
