package app_test

// Wave-2 guards (second round) for 07 and 08 rules that were kept as text
// (docs/prune/rules/07.tsv, 08.tsv).

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §1.3: opening a plan is not switching: the session edits the open plan while the
// game's current plan stays; once the open plan becomes current the session follows the
// current plan again, a plan opened while another is current stays open over a switch, and
// --open-plan (App.PlanName) targets a plan for one command without switching.
func TestRule07OpenPlanIsNotSwitching(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("plan", "new", "b", "--from", "current")
	e.MustRun("plan", "new", "c", "--from", "current")
	cur := func() string {
		en, _ := e.App.Env()
		p, _ := e.App.Store.CurrentPlan(en.ID)
		return p.Name
	}
	open := func() string { st, _ := e.App.Loadout(); return st.Plan.Name }
	elsewhere := func(name string) {
		en, _ := e.App.Env()
		p, _ := e.App.Store.PlanByName(name)
		if err := e.App.Store.SetCurrentPlan(en.ID, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := e.App.Store.PlanByName("b")
	e.App.OpenPlan = b.ID
	e.MustRun("disable", "pkg:gone.mod")
	if open() != "b" || cur() != "default" {
		t.Fatalf("open %s, current %s", open(), cur())
	}
	elsewhere("c") // a switch in another process: b stays open
	if open() != "b" || e.App.OpenPlan != b.ID {
		t.Fatalf("a held-open plan followed a switch: %s", open())
	}
	elsewhere("b") // b becomes current: the session follows the current plan
	if open() != "b" || e.App.OpenPlan != 0 {
		t.Fatalf("open plan that became current is still held: %d", e.App.OpenPlan)
	}
	elsewhere("c")
	if open() != "c" {
		t.Fatalf("session did not follow the current plan: %s", open())
	}
	e.App.PlanName = "default"
	e.MustRun("enable", refOf(t, e, "B", ""))
	e.App.PlanName = ""
	if cur() != "c" || open() != "c" {
		t.Fatalf("--open-plan switched: current %s", cur())
	}
	d, _ := e.App.Store.PlanByName("default")
	ws, _ := e.App.Store.Workspace(d.ID)
	if !strings.Contains(ws.Entries, refID(t, e, "B", "")) {
		t.Fatal("--open-plan did not edit plan default")
	}
	e.App.OpenPlan = d.ID // saving the opened list to the game chooses it
	e.MustRun("save")
	if cur() != "default" || e.App.OpenPlan != 0 {
		t.Fatalf("save from an opened list: current %s, open %d", cur(), e.App.OpenPlan)
	}
}

// 07 §1.4: a game with no ModsConfig.xml in shared or chosen saves adopts the most recently
// edited plan; one with own saves gets a plan of its own named after the game when
// "default" is taken, numbered when that name is taken too.
func TestRule07FirstUseAdoptsAndNames(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("plan", "new", "raid", "--from", "current")
	e.Advance(time.Minute)
	e.MustRun("plan", "use", "raid")
	e.MustRun("disable", "pkg:gone.mod") // raid is the most recently edited plan
	e.MustRun("plan", "use", "default")
	e.MustRun("plan", "new", "solo")

	g2 := secondGame(e, "Game2")
	empty := filepath.Join(e.Root, "empty-userdata")
	e.MkdirAll(empty)
	e.MustRun("env", "add", "chosen", "--game", g2, "--user-data", empty)
	e.MustRun("env", "use", "chosen")
	if p, _ := e.App.CurrentPlan(); p == nil || p.Name != "raid" {
		t.Fatalf("adopted %+v, want raid", p)
	}
	for _, c := range []struct{ env, want string }{{"own", "own"}, {"solo", "solo 2"}} {
		e.MustRun("env", "add", c.env, "--game", g2, "--saves", "own")
		e.MustRun("env", "use", c.env)
		if p, _ := e.App.CurrentPlan(); p == nil || p.Name != c.want {
			t.Fatalf("first plan of %s: %+v, want %s", c.env, p, c.want)
		}
	}
}

// 07 §1.6: version.unsupported checks the current game version whatever versions the plan
// allows.
func TestRule07UnsupportedIgnoresAllowedVersions(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	m := testkit.Sample("tester.old", "Old")
	m.Supported = []string{"1.4"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Old"), m)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.old")
	scanNow(t, e)
	p, _ := e.App.CurrentPlan()
	e.MustRun("plan", "versions", p.Name, "1.4", "1.6")
	if out := e.MustRun("problems", "--all"); !strings.Contains(out, "version.unsupported") {
		t.Fatalf("allowed versions hid version.unsupported:\n%s", out)
	}
}

// 07 §4.1: save refuses a ModsConfig.xml it cannot read, and a Game Config without a user
// data directory, suggesting env set --user-data; nothing is written.
func TestRule07SaveRefusesWithoutReadableFile(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("disable", "pkg:gone.mod")
	e.WriteFile(e.ModsConfig, "<ModsConfigData><activeMods><li>broken")
	if out, code := e.Run("save"); code == 0 || !strings.Contains(out, "cannot read") {
		t.Fatalf("unreadable file: exit %d\n%s", code, out)
	}
	if e.ReadModsConfig() != "<ModsConfigData><activeMods><li>broken" {
		t.Fatal("an unreadable file was overwritten")
	}
	if _, err := e.App.Store.DB.Exec(`UPDATE environment SET user_data_root=''`); err != nil {
		t.Fatal(err)
	}
	if out, code := e.Run("save"); code == 0 || !strings.Contains(out, "env set --user-data") {
		t.Fatalf("no user data directory: exit %d\n%s", code, out)
	}
}

// 07 §4.3: while a reset question is open, the writers that never write a plan go on: pack
// builds and launches, test runs (their own data), uninstall's plan for ModsConfig.xml, and
// a new user data folder that receives a copy of the game's file.
func TestRule07ResetQuestionLeavesPacksAlone(t *testing.T) {
	t.Parallel()
	e := resetEnv(t)
	e.MustRun("pack", "build", "rule07")
	e.WriteModsConfig(resetVer, "ludeon.rimworld")
	e.MustRun("status")
	if question(t, e) == nil {
		t.Fatal("no reset question")
	}
	if out, code := e.Run("pack", "build", "rule07b"); code != 0 {
		t.Fatalf("pack build while the question is open: exit %d\n%s", code, out)
	}
	if out, code := e.Run("pack", "launch", "rule07"); code != 0 || len(e.Launched) != 1 {
		t.Fatalf("pack launch while the question is open: exit %d\n%s", code, out)
	}
	if out, code := e.Run("uninstall"); code != 0 || !strings.Contains(out, "ModsConfig.xml") {
		t.Fatalf("uninstall plan while the question is open: exit %d\n%s", code, out)
	}
	e.App.GameProbe = func(string) *app.GameRun { return nil }
	e.App.TestGameStart = fakeTestGame(t, "menu", "")
	if out, code := e.Run("test", "run", "--timeout", "5s", "--settle", "1ms"); code != 0 {
		t.Fatalf("test run while the question is open: exit %d\n%s", code, out)
	}
	fresh := filepath.Join(e.Root, "fresh-userdata")
	if _, _, err := e.App.EnvAdd("fresh", app.EnvSpec{GameRoot: e.Game, UserDataRoot: fresh, GameList: e.UserData}); err != nil {
		t.Fatalf("new user data folder while the question is open: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(fresh, "Config", "ModsConfig.xml")); string(b) != e.ReadModsConfig() {
		t.Fatalf("the new user data folder did not get the game's file: %q", b)
	}
	if question(t, e) == nil {
		t.Fatal("a pack settled the plan's question")
	}
}

// 07 §5.1: the per-environment lock folders RimArcho used before the library was shared
// (src:locked-<env>) still count as the lock library.
func TestRule07LegacyLockFoldersCount(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	old := &source.Source{Kind: source.Extra, Label: app.LockLabel + "-main", Root: filepath.Join(e.App.LockDir(), "main")}
	other := &source.Source{Kind: source.Extra, Label: "mods", Root: filepath.Join(e.Root, "mods")}
	if !e.App.IsLockSource(old) || e.App.IsLockSource(other) {
		t.Fatalf("legacy %v, other %v", e.App.IsLockSource(old), e.App.IsLockSource(other))
	}
}

// 07 §5.1, §5.2, H10: pin refuses a lock library inside RimArcho's data or a Mod folder;
// the copy leaves out the upstream's .rimarcho/, keeps modification times and skips a
// link back into the Mod; the output names the copy, its path, file count, bytes and
// skipped links; another plan keeps the Workshop copy; a pack's copies are not locked
// versions.
func TestRule07PinCopyRules(t *testing.T) {
	t.Parallel()
	e, ws := pinFixture(t)
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	os.Chtimes(filepath.Join(ws, "Defs", "a.xml"), old, old)
	e.WriteFile(filepath.Join(ws, ".rimarcho", "origin.json"), `{"origin_instance":"upstream's"}`)
	e.Junction(filepath.Join(ws, "Loop"), ws)
	e.MustRun("plan", "new", "other", "--from", "current")
	scanNow(t, e)
	ref := refOf(t, e, "Lockable", "")
	for _, bad := range []string{filepath.Join(e.Home, "locked"), filepath.Join(e.Workshop, "locked")} {
		e.MustRun("config", "set", "lock.dir", bad)
		out, code := e.Run("pin", ref)
		if code == 0 {
			t.Fatalf("lock library %s accepted:\n%s", bad, out)
		}
	}
	e.MustRun("config", "set", "lock.dir", library(e))
	out := e.MustRun("pin", ref)
	dst := filepath.Join(library(e), "5100_local")
	for _, want := range []string{"locked: copied to " + dst, "files: 2 (", " MB)", "skipped: 1 links", "Loop"} {
		if !strings.Contains(out, want) {
			t.Fatalf("pin output lacks %q:\n%s", want, out)
		}
	}
	if fi, err := os.Stat(filepath.Join(dst, "Defs", "a.xml")); err != nil || !fi.ModTime().Equal(old) {
		t.Fatalf("modification time not kept: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, ".rimarcho", "origin.json")); strings.Contains(string(b), "upstream's") {
		t.Fatal("the upstream's .rimarcho was copied")
	}
	if _, err := os.Stat(filepath.Join(dst, "Loop")); err == nil {
		t.Fatal("a link back into the Mod was copied")
	}
	e.MustRun("pack", "build", "rule07") // the pack holds the locked copy too
	scanNow(t, e)
	if st, err := e.App.Loadout(); err != nil || len(st.Locked()) != 1 {
		t.Fatalf("locked versions after a pack build: %v", err)
	}
	e.MustRun("plan", "use", "other")
	if !inPlan(t, e, refID(t, e, "Lockable", source.Workshop)) {
		t.Fatal("another plan lost the Workshop copy")
	}
}

// 07 §5.5: unpinning a RimCrow-style pin refuses while the Workshop copy already has an
// About.xml, and the pinning copy stays after an unpin.
func TestRule07UnpinRimCrowFormRefusesExistingAbout(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	ws := e.AddWorkshop("4100", testkit.Sample("tester.pin", "Pinned"))
	local := filepath.Join(e.Game, "Mods", "_4100_")
	e.CopyTree(ws, local)
	hide(e, ws)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.pin")
	scanNow(t, e)
	ref := refOf(t, e, "Pinned", source.Workshop)
	e.WriteFile(filepath.Join(ws, "About", "About.xml"), "<ModMetaData/>")
	if out, code := e.Run("unpin", ref); code == 0 {
		t.Fatalf("unpin over an existing About.xml:\n%s", out)
	}
	e.Remove(filepath.Join(ws, "About", "About.xml"))
	e.MustRun("unpin", ref)
	if _, err := os.Stat(filepath.Join(local, "About", "About.xml")); err != nil {
		t.Fatal("the pinning copy did not stay")
	}
}

// 07 §6.1: log attribution still matches the About.xml name of a Mod that has an alias.
func TestRule07LogMatchesAboutNameOfAliasedMod(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Real"), testkit.Sample("tester.real", "Real Name"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.real")
	scanNow(t, e)
	id := refID(t, e, "Real Name", "")
	e.MustRun("alias", refOf(t, e, "Real Name", ""), "Nick")
	rep, err := e.App.AnalyzeLogText("RimWorld 1.6.4633 rev1261\n\n[Real Name] InvalidOperationException: tick failure\n  at Mods.Tick.Fail () [0x00001] in <test>:0\n\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, lc := range rep.Clusters {
		for _, at := range lc.Attr {
			if at.Instance == id {
				return
			}
		}
	}
	t.Fatalf("the [About.xml name] prefix was not attributed: %+v", rep.Clusters)
}

// 07 §6.3: RimSort's userRules.json imports loadAfter, loadBefore, incompatibleWith and
// true loadTop/loadBottom as user rules; a packageId with no single live Lineage is
// skipped; repeats are deduplicated; the file is not written and no list is sorted or saved.
func TestRule07RimSortRulesImport(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "A2"), testkit.Sample("tester.a", "A fork")) // tester.a: two Lineages
	scanNow(t, e)
	path := filepath.Join(e.Root, "RimSort", "dbs", "userRules.json")
	body := `{"rules":{"tester.b":{"loadAfter":{"brrainz.harmony":{}},"loadBefore":{"ludeon.rimworld":{}},"incompatibleWith":{"tester.a":{}},"loadTop":{"value":true},"loadBottom":{"value":false},"other":{}},
		"brrainz.harmony":{"loadBottom":{"value":"true"}}}}`
	e.WriteFile(path, body)
	mc, before := e.ReadModsConfig(), joined(active(t, e))
	rep, err := e.App.ImportRimSortRules(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.RuleNew != 4 || len(rep.RulesSkipped) != 1 || rep.NotMapped["other"] != 1 {
		t.Fatalf("import: new %d skipped %v not mapped %v", rep.RuleNew, rep.RulesSkipped, rep.NotMapped)
	}
	again, err := e.App.ImportRimSortRules(path, false)
	if err != nil || again.RuleNew != 0 || again.RuleSame != 4 {
		t.Fatalf("second import: %+v %v", again, err)
	}
	if b, _ := os.ReadFile(path); string(b) != body || e.ReadModsConfig() != mc || joined(active(t, e)) != before {
		t.Fatal("the import wrote the rules file, ModsConfig.xml or the list")
	}
}

// 07 §6.4: the tags made for another manager's colour marks are named in ui.lang, and a tag
// that already has a colour keeps it.
func TestRule07ManagerTagNamesFollowLang(t *testing.T) {
	t.Parallel()
	names := app.ManagerTagNamesIn(l10ndata.ResolveLang("zh-CN"))
	if names.Color == "" {
		t.Fatal("no zh-CN name for a manager colour tag")
	}
	e := testkit.New(t)
	alpha := e.AddWorkshop("3000000002", testkit.Sample("tester.alpha", "Alpha"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.alpha")
	e.AddEnv(false)
	e.MustRun("scan")
	path := filepath.Join(e.Root, "RimSort", "aux_metadata.db")
	rimsortAuxDB(t, path, `INSERT INTO auxiliary_metadata (path, published_file_id, color_hex) VALUES ('`+strings.ReplaceAll(alpha, "'", "''")+`', '3000000002', '#E06C75')`)
	tag := fmt.Sprintf(names.Color, "RimSort", "#e06c75")
	if err := e.App.Store.SetTagColor(tag, "#123456"); err != nil { // the tag has its own colour already
		t.Fatal(err)
	}
	e.MustRun("config", "set", "ui.lang", "zh")
	e.MustRun("import", "rimsort", "--db", path)
	if out := e.MustRun("mod", "ws:3000000002"); !strings.Contains(out, tag) {
		t.Fatalf("tag not named in zh-CN (%q):\n%s", tag, out)
	}
	if colors, _ := e.App.Store.TagColors(); colors[strings.ToLower(tag)] != "#123456" {
		t.Fatalf("existing colour replaced: %v", colors)
	}
}

// 07 §6.2, §6.6: discovery reads at most 100 entries of a list folder and offers only files
// that read as a Mod list of at most 4 MB, each once; of RimStack's data folder it offers notes.json,
// rules.json and lists/, never its own state or caches.
func TestRule07DiscoveryBounds(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	sort := filepath.Join(e.Root, "RimSort")
	for i := 0; i < 105; i++ {
		e.WriteFile(filepath.Join(sort, "modlists", fmt.Sprintf("%03d.xml", i)), syntheticList)
	}
	big := filepath.Join(e.Root, "Big")
	e.WriteFile(filepath.Join(big, "modlists", "big.xml"), strings.Replace(syntheticList, "<activeMods>", "<activeMods>"+strings.Repeat("<li>tester.pad</li>", 4<<20/19+1), 1))
	stack := filepath.Join(e.Root, "RimStack")
	e.WriteFile(filepath.Join(stack, "notes.json"), `{}`)
	e.WriteFile(filepath.Join(stack, "lists", "mine.json"), `{"name":"mine","ids":["tester.alpha"]}`)
	for _, f := range []string{"snapshots/s1.json", "journal.json", "activated.json", "at-launch.json"} {
		e.WriteFile(filepath.Join(stack, filepath.FromSlash(f)), `{"name":"x","ids":["tester.alpha"]}`)
	}
	found := app.DiscoverManagerImports(app.ManagerLocations{RimSort: []string{sort, big, sort}, RimStack: []string{stack}})
	lists := map[string]int{}
	for _, f := range found {
		if f.Kind == "list" {
			lists[f.Manager]++
		}
		if f.Manager == "RimStack" && !strings.HasSuffix(f.Path, "notes.json") && !strings.HasSuffix(f.Path, "mine.json") {
			t.Fatalf("RimStack's own state offered: %s", f.Path)
		}
		if strings.HasSuffix(f.Path, "big.xml") {
			t.Fatal("a list over 4 MB was offered")
		}
	}
	if lists["RimSort"] != 100 || lists["RimStack"] != 1 {
		t.Fatalf("lists: %v", lists)
	}
}

// 07 §7.3: applying a list's Mod settings refuses while a game runs and writes nothing.
func TestRule07ListSettingsWaitForClosedGame(t *testing.T) {
	t.Parallel()
	e, _ := configEnv(t)
	hugsFile := filepath.Join(e.UserData, "HugsLib", "ModSettings.xml")
	e.WriteFile(hugsFile, "<settings><tester.a><x>mine</x></tester.a></settings>")
	s := &app.PackSettings{HugsLib: []app.PackHugsLib{{PackageID: "tester.a", ID: "tester.a", XML: "<tester.a><x>list</x></tester.a>"}}}
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 9} }
	if _, err := e.App.ApplyListSettings(s, nil, true, false); err == nil || !strings.Contains(err.Error(), "the game is running") {
		t.Fatalf("applied while the game runs: %v", err)
	}
	if readFile(t, hugsFile) != "<settings><tester.a><x>mine</x></tester.a></settings>" {
		t.Fatal("settings written while the game runs")
	}
}

// rule07Steam is a fake Steam Web API: collection 3000000001 with n children (Workshop IDs
// 1000001…) and their titles, which answer 500 while failTitles is set. It counts collection
// reads, title requests and the largest itemcount asked.
type rule07Steam struct {
	failTitles                   atomic.Bool
	colReqs, titleReqs, maxItems atomic.Int32
}

func rule07CollectionServer(t *testing.T, e *testkit.Env, n int) *rule07Steam {
	s := &rule07Steam{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch r.URL.Path {
		case "/collection":
			s.colReqs.Add(1)
			var b strings.Builder
			b.WriteString(`{"response":{"result":1,"resultcount":1,"collectiondetails":[{"publishedfileid":"3000000001","result":1,"children":[`)
			for i := 0; i < n; i++ {
				if i > 0 {
					b.WriteString(",")
				}
				fmt.Fprintf(&b, `{"publishedfileid":"%d","sortorder":%d,"filetype":0}`, 1000001+i, i+1)
			}
			b.WriteString(`]}]}}`)
			w.Write([]byte(b.String()))
		case "/api":
			s.titleReqs.Add(1)
			var c int32
			fmt.Sscan(r.Form.Get("itemcount"), &c)
			if c > s.maxItems.Load() {
				s.maxItems.Store(c)
			}
			if s.failTitles.Load() {
				http.Error(w, "down", http.StatusInternalServerError)
				return
			}
			w.Write([]byte(`{"response":{"publishedfiledetails":[{"publishedfileid":"1000001","result":1,"title":"First Title"}]}}`))
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.SteamCollectionAPI = srv.URL+"/api", srv.URL+"/collection"
	return s
}

// 07 §7.5: titles are asked 100 per request; when they cannot be read the comparison is
// still made; a collection is named by a link's id= or by 6 or more leading digits.
func TestRule07CollectionTitlesInBatches(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in, want string
	}{{"https://steamcommunity.com/sharedfiles/filedetails/?l=en&id=3000000001", "3000000001"}, {"3000000001 my pack", "3000000001"}, {"123456", "123456"}} {
		if id, err := app.CollectionID(c.in); err != nil || id != c.want {
			t.Fatalf("%q: %q %v", c.in, id, err)
		}
	}
	if _, err := app.CollectionID("12345"); err == nil {
		t.Fatal("five digits read as a collection")
	}
	e := loadoutEnv(t)
	scanNow(t, e)
	s := rule07CollectionServer(t, e, 150)
	c, err := e.App.ReadCollection("3000000001")
	if err != nil || len(c.Items) != 150 || c.Items[0].Title != "First Title" {
		t.Fatalf("collection: %v %+v", err, c)
	}
	if s.titleReqs.Load() != 2 || s.maxItems.Load() > 100 {
		t.Fatalf("title requests %d, largest %d", s.titleReqs.Load(), s.maxItems.Load())
	}
	s.failTitles.Store(true)
	if out, code := e.Run("collection", "3000000001"); code != 0 || !strings.Contains(out, "150 items") || !strings.Contains(out, "not installed: 150") {
		t.Fatalf("comparison without titles: exit %d\n%s", code, out)
	}
}

// 07 §7.6: a followed collection is read again only when its check is due (all lists asks
// without force) or when forced (plan sync --check); a read within CheckEvery uses no network.
func TestRule07FollowedCheckOnlyWhenDue(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	s := rule07CollectionServer(t, e, 2)
	e.MustRun("plan", "follow", "default", "3000000001")
	n := s.colReqs.Load()
	if _, err := e.App.CheckFollowed("default", "", false); err != nil || s.colReqs.Load() != n {
		t.Fatalf("a check within %v went online: %v (%d)", app.CheckEvery, err, s.colReqs.Load()-n)
	}
	e.MustRun("plan", "sync", "default", "--check")
	if s.colReqs.Load() != n+1 {
		t.Fatalf("plan sync --check did not read the collection: %d", s.colReqs.Load()-n)
	}
	e.Advance(app.CheckEvery)
	if _, err := e.App.CheckFollowed("default", "", false); err != nil || s.colReqs.Load() != n+2 {
		t.Fatalf("a due check did not read the collection: %v %d", err, s.colReqs.Load()-n)
	}
}

// rule08DataSources points every dataset at a local file except rules, which goes to url.
func rule08DataSources(e *testkit.Env, url string) {
	payloads := map[string]string{
		"steamdb":          `{"version":1,"database":{}}`,
		"replacements":     `{"version":"v","rules":[]}`,
		"noversionwarning": `<ModIdsToFix><li>tester.a</li></ModIdsToFix>`,
	}
	for _, d := range app.Datasets {
		u := url
		if d.Key != "rules" {
			u = filepath.Join(e.Root, "sources", d.File)
			e.WriteFile(u, payloads[d.Key])
		}
		e.MustRun("config", "set", "data."+d.Key+".url", u)
	}
}

// 08 §2.3: the community data goes online only on an update; reading pages (status, mod,
// problems, sort preview, data status) stays offline.
func TestRule08DataReadsStayOffline(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte(`{"timestamp":1,"rules":{}}`))
	}))
	t.Cleanup(srv.Close)
	rule08DataSources(e, srv.URL+"/rules.json")
	for _, argv := range [][]string{{"status"}, {"mod", "pkg:tester.a"}, {"problems"}, {"sort", "--dry-run"}, {"data", "status"}, {"data", "update", "--dry-run"}} {
		e.MustRun(argv...)
	}
	if hits.Load() != 0 {
		t.Fatalf("page reads went online %d times", hits.Load())
	}
	e.MustRun("data", "update", "rules")
	if hits.Load() != 1 {
		t.Fatalf("update requests: %d", hits.Load())
	}
}

