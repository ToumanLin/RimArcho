package app_test

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 07 §1.7: on a game switch, Mods the current plan takes from the previous game's own
// Mods/ folder are linked into the new game's Mods/ as _Archo_env_<ID>.
func TestRule07PSwitchLinksPreviousGamesMods(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	g2 := secondGame(e, "Game15")
	e.WriteMod(filepath.Join(g2, "Mods", "OldOnly"), testkit.Sample("tester.oldonly", "Old Only"))
	e.MustRun("env", "add", "old", "--game", g2, "--saves", "own")
	e.MustRun("env", "use", "old")
	scanNow(t, e)
	oldOnly := refID(t, e, "Old Only", source.Local)
	// The plan current in both games takes the old game's own Mod.
	e.MustRun("plan", "use", "default")
	e.MustRun("enable", "#"+oldOnly[:6])
	e.MustRun("save")
	e.MustRun("env", "use", "main")
	link := filepath.Join(e.Game, "Mods", "_Archo_env_"+oldOnly)
	if !source.IsLink(link) {
		t.Fatalf("switching games did not link the previous game's Mod: %s", link)
	}
}

// 07 §4.1: writing ModsConfig.xml adds a plan version, records hash, writer (plan,
// version, game) and time for the user data folder, and sets the workspace's origin to
// that version as "save" with no outside-version marker.
func TestRule07PSaveRecordsWriteAndOrigin(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("enable", "pkg:tester.b")
	e.MustRun("save")
	cur, err := e.App.Store.CurrentEnv()
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.App.Store.CurrentPlan(cur.ID)
	if err != nil || p == nil {
		t.Fatalf("no current plan: %v", err)
	}
	vs, err := e.App.Store.Versions(p.ID)
	if err != nil || len(vs) == 0 {
		t.Fatalf("no versions: %v", err)
	}
	last := vs[0]
	for _, v := range vs {
		if v.N > last.N {
			last = v
		}
	}
	if last.Source != "user" {
		t.Fatalf("a save is recorded as %q, want user", last.Source)
	}
	ws, err := e.App.Store.Workspace(p.ID)
	if err != nil || ws == nil {
		t.Fatalf("no workspace: %v", err)
	}
	if ws.OriginKind != "save" || ws.OriginVersion != last.N || ws.Conflict != 0 {
		t.Fatalf("workspace origin after save: %s v%d conflict %d, want save v%d", ws.OriginKind, ws.OriginVersion, ws.Conflict, last.N)
	}
	st, err := e.App.Store.ModsConfigStateAt(cur.UserDataRoot)
	if err != nil || st == nil {
		t.Fatalf("no write record: %v", err)
	}
	if st.WriterPlan != p.ID || st.WriterVersion != last.N || st.WriterEnv != cur.ID || st.WrittenAt.IsZero() || len(st.Written) == 0 {
		t.Fatalf("write record: %+v", st)
	}
}

