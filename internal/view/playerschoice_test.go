package view_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// stopKinds are the actions with which the player stops an item (16 §2.4 "Ignore and dismiss").
var stopKinds = []string{view.ActIgnore, view.ActDismiss, view.ActUndismiss, view.ActVersionMute, view.ActIgnoreRule,
	view.ActDismissConflict, view.ActKeepOutside, view.ActAnswer, view.ActForgetRefused}

// requireChoice fails for a warning or error of Can it run the player cannot stop: every one
// has an ignore or a dismiss (or settles itself), whatever the last run showed, also one the
// corpus made a hint of (the folded weaker order preferences, 1.1.11 V3 Bug 13). The run's
// errors (StatusLog) are the game log's. It returns the kinds it checked.
func requireChoice(t *testing.T, n *view.Needs) map[string]bool {
	t.Helper()
	seen := map[string]bool{}
	for i := range n.Items {
		it := &n.Items[i]
		corpus := it.Status == view.StatusHint && it.Evidence != nil && it.Evidence.Kind == view.EvCorpus
		if it.Status != view.StatusErr && it.Status != view.StatusWarn && !corpus || it.Into != "" {
			continue
		}
		kind := it.Kind
		if kind == "" {
			kind = it.Title
		}
		seen[kind] = true
		if !slices.ContainsFunc(it.Actions, func(a view.Action) bool { return slices.Contains(stopKinds, a.Kind) }) {
			var ks []string
			for _, a := range it.Actions {
				ks = append(ks, a.Kind)
			}
			t.Errorf("%s %q: no ignore or dismiss (actions %v)", kind, it.Text, ks)
		}
	}
	return seen
}

