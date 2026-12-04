package app_test

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// crowInstall builds a portable RimCrow folder: data/mod_manager.db with one profile of a
// second game whose ModsConfig.xml enables a Mod kept only in RimCrow's own Mod folder.
func crowInstall(t *testing.T, e *testkit.Env, selfDir string) (db, game, mods string) {
	t.Helper()
	install := filepath.Join(e.Root, "RimCrow")
	mods = filepath.Join(install, "mods")
	if selfDir != "" {
		mods = selfDir
		e.WriteFile(filepath.Join(install, "data", "config.json"), `{"self_mods_path": `+jsonString(selfDir)+`}`)
	}
	e.WriteMod(filepath.Join(mods, "SelfMod"), testkit.Sample("tester.self", "Self Mod"))
	game = e.OtherGame("crowgame", "1.6.4633 rev1261")
	user := filepath.Join(e.Root, "Crow data", "p")
	e.WriteFile(filepath.Join(user, "Config", "ModsConfig.xml"), `<?xml version="1.0"?><ModsConfigData><version>1.6.4633 rev1261</version><activeMods><li>ludeon.rimworld</li><li>tester.self</li></activeMods></ModsConfigData>`)
	db = filepath.Join(install, "data", "mod_manager.db")
	e.MkdirAll(filepath.Dir(db))
	testkit.RimCrowProfiles(t, db, testkit.CrowProfile{ID: "p", Name: "Crow", Game: game, UserData: user})
	return db, game, mods
}

// 03 §6.4: importing profiles adds RimCrow's own Mod folder, so their lists find its Mods.
func TestRimCrowImportAddsItsModFolder(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "self_mods_path"}[custom], func(t *testing.T) {
			e := loadoutEnv(t)
			scanNow(t, e)
			self := ""
			if custom {
				self = filepath.Join(e.Root, "Elsewhere", "My Mods")
			}
			db, _, mods := crowInstall(t, e, self)
			dry, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db, DryRun: true})
			if err != nil {
				t.Fatal(err)
			}
			if dry.ModFolder != mods || dry.ModFolderAdded != "" {
				t.Fatalf("preview folder %q added %q, want %q", dry.ModFolder, dry.ModFolderAdded, mods)
			}
			// the Import page's profile row names it too (VM 12-03 V3 bug 7)
			named := false
			for _, m := range e.App.SurveyMigration([]app.ManagerImport{{Kind: "rimcrow", Path: db}}, app.ManagerTagNames{}) {
				for _, g := range m.Groups {
					for _, p := range g.Parts {
						named = named || strings.HasPrefix(p.Part, "profile:") && p.ModFolder == mods && p.ModFolderWhy == ""
					}
				}
			}
			if !named {
				t.Fatal("the Import page's profile row does not name RimCrow's Mod folder")
			}
			rep, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db})
			if err != nil {
				t.Fatal(err)
			}
			if rep.Profiles[0].Status != "imported" || rep.ModFolderAdded == "" {
				t.Fatalf("import: %+v added %q skipped %q", rep.Profiles, rep.ModFolderAdded, rep.ModFolderSkipped)
			}
			shared, _ := e.App.Store.SharedSources()
			found := false
			for _, s := range shared {
				found = found || s.Kind == source.Extra && filepath.Clean(s.Root) == mods
			}
			if !found {
				t.Fatal("RimCrow's Mod folder is not a Mod folder")
			}
			if len(rep.Profiles[0].Unresolved) != 0 {
				t.Fatalf("unresolved after import: %v", rep.Profiles[0].Unresolved)
			}
			e.App.EnvName = "Crow"
			st, err := e.App.Loadout()
			if err != nil {
				t.Fatal(err)
			}
			if enc := st.List.Encode(); strings.Contains(enc, "tester.self") || strings.Count(enc, `"i"`) != 2 {
				t.Fatalf("list: %s", st.List.Encode())
			}
			// Importing again changes nothing.
			again, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db})
			if err != nil || again.ModFolderAdded != "" || again.ModFolderSkipped != "" {
				t.Fatalf("again: %v %+v", err, again)
			}
		})
	}
}

