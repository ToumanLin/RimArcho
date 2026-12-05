package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// A library stored by RimArcho before GitHub #50 holds the old derived IDs: a Mod with no
// <name> and no <packageId> was <author>none. whatever its folder. A scan of the unchanged
// folders brings them up to date in place, and what was keyed by a Mod's old ID follows it:
// an ignore, a list entry that matched nothing, a pack's entry. An old ID that several
// Mods shared names none of them, so nothing follows that one.
func TestDerivedIDsFromAnOldLibrary(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	for _, n := range []string{"Old A", "Old B"} {
		e.WriteFile(filepath.Join(mods, n, "About", "About.xml"), "<ModMetaData><author>Someone</author></ModMetaData>")
	}
	e.WriteFile(filepath.Join(mods, "Solo", "About", "About.xml"), "<ModMetaData><author>Solo</author></ModMetaData>")
	scanNow(t, e)
	db := e.App.Store.DB
	storeOldStyle(t, e, 3)
	envID := mustIndex(t, e).Env.ID
	for _, k := range []string{"solonone.", "pack|old@1.0.x|unloadable|solonone."} {
		if _, err := db.Exec(`INSERT INTO finding_ignore(environment_id, lineage_id, code, key, snapshot_id, created_at) VALUES(?, '', 'pkg.duplicate-mods', ?, 0, 0)`, envID, k); err != nil {
			t.Fatal(err)
		}
	}
	var plan int64
	var entries string
	if err := db.QueryRow(`SELECT plan_id, entries FROM workspace LIMIT 1`).Scan(&plan, &entries); err != nil {
		t.Fatal(err)
	}
	entries = strings.TrimSuffix(entries, "]")
	if entries != "[" {
		entries += ","
	}
	if _, err := db.Exec(`UPDATE workspace SET entries=? WHERE plan_id=?`, entries+`{"m":"solonone."}]`, plan); err != nil {
		t.Fatal(err)
	}
	pk := app.Pack{Format: 2, Name: "old", Game: "1.6.4633 rev1261", Entries: []app.PackEntry{{PackageID: "solonone.", Name: "Solo", Folder: "solo"}}}
	b, _ := json.Marshal(pk)
	e.WriteFile(filepath.Join(e.App.PacksDir(), "old", "pack.json"), string(b))
	if out := e.MustRun("problems", "--code", "pkg.duplicate-mods"); !strings.Contains(out, "someonenone.") {
		t.Fatalf("the old library's duplicate is not there to begin with:\n%s", out)
	}

	// the window's automatic rescan (04 §1.6) reuses unchanged folders' declarations; an
	// old-style one is read again
	if _, err := e.App.ScanWith(app.ScanOptions{Unchanged: true, Trigger: "window focus"}); err != nil {
		t.Fatal(err)
	}
	if out := e.MustRun("problems", "--code", "pkg.duplicate-mods"); strings.Contains(out, "pkg.duplicate-mods") {
		t.Fatalf("the old derived ID survived the scan:\n%s", out)
	}
	pkgs := map[string]string{}
	solo := ""
	for _, m := range mustIndex(t, e).Mods {
		pkgs[m.Rel] = m.PackageID
		if m.Rel == "Solo" {
			solo = m.ID
			if d := m.Decl(); d.PackageID != "solonone.solo" || !strings.EqualFold(d.DerivedPrefix, "solonone.") {
				t.Fatalf("stored declaration: %+v", d)
			}
		}
	}
	if pkgs["Old A"] != "someonenone.oldha" || pkgs["Old B"] != "someonenone.oldhb" || pkgs["Solo"] != "solonone.solo" {
		t.Fatalf("packageIds after the scan: %v", pkgs)
	}
	var keys []string
	krows, _ := db.Query(`SELECT key FROM finding_ignore ORDER BY key`)
	for krows.Next() {
		var k string
		krows.Scan(&k)
		keys = append(keys, k)
	}
	krows.Close()
	if strings.Join(keys, " ") != "pack|old@1.0.x|unloadable|solonone.solo solonone.solo" {
		t.Fatalf("ignore keys: %v", keys)
	}
	db.QueryRow(`SELECT entries FROM workspace WHERE plan_id=?`, plan).Scan(&entries)
	if strings.Contains(entries, `"m":"solonone."`) || !strings.Contains(entries, `"i":"`+solo+`"`) {
		t.Fatalf("the list entry did not follow: %s", entries)
	}
	if p, err := e.App.ReadPack("old"); err != nil || p.Entries[0].PackageID != "solonone.solo" || !p.Entries[0].NamedByFolder {
		t.Fatalf("pack entry: %+v %v", p, err)
	}
}

