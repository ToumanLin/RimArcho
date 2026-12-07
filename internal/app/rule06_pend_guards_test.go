package app_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/known"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule06PMayBeFixedNoted: 06 §8: corpus entries carry lastLog and mayBeFixed; an entry
// whose Mod was updated after its last shared log says "may be fixed" with that date and
// drops to information. Not parallel: known.SetForTesting swaps the package's data.
func TestRule06PMayBeFixedNoted(t *testing.T) {
	defer known.SetForTesting(&known.Data{Combos: []*known.Combo{
		{Mods: []string{"tester.user", "tester.other"}, Class: "patch-failed", Templates: []string{"patch-failed|[User] Patch operation failed"},
			Logs: 30, Players: 20, With: 40, Without: 100, WithoutErr: 2, Seen: known.Seen{LastLog: "2026-10-01", MayBeFixed: true}},
	}})()
	e := setup(t, false)
	e.WriteMod(filepath.Join(e.Game, "Mods", "User"), testkit.Sample("tester.user", "User"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Other"), testkit.Sample("tester.other", "Other"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.other", "tester.user")
	scanNow(t, e)
	ps := problems(t, e)
	cs := byCode(append(append([]*appProblem{}, ps.List...), ps.Ignored...), "combo.known-bad")
	if len(cs) != 1 {
		t.Fatalf("combo.known-bad: %+v", cs)
	}
	c := cs[0]
	noted := false
	for _, ev := range c.Evidence {
		noted = noted || strings.Contains(ev.Text, "may be fixed") && strings.Contains(ev.Text, "2026-10-01")
	}
	if !noted || c.Severity != finding.Info || c.Confidence != finding.Possible {
		t.Fatalf("may-be-fixed entry not noted: %+v %+v", c.Finding, c.Evidence)
	}
}

// TestRule06PWaylithOwnerOnlyHeaderFolderCompetes: 06 §4: the 1.7 default-folder log belongs
// to the newest Waylith launch's Game Config, but only Game Configs on the game folder the
// header names compete: another 1.7 game on the same default data folder that launched later
// never takes it.
func TestRule06PWaylithOwnerOnlyHeaderFolderCompetes(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
	scanNow(t, e)
	e.MustRun("env", "add", "sib", "--like", "main")
	other := filepath.Join(e.Root, "Games", "RimWorld 1.7 copy")
	e.WriteFile(filepath.Join(other, "RimWorld.exe"), "")
	e.WriteFile(filepath.Join(other, "Version.txt"), "1.7.5014 rev1195\n")
	// Same (default) data folder as main: only the header's game folder tells them apart.
	e.MustRun("env", "add", "copy17", "--game", other)
	e.MustRun("env", "use", "main")
	main, _ := e.App.Store.EnvByName("main")
	copy17, _ := e.App.Store.EnvByName("copy17")
	if copy17.UserDataRoot != main.UserDataRoot {
		t.Fatalf("copy17 got its own data folder %q; the case needs a shared one", copy17.UserDataRoot)
	}
	// sib once launched on the default data folder too: two Game Configs of this game compete,
	// so the launch records decide.
	sib, _ := e.App.Store.EnvByName("sib")
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: sib.ID, UserDataRoot: main.UserDataRoot, Started: e.Now().Add(-50 * time.Minute), Method: "direct"}); err != nil {
		t.Fatal(err)
	}
	for env, ago := range map[string]time.Duration{main.ID: 30 * time.Minute, copy17.ID: 10 * time.Minute} {
		if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: env, Started: e.Now().Add(-ago), Method: "direct"}); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(e.UserData, "Logs", "Player.log")
	writeLogAt(t, e, log, "=== Waylith log ===\nVersion:   1.7.5028.893\nCommand:   "+filepath.Join(e.Game, "RimWorld.dll")+" -quicktest\n\n", e.Now())
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if err := e.App.CheckLogOwner(st, log); err != nil {
		t.Fatalf("a later launch of another 1.7 game took this game's log: %v", err)
	}
}

// TestRule06PLogFileSelection: 06 §4: on a 1.7+ game's default folder the log is read from
// Logs/ before the folder root; a pre-1.7 game never picks a Waylith-format file.
func TestRule06PLogFileSelection(t *testing.T) {
	t.Parallel()
	header := func(e *testkit.Env, v string) string {
		return "=== Waylith log ===\nVersion:   " + v + "\nCommand:   " + filepath.Join(e.Game, "RimWorld.dll") + " -quicktest\n\n"
	}
	t.Run("1.7 default folder prefers Logs", func(t *testing.T) {
		t.Parallel()
		e := loadoutEnv(t)
		e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.7.5028 rev893")
		scanNow(t, e)
		logs := filepath.Join(e.UserData, "Logs", "Player.log")
		writeLogAt(t, e, filepath.Join(e.UserData, "Player.log"), header(e, "1.7.5028.893"), e.Now().Add(-time.Minute))
		writeLogAt(t, e, logs, header(e, "1.7.5028.893"), e.Now())
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		if cur, _ := e.App.LogPaths(st); !strings.EqualFold(cur, logs) {
			t.Fatalf("1.7 default folder read %q, want %q", cur, logs)
		}
	})
	t.Run("pre-1.7 never picks a Waylith file", func(t *testing.T) {
		t.Parallel()
		e := loadoutEnv(t)
		e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.6.4633 rev1261")
		scanNow(t, e)
		writeLogAt(t, e, filepath.Join(e.UserData, "Player.log"), header(e, "1.7.5028.893"), e.Now())
		st, err := e.App.Loadout()
		if err != nil {
			t.Fatal(err)
		}
		if cur, prev := e.App.LogPaths(st); cur != "" || prev != "" {
			t.Fatalf("a 1.6 game read a 1.7 log: %q %q", cur, prev)
		}
	})
}
