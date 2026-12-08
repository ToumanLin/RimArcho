package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/oplog"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule04Count runs a count query.
func rule04Count(t *testing.T, e *testkit.Env, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.App.Store.DB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// 04 §1.3: when unchanged files' dependencies now read differently (a parser that learned a
// field), the scan rewrites the stored declaration in place: no new snapshot, no event.
func TestRule04DeclarationReparsedInPlace(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	m := testkit.Sample("tester.reparse", "Reparse")
	m.Deps = []string{"tester.dep"}
	e.AddWorkshop("4601", m)
	scanNow(t, e)
	mod := one(t, e, "Reparse")
	// What an older parser stored: the same declaration without its dependencies.
	if _, err := e.App.Store.DB.Exec(`UPDATE snapshot SET decl_blob=json_remove(decl_blob, '$.dependencies') WHERE id=?`, mod.SnapID); err != nil {
		t.Fatal(err)
	}
	if deps := one(t, e, "Reparse").Decl().Dependencies; len(deps) != 0 {
		t.Fatalf("setup: stored dependencies %+v", deps)
	}
	snaps := rule04Count(t, e, `SELECT count(*) FROM snapshot WHERE instance_id=?`, mod.ID)
	sid := scanNow(t, e)
	wantKinds(t, eventsOf(t, e, sid), map[string]int{})
	after := one(t, e, "Reparse")
	if after.SnapID != mod.SnapID || rule04Count(t, e, `SELECT count(*) FROM snapshot WHERE instance_id=?`, mod.ID) != snaps {
		t.Fatalf("a new snapshot was written (%d, was %d)", after.SnapID, mod.SnapID)
	}
	if deps := after.Decl().Dependencies; len(deps) != 1 || deps[0].PackageID != "tester.dep" {
		t.Fatalf("stored dependencies after the rescan %+v, want tester.dep", deps)
	}
}

// 04 §1.4: when a stored file list was dropped (04 §4.1), provenance says the files differ
// and that the stored lists do not say which, pointing to archo scan --full.
func TestRule04ProvenanceWithoutFileLists(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	s := testkit.Sample("tester.provlist", "ProvList")
	e.AddWorkshop("4602", s)
	s.Files["Defs/Extra.xml"] = "<Defs/>\n"
	e.WriteMod(filepath.Join(e.Game, "Mods", "ProvListLocal"), s)
	e.AddEnv(false)
	scanNow(t, e)
	var ws string
	for _, m := range named(t, e, "ProvList") {
		if m.WorkshopID() == "4602" && m.Rel == "4602" {
			if _, err := e.App.Store.DB.Exec(`DELETE FROM snapshot_file WHERE snapshot_id=?`, m.SnapID); err != nil {
				t.Fatal(err)
			}
			if _, err := e.App.Store.DB.Exec(`DELETE FROM snapshot_list WHERE snapshot_id=?`, m.SnapID); err != nil {
				t.Fatal(err)
			}
			ws = m.ID
		}
	}
	if ws == "" {
		t.Fatal("setup: no Workshop copy")
	}
	ix, _ := e.App.Index()
	local := rule04Local(t, e, "ProvList")
	out := e.MustRun("mod", ix.Ref(local.ID))
	if !strings.Contains(out, "files differ from Workshop 4602") || !strings.Contains(out, "the stored file lists do not say which (archo scan --full)") {
		t.Fatalf("provenance:\n%s", out)
	}
}

// 04 §4: an operation-log row of an action in a Game Config carries that environment's ID.
func TestRule04OpLogRowsCarryTheEnvironment(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.MustRun("launch")
	en, _ := e.App.Env()
	rows := opRows(t, e)
	for _, op := range []string{oplog.Launch, oplog.ModsConfigWrite} {
		r := findOp(rows, op, oplog.OK)
		if r == nil || r.EnvID != en.ID {
			t.Fatalf("%s row %+v, want env %s", op, r, en.ID)
		}
	}
}

// 04 §4: Store.ApplyScan publishes a scan atomically across sources: a failure while writing
// one source's results leaves no Instance of any source behind.
func TestRule04ApplyScanIsAtomic(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("4603", testkit.Sample("tester.wsatomic", "WS Atomic"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Rule04Fail"), testkit.Sample("tester.failing", "Failing"))
	if _, err := e.App.Store.DB.Exec(`CREATE TRIGGER rule04_fail BEFORE INSERT ON change_event
		WHEN NEW.detail LIKE '%Rule04Fail%' BEGIN SELECT RAISE(ABORT, 'rule04 injected failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.Scan(false); err == nil || !strings.Contains(err.Error(), "rule04 injected failure") {
		t.Fatalf("scan error %v, want the injected failure", err)
	}
	if n := rule04Count(t, e, `SELECT count(*) FROM instance`); n != 0 {
		t.Fatalf("%d Instances written by a failed scan", n)
	}
	if n := rule04Count(t, e, `SELECT count(*) FROM change_event`); n != 0 {
		t.Fatalf("%d events written by a failed scan", n)
	}
}

// 04 §1.1: the guide's second step leaves out --game-only while the shared Mod folders were
// never read (App.SharedUnread); a --game-only scan does not read them.
func TestRule04SharedUnreadUntilAFullScan(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	e.AddWorkshop("4604", testkit.Sample("tester.shared", "Shared"))
	if !e.App.SharedUnread() {
		t.Fatal("shared folders count as read before any scan")
	}
	e.MustRun("scan", "--game-only")
	if !e.App.SharedUnread() {
		t.Fatal("a --game-only scan counted as reading the shared folders")
	}
	e.MustRun("scan")
	if e.App.SharedUnread() {
		t.Fatal("shared folders still unread after a full scan")
	}
}
