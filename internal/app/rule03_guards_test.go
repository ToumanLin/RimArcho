package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule03Labels maps every source label, retired ones included, to its status.
func rule03Labels(t *testing.T, e *testkit.Env) map[string]string {
	t.Helper()
	rows, err := e.App.Store.DB.Query(`SELECT label, status FROM source`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var l, s string
		if err := rows.Scan(&l, &s); err != nil {
			t.Fatal(err)
		}
		out[l] = s
	}
	return out
}

// 03 §3.1: an environment name is not empty and has no spaces, ':' or '#'.
func TestRule03EnvNameRejected(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for _, name := range []string{"two words", "a:b", "a#b", ""} {
		if out, code := e.Run("env", "add", name, "--game", e.Game); code == 0 || !strings.Contains(out, "without spaces, ':', '#'") {
			t.Errorf("env add %q: exit %d, want the name refused:\n%s", name, code, out)
		}
	}
	if out, code := e.Run("env", "add", "fine-name", "--game", e.Game); code != 0 {
		t.Fatalf("a valid name was refused: exit %d\n%s", code, out)
	}
}

// 03 §3.1 "Data directory check", 03 §5 A29: a game or user data folder that overlaps
// RimArcho's data directory is refused by env add and env set (own saves under
// <data>/userdata are the exception); a user data folder elsewhere is "custom" saves.
func TestRule03DataDirectoryCheck(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	inside := filepath.Join(e.Home, "Games", "RimWorld")
	e.CopyTemplate("core", filepath.Join(inside, "Data", "Core"))
	e.WriteFile(filepath.Join(inside, "RimWorldWin64.exe"), "")
	if out, code := e.Run("env", "add", "inner", "--game", inside); code == 0 || !strings.Contains(out, "overlaps") {
		t.Fatalf("env add with the game inside the data directory: exit %d\n%s", code, out)
	}
	if out, code := e.Run("env", "set", "main", "--user-data", filepath.Join(e.Home, "custom")); code == 0 || !strings.Contains(out, "overlaps") {
		t.Fatalf("env set with user data inside the data directory: exit %d\n%s", code, out)
	}
	if out := e.MustRun("env", "set", "main", "--user-data", filepath.Join(e.Root, "MyUserData")); !strings.Contains(out, "saves: custom") {
		t.Fatalf("a user data folder elsewhere is custom saves:\n%s", out)
	}
}

// 03 §4.1: the default label is the kind and further sources of the same kind get
// steamcmd2, steamcmd3…; a removed Mod folder is retired and relabelled
// <label>-removed, and the next scan tombstones its Instances.
func TestRule03SourceLabels(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	a := filepath.Join(e.Root, "CmdA")
	b := filepath.Join(e.Root, "CmdB")
	e.WriteMod(filepath.Join(a, "7001"), testkit.Sample("tester.a", "Cmd A"))
	e.WriteMod(filepath.Join(b, "7002"), testkit.Sample("tester.b", "Cmd B"))
	e.MustRun("folder", "add", "steamcmd", a)
	e.MustRun("folder", "add", "steamcmd", b)
	got := rule03Labels(t, e)
	if got["steamcmd"] != "ok" || got["steamcmd2"] != "ok" {
		t.Fatalf("labels %v, want steamcmd and steamcmd2", got)
	}
	scanNow(t, e)
	e.MustRun("folder", "remove", "src:steamcmd2")
	got = rule03Labels(t, e)
	if got["steamcmd2-removed"] != "retired" || got["steamcmd2"] != "" {
		t.Fatalf("labels %v, want steamcmd2-removed retired", got)
	}
	sid := scanNow(t, e)
	if k := kinds(eventsOf(t, e, sid)); k["disappeared"] != 1 {
		t.Fatalf("events %v, want one disappeared", k)
	}
}

// 03 §4.2, 03 §5 A24: answering no to a pending re-binding retires the old source as
// <label>-old and creates a new source at the new root under the original label.
func TestRule03RebindNoRelabelsOld(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	for _, n := range []string{"L0", "L1", "L2"} {
		e.WriteMod(filepath.Join(e.Game, "Mods", n), testkit.Sample("tester."+strings.ToLower(n), n))
	}
	scanNow(t, e)
	other := filepath.Join(e.Root, "Other", "RimWorld")
	e.CopyTemplate("core", filepath.Join(other, "Data", "Core"))
	e.WriteFile(filepath.Join(other, "RimWorldWin64.exe"), "")
	for _, n := range []string{"O0", "O1", "O2"} {
		e.WriteMod(filepath.Join(other, "Mods", n), testkit.Sample("tester."+strings.ToLower(n), n))
	}
	e.MustRun("env", "set", "main", "--game", other)
	if got := rule03Labels(t, e); got["local"] != "rebind-pending" {
		t.Fatalf("labels %v, want local rebind-pending", got)
	}
	e.MustRun("env", "rebind", "src:local", "no")
	got := rule03Labels(t, e)
	if got["local-old"] != "retired" || got["local"] != "ok" {
		t.Fatalf("labels %v, want local-old retired and a new local ok", got)
	}
}
