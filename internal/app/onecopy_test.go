package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// twoCopies is a home with t.x in Mods/ (XLocal) and in the Workshop (700), and t.a, t.b.
func twoCopies(t *testing.T, version string, active ...string) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	if strings.HasPrefix(version, "1.7") {
		e.WriteFile(filepath.Join(e.Game, "Version.txt"), version+"\n")
		e.WriteFile(filepath.Join(e.Game, "Waylith.dll"), "MZ")
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "XLocal"), testkit.Sample("t.x", "X"))
	e.AddWorkshop("700", testkit.Sample("t.x", "X"))
	e.AddWorkshop("701", testkit.Sample("t.a", "A"))
	e.AddWorkshop("702", testkit.Sample("t.b", "B"))
	e.WriteModsConfig(version, active...)
	e.AddEnv(true)
	scanNow(t, e)
	return e
}

// wantCopy: the list is want (package ids), and its t.x is the copy in Mods/.
func wantCopy(t *testing.T, e *testkit.Env, want string) {
	t.Helper()
	st := state(t, e)
	var got []string
	for _, x := range st.List {
		m := st.Ix.ByID[x.Instance]
		if m == nil {
			t.Fatalf("%+v is no installed Mod", x)
		}
		got = append(got, m.PackageID)
		if m.PackageID == "t.x" && filepath.Base(m.RealPath) != "XLocal" {
			t.Errorf("t.x is %s, want the copy in Mods/", m.RealPath)
		}
	}
	if s := strings.Join(got, " "); s != want {
		t.Errorf("the list is %s, want %s", s, want)
	}
}

// 07 §4.1, §4.3: of a Mod's two copies named in ModsConfig.xml the list keeps the one the game
// loads, the one in Mods/, where the file has it, whichever comes first, on 1.6 and 1.7. The
// note of the outside change names the Mod and the copy left out. Reading writes nothing, the
// next save does; undo gives back the list before.
func TestRule07OneCopyOfTwoInTheFile(t *testing.T) {
	t.Parallel()
	for _, version := range []string{"1.6.4633 rev1261", "1.7.5028 rev893"} {
		for name, c := range map[string]struct{ file, want string }{
			"plain first":  {"ludeon.rimworld t.x t.a t.x_steam t.b", "ludeon.rimworld t.x t.a t.b"},
			"_steam first": {"ludeon.rimworld t.x_steam t.a t.x t.b", "ludeon.rimworld t.a t.x t.b"},
			// A broken file: the game itself takes out the first _steam only and would load both
			// copies until the next save, which writes each name once.
			"_steam twice": {"ludeon.rimworld t.x_steam t.x t.a t.x_steam", "ludeon.rimworld t.x t.a"},
		} {
			t.Run(version[:3]+" "+name, func(t *testing.T) {
				t.Parallel()
				e := twoCopies(t, version, "ludeon.rimworld", "t.a")
				e.MustRun("save")
				e.WriteModsConfig(version, strings.Fields(c.file)...)
				file := e.ReadModsConfig()
				out := e.MustRun("status")
				if !strings.Contains(out, "ModsConfig.xml changed outside RimArcho: loaded as") || !strings.Contains(out, "X is there twice: left out the copy the game does not load (Workshop 700)") {
					t.Errorf("the note does not say it:\n%s", out)
				}
				if n := strings.Count(out, "is there twice"); n != 1 {
					t.Errorf("the note says it %d times:\n%s", n, out)
				}
				wantCopy(t, e, c.want)
				// The file differs from the list until the save, and that is said once: no read
				// after it, a scan's or another process's, takes the file for changed again.
				st := state(t, e)
				versions, steps := planVersions(t, e, st.Plan.Name), e.App.Store.StepCount(st.Plan.ID, "undo")
				for _, cmd := range []string{"status", "scan", "status"} {
					if out := e.MustRun(cmd); strings.Contains(out, "outside RimArcho") || strings.Contains(out, "is there twice") {
						t.Errorf("%s says it again:\n%s", cmd, out)
					}
				}
				other, err := e.ChildApp()
				if err != nil {
					t.Fatal(err)
				}
				defer other.Close()
				if o, err := other.Loadout(); err != nil || len(o.Notices) > 0 || o.WS.Conflict != 0 {
					t.Errorf("another process reads it as a change: %v %+v", err, o)
				}
				if v, n := planVersions(t, e, st.Plan.Name), e.App.Store.StepCount(st.Plan.ID, "undo"); v != versions || n != steps {
					t.Errorf("reading again made versions %d → %d, undo steps %d → %d", versions, v, steps, n)
				}
				if e.ReadModsConfig() != file {
					t.Error("reading changed ModsConfig.xml")
				}
				if _, _, err := e.App.UndoRedo(false); err != nil {
					t.Fatal(err)
				}
				wantCopy(t, e, "ludeon.rimworld t.a")
				if _, _, err := e.App.UndoRedo(true); err != nil {
					t.Fatal(err)
				}
				e.MustRun("save")
				if got := e.ReadModsConfig(); strings.Contains(got, "_steam") || strings.Count(got, "<li>t.x</li>") != 1 {
					t.Errorf("the save left both in the file:\n%s", got)
				}
				if out := e.MustRun("status"); strings.Contains(out, "outside RimArcho") {
					t.Errorf("after the save:\n%s", out)
				}
			})
		}
	}
}

