package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func listedMods(t *testing.T, e *testkit.Env) []string {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, en := range st.List {
		if m := st.Ix.ByID[en.Instance]; m != nil && m.WorkshopID() != "" {
			out = append(out, m.WorkshopID()+" "+m.Status)
		}
	}
	return out
}

// TestRule04ScansAtOnceOneRecord: 04 §2, two scans at once (the window and archo.exe) that
// find the same new folder give it one record. The second to write reads what is known again.
func TestRule04ScansAtOnceOneRecord(t *testing.T) {
	t.Parallel()
	e := sharedFixture(t)
	e.AddWorkshop("1003", testkit.Sample("tester.c", "Gamma"))
	other, err := e.ChildApp()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	ran := false
	_, err = e.App.ScanWith(app.ScanOptions{Progress: func(p app.ScanProgress) {
		if p.Saving && !ran { // the folders are read, nothing is written yet
			ran = true
			if _, err := other.Scan(false); err != nil {
				t.Error(err)
			}
		}
	}})
	if err != nil || !ran {
		t.Fatal(ran, err)
	}
	var n int
	if err := e.App.Store.DB.QueryRow(`SELECT count(*) FROM instance WHERE rel_path='1003'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("%d records of one folder (%v)", n, err)
	}
}

// TestRule04ScannedTwiceMerges: 04 §2, the two records older versions made that way become
// one, and a list that names the dropped record names the kept one.
func TestRule04ScannedTwiceMerges(t *testing.T) {
	t.Parallel()
	e := sharedFixture(t)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	live := st.List[1].Instance
	const gone = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	db := e.App.Store.DB
	for _, q := range []string{
		`INSERT INTO lineage SELECT '` + gone + `', environment_id, '` + gone + `', created_at FROM lineage WHERE id=(SELECT lineage_id FROM instance WHERE id='` + live + `')`,
		`INSERT INTO instance SELECT '` + gone + `', game_id, '` + gone + `', lineage_basis, source_id, rel_path, real_path, 'tombstone', residue, current_snapshot_id, first_seen+3, first_seen+3, first_seen+1000, unloadable FROM instance WHERE id='` + live + `'`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	list := st.List.Clone()
	list[1] = loadout.Entry{Instance: gone}
	if _, err := db.Exec(`UPDATE workspace SET entries=?`, list.Encode()); err != nil {
		t.Fatal(err)
	}
	e.Open()
	if got := listedMods(t, e); len(got) != 1 || got[0] != "1001 live" {
		t.Fatalf("list: %v", got)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM instance WHERE id=?`, gone).Scan(&n); err != nil && n != 0 {
		t.Fatal("the dropped record stayed")
	}
}

// TestRule07GoneModFollowsPackage: 07 §1.1, a listed Mod that left the disk (one of two with a
// packageId, unsubscribed) reads as the copy the game loads in its place, with nothing to
// disable; when it comes back before the list is edited, the list has it again.
func TestRule07GoneModFollowsPackage(t *testing.T) {
	t.Parallel()
	e := sharedFixture(t)
	e.AddWorkshop("1009", testkit.Sample("tester.a", "Alpha again"))
	e.MustRun("scan")
	if got := listedMods(t, e); len(got) != 1 || got[0] != "1001 live" {
		t.Fatalf("before: %v", got)
	}
	e.Unsubscribe("1001")
	if err := os.RemoveAll(filepath.Join(e.Workshop, "1001")); err != nil {
		t.Fatal(err)
	}
	e.MustRun("scan")
	if got := listedMods(t, e); len(got) != 1 || got[0] != "1009 live" {
		t.Fatalf("after: %v", got)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	if ch := st.Changes(); len(ch) != 0 {
		t.Fatalf("the list reads as edited: %+v", ch)
	}
	e.AddWorkshop("1001", testkit.Sample("tester.a", "Alpha"))
	e.MustRun("scan")
	if got := listedMods(t, e); len(got) != 1 || got[0] != "1001 live" {
		t.Fatalf("back: %v", got)
	}
}
