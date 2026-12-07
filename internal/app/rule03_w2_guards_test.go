package app_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule03Source returns the shared or game source of a kind, or nil.
func rule03Source(t *testing.T, e *testkit.Env, gameID string, kind source.Kind) *source.Source {
	t.Helper()
	srcs, err := e.App.Store.Sources(gameID)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range srcs {
		if s.Kind == kind && s.Status == "ok" {
			return s
		}
	}
	return nil
}

// 03 §2 item 3: adding a game that sits in a Steam library while no Workshop folder is
// registered adds that library's Workshop folder.
func TestRule03LibraryWorkshopAddedWithTheGame(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.MustRun("env", "add", "main", "--game", e.Game, "--user-data", e.UserData)
	ws := rule03Source(t, e, "", source.Workshop)
	if ws == nil || env.PathKey(ws.Root) != env.PathKey(e.Workshop) {
		t.Fatalf("Workshop source %+v, want the library's %s", ws, e.Workshop)
	}
}

// 03 §6.1, 03 §6.3, 09 §2: --launch-args refuses -savedatafolder (written or stored) and
// points to --user-data; a launch with such stored arguments starts nothing.
func TestRule03LaunchArgsRefuseSaveDataFolder(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	scanNow(t, e)
	en, _ := e.App.Env()
	for _, args := range []string{"-savedatafolder elsewhere", "-SaveDataFolder=elsewhere", `["-savedatafolder", "x"]`} {
		out, code := e.Run("env", "set", "main", "--launch-args", args)
		if code == 0 || !strings.Contains(out, "--user-data") || !strings.Contains(out, "remove -savedatafolder") {
			t.Fatalf("typed %q: exit %d\n%s", args, code, out)
		}
		if out, code := e.Run("env", "add", "other", "--game", e.Game, "--saves", "own", "--launch-args", args); code == 0 {
			t.Fatalf("env add with %q: exit 0\n%s", args, out)
		}
		if err := e.App.Store.SetMeta("env:"+en.ID+":launch_args", args); err != nil {
			t.Fatal(err)
		}
		if _, err := e.App.Launch(false); err == nil || !strings.Contains(err.Error(), "remove -savedatafolder") {
			t.Fatalf("stored %q: launch error %v", args, err)
		}
		if len(e.Launched) != 0 {
			t.Fatal("a refused launch started the game")
		}
	}
}

// 03 §6.1: game.name starts as the first environment's name and stays when siblings are
// added or that environment is renamed; env set --name renames only that environment and
// keeps its user data folder, current plan and the names in its launch history.
func TestRule03RenameKeepsInstallationAndHistory(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	scanNow(t, e)
	main, _ := e.App.Store.EnvByName("main")
	plan := e.App.Store.CurrentPlanID(main.ID)
	if err := e.App.Store.AddLaunchRecord(&store.LaunchRecord{EnvID: main.ID, Started: e.Now(), Method: "direct"}); err != nil {
		t.Fatal(err)
	}
	e.MustRun("env", "add", "alt", "--game", e.Game, "--saves", "own")
	e.MustRun("env", "set", "main", "--name", "renamed")
	got, _ := e.App.Store.EnvByName("renamed")
	if got == nil || got.ID != main.ID || got.UserDataRoot != main.UserDataRoot || got.GameID != main.GameID {
		t.Fatalf("renamed %+v, was %+v", got, main)
	}
	if p := e.App.Store.CurrentPlanID(main.ID); p != plan {
		t.Fatalf("current plan %d, was %d", p, plan)
	}
	if alt, _ := e.App.Store.EnvByName("alt"); alt == nil || alt.GameID != main.GameID {
		t.Fatalf("the sibling changed: %+v", alt)
	}
	g, err := e.App.Store.GameByID(main.GameID)
	if err != nil || g == nil || g.Name != "main" {
		t.Fatalf("game %+v (%v), want the name main kept", g, err)
	}
	ls, err := e.App.Store.Launches(main.ID, 10)
	if err != nil || len(ls) != 1 || ls[0].EnvName != "main" {
		t.Fatalf("launches %+v (%v), want the historical name main", ls, err)
	}
}

// rule03Pairs yields the same bytes for two reads in a row, then other bytes: an
// Instance and the Lineage created right after it get one ID.
type rule03Pairs struct{ n int }

func (r *rule03Pairs) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(0x40 + r.n/2)
	}
	r.n++
	return len(p), nil
}

// 03 §1: output shortens an ID to its shortest unique prefix (at least 4 characters);
// Instance and Lineage prefixes are computed separately, so an Instance and a Lineage
// with one ID both get 4 characters.
func TestRule03PrefixesPerKind(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.App.Rand = &rule03Pairs{}
	e.AddWorkshop("4301", testkit.Sample("tester.prefix", "Prefix"))
	scanNow(t, e)
	m := one(t, e, "Prefix")
	if m.ID != m.LineageID {
		t.Fatalf("setup: instance %s and lineage %s differ", m.ID, m.LineageID)
	}
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	if r, l := ix.Ref(m.ID), ix.LRef(m.LineageID); r != "#"+m.ID[:4] || l != "L#"+m.ID[:4] {
		t.Fatalf("refs %s %s, want 4 characters each", r, l)
	}
}