// 07 §2.6: the copy that stays is in the Mod's group; the first list read from a game and a
// Workshop copy named alone follow the same rule.
func TestRule07OneCopyKeepsGroupAndFirstList(t *testing.T) {
	t.Parallel()
	const v = "1.6.4633 rev1261"
	e := twoCopies(t, v, "ludeon.rimworld", "t.x_steam", "t.a", "t.x")
	wantCopy(t, e, "ludeon.rimworld t.a t.x")
	st := state(t, e)
	if _, _, err := e.App.NewGroup("One", []string{st.Ix.Ref(st.List[2].Instance)}, 0); err != nil {
		t.Fatal(err)
	}
	e.MustRun("save")
	e.WriteModsConfig(v, "ludeon.rimworld", "t.x", "t.x_steam", "t.b")
	wantCopy(t, e, "ludeon.rimworld t.x t.b")
	if g, _ := state(t, e).Groups.Of("t.x"); g == nil || g.Name != "One" {
		t.Errorf("t.x left its group: %+v", state(t, e).Groups)
	}
	e.MustRun("save")
	e.WriteModsConfig(v, "ludeon.rimworld", "t.x_steam", "t.b")
	st = state(t, e)
	if m := st.Ix.ByID[st.List[1].Instance]; m == nil || m.WorkshopID() != "700" {
		t.Errorf("t.x_steam alone is not the Workshop copy: %+v", m)
	}
}

// 07 §7.1: a list from elsewhere that names both, a list file, a save or a list stored with
// both by an older RimArcho, has the one copy too.
func TestRule07OneCopyInOtherLists(t *testing.T) {
	t.Parallel()
	const v = "1.6.4633 rev1261"
	e := twoCopies(t, v, "ludeon.rimworld", "t.a")
	both := filepath.Join(e.Root, "both.xml")
	e.WriteModsConfig(v, "ludeon.rimworld", "t.x_steam", "t.b", "t.x")
	b, err := os.ReadFile(e.ModsConfig)
	if err != nil {
		t.Fatal(err)
	}
	e.WriteFile(both, string(b))
	save := e.WriteSave("Both.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld", "t.x_steam", "t.b", "t.x"}})
	e.WriteModsConfig(v, "ludeon.rimworld", "t.a")
	for _, file := range []string{both, save} {
		e.MustRun("loadout", "import", file)
		wantCopy(t, e, "ludeon.rimworld t.b t.x")
		e.MustRun("undo")
	}

	st := state(t, e)
	ids := map[string]string{}
	for _, m := range st.Ix.Mods {
		ids[filepath.Base(m.RealPath)] = m.ID
	}
	ws := *st.WS
	ws.Entries = loadout.List{st.List[0], {Instance: ids["700"]}, {Instance: ids["XLocal"]}, {Instance: ids["702"]}}.Encode()
	if err := e.App.Store.SetWorkspace(&ws); err != nil {
		t.Fatal(err)
	}
	wantCopy(t, e, "ludeon.rimworld t.x t.b")
}

// 17 §6: of two folders in Mods/ with one package id the game loads the first as Windows lists
// them: whatever the case, and "_" after the letters.
func TestRule07OneCopyOfTwoFolders(t *testing.T) {
	t.Parallel()
	for _, c := range [][2]string{{"abc", "Zed"}, {"Abc", "abd"}, {"!x", "a"}, {"zed", "_first"}} {
		e := testkit.New(t)
		for _, d := range c {
			e.WriteMod(filepath.Join(e.Game, "Mods", d), testkit.Sample("t.x", "X"))
		}
		e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "t.x")
		e.AddEnv(false)
		scanNow(t, e)
		st := state(t, e)
		var m *store.Mod
		if len(st.List) == 2 {
			m = st.Ix.ByID[st.List[1].Instance]
		}
		if m == nil || filepath.Base(m.RealPath) != c[0] {
			t.Errorf("of %v the list has %+v, want %s", c, m, c[0])
		}
	}
}