// A Mod with neither <packageId> nor <name> gets its ID from the folder the game sees: a
// RimArcho link's name, not the folder it was scanned in (GitHub #50). The list RimArcho
// writes names it so, or the game would not load it.
func TestNamelessModLinkedUnderItsLinkName(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	extra := filepath.Join(e.Root, "extra")
	e.WriteFile(filepath.Join(extra, "Nameless", "About", "About.xml"), "<ModMetaData><author>Maker</author></ModMetaData>")
	e.MustRun("folder", "add", "extra", extra)
	scanNow(t, e)
	var m = func() string {
		for _, m := range mustIndex(t, e).Mods {
			if m.Rel == "Nameless" {
				return m.ID
			}
		}
		t.Fatal("no Nameless")
		return ""
	}()
	e.MustRun("enable", "#"+m)
	e.MustRun("save")
	link := ""
	ents, _ := os.ReadDir(filepath.Join(e.Game, "Mods"))
	for _, d := range ents {
		if strings.HasPrefix(d.Name(), app.DeployPrefix) {
			link = d.Name()
		}
	}
	want := strings.ToLower(scan.DerivePackageID("Maker", link, ""))
	if link == "" || !strings.Contains(strings.ToLower(e.ReadModsConfig()), "<li>"+want+"</li>") || strings.Contains(e.ReadModsConfig(), "makernone.nameless") {
		t.Fatalf("link %q, want %s in:\n%s", link, want, e.ReadModsConfig())
	}
}

// A broken link to another game's Mod (_Archo_env_) does not stop a save: the save takes it
// out of Mods/ (its owner unproven, it is moved beside Mods/, not deleted), as the game would
// not start with it, and says the game does not see that Mod (09 §3).
func TestBrokenEnvLinkIsAWarning(t *testing.T) {
	t.Parallel()
	e, _, _ := linkHealthEnv(t)
	link := filepath.Join(e.Game, "Mods", "_Archo_env_gone")
	e.Junction(link, filepath.Join(e.Root, "gone"))
	out, code := e.Run("save")
	if code != 0 || !strings.Contains(out, "moved the broken link "+link) || !strings.Contains(out, "the game does not see") || source.IsLink(link) {
		t.Fatalf("save: exit %d\n%s", code, out)
	}
	e.Junction(link, filepath.Join(e.Root, "gone"))
	if out := e.MustRun("launch", "--dry-run"); strings.Count(out, "_Archo_env_gone:") != 1 {
		t.Fatalf("launch: one warning for the link:\n%s", out)
	}
}

// What Mods/ holds is not in the stored problem set; its ignores still say what they were
// in Settings › ignored warnings (16 §2.4), not the raw code and key.
func TestIgnoredModsFindingsSayWhatTheyWere(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	mods := filepath.Join(e.Game, "Mods")
	e.WriteMod(filepath.Join(mods, "Twin A"), testkit.Sample("tester.twin", "Twin"))
	e.WriteMod(filepath.Join(mods, "Twin B"), testkit.Sample("tester.twin", "Twin"))
	scanNow(t, e)
	pr := e.MustRun("problems", "--code", "pkg.duplicate-mods")
	ref := pr[strings.Index(pr, "(p:")+1:]
	ref = ref[:strings.Index(ref, ")")]
	e.MustRun("problems", "ignore", ref)
	out := e.MustRun("problems", "ignored")
	if strings.Contains(out, "no longer reported") || strings.Contains(out, "was: pkg.duplicate-mods tester.twin") || !strings.Contains(out, "Twin") {
		t.Fatalf("ignored:\n%s", out)
	}
}