// 08 §2.3: a sidecar written before check times existed shows its download time as the
// last check.
func TestRule08OldSidecarUsesDownloadTime(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	fetched := time.Date(2026, 9, 1, 8, 30, 0, 0, time.UTC)
	d := app.Datasets[0]
	e.WriteFile(filepath.Join(e.Home, "cache", d.File+".source.json"), fmt.Sprintf(`{"key":%q,"source":"x","fetched":%q,"entries":1}`, d.Key, fetched.Format(time.RFC3339)))
	if out := e.MustRun("data", "status"); !strings.Contains(out, "last checked: "+e.App.FormatTime(fetched)) {
		t.Fatalf("old sidecar (%s):\n%s", e.App.FormatTime(fetched), out)
	}
}

// 08 §2.3: an update advances community:generation, so another connection to the same data
// drops the indexes it built before; updates share one lock.
func TestRule08DataGenerationReachesOtherConnections(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	rule08DataSources(e, filepath.Join(e.Root, "sources", "rules.json"))
	e.WriteFile(filepath.Join(e.Root, "sources", "rules.json"), `{"timestamp":1,"rules":{}}`)
	e.MustRun("data", "update")
	other, err := e.ChildApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Close() })
	if _, ok := other.WorkshopFor("gone.mod"); ok {
		t.Fatal("fixture: gone.mod known before the update")
	}
	gen := e.App.Store.Meta("community:generation")
	e.WriteFile(filepath.Join(e.Root, "sources", app.Datasets[1].File), `{"version":2,"database":{"4242":{"packageId":"Gone.Mod","name":"Gone Mod"}}}`)
	e.MustRun("data", "update")
	if e.App.Store.Meta("community:generation") == gen {
		t.Fatal("generation not advanced")
	}
	if _, ok := other.WorkshopFor("gone.mod"); !ok {
		t.Fatal("the other connection kept its old index")
	}
}

