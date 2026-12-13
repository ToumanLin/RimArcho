package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16EnableUnloadableSaysWhy: enabling a Mod the game cannot load is refused with why
// and what to do, in the player's language (16 §1 rule 4, 07 §2.1): space, a double-click
// and a drop or "Enable at…" alike, one Mod or several; a batch enables the others and names
// the cause of what it left out. The row carries the same cause and step for its status
// popover and details. 1.1.11 player report: freshly subscribed Workshop Mods Steam's manifest
// did not list yet were dimmed, and enabling one moved nothing and said, on a Chinese
// window, "cannot enable …: residue: the workshop folder is no longer subscribed" in English;
// the player read it as no reaction at all.
func TestRule16EnableUnloadableSaysWhy(t *testing.T) {
	defer SetLang("en")
	for _, lang := range []string{"en", "zh"} {
		SetLang(lang)
		tc := struct{ lang, refused, steamWhy, goneWhy, rescan string }{lang,
			strings.SplitN(T("Can't enable %s: %s"), "%s", 2)[0], T("Not in Steam's subscription list"), T("No longer subscribed"), strings.ToLower(T("Rescan"))}
		if lang != "en" && (tc.refused == "cannot enable " || tc.steamWhy == "Not in Steam's subscription list" || tc.rescan == "rescan") {
			t.Fatalf("%s: the words are not translated: %+v", lang, tc)
		}
		e := testkit.New(t)
		e.AddWorkshop("4101", testkit.Mod{PackageID: "tester.hunt", Name: "Hunt for Me"})
		e.AddWorkshop("4102", testkit.Mod{PackageID: "tester.kill", Name: "Kill for Me"})
		e.AddWorkshop("4103", testkit.Mod{PackageID: "tester.field", Name: "RimField"})
		e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
		e.AddEnv(false)
		e.MustRun("scan")
		e.DropFromDetails("4101") // installed, not in Steam's subscription list; no Steam to ask
		e.Unsubscribe("4102")     // not in the manifest at all
		e.MustRun("scan")
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		id := func(pkg string) string {
			for _, m := range st.Ix.Mods {
				if m.PackageID == pkg {
					return m.ID
				}
			}
			t.Fatalf("%s: no %s", tc.lang, pkg)
			return ""
		}
		hunt, kill, field := id("tester.hunt"), id("tester.kill"), id("tester.field")

		// the rows: dimmed, with the cause and the step
		for _, c := range []struct{ id, why string }{{hunt, tc.steamWhy}, {kill, tc.goneWhy}} {
			it := ModItem(st, st.Ix.ByID[c.id])
			if !it.Dim || it.Why != c.why || !strings.Contains(it.Next, tc.rescan) || it.Cause == "" {
				t.Errorf("%s: row %s: %+v", tc.lang, it.Name, it)
			}
		}
		if it := ModItem(st, st.Ix.ByID[field]); it.Dim || it.Why != "" || it.Next != "" {
			t.Errorf("%s: a loadable row says why not: %+v", tc.lang, it)
		}

		// space or a double-click, and a drop or "Enable at…": refused, in words
		for name, do := range map[string]func(Object) error{
			"toggle": func(o Object) error { _, err := Toggle(e.App, Inactive, o); return err },
			"place":  func(o Object) error { _, err := Place(e.App, Inactive, o, 1); return err },
		} {
			for _, c := range []struct{ id, why string }{{hunt, tc.steamWhy}, {kill, tc.goneWhy}} {
				err := do(ObjectOf(st, []string{c.id}))
				if err == nil {
					t.Fatalf("%s %s: enabled a Mod the game cannot load", tc.lang, name)
				}
				msg := Humanize(st, err.Error())
				if !strings.HasPrefix(msg, tc.refused) || !strings.Contains(msg, Fragment(c.why)) || !strings.Contains(msg, tc.rescan) {
					t.Errorf("%s %s: %q", tc.lang, name, msg)
				}
				if tc.lang == "zh" && strings.ContainsAny(strings.ReplaceAll(strings.ReplaceAll(msg, st.Ix.ByID[c.id].DisplayName(), ""), "Steam", ""), "abcdefghijklmnopqrstuvwxyz") {
					t.Errorf("%s %s: English left in %q", tc.lang, name, msg)
				}
			}
		}
		if st2, _ := e.App.Loadout(); st2.Position(hunt) > 0 || st2.Position(kill) > 0 {
			t.Fatalf("%s: a refused Mod is in the list", tc.lang)
		}

		// several at once: the loadable one is enabled, the line names the cause of the rest
		r, err := Toggle(e.App, Inactive, ObjectOf(st, []string{field, hunt}))
		if err != nil {
			t.Fatalf("%s: batch: %v", tc.lang, err)
		}
		if !strings.Contains(r.Text, Fragment(tc.steamWhy)) || strings.Contains(r.Text, "residue") {
			t.Errorf("%s: batch line %q", tc.lang, r.Text)
		}
		if st2, _ := e.App.Loadout(); st2.Position(field) == 0 {
			t.Errorf("%s: the batch left the loadable Mod out", tc.lang)
		}

		// the CLI and MCP (English) say the step too
		if out, code := e.Run("enable", st.Ix.Ref(kill)); code == 0 || !strings.Contains(out, "archo scan") {
			t.Errorf("%s: CLI refusal %d %q", tc.lang, code, out)
		}
	}

	// every cause has a step, except none
	SetLang("en")
	for cause, m := range map[string]*store.Mod{
		"gone":         {Status: identity.Tombstone},
		"renamed":      {Status: identity.Live, Unloadable: "about-disabled"},
		"unsubscribed": {Status: identity.Live, Residue: true},
		"unconfirmed":  {Status: identity.Live, Residue: true, ResidueUnconfirmed: true},
	} {
		if UnloadableNext(nil, m) == "" {
			t.Errorf("%s: no step", cause)
		}
	}
	if UnloadableNext(nil, &store.Mod{Status: identity.Live}) != "" || EnableRefusal(nil, &store.Mod{Status: identity.Live}) != "" {
		t.Error("a loadable Mod has a step or a refusal")
	}
}