// 07 §5.2: another tool's link in Mods/ holding another version of a listed Mod is never
// moved: --move-duplicates refuses it and the link stays.
func TestRule07PMoveDuplicatesRefusesLinks(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	e.WriteMod(filepath.Join(e.SteamCMD, "8888"), testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	old := testkit.Sample("tester.cmd", "CmdOnly")
	old.Files = map[string]string{"Defs/Old.xml": "<Defs><ThingDef><defName>O</defName></ThingDef></Defs>"}
	outside := filepath.Join(e.Root, "OtherTool", "CmdOld")
	e.WriteMod(outside, old)
	mods := filepath.Join(e.Game, "Mods")
	e.Junction(filepath.Join(mods, "_Link_CmdOld"), outside)
	scanNow(t, e)
	out, _ := e.Run("save", "--move-duplicates")
	if !source.IsLink(filepath.Join(mods, "_Link_CmdOld")) || !source.HasAbout(outside) {
		t.Fatalf("--move-duplicates moved another tool's link:\n%s", out)
	}
	if !strings.Contains(out, "does not move links") {
		t.Fatalf("the refusal does not say links never move:\n%s", out)
	}
}

// 07 §6.5: in the migration survey a list file that cannot be read is a part in state
// blocked with the reason, and it is not chosen by default.
func TestRule07PMigrationUnreadableListBlocked(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	sortRoot := filepath.Join(e.Root, "RimSort")
	list := filepath.Join(sortRoot, "modlists", "Empty.xml")
	e.WriteFile(list, "<ModsConfigData><activeMods><li>ludeon.rimworld</li></activeMods></ModsConfigData>")
	found := app.DiscoverManagerImports(app.ManagerLocations{RimSort: []string{sortRoot}})
	// The file breaks between discovery and the survey.
	e.WriteFile(list, "<ModsConfigData><activeMods></activeMods></ModsConfigData>")
	seen := false
	for _, m := range e.App.SurveyMigration(found, app.ManagerTagNames{}) {
		for _, g := range m.Groups {
			for _, p := range g.Parts {
				if g.Kind != app.MigrateLists || !strings.HasSuffix(p.Path, "Empty.xml") {
					continue
				}
				seen = true
				if p.State != app.PartBlocked || p.Why == "" || p.Default {
					t.Fatalf("an unreadable list: state %s, why %q, default %v", p.State, p.Why, p.Default)
				}
			}
		}
	}
	if !seen {
		t.Fatal("the survey leaves out the unreadable list")
	}
}

// 07 §6.6: RimStack notes are keyed by packageId case-insensitively and without the
// _steam suffix, so "Tester.Alpha_steam" lands on the one installed Alpha.
func TestRule07PRimStackKeysDropSteamSuffix(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddWorkshop("3000000002", testkit.Sample("tester.alpha", "Alpha"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.alpha")
	e.AddEnv(false)
	e.MustRun("scan")
	dir := filepath.Join(e.Root, "RimStack")
	testkit.RimStackData(t, dir, map[string]testkit.RimStackNote{
		"Tester.Alpha_steam": {Tags: []string{"combat"}, Note: "n"},
	}, nil, nil, nil)
	r, err := e.App.ImportRimStack(app.RimStackOptions{Notes: filepath.Join(dir, "notes.json"), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.ByPackage != 1 || len(r.Unmapped) != 0 {
		t.Fatalf("a _steam key did not map to the installed Mod: %+v", r)
	}
}

// 07 §7.1: a list imported as a new plan (pasted text, share code, collection) starts
// with v1 recorded as an import whose note names where it came from ("import" when
// nothing does); the current plan stays.
func TestRule07PImportAsNewPlanV1(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	cur := mustPlan(t, e)
	for _, c := range []struct{ name, source, note string }{{"Pasted", "pasted text", "pasted text"}, {"Bare", "", "import"}} {
		il, err := app.ParseList([]byte("ludeon.rimworld\ntester.b\n"))
		if err != nil {
			t.Fatal(err)
		}
		r, err := e.App.NewPlanFromImport(c.name, il, c.source)
		if err != nil {
			t.Fatal(err)
		}
		vs, _ := e.App.Store.Versions(r.Plan.ID)
		if len(vs) != 1 || vs[0].Source != "import" || vs[0].Note != c.note {
			t.Fatalf("%s: v1 %+v", c.name, vs)
		}
	}
	if mustPlan(t, e) != cur {
		t.Fatal("importing as a new plan changed the current plan")
	}
}

// 07 §7.1: for a Mod the game sees no copy of, an import picks among the linkable copies
// that list the game version the one with the list's content hash.
func TestRule07PImportPicksCopyByHash(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	for _, id := range []string{"3101", "3102"} {
		e.WriteMod(filepath.Join(e.SteamCMD, id), testkit.Mod{PackageID: "tester.dup", Name: "Dup " + id, Supported: []string{"1.6"},
			Files: map[string]string{"Defs/" + id + ".xml": "<Defs><ThingDef><defName>D" + id + "</defName></ThingDef></Defs>"}})
	}
	scanNow(t, e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var copies []string
	hashes := map[string]string{}
	for _, m := range st.Ix.Mods {
		if m.PackageID == "tester.dup" {
			copies = append(copies, m.ID)
			hashes[m.ID] = hex.EncodeToString(m.SnapHash)
		}
	}
	if len(copies) != 2 || hashes[copies[0]] == hashes[copies[1]] || hashes[copies[0]] == "" {
		t.Fatalf("two copies with different content expected: %v", hashes)
	}
	for _, want := range copies {
		il := &app.ImportedList{Tokens: []string{"ludeon.rimworld", "tester.dup"}, Hashes: map[string]string{"tester.dup": hashes[want]}}
		list, _ := app.ImportedEntries(st, il)
		if list.Index(want) < 0 {
			t.Fatalf("the import did not pick the copy with the list's content %s: %+v", want, list)
		}
	}
}

// 07 §7.3: each export format writes its own shape and reads back to the same Mods, and
// the game version written is the Game Config's, not the one ModsConfig.xml names.
func TestRule07PExportFormats(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	e.WriteMod(filepath.Join(e.Game, "Mods", "B"), testkit.Sample("tester.b", "B"))
	e.WriteModsConfig("1.5.4409 rev1118", "ludeon.rimworld", "tester.b")
	scanNow(t, e)
	cur, err := e.App.Store.CurrentEnv()
	if err != nil || cur.GameVersion == "" || strings.HasPrefix(cur.GameVersion, "1.5") {
		t.Fatalf("the Game Config needs its own game version: %+v %v", cur, err)
	}
	p := mustPlan(t, e)
	for format, marker := range map[string]string{
		app.FormatArcho:        `"format"`,
		app.FormatText:         "# RimArcho loadout",
		app.FormatModsConfig:   "<ModsConfigData>",
		app.FormatRimSort:      "<ModsConfigData>",
		app.FormatRML:          "<savedModList>",
		app.FormatRimCrowXML:   "<",
		app.FormatRimStack:     `"ids"`,
		app.FormatRimStackText: "Created with RimArcho",
	} {
		b, err := e.App.ExportPlan(p, format)
		if err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if !strings.Contains(string(b), marker) {
			t.Fatalf("%s export lacks %q:\n%s", format, marker, b)
		}
		il, err := app.ParseList(b)
		if err != nil {
			t.Fatalf("%s export does not read back: %v\n%s", format, err, b)
		}
		if !slices.Contains(il.Tokens, "tester.b") {
			t.Fatalf("%s export lost tester.b: %v", format, il.Tokens)
		}
		switch format {
		case app.FormatArcho, app.FormatModsConfig, app.FormatRimStackText:
			if !strings.Contains(string(b), cur.GameVersion) {
				t.Fatalf("%s export does not name the Game Config's version %s:\n%s", format, cur.GameVersion, b)
			}
		}
	}
}

// rule07pCollection serves collection 3000000009 with the children *items holds at each
// read, titles every id asked for, and records the reads and the ids whose titles were asked.
type rule07pCollection struct {
	mu     sync.Mutex
	reads  int
	titled []string
}

func rule07pServe(t *testing.T, e *testkit.Env, items *[]string) *rule07pCollection {
	c := &rule07pCollection{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		c.mu.Lock()
		defer c.mu.Unlock()
		switch r.URL.Path {
		case "/collection":
			c.reads++
			var b strings.Builder
			b.WriteString(`{"response":{"result":1,"resultcount":1,"collectiondetails":[{"publishedfileid":"3000000009","result":1,"children":[`)
			for i, id := range *items {
				if i > 0 {
					b.WriteString(",")
				}
				fmt.Fprintf(&b, `{"publishedfileid":"%s","sortorder":%d,"filetype":0}`, id, i+1)
			}
			b.WriteString(`]}]}}`)
			w.Write([]byte(b.String()))
		case "/api":
			var b strings.Builder
			b.WriteString(`{"response":{"publishedfiledetails":[`)
			for i := 0; ; i++ {
				id := r.Form.Get(fmt.Sprintf("publishedfileids[%d]", i))
				if id == "" {
					break
				}
				c.titled = append(c.titled, id)
				if i > 0 {
					b.WriteString(",")
				}
				fmt.Fprintf(&b, `{"publishedfileid":"%s","result":1,"title":"Title %s"}`, id, id)
			}
			b.WriteString(`]}}`)
			w.Write([]byte(b.String()))
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.SteamCollectionAPI = srv.URL+"/api", srv.URL+"/collection"
	return c
}

// 07 §7.6: following a collection reads it once and takes what it holds as the snapshot
// (no change yet); following it again changes only the mode, without reading it.
func TestRule07PFollowReadsOnce(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	items := []string{"2009463077", "1001"}
	srv := rule07pServe(t, e, &items)
	if out := e.MustRun("plan", "follow", "default", "3000000009"); !strings.Contains(out, "no change since the last catch-up") {
		t.Fatalf("a new link shows changes:\n%s", out)
	}
	e.MustRun("plan", "follow", "default", "3000000009", "--mode", "follow")
	if srv.reads != 1 {
		t.Fatalf("following an already linked collection read it again: %d reads", srv.reads)
	}
	p, _ := e.App.FindPlan("default")
	cs, err := e.App.Store.PlanCollections(p.ID)
	if err != nil || len(cs) != 1 || cs[0].Mode != "follow" {
		t.Fatalf("the plan holds one link in the new mode: %+v %v", cs, err)
	}
}

// 07 §7.6: a check asks Steam only for the titles of items the collection did not hold
// before.
func TestRule07PCheckTitlesNewItemsOnly(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	items := []string{"2009463077", "1001", "7770001"}
	srv := rule07pServe(t, e, &items)
	e.MustRun("plan", "follow", "default", "3000000009")
	items = append(items, "7770002")
	srv.titled = nil
	e.MustRun("plan", "sync", "default", "--check")
	for _, id := range srv.titled {
		if id == "2009463077" || id == "1001" || id == "7770001" {
			t.Fatalf("the check asked again for known titles: %v", srv.titled)
		}
	}
	if !slices.Contains(srv.titled, "7770002") {
		t.Fatalf("the check did not ask for the new item's title: %v", srv.titled)
	}
}

// 07 §7.6 (C6): enabling downloaded items of a followed collection enables only the
// arrived items asked for, in the collection's order, as one undoable edit, and clears
// only their missing flags; disabling one afterwards is no change to catch up with.
func TestRule07PCatchUpDownloaded(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	items := []string{"2009463077", "1003", "1001", "1004"}
	rule07pServe(t, e, &items)
	e.MustRun("plan", "follow", "default", "3000000009")
	e.AddWorkshop("1003", testkit.Sample("tester.e", "E"))
	e.AddWorkshop("1004", testkit.Sample("tester.f", "F"))
	scanNow(t, e)
	before := joined(active(t, e))
	if _, err := e.App.CatchUpDownloaded("default", "3000000009", []string{"1003"}); err != nil {
		t.Fatal(err)
	}
	if got := joined(active(t, e)); got != "Core, Harmony, E, A, ?gone.mod" {
		t.Fatalf("after enabling the download: %s", got)
	}
	p, _ := e.App.FindPlan("default")
	cs, err := e.App.Store.PlanCollections(p.ID)
	if err != nil || len(cs) != 1 {
		t.Fatalf("%+v %v", cs, err)
	}
	for _, it := range cs[0].Snapshot {
		switch it.WorkshopID {
		case "1003":
			if it.Missing == nil || *it.Missing {
				t.Fatalf("the enabled item is still recorded missing: %+v", it)
			}
		case "1004":
			if it.Missing == nil || !*it.Missing {
				t.Fatalf("an item not asked for lost its missing flag: %+v", it)
			}
		}
	}
	e.MustRun("disable", refOf(t, e, "E", ""))
	if out := e.MustRun("plan", "sync", "default", "--check"); strings.Contains(out, "ws:1003") {
		t.Fatalf("disabling an enabled download shows as a change:\n%s", out)
	}
	e.MustRun("undo")
	e.MustRun("undo")
	if got := joined(active(t, e)); got != before {
		t.Fatalf("one undo does not take back the catch-up: %s, want %s", got, before)
	}
}

// 07 §7.6: unlinking a collection deletes the link and its snapshot and keeps the plan;
// deleting a plan deletes its links.
func TestRule07PUnlinkAndDeletePlanDropLinks(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	items := []string{"2009463077", "1001"}
	rule07pServe(t, e, &items)
	e.MustRun("plan", "new", "other", "--from", "current")
	e.MustRun("plan", "follow", "default", "3000000009")
	e.MustRun("plan", "follow", "other", "3000000009")
	def, _ := e.App.FindPlan("default")
	other, _ := e.App.FindPlan("other")
	before := joined(active(t, e))
	e.MustRun("plan", "unfollow", "default", "3000000009")
	if cs, err := e.App.Store.PlanCollections(def.ID); err != nil || len(cs) != 0 {
		t.Fatalf("unlinking kept the link: %+v %v", cs, err)
	}
	if got := joined(active(t, e)); got != before {
		t.Fatalf("unlinking changed the plan: %s", got)
	}
	e.MustRun("plan", "remove", "other", "--yes")
	var n int
	if err := e.App.Store.DB.QueryRow(`SELECT count(*) FROM plan_collection WHERE plan_id=?`, other.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("deleting a plan kept %d of its links (%v)", n, err)
	}
}

// 07 §8 (V15): restoring all staged Mods puts each back at its original position, also
// when the Mods they followed are gone and only the positions are left.
func TestRule07PStageRestoreAllByPosition(t *testing.T) {
	t.Parallel()
	e := stageEnv(t)
	e.MustRun("stage", "add", ref(t, e, "M05"), ref(t, e, "M10"))
	// Their neighbours are replaced in place: the anchors are gone, the length is kept.
	e.MustRun("disable", ref(t, e, "M04"))
	e.MustRun("enable", ref(t, e, "M31"), "--before", ref(t, e, "M06"))
	e.MustRun("disable", ref(t, e, "M09"))
	e.MustRun("enable", ref(t, e, "M32"), "--before", ref(t, e, "M11"))
	e.MustRun("stage", "restore", "--all")
	got := strings.Fields(names(t, e))
	if len(got) < 11 || got[5] != "M05" || got[10] != "M10" {
		t.Fatalf("restore all by position: %v", got)
	}
}

// 07 §8 (X4a): a list without official content keeps the official content the current
// plan has enabled, and the installed Core when the plan has none.
func TestRule07PImportWithoutOfficialAddsCore(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteModsConfig("1.6.4633 rev1261", "brrainz.harmony", "tester.a")
	scanNow(t, e)
	e.MustRun("disable", "pkg:ludeon.rimworld")
	if got := joined(active(t, e)); strings.Contains(got, "Core") {
		t.Fatalf("the plan should hold no official content: %s", got)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	il, err := app.ParseList([]byte("tester.a\n"))
	if err != nil {
		t.Fatal(err)
	}
	list, _ := app.ImportedEntries(st, il)
	if len(list) == 0 || st.Ix.ByID[list[0].Instance] == nil || st.Ix.ByID[list[0].Instance].PackageID != "ludeon.rimworld" {
		t.Fatalf("the import does not start with the installed Core: %+v", list)
	}
}
