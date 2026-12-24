package store_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func rule05Names(fs []analyze.DefFact) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Instance+":"+f.DefName+"@"+f.File)
	}
	return out
}

// 05 §3 "Def lookup order by name": Store.DefsNamed orders by Instance ID first, then by file
// order within a Mod, never by table row order: a rebuilt fact set (new, higher row numbers)
// of the Mod with the lower Instance ID still comes first.
func TestRule05DefsNamedOrder(t *testing.T) {
	e := testkit.New(t)
	files := func(tag string) map[string]string {
		return map[string]string{
			"Defs/A.xml": `<Defs><ThingDef Name="R05Base"><defName>` + tag + `_A</defName></ThingDef></Defs>`,
			"Defs/B.xml": `<Defs><ThingDef Name="R05Base"><defName>` + tag + `_B</defName></ThingDef></Defs>`,
		}
	}
	dirs := map[string]string{
		"x": e.AddWorkshop("9101", testkit.Mod{PackageID: "test.r05x", Name: "R05 X", Files: files("x")}),
		"y": e.AddWorkshop("9102", testkit.Mod{PackageID: "test.r05y", Name: "R05 Y", Files: files("y")}),
	}
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze", "--game-version", "1.6")
	s := e.App.Store
	s.MM = "1.6"
	fs, err := s.DefsNamed("R05Base", true)
	if err != nil || len(fs) != 4 {
		t.Fatalf("%v %v", rule05Names(fs), err)
	}
	first := fs[0].DefName[:1] // the Mod with the lower Instance ID
	if fs[0].Instance > fs[2].Instance {
		t.Fatalf("not by Instance ID: %v", rule05Names(fs))
	}
	// rebuild the first Mod's set: its rows are now the newest
	e.WriteFile(filepath.Join(dirs[first], "Defs", "A.xml"), `<Defs><ThingDef Name="R05Base"><defName>`+first+`_A2</defName></ThingDef></Defs>`)
	e.MustRun("scan")
	e.MustRun("analyze", "--game-version", "1.6")
	fs, err = s.DefsNamed("R05Base", true)
	if err != nil || len(fs) != 4 {
		t.Fatalf("%v %v", rule05Names(fs), err)
	}
	want := []string{first + "_A2", first + "_B"}
	if fs[0].DefName != want[0] || fs[1].DefName != want[1] || fs[0].Instance > fs[2].Instance {
		t.Errorf("after a rebuild: %v, want %v first, then the other Mod", rule05Names(fs), want)
	}
	if fs[2].File != "Defs/A.xml" || fs[3].File != "Defs/B.xml" {
		t.Errorf("not in file order within a Mod: %v", rule05Names(fs))
	}
}

// 05 §1 / §3: the version view's content key decides whether a disabled Mod keeps its DLL
// view: with its snapshot unchanged since it was analysed while enabled, it keeps it,
// whatever folders another list gives it (TestRule05SaveVerdictSameAfterAnotherListChecked);
// changed while disabled, the next analysis drops it (FactViews says which).
func TestRule05DisabledModKeepsDLLViewOnlyUnchanged(t *testing.T) {
	e := testkit.New(t)
	e.HarmonyLogFixture()
	e.MustRun("analyze", "--game-version", "1.6")
	s := e.App.Store
	s.MM = "1.6"
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	r, err := ix.ResolveOne("pkg:tester.modb")
	if err != nil {
		t.Fatal(err)
	}
	view := func() rule05View {
		t.Helper()
		v, err := s.FactViews([]string{r.ID})
		if err != nil {
			t.Fatal(err)
		}
		return rule05View{v[r.ID].Defs, v[r.ID].DLLs, s.ContentKey(r.ID)}
	}
	if v := view(); !v.dlls || v.key == "" {
		t.Fatalf("enabled: %+v", v)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "brrainz.harmony", "ludeon.rimworld", "tester.moda", "tester.modc", "tester.manual", "tester.compat", "tester.refer")
	e.MustRun("scan")
	e.MustRun("analyze", "--game-version", "1.6")
	kept := view()
	if !kept.dlls {
		t.Fatalf("disabled, unchanged: %+v, want its DLL view kept", kept)
	}
	e.WriteFile(filepath.Join(e.Game, "Mods", "ModB", "About", "Extra.txt"), "changed")
	e.MustRun("scan")
	e.MustRun("analyze", "--game-version", "1.6")
	if v := view(); v.dlls || v.key == kept.key {
		t.Errorf("disabled, changed: %+v, want a new key and no DLL view", v)
	}
}

// rule05View is what TestRule05DisabledModKeepsDLLViewOnlyUnchanged reads of one Instance.
type rule05View struct {
	defs, dlls bool
	key        string
}

// 05 §3 "Publication": a writer's staging whose last heartbeat is less than one hour old
// stays (a paused or sleeping writer may resume); once the heartbeat is more than an hour old,
// the next save retires and removes it.
func TestRule05StagingHeartbeatHour(t *testing.T) {
	s, reader, game := analysisWriteFixture(t)
	now := time.Now()
	res, err := s.DB.Exec(`INSERT INTO analysis(game_id,set_key,run_key,game_mm,version,started_at,finished_at,publication)
		VALUES(?,?,?,?,?,?,?,0)`, game, "plan", "paused", "1.6", analyze.Version, now.Unix(), now.Add(-55*time.Minute).Unix())
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if _, err := s.SaveAnalysis(game, "plan", "a", "1.6", []string{"plan"}, &analyze.Output{}, now, now); err != nil {
		t.Fatal(err)
	}
	if n := factCount(t, reader, `SELECT count(*) FROM analysis WHERE id=? AND publication=0`, id); n != 1 {
		t.Fatal("a staging with a 55-minute-old heartbeat was retired")
	}
	if _, err := s.DB.Exec(`UPDATE analysis SET finished_at=? WHERE id=?`, now.Add(-65*time.Minute).Unix(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveAnalysis(game, "plan", "b", "1.6", []string{"plan"}, &analyze.Output{}, now, now); err != nil {
		t.Fatal(err)
	}
	if n := factCount(t, reader, `SELECT count(*) FROM analysis WHERE id=?`, id); n != 0 {
		t.Fatal("a staging with a 65-minute-old heartbeat was kept")
	}
}
