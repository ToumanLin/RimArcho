package view_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Settings › ignored warnings says an ignore rule in Can it run's words, its Mods by name
// (16 §2.14): never the stored decl:… key, which is only the row's hover and the CLI's key
// line. Two rules of one kind differ by their Mods; a Mod no longer installed says so, by
// the name last seen or as "a Mod that is not installed", never by its id. Not parallel:
// it switches the interface language.
func TestIgnoredRulesSayWhatTheyStop(t *testing.T) {
	view.SetLang("en")
	t.Cleanup(func() { view.SetLang("en") })
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	long := "Storage Gamma Rebalanced Furniture Expansion Continued and Extended"
	for _, m := range []testkit.Mod{
		{PackageID: "tester.alpha", Name: "Storage Alpha"}, {PackageID: "tester.beta", Name: "Storage Beta"},
		{PackageID: "tester.gamma", Name: long}, {PackageID: "tester.leaving", Name: "Leaving Mod"},
	} {
		m.Author = "Tester"
		e.WriteMod(filepath.Join(mods, m.Name), m)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.alpha", "tester.beta", "tester.gamma", "tester.leaving")
	e.AddEnv(false)
	e.MustRun("scan")
	for _, ref := range []string{
		"decl:tester.alpha:loadafter:tester.beta",               // A after B
		"decl:tester.gamma:loadbefore:tester.alpha",             // loadBefore: alpha after gamma
		"decl:tester.leaving:loadafter:tester.alpha",            // its owner is removed below
		"decl:tester.beta:loadafter:ferny.progressionfurniture", // a target never installed
		"official:tester.beta",
	} {
		e.MustRun("rule", "add", "ignore", ref)
	}
	if err := os.RemoveAll(filepath.Join(mods, "Leaving Mod")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	rows := func() map[string]view.SettingItem {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]view.SettingItem{}
		for _, it := range view.IgnoredGroup(e.App, st).Items[1:] {
			out[it.Value] = it
			if it.Label != view.T("load-order rule") || strings.Contains(it.Value, "decl:") || strings.Contains(it.Value, "tester.") || strings.Contains(it.Value, "ferny") {
				t.Errorf("row %q | %q", it.Label, it.Value)
			}
			if !strings.HasPrefix(it.Hover, "decl:") && !strings.HasPrefix(it.Hover, "official:") {
				t.Errorf("row %q: hover %q is not its key", it.Value, it.Hover)
			}
		}
		return out
	}
	got := rows()
	for want, emph := range map[string]string{
		"Storage Alpha should load after Storage Beta":                "Storage Beta",
		"Storage Alpha should load after " + long:                     long,
		"Leaving Mod (not installed) should load after Storage Alpha": "Leaving Mod",
		"Storage Beta should load after a Mod that is not installed":  "Storage Beta",
		"Storage Beta should load after Core and the DLCs":            "Storage Beta",
	} {
		it, ok := got[want]
		if !ok {
			t.Errorf("no row %q in %v", want, keys(got))
			continue
		}
		if !strings.Contains(strings.Join(it.Emph, "|"), emph) {
			t.Errorf("row %q: names set apart %q", want, it.Emph)
		}
	}
	// the CLI and an agent: the same words in English, the key on its own line
	out := e.MustRun("problems", "ignored")
	if !strings.Contains(out, "was: Leaving Mod (not installed) should load after Storage Alpha") || !strings.Contains(out, "key: decl:") {
		t.Fatalf("problems ignored:\n%s", out)
	}
	view.SetLang("zh")
	got = rows()
	for _, want := range []string{"Storage Alpha 应该排在 Storage Beta 之后", "Leaving Mod（未安装） 应该排在 Storage Alpha 之后", "Storage Beta 应该排在 一个未安装的 Mod 之后", "Storage Beta 应该排在 Core 和 DLC 之后"} {
		if _, ok := got[want]; !ok {
			t.Errorf("zh: no row %q in %v", want, keys(got))
		}
	}
}

func keys(m map[string]view.SettingItem) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
