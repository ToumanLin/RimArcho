package store

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// 07 §2.6, 04 §4: schema 50 adds mod_groups to the lists, versions and undo steps of a
// schema 49 database; what was stored before stays byte for byte, with no groups.
func TestRule07GroupsSchemaUpgrade(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "archo.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.CreatePlan("", "one", time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	const old, now = `[{"i":"a"},{"m":"gone.mod"}]`, `[{"i":"b"}]`
	if _, err := s.AddVersion(p.ID, &Version{Created: time.Unix(2, 0), Source: "user", Entries: old, GameVersion: "1.6", Note: "n"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWorkspace(&Workspace{PlanID: p.ID, Entries: old, OriginVersion: 1, OriginKind: "save", Updated: time.Unix(3, 0)}); err != nil {
		t.Fatal(err)
	}
	if err := s.EditWorkspace(&Workspace{PlanID: p.ID, Entries: now, OriginVersion: 1, OriginKind: "save", Updated: time.Unix(4, 0)}, old, "disable", nil); err != nil {
		t.Fatal(err)
	}
	for _, tb := range []string{"workspace", "workspace_undo", "loadout_version"} {
		if _, err := s.DB.Exec(`ALTER TABLE ` + tb + ` DROP COLUMN mod_groups`); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.Exec(`UPDATE meta SET value='49' WHERE key='schema_version'`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := s.Meta("schema_version"); got != strconv.Itoa(SchemaVersion) {
		t.Fatalf("schema = %s", got)
	}
	w, err := s.Workspace(p.ID)
	if err != nil || w.Entries != now || w.Groups != "" || w.OriginVersion != 1 {
		t.Fatalf("workspace %+v %v", w, err)
	}
	v, err := s.Version(p.ID, 1)
	if err != nil || v.Entries != old || v.Groups != "" || v.GameVersion != "1.6" || v.Note != "n" {
		t.Fatalf("version %+v %v", v, err)
	}
	st, err := s.PeekStep(p.ID, "undo")
	if err != nil || st == nil || st.Entries != old || st.Groups != "" || st.Op != "disable" {
		t.Fatalf("step %+v %v", st, err)
	}
}

// 07 §2.6: a change of the groups alone is an undo step of its own, and undo and redo bring
// the groups back with the list.
func TestRule07GroupsStep(t *testing.T) {
	t.Parallel()
	s, err := Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, _ := s.CreatePlan("", "one", time.Unix(1, 0))
	w := &Workspace{PlanID: p.ID, Entries: `[]`, Updated: time.Unix(1, 0)}
	if err := s.SetWorkspace(w); err != nil {
		t.Fatal(err)
	}
	w.Groups = `[{"id":1,"name":"A"}]`
	if err := s.EditWorkspace(w, `[]`, "group new", nil); err != nil {
		t.Fatal(err)
	}
	if _, moved := s.WorkspaceMoved(p.ID, `[]`, ""); !moved {
		t.Fatal("a change of the groups is not seen by another window")
	}
	for _, x := range []struct{ from, to, want string }{{"undo", "redo", ""}, {"redo", "undo", w.Groups}} {
		st, err := s.PeekStep(p.ID, x.from)
		if err != nil || st == nil || st.Groups != x.want {
			t.Fatalf("%s: %+v %v", x.from, st, err)
		}
		n := *w
		n.Groups = st.Groups
		if err := s.RestoreStep(&n, `[]`, x.from, x.to, *st); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.Workspace(p.ID); got.Groups != x.want {
			t.Fatalf("after %s: %q", x.from, got.Groups)
		}
	}
}