// Every warning and error of Can it run can be stopped by the player (16 §2.4; the
// maintainer, 2026-12-04: respect the player's will): one synthetic home stages as many kinds as one list
// can hold at once, with the last run's log, and each of them has I. Then a dismiss: the
// item leaves the count and moves under worth knowing with "Show it again", and shows again.
func TestEveryWarningCanBeStopped(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	about := func(pkg, name, extra string, versions ...string) string {
		if len(versions) == 0 {
			versions = []string{"1.6"}
		}
		return fmt.Sprintf("<ModMetaData><packageId>%s</packageId><name>%s</name><author>Tester</author><supportedVersions><li>%s</li></supportedVersions>%s</ModMetaData>",
			pkg, name, strings.Join(versions, "</li><li>"), extra)
	}
	mod := func(dir, pkg, name, extra string, files map[string]string, versions ...string) {
		if files == nil {
			files = map[string]string{}
		}
		files["About/About.xml"] = about(pkg, name, extra, versions...)
		e.WriteMod(filepath.Join(mods, dir), testkit.Mod{PackageID: pkg, Name: name, Author: "Tester", Files: files})
	}
	mod("Lib", "tester.lib", "Lib", "", map[string]string{"Defs/Lib.xml": "<Defs><ThingDef><defName>Lib_Station</defName></ThingDef></Defs>\n"})
	mod("Off", "tester.off", "Off", "", map[string]string{"Defs/Off.xml": "<Defs><ThingDef><defName>Off_Thing</defName></ThingDef></Defs>\n"})
	mod("Needy", "tester.needy", "Needy", "<modDependencies><li><packageId>tester.absent</packageId><displayName>Absent</displayName></li><li><packageId>tester.off</packageId><displayName>Off</displayName></li></modDependencies>", nil)
	mod("Hater", "tester.hater", "Hater", "<incompatibleWith><li>tester.lib</li></incompatibleWith>", nil)
	mod("Zed", "tester.zed", "Zed", "", nil)
	mod("Late", "tester.late", "Late", "<modDependencies><li><packageId>tester.zed</packageId><displayName>Zed</displayName></li></modDependencies>", nil)
	mod("Patcher", "tester.patcher", "Patcher", "", map[string]string{"Patches/P.xml": "<Patch>\n  <Operation Class=\"PatchOperationAdd\">\n    <xpath>Defs/ThingDef[defName=\"Off_Thing\"]</xpath>\n    <value><x/></value>\n  </Operation>\n</Patch>\n"})
	deco := filepath.Join(mods, "Deco", "1.6", "Patches", "LibPatch.xml")
	mod("Deco", "tester.deco", "Deco", "", map[string]string{"1.6/Patches/LibPatch.xml": "<Patch>\n  <Operation Class=\"PatchOperationFindMod\">\n    <mods><li>Lib</li></mods>\n    <match Class=\"PatchOperationAdd\">\n" +
		"      <xpath>Defs/ThingDef[defName=\"Lib_Station\"]/comps/li[@Class=\"CompProperties_Styling\"]/styles</xpath>\n      <value><li>x</li></value>\n    </match>\n  </Operation>\n</Patch>\n"})
	mod("Kid", "tester.kid", "Kid", "", map[string]string{"Defs/Kid.xml": "<Defs><ThingDef ParentName=\"NoSuchBase\"><defName>Kid_Thing</defName></ThingDef></Defs>\n"})
	mod("Old", "tester.old", "Old", "", nil, "1.5")
	e.AddWorkshop("3000000501", testkit.Mod{PackageID: "tester.bad", Name: "Bad"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.lib", "tester.needy", "tester.hater", "tester.late", "tester.zed",
		"tester.patcher", "tester.deco", "tester.kid", "tester.old", "tester.bad", "tester.ghost")
	os.Chtimes(e.ModsConfig, e.Now().Add(-time.Hour), e.Now().Add(-time.Hour))
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.Home, app.KnownBadFile), `{"entries":[{"workshop":"3000000501","reason":"steals saves","source":"manual"}]}`)
	e.MustRun("scan")
	e.MustRun("plan", "versions", "default", "1.4-1.5")
	if _, err := e.App.EnsureAnalysis(nil); err != nil {
		t.Fatal(err)
	}
	e.RecordLaunch(e.Now().Add(-30 * time.Minute))
	logPath := filepath.Join(e.UserData, "Player.log")
	e.WriteFile(logPath, fmt.Sprintf("Mono path[0] = 'x'\nRimWorld 1.6.4633 rev1261\n\n"+
		"[Deco] Patch operation Verse.PatchOperationFindMod(Lib) failed\nfile: %s\n\n", deco))
	os.Chtimes(logPath, e.Now(), e.Now())
	e.App.LazyLog, e.App.LogCacheOnly = false, false

	n := needsOf(t, e)
	seen := requireChoice(t, n)
	var missing []string
	for _, k := range []string{"dep.missing", "dep.inactive", "incompat.active", "order.violated", "entry.missing", "patch.no-match",
		"def.parent-missing", "version.unsupported", "security.known-bad"} {
		if !seen[k] {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		var got []string
		for k := range seen {
			got = append(got, k)
		}
		sort.Strings(got)
		t.Fatalf("not staged: %v (got %v)", missing, got)
	}

	// dismiss the list's game-version item (no problem behind it), then show it again
	find := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			if strings.Contains(n.Items[i].Text, "allows 1.4–1.5") {
				return &n.Items[i]
			}
		}
		return nil
	}
	it := find(n)
	if it == nil || !it.Counted {
		t.Fatalf("no game-version item: %+v", it)
	}
	count := n.Count
	var dismiss view.Action
	for _, a := range it.Actions {
		if a.Kind == view.ActDismiss {
			dismiss = a
		}
	}
	if dismiss.Key != "I" || len(dismiss.Refs) != 1 || !strings.HasPrefix(dismiss.Refs[0], "need:") {
		t.Fatalf("dismiss: %+v", dismiss)
	}
	if _, err := view.Do(e.App, dismiss, 0); err != nil {
		t.Fatal(err)
	}
	n = needsOf(t, e)
	it = find(n)
	if it == nil || !it.Dismissed || it.Counted || it.Section != view.SectionHint || n.Count != count-1 {
		t.Fatalf("dismissed item (count %d → %d): %+v", count, n.Count, it)
	}
	var again view.Action
	for _, a := range it.Actions {
		if a.Kind == view.ActUndismiss {
			again = a
		}
	}
	if _, err := view.Do(e.App, again, 0); err != nil {
		t.Fatal(err)
	}
	if n = needsOf(t, e); find(n) == nil || find(n).Dismissed || n.Count != count {
		t.Fatalf("shown again: count %d, %+v", n.Count, find(n))
	}
}

// checkedNeeds is view.BuildNeeds with requireChoice: every Can it run the view tests build is
// checked for warnings the player cannot stop.
func checkedNeeds(t *testing.T, a *app.App, st *app.LoadoutState, ps *app.ProblemSet) *view.Needs {
	t.Helper()
	n := view.BuildNeeds(a, st, ps)
	requireChoice(t, n)
	return n
}