// The pack's ignore is the pack's: a broken game link stays on Can it run and in every
// other launch (16 §2.5). And it holds until the pack or the game changes.
func TestPackIgnoreIsThePacks(t *testing.T) {
	t.Parallel()
	e, _, _ := linkHealthEnv(t)
	e.MustRun("pack", "build", "healthpack")
	p, err := e.App.ReadPack("healthpack")
	if err != nil {
		t.Fatal(err)
	}
	p.Entries = append(p.Entries, app.PackEntry{PackageID: "ludeon.rimworld.biotech", Name: "Biotech", Official: true})
	write := func() {
		b, _ := json.Marshal(p)
		e.WriteFile(filepath.Join(e.App.PacksDir(), "healthpack", "pack.json"), string(b))
	}
	write()
	link := filepath.Join(e.Game, "Mods", "_Archo_old_missing")
	e.Junction(link, filepath.Join(e.Root, "gone"))
	e.MustRun("pack", "ignore", "healthpack")
	out := e.MustRun("pack", "launch", "healthpack", "--dry-run")
	if strings.Contains(out, "Biotech") || !strings.Contains(out, "warning: "+link) {
		t.Fatalf("pack launch after its ignore:\n%s", out)
	}
	if out := e.MustRun("launch", "--dry-run"); !strings.Contains(out, "warning: "+link) {
		t.Fatalf("the pack's ignore hid a game link from the plan's launch:\n%s", out)
	}
	if out := e.MustRun("problems", "ignored"); !strings.Contains(out, "pack healthpack:") || strings.Contains(out, "broken game link") {
		t.Fatalf("ignored:\n%s", out)
	}
	p.Revision++ // a new revision of the pack: its check speaks again
	write()
	if out := e.MustRun("pack", "launch", "healthpack", "--dry-run"); !strings.Contains(out, "Biotech") {
		t.Fatalf("an ignore outlived the pack's change:\n%s", out)
	}
}