// 03 §6.4: a removed imported Game Config stays removed on a full import; picking its
// profile imports it again.
func TestRimCrowRemovedProfilePickedAgain(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	db, _, _ := crowInstall(t, e, "")
	if _, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("env", "remove", "Crow", "--yes")
	rep, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db})
	if err != nil || rep.Profiles[0].Status != app.CrowProfileRemoved {
		t.Fatalf("full import: %v %+v", err, rep.Profiles)
	}
	if got, _ := e.App.Store.EnvByName("Crow"); got != nil {
		t.Fatal("full import recreated the removed Game Config")
	}
	groups := e.App.SurveyMigration([]app.ManagerImport{{Manager: "RimCrow", Kind: "rimcrow", Path: db}}, app.ManagerTagNames{})
	var part *app.MigrationPart
	for _, f := range groups {
		for _, g := range f.Groups {
			for i := range g.Parts {
				if g.Parts[i].Part == "profile:p" {
					part = &g.Parts[i]
				}
			}
		}
	}
	if part == nil || part.State != app.PartNew || part.Default {
		t.Fatalf("Import page part: %+v", part)
	}
	out, err := e.App.MigratePart(app.MigrationPick{Source: "rimcrow", Path: db, Part: "profile:p"}, app.ManagerTagNames{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Report.Profiles[0].Status != "imported" {
		t.Fatalf("picked: %+v", out.Report.Profiles)
	}
	if got, _ := e.App.Store.EnvByName("Crow"); got == nil || e.App.Store.CurrentPlanID(got.ID) == 0 {
		t.Fatal("picking the profile did not import it again")
	}
}

// 03 §6.4: a RimCrow Mod folder the player removed from the Mod folders is not brought back
// by the next import, and the result says why.
func TestRimCrowImportLeavesRemovedFolder(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	db, game, mods := crowInstall(t, e, "")
	if _, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db}); err != nil {
		t.Fatal(err)
	}
	shared, _ := e.App.Store.SharedSources()
	label := ""
	for _, s := range shared {
		if filepath.Clean(s.Root) == mods {
			label = s.Label
		}
	}
	e.MustRun("folder", "remove", "src:"+label)
	// a second profile to import
	user := filepath.Join(e.Root, "Crow data", "q")
	e.WriteFile(filepath.Join(user, "Config", "ModsConfig.xml"), `<?xml version="1.0"?><ModsConfigData><version>1.6.4633 rev1261</version><activeMods><li>ludeon.rimworld</li></activeMods></ModsConfigData>`)
	addCrowProfile(t, db, "q", "Second", game, user)
	for _, dry := range []bool{true, false} {
		rep, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db, DryRun: dry})
		if err != nil {
			t.Fatal(err)
		}
		if rep.ModFolder != mods || rep.ModFolderSkipped != app.CrowFolderRemoved || rep.ModFolderAdded != "" {
			t.Fatalf("dry %v: folder %q skipped %q added %q", dry, rep.ModFolder, rep.ModFolderSkipped, rep.ModFolderAdded)
		}
	}
	shared, _ = e.App.Store.SharedSources()
	for _, s := range shared {
		if filepath.Clean(s.Root) == mods && s.Status != source.StatusRetired {
			t.Fatalf("the removed folder came back as %s", s.Status)
		}
	}
}

// 03 §6.4: a dry run promises the folder only when the import can add it; a relative
// --db still finds it.
func TestRimCrowFolderPreviewRefusalAndRelativeDB(t *testing.T) {
	e := loadoutEnv(t)
	scanNow(t, e)
	// RimCrow's folder set to this game's own Mods: folder add refuses it
	db, _, _ := crowInstall(t, e, filepath.Join(e.Game, "Mods"))
	dry, err := e.App.ImportRimCrow(app.RimCrowOptions{DB: db, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.ModFolder == "" || dry.ModFolderSkipped == "" {
		t.Fatalf("preview promised a folder it cannot add: %q skipped %q", dry.ModFolder, dry.ModFolderSkipped)
	}
	e2 := loadoutEnv(t)
	scanNow(t, e2)
	db2, _, mods2 := crowInstall(t, e2, "")
	t.Chdir(filepath.Dir(db2))
	rel, err := e2.App.ImportRimCrow(app.RimCrowOptions{DB: filepath.Base(db2), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if rel.ModFolder != mods2 {
		t.Fatalf("relative --db: folder %q, want %q", rel.ModFolder, mods2)
	}
}

func addCrowProfile(t *testing.T, db, id, name, game, user string) {
	t.Helper()
	d, err := sql.Open("sqlite", db)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec(`INSERT INTO gameprofile VALUES(?,?,?,?,'[]',0,1,0)`, id, name, game, user); err != nil {
		t.Fatal(err)
	}
}