// 07 §6.2 (profiles, 03 §6.4): a RimCrow profile's preview names its game folder, user data
// folder, launch arguments and list tokens before anything is imported.
func TestRule07RimCrowProfilePreviewNamesItsParts(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	root := filepath.Join(e.Root, "Crow data", "p")
	e.WriteFile(filepath.Join(root, "Config", "ModsConfig.xml"), `<?xml version="1.0"?><ModsConfigData><version>1.6.4633 rev1261</version><activeMods><li>ludeon.rimworld</li><li>tester.a</li></activeMods></ModsConfigData>`)
	path := filepath.Join(e.Root, "profiles.db")
	testkit.RimCrowProfiles(t, path, testkit.CrowProfile{ID: "p", Name: "Preview", Game: e.Game, UserData: root, Args: []string{"-title", "two words"}})
	dry, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: path, DryRun: true})
	if err != nil || len(dry.Profiles) != 1 {
		t.Fatalf("preview: %v %+v", err, dry)
	}
	p := dry.Profiles[0]
	if p.Game == "" || !strings.EqualFold(p.UserData, root) || p.Args != `["-title","two words"]` || strings.Join(p.Tokens, " ") != "ludeon.rimworld tester.a" {
		t.Fatalf("preview: %+v", p)
	}
}
