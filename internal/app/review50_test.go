package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/scan"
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
	// what the old code stored: <author>none., no derived prefix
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
	if len(snaps) != 3 {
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

	scanNow(t, e)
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

// A broken link to another game's Mod (_Archo_env_) does not stop a save: it stays as it
// is, and the save says the game does not see that Mod (09 §3).
func TestBrokenEnvLinkIsAWarning(t *testing.T) {
	t.Parallel()
	e, _, _ := linkHealthEnv(t)
	link := filepath.Join(e.Game, "Mods", "_Archo_env_gone")
	e.Junction(link, filepath.Join(e.Root, "gone"))
	out, code := e.Run("save")
	if code != 0 || !strings.Contains(out, "_Archo_env_gone: target does not exist") || !strings.Contains(out, "the game does not see") {
		t.Fatalf("save: exit %d\n%s", code, out)
	}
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
	if !strings.Contains(out, "copies the pack's newest save") {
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