// A pack launched without DLC it needs: its newest save is copied as the game starts even
// with automatic copies off, so a save made without the DLC can be undone (10 §3).
func TestPackWithoutDLCCopiesItsSave(t *testing.T) {
	t.Parallel()
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("pack", "build", "dlcpack")
	p, err := e.App.ReadPack("dlcpack")
	if err != nil {
		t.Fatal(err)
	}
	p.Entries = append(p.Entries, app.PackEntry{PackageID: "ludeon.rimworld.biotech", Name: "Biotech", Official: true})
	b, _ := json.Marshal(p)
	dir := filepath.Join(e.App.PacksDir(), "dlcpack")
	e.WriteFile(filepath.Join(dir, "pack.json"), string(b))
	e.WriteFile(filepath.Join(dir, "userdata", "Saves", "Colony.rws"), "<savegame/>")
	e.MustRun("config", "set", "saves.launch_copy", "off")
	out := e.MustRun("pack", "launch", "dlcpack")
	if !strings.Contains(out, "copies the newest save as the game starts") {
		t.Fatalf("the warning does not say the save is copied:\n%s", out)
	}
	e.App.WaitLaunchCopies()
	found := false
	filepath.WalkDir(filepath.Join(e.Home, "backups", "saves"), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "Colony.rws" {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("the pack's save was not copied")
	}
}

// storeOldStyle makes the stored derived declarations what RimArcho stored before GitHub
// #50: <author>none., no derived prefix. want is how many there are.
func storeOldStyle(t *testing.T, e *testkit.Env, want int) {
	t.Helper()
	db := e.App.Store.DB
	rows, err := db.Query(`SELECT id, decl_blob FROM snapshot WHERE package_id LIKE '%none.%'`)
	if err != nil {
		t.Fatal(err)
	}
	type snap struct {
		id   int64
		decl scan.Decl
	}
	var snaps []snap
	for rows.Next() {
		var s snap
		var blob string
		if err := rows.Scan(&s.id, &blob); err != nil {
			t.Fatal(err)
		}
		json.Unmarshal([]byte(blob), &s.decl)
		snaps = append(snaps, s)
	}
	rows.Close()
	if len(snaps) != want {
		t.Fatalf("derived snapshots: %d", len(snaps))
	}
	for _, s := range snaps {
		old := strings.ToLower(s.decl.Authors[0]) + "none."
		s.decl.PackageID, s.decl.DerivedPrefix = old, ""
		b, _ := json.Marshal(s.decl)
		if _, err := db.Exec(`UPDATE snapshot SET package_id=?, decl_blob=? WHERE id=?`, old, string(b), s.id); err != nil {
			t.Fatal(err)
		}
	}
}

// Two Mods shared one old derived ID; a partial scan moves one, a later scan the other.
// Neither gets what was keyed by the shared ID: the player's ignore and list entry stay
// as they were, and the second Mod is not put in a list the player never put it in.
func TestSharedOldIDFollowsNoMod(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	extra := filepath.Join(e.Root, "extra")
	e.WriteFile(filepath.Join(extra, "Pair A", "About", "About.xml"), "<ModMetaData><author>Twin</author></ModMetaData>")
	e.MustRun("folder", "add", "extra", extra)
	e.WriteFile(filepath.Join(e.Game, "Mods", "Pair B", "About", "About.xml"), "<ModMetaData><author>Twin</author></ModMetaData>")
	scanNow(t, e)
	storeOldStyle(t, e, 2)
	db := e.App.Store.DB
	ix := mustIndex(t, e)
	if _, err := db.Exec(`INSERT INTO finding_ignore(environment_id, lineage_id, code, key, snapshot_id, created_at) VALUES(?, '', 'pkg.duplicate-mods', 'twinnone.', 0, 0)`, ix.Env.ID); err != nil {
		t.Fatal(err)
	}
	var plan int64
	var entries string
	db.QueryRow(`SELECT plan_id, entries FROM workspace LIMIT 1`).Scan(&plan, &entries)
	entries = strings.TrimSuffix(entries, "]")
	if entries != "[" {
		entries += ","
	}
	db.Exec(`UPDATE workspace SET entries=? WHERE plan_id=?`, entries+`{"m":"twinnone."}]`, plan)
	extraID := ""
	for _, s := range ix.Sources {
		if s.Label == "extra" {
			extraID = s.ID
		}
	}
	if _, err := e.App.ScanWith(app.ScanOptions{Sources: []string{extraID}}); err != nil {
		t.Fatal(err)
	}
	if e.App.Store.Meta("derived-held:twinnone.") == "" {
		t.Fatal("the first Mod moved off the shared ID is not remembered")
	}
	scanNow(t, e)
	if v := e.App.Store.Meta("derived-held:twinnone."); v != "" {
		t.Fatalf("nothing holds the old ID any more, yet its record stays: %s", v)
	}
	var key string
	db.QueryRow(`SELECT key FROM finding_ignore`).Scan(&key)
	db.QueryRow(`SELECT entries FROM workspace WHERE plan_id=?`, plan).Scan(&entries)
	var aliases int
	db.QueryRow(`SELECT count(*) FROM id_alias WHERE kind='package'`).Scan(&aliases)
	if key != "twinnone." || !strings.Contains(entries, `"m":"twinnone."`) || aliases != 0 {
		t.Fatalf("a shared old ID followed a Mod: ignore %q, list %s, aliases %d", key, entries, aliases)
	}
	pkgs := map[string]string{}
	for _, m := range mustIndex(t, e).Mods {
		pkgs[m.Rel] = m.PackageID
	}
	if pkgs["Pair A"] != "twinnone.pairha" || pkgs["Pair B"] != "twinnone.pairhb" {
		t.Fatalf("IDs: %v", pkgs)
	}
}

// A launch past a warning that may cost a save (another version standing in for a list
// Mod) copies the newest save as the game starts, even with automatic copies off, and
// says so (12 §4.4).
func TestRiskyLaunchCopiesTheSave(t *testing.T) {
	t.Parallel()
	e := setup(t, true)
	cmdDir := filepath.Join(e.SteamCMD, "8888")
	e.WriteMod(cmdDir, testkit.Sample("tester.cmd", "CmdOnly"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	scanNow(t, e)
	e.MustRun("enable", refOf(t, e, "CmdOnly", ""))
	old := testkit.Sample("tester.cmd", "CmdOnly")
	old.Files = map[string]string{"Defs/Old.xml": "<Defs><ThingDef><defName>O</defName></ThingDef></Defs>"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "CmdOld"), old)
	scanNow(t, e)
	g, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(g.UserDataRoot, "Saves", "Colony.rws"), "<savegame/>")
	e.MustRun("config", "set", "saves.launch_copy", "off")
	e.MustRun("env", "set", "main", "--launch", "direct")
	out := e.MustRun("launch")
	if !strings.Contains(out, "warning: Mods/CmdOld") || !strings.Contains(out, "copies the newest save as the game starts") {
		t.Fatalf("launch:\n%s", out)
	}
	e.App.WaitLaunchCopies()
	found := false
	filepath.WalkDir(filepath.Join(e.Home, "backups", "saves"), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "Colony.rws" {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("the save was not copied")
	}
}

// ignoreCode ignores the current problems with code, as I on Can it run does.
func ignoreCode(t *testing.T, e *testkit.Env, code string) {
	t.Helper()
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range ps.List {
		if p.Code == code {
			e.MustRun("problems", "ignore", p.Ref)
			n++
		}
	}
	if n == 0 {
		t.Fatalf("no %s to ignore", code)
	}
}

// A list Mod's folder deleted after the last scan: the launch goes on without it, names
// the Mod and the fix, and copies the newest save first (09 §2, 12 §4.4), where it once
// failed on the link it could not make.
func TestGoneListModIsAWarning(t *testing.T) {
	t.Parallel()
	e, target, _ := linkHealthEnv(t)
	e.MustRun("enable", "pkg:health.known")
	e.MustRun("save")
	g, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(filepath.Join(g.UserDataRoot, "Saves", "Colony.rws"), "<savegame/>")
	e.MustRun("config", "set", "saves.launch_copy", "off")
	if err := os.RemoveAll(target); err != nil {
		t.Fatal(err)
	}
	out, code := e.Run("launch")
	if code != 0 || !strings.Contains(out, "warning:") || !strings.Contains(out, "Known") || !strings.Contains(out, "fix: archo") || !strings.Contains(out, "copies the newest save") {
		t.Fatalf("launch: exit %d\n%s", code, out)
	}
	e.App.WaitLaunchCopies()
	found := false
	filepath.WalkDir(filepath.Join(e.Home, "backups", "saves"), func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "Colony.rws" {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("the save was not copied")
	}
	// never linked: the Mod's own warning
	e2, target2, _ := linkHealthEnv(t)
	e2.MustRun("enable", "pkg:health.known")
	os.RemoveAll(target2)
	if out, code := e2.Run("save"); code != 0 || !strings.Contains(out, "is gone: RimArcho links nothing for Known") || !strings.Contains(out, "fix: archo scan") {
		t.Fatalf("save: exit %d\n%s", code, out)
	}
}

// planPackEntries itself picks the stand-in by name without case: "a2" before "B1", which
// a byte order would reverse (10 §3).
func TestPackStandInIsCaseBlind(t *testing.T) {
	t.Parallel()
	e := dupEnv(t)
	mods := filepath.Join(e.Game, "Mods")
	os.RemoveAll(filepath.Join(mods, "_2888837973_"))
	for _, n := range []string{"B1", "a2"} {
		v := testkit.Sample("hair.Kawaii", "Kawaii Hair")
		v.Files = map[string]string{"Defs/" + n + ".xml": "<Defs><ThingDef><defName>" + n + "</defName></ThingDef></Defs>"}
		e.WriteMod(filepath.Join(mods, n), v)
	}
	scanNow(t, e)
	p, err := e.App.ReadPack("Test pack")
	if err != nil {
		t.Fatal(err)
	}
	folder := ""
	for _, pe := range p.Entries {
		if strings.EqualFold(pe.PackageID, "hair.kawaii") {
			folder = pe.Folder
		}
	}
	if got, err := e.App.StandInFor("Test pack", folder); err != nil || got != "a2" {
		t.Fatalf("stand-in %q %v", got, err)
	}
}

// A Mod whose content changed in the scan that corrects its old derived ID follows the
// correction too (changedMove); a row already under the new key wins and the old one goes;
// version mutes and their times follow; a launch record's fingerprint follows its list.
func TestDerivedRemapDetails(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	solo := filepath.Join(e.Game, "Mods", "Solo")
	e.WriteFile(filepath.Join(solo, "About", "About.xml"), "<ModMetaData><author>Solo</author></ModMetaData>")
	scanNow(t, e)
	storeOldStyle(t, e, 1)
	db := e.App.Store.DB
	envID := mustIndex(t, e).Env.ID
	for _, k := range []string{"solonone.", "solonone.solo"} {
		db.Exec(`INSERT INTO finding_ignore(environment_id, lineage_id, code, key, snapshot_id, created_at) VALUES(?, '', 'pkg.duplicate-mods', ?, 0, 0)`, envID, k)
	}
	db.Exec(`INSERT INTO finding_ignore(environment_id, lineage_id, code, key, snapshot_id, created_at) VALUES(?, '', 'mod.unsupported', 'solonone.', 0, 0)`, envID)
	db.Exec(`INSERT INTO version_mute(package_id, game_mm) VALUES('solonone.', '1.6'), ('solonone.solo', '1.6'), ('solonone.', '1.5')`)
	db.Exec(`INSERT OR REPLACE INTO meta(key, value) VALUES('version_mute.at', '{"1.5|solonone.":7}')`)
	var plan int64
	var entries string
	db.QueryRow(`SELECT plan_id, entries FROM workspace LIMIT 1`).Scan(&plan, &entries)
	entries = strings.TrimSuffix(entries, "]")
	if entries != "[" {
		entries += ","
	}
	entries += `{"m":"solonone."}]`
	db.Exec(`UPDATE workspace SET entries=? WHERE plan_id=?`, entries, plan)
	fp := store.EntriesFingerprint(entries)
	db.Exec(`INSERT INTO launch(environment_id, started_at, method, command, plan_id, fingerprint) VALUES(?, 1, 'direct', 'x', ?, ?)`, envID, plan, fp)
	// the content changes in the same scan as the correction
	e.WriteFile(filepath.Join(solo, "Defs", "New.xml"), "<Defs><ThingDef><defName>N</defName></ThingDef></Defs>")
	scanNow(t, e)

	var keys []string
	rows, _ := db.Query(`SELECT code||' '||key FROM finding_ignore ORDER BY code, key`)
	for rows.Next() {
		var k string
		rows.Scan(&k)
		keys = append(keys, k)
	}
	rows.Close()
	if strings.Join(keys, ", ") != "mod.unsupported solonone.solo, pkg.duplicate-mods solonone.solo" {
		t.Fatalf("ignores: %v", keys)
	}
	var mutes []string
	rows, _ = db.Query(`SELECT package_id||' '||game_mm FROM version_mute ORDER BY 1`)
	for rows.Next() {
		var k string
		rows.Scan(&k)
		mutes = append(mutes, k)
	}
	rows.Close()
	if strings.Join(mutes, ", ") != "solonone.solo 1.5, solonone.solo 1.6" {
		t.Fatalf("mutes: %v", mutes)
	}
	if at := e.App.Store.Meta("version_mute.at"); at != `{"1.5|solonone.solo":7}` {
		t.Fatalf("mute times: %s", at)
	}
	db.QueryRow(`SELECT entries FROM workspace WHERE plan_id=?`, plan).Scan(&entries)
	var now string
	db.QueryRow(`SELECT fingerprint FROM launch WHERE plan_id=?`, plan).Scan(&now)
	if strings.Contains(entries, `"m":"solonone."`) || now != store.EntriesFingerprint(entries) || now == fp {
		t.Fatalf("list %s, launch fingerprint %s (was %s)", entries, now, fp)
	}
}

// A Mod with no <packageId> and no <name>, linked by RimArcho, collides with a Mods/
// folder holding the ID the game gives it under its link: the save goes on with the
// in-the-way warning, never linking it beside that folder (deployDuplicates by gameID).
func TestNamelessModInTheWayByItsLinkID(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	extra := filepath.Join(e.Root, "extra")
	e.WriteFile(filepath.Join(extra, "Nameless", "About", "About.xml"), "<ModMetaData><author>Maker</author></ModMetaData>")
	e.MustRun("folder", "add", "extra", extra)
	scanNow(t, e)
	var id string
	for _, m := range mustIndex(t, e).Mods {
		if m.Rel == "Nameless" {
			id = m.ID
		}
	}
	link := app.DeployName(mustIndex(t, e).ByID[id])
	gameID := strings.ToLower(scan.DerivePackageID("Maker", link, ""))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Squatter"), testkit.Sample(gameID, "Squatter"))
	scanNow(t, e)
	e.MustRun("enable", "#"+id)
	out, code := e.Run("save")
	if code != 0 || !strings.Contains(out, "warning: Mods/Squatter") {
		t.Fatalf("save: exit %d\n%s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(e.Game, "Mods", link)); err == nil {
		t.Fatal("linked beside the folder with its ID")
	}
}