// Settings › ignored warnings (16 §2.14): what the player ignored or hid on Can it run, and a
// muted version reminder, are listed with when; restore brings one back on Can it run at once,
// restore all the rest, through the commands the rows run (view.SettingCommand allows them).
func TestIgnoredWarningsCanBeRestored(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Needy"), testkit.Mod{PackageID: "tester.needy", Name: "Needy", Author: "Tester", Deps: []string{"tester.absent"}})
	e.WriteMod(filepath.Join(mods, "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old", Author: "Tester", Supported: []string{"1.5"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.needy", "tester.old")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "versions", "default", "1.4-1.5")
	item := func(n *view.Needs, kind, text string) *view.Need {
		for i := range n.Items {
			if n.Items[i].Kind == kind && strings.Contains(n.Items[i].Text, text) && !n.Items[i].Dismissed {
				return &n.Items[i]
			}
		}
		return nil
	}
	stop := func(it *view.Need) {
		t.Helper()
		for _, a := range it.Actions {
			if a.Kind == view.ActIgnore || a.Kind == view.ActDismiss {
				if a.Confirm != "" || a.Warn != "" {
					t.Fatalf("%q asks first: %+v", it.Text, a)
				}
				if _, err := view.Do(e.App, a, 0); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("%q: no ignore or dismiss", it.Text)
	}
	n := needsOf(t, e)
	dep, ver := item(n, "dep.missing", "tester.absent"), item(n, "", "allows 1.4–1.5")
	if dep == nil || ver == nil {
		t.Fatalf("items %+v", n.Items)
	}
	stop(dep)
	stop(ver)
	if err := e.App.SetVersionMute([]string{"pkg:tester.old"}, "1.6", true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Store.AddRule(store.Shared, &store.UserRule{Kind: "ignore", Target: "decl:old:loadafter:tester.x", Created: time.Now()}); err != nil {
		t.Fatal(err)
	}
	n = needsOf(t, e)
	if item(n, "dep.missing", "tester.absent") != nil || item(n, "", "allows 1.4–1.5") != nil {
		t.Fatal("still on Can it run after ignore and hide")
	}
	group := func() view.SettingGroup {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		return view.IgnoredGroup(e.App, st)
	}
	g := group()
	// the window's Settings page builds it with no state: the words still name Mods, not tokens
	for _, it := range view.IgnoredGroup(e.App, nil).Items {
		if strings.Contains(it.Value, "@{") {
			t.Errorf("token in %q", it.Value)
		}
	}
	rows := map[string]view.SettingItem{}
	for _, it := range g.Items[1:] {
		rows[it.Label+" | "+it.Value] = it
	}
	if len(g.Items) != 5 || g.Items[0].Actions[0].Argv[2] != "--all" || len(rows) != 4 {
		t.Fatalf("list: %+v", g.Items)
	}
	var depRow view.SettingItem
	for k, it := range rows {
		switch {
		case strings.HasPrefix(k, "Needy | ") && strings.Contains(k, "tester.absent"):
			depRow = it
		case strings.HasPrefix(k, "Diagnostics item | ") && strings.Contains(k, "allows 1.4–1.5"):
		case k == "Old | Does not list 1.6 as supported":
		case k == "Load-order rule | a Mod that is not installed should load after a Mod that is not installed" && it.Hover == "decl:old:loadafter:tester.x":
		default:
			t.Errorf("row %q", k)
		}
		if !strings.Contains(it.ValueNote, "Ignored ") {
			t.Errorf("row %q: no time (%q)", k, it.ValueNote)
		}
	}
	run := func(argv []string) {
		t.Helper()
		if err := view.SettingCommand(argv); err != nil {
			t.Fatal(err)
		}
		e.MustRun(argv...)
	}
	if out := e.MustRun("problems", "--ignored"); !strings.Contains(out, "dep.missing") || !strings.Contains(out, "also-ignored") {
		t.Fatalf("problems --ignored does not lead to the rest:\n%s", out)
	}
	// the CLI list says what each was in words, Mods by name
	if out := e.MustRun("problems", "ignored"); strings.Contains(out, "@{") || !strings.Contains(out, "Needy requires tester.absent") ||
		!strings.Contains(out, "allows 1.4–1.5") || !strings.Contains(out, "mod: Old") || !strings.Contains(out, "decl:old:loadafter:tester.x") {
		t.Fatalf("problems ignored:\n%s", out)
	}
	// the row has Can it run's title, which follows the interface language (a claim does not)
	if depRow.Value != "Missing dependency: tester.absent" {
		t.Errorf("dependency row %q", depRow.Value)
	}
	// an id the list does not hold, or a bad one, restores nothing, not even the good ones
	before := len(g.Items)
	depID := depRow.Actions[0].Argv[2]
	for _, bad := range [][]string{{"d:0123456789abcdef"}, {"v:1.6:tester.none"}, {"i:abc"}, {"r:999"}, {depID, "d:0123456789abcdef"}} {
		if out, code := e.Run(append([]string{"problems", "unignore"}, bad...)...); code == 0 {
			t.Errorf("unignore %v succeeded:\n%s", bad, out)
		}
		if got := len(group().Items); got != before {
			t.Fatalf("unignore %v changed the list: %d → %d", bad, before, got)
		}
	}
	run(depRow.Actions[0].Argv)
	if n = needsOf(t, e); item(n, "dep.missing", "tester.absent") == nil || item(n, "", "allows 1.4–1.5") != nil {
		t.Fatal("restore did not bring back just the dependency")
	}
	run(group().Items[0].Actions[0].Argv)
	if n = needsOf(t, e); item(n, "", "allows 1.4–1.5") == nil || len(group().Items) != 0 {
		t.Fatalf("restore all: %+v", group())
	}
	if rules, _ := e.App.Store.Rules(store.Shared); len(rules) != 0 {
		t.Fatalf("ignore rule left: %+v", rules)
	}
	if muted, _ := e.App.Store.VersionMutes("1.6"); len(muted) != 0 {
		t.Fatalf("version mute left: %v", muted)
	}
}

// Switching the interface language keeps what was dismissed dismissed, and the list holds one
// entry for it (16 §2.4: a dismissal is kept by what the item is about, not its words). Not
// parallel: the language is the process's.
func TestDismissSurvivesLanguageSwitch(t *testing.T) {
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old", Author: "Tester", Supported: []string{"1.6"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.old")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "versions", "default", "1.4-1.5")
	defer view.SetLang("en")
	version := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			for _, a := range n.Items[i].Actions {
				if a.Kind == view.ActAddVersion {
					return &n.Items[i]
				}
			}
		}
		t.Fatalf("no game-version item: %+v", n.Items)
		return nil
	}
	it := version(needsOf(t, e))
	for _, a := range it.Actions {
		if a.Kind == view.ActDismiss {
			if _, err := view.Do(e.App, a, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	view.SetLang("zh")
	if it := version(needsOf(t, e)); !it.Dismissed {
		t.Fatalf("shown again after the language changed: %q", it.Text)
	}
	if es, err := e.App.Ignored(); err != nil || len(es) != 1 {
		t.Fatalf("ignored list: %+v %v", es, err)
	}
}

// A hidden item is said in the current language, not the one it was hidden in: Settings ›
// ignored warnings in the window, and in English in `archo problems ignored` (16 §2.14). An
// item hidden before its wording was kept (text only) is found again from that text. Not
// parallel: the language is the process's.
func TestHiddenItemFollowsTheLanguage(t *testing.T) {
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old", Author: "Tester", Supported: []string{"1.6"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.old")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "versions", "default", "1.4-1.5")
	defer view.SetLang("en")
	version := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			for _, a := range n.Items[i].Actions {
				if a.Kind == view.ActAddVersion {
					return &n.Items[i]
				}
			}
		}
		t.Fatalf("no game-version item: %+v", n.Items)
		return nil
	}
	said := map[string]string{}
	for _, lang := range []string{"en", "ja", "zh"} {
		view.SetLang(lang)
		it := version(needsOf(t, e))
		said[lang] = it.Title
		if lang == "zh" {
			for _, a := range it.Actions {
				if a.Kind == view.ActDismiss {
					if _, err := view.Do(e.App, a, 0); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
	if said["en"] == said["zh"] || said["en"] == "" {
		t.Fatalf("titles: %q", said)
	}
	row := func() string {
		t.Helper()
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range view.IgnoredGroup(e.App, st).Items {
			if strings.HasPrefix(it.Key, "ignored.d:") {
				return it.Value
			}
		}
		t.Fatal("no hidden row")
		return ""
	}
	cli := func() string {
		t.Helper()
		es, err := e.App.Ignored()
		if err != nil || len(es) != 1 {
			t.Fatalf("ignored: %+v %v", es, err)
		}
		return es[0].What
	}
	for _, lang := range []string{"zh", "en", "ja"} {
		view.SetLang(lang)
		if got := row(); got != said[lang] {
			t.Fatalf("%s row: %q, want %q", lang, got, said[lang])
		}
	}
	if got := cli(); got != said["en"] {
		t.Fatalf("CLI: %q, want %q", got, said["en"])
	}

	// hidden by 1.1.9: the Chinese text alone
	list := e.App.DismissedList()
	if len(list) != 1 || list[0].Format == "" {
		t.Fatalf("wording not kept: %+v", list)
	}
	if _, err := e.App.SetNeedsDismissed([]string{list[0].ID}, "", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.SetNeedsDismissed([]string{list[0].ID}, said["zh"], "", true); err != nil {
		t.Fatal(err)
	}
	if l := e.App.DismissedList(); len(l) != 1 || l[0].Format != "" {
		t.Fatalf("not a text-only entry: %+v", l)
	}
	view.SetLang("en")
	if got := row(); got != said["en"] {
		t.Fatalf("text-only row: %q, want %q", got, said["en"])
	}
	if got := cli(); got != said["en"] {
		t.Fatalf("text-only CLI: %q", got)
	}
}

// An ignore whose Mod changed is over: the warning is back on Can it run, and the list no
// longer holds it (05 §4.2). unignore takes several p: refs at once (13 §4.2).
func TestExpiredIgnoreLeavesTheList(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	write := func(desc string) {
		e.WriteMod(filepath.Join(mods, "Needy"), testkit.Mod{PackageID: "tester.needy", Name: "Needy", Author: desc,
			Deps: []string{"tester.absent", "tester.gone"}})
	}
	write("one")
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.needy")
	e.AddEnv(false)
	e.MustRun("scan")
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, p := range ps.List {
		if p.Code == "dep.missing" {
			refs = append(refs, p.Ref)
		}
	}
	if len(refs) != 2 {
		t.Fatalf("dep.missing refs %v", refs)
	}
	for _, r := range refs {
		e.MustRun("problems", "ignore", r)
	}
	if out := e.MustRun(append([]string{"problems", "unignore"}, refs...)...); !strings.Contains(out, "restored 2") {
		t.Fatalf("unignore of two refs:\n%s", out)
	}
	// p: refs and list ids in one call; a ref to a problem not ignored restores nothing
	e.MustRun("problems", "ignore", refs[0])
	if err := e.App.SetVersionMute([]string{"pkg:tester.needy"}, "1.6", true); err != nil {
		t.Fatal(err)
	}
	vid := ""
	es, _ := e.App.Ignored()
	for _, x := range es {
		if x.Kind == app.IgnoredVersion {
			vid = x.ID
		}
	}
	if out, code := e.Run("problems", "unignore", refs[0], vid, "d:0123456789abcdef"); code == 0 {
		t.Fatalf("a bad id among good ones succeeded:\n%s", out)
	}
	if es, _ := e.App.Ignored(); len(es) != 2 {
		t.Fatalf("a refused call changed the list: %+v", es)
	}
	if out := e.MustRun("problems", "unignore", refs[0], refs[1], vid); !strings.Contains(out, "restored 2") {
		t.Fatalf("mixed unignore:\n%s", out)
	}
	if es, _ := e.App.Ignored(); len(es) != 0 {
		t.Fatalf("left after the mixed unignore: %+v", es)
	}
	if out := e.MustRun("problems", "unignore", refs[1]); !strings.Contains(out, "not ignored") {
		t.Fatalf("unignore of a problem not ignored:\n%s", out)
	}
	e.MustRun("problems", "ignore", refs[0])
	if es, _ := e.App.Ignored(); len(es) != 1 {
		t.Fatalf("listed: %+v", es)
	}
	write("two") // the Mod changes: its ignore is over
	e.MustRun("scan")
	if es, _ := e.App.Ignored(); len(es) != 0 {
		t.Fatalf("an expired ignore is still listed: %+v", es)
	}
}

// A partial refresh (RefreshDirectories keeps the items it does not rebuild) puts an item
// shown again back where it was, and leaves the cached Needs it started from as they were.
func TestShowAgainAfterPartialRefresh(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Old"), testkit.Mod{PackageID: "tester.old", Name: "Old", Author: "Tester", Supported: []string{"1.6"}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.old")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("plan", "versions", "default", "1.4-1.5")
	version := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			for _, a := range n.Items[i].Actions {
				if a.Kind == view.ActAddVersion {
					return &n.Items[i]
				}
			}
		}
		t.Fatalf("no game-version item: %+v", n.Items)
		return nil
	}
	first := needsOf(t, e)
	count := first.Count
	var key string
	for _, a := range version(first).Actions {
		if a.Kind == view.ActDismiss {
			key = a.Refs[0]
			if _, err := view.Do(e.App, a, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	cached := needsOf(t, e)
	if it := version(cached); !it.Dismissed || cached.Count != count-1 {
		t.Fatalf("not dismissed (count %d → %d)", count, cached.Count)
	}
	if _, err := e.App.SetNeedsDismissed([]string{key}, "", "", false); err != nil {
		t.Fatal(err)
	}
	fresh := view.RefreshDirectories(e.App, cached)
	if it := version(fresh); it.Dismissed || !it.Counted || fresh.Count != count {
		t.Fatalf("still dismissed after a partial refresh (count %d, want %d): %+v", fresh.Count, count, it)
	}
	it := version(cached)
	if !it.Dismissed || !slices.ContainsFunc(it.Actions, func(a view.Action) bool { return a.Kind == view.ActUndismiss }) {
		t.Fatalf("the cached Needs changed: %+v", it)
	}
}

// A hidden item keeps the English key and arguments its title was made from, not only the
// words shown, so Settings › ignored warnings says it in the language of the day and
// `archo problems ignored` in English, whichever language it was hidden in (16 §2.14). An
// argument that is an interface text of its own ("Locate %s" with "Workshop folder") is said
// in that language too: found again from the English words alone it stayed English. The
// window sends the action back as JSON; the wording travels with it. Not parallel: the
// language is the process's.
func TestHiddenItemKeepsItsWording(t *testing.T) {
	defer view.SetLang("en")
	for _, hideIn := range []string{"en", "zh", "ja"} {
		e := testkit.New(t)
		e.AddEnv(false)
		e.MustRun("scan")
		dirs, err := e.App.ManagedDirectories()
		if err != nil {
			t.Fatal(err)
		}
		ws := slices.IndexFunc(dirs, func(d app.ManagedDirectory) bool { return d.Kind == "workshop" })
		if ws < 0 {
			t.Fatalf("no Workshop folder: %+v", dirs)
		}
		if err := e.App.Store.SetMeta("directory.links:"+dirs[ws].ID, "x"); err != nil { // to be located again
			t.Fatal(err)
		}
		locate := func() *view.Need {
			t.Helper()
			n := needsOf(t, e)
			for i := range n.Items {
				for _, a := range n.Items[i].Actions {
					if a.Kind == view.ActLocateDirectory && slices.Equal(a.Refs, []string{dirs[ws].ID}) {
						return &n.Items[i]
					}
				}
			}
			t.Fatalf("no Workshop item: %+v", n.Items)
			return nil
		}
		said := map[string]string{}
		for _, lang := range []string{"en", "zh", "ja", "ru"} {
			view.SetLang(lang)
			said[lang] = locate().Title
		}
		if said["en"] != "Locate Workshop folder" || said["zh"] == said["en"] {
			t.Fatalf("titles: %q", said)
		}
		view.SetLang(hideIn)
		for _, a := range locate().Actions {
			if a.Kind == view.ActDismiss {
				b, _ := json.Marshal(a)
				var sent view.Action
				if err := json.Unmarshal(b, &sent); err != nil {
					t.Fatal(err)
				}
				if _, err := view.Do(e.App, sent, 0); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, lang := range []string{"en", "zh", "ja", "ru"} {
			view.SetLang(lang)
			st, err := e.App.Loadout()
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, it := range view.IgnoredGroup(e.App, st).Items {
				if strings.HasPrefix(it.Key, "ignored.d:") {
					got = it.Value
				}
			}
			if got != said[lang] {
				t.Errorf("hidden in %s, read in %s: %q, want %q", hideIn, lang, got, said[lang])
			}
		}
		if es, err := e.App.Ignored(); err != nil || len(es) != 1 || es[0].What != said["en"] {
			t.Errorf("hidden in %s, CLI: %+v %v", hideIn, es, err)
		}
	}
}
