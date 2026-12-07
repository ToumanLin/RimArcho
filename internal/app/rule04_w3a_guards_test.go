package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule04w3aQuestion leaves a question asking whether "Elsewhere" (Instance new) is the gone
// Instance orig.
func rule04w3aQuestion(t *testing.T) (e *testkit.Env, qid int64, orig, newID string) {
	t.Helper()
	e = setup(t, false)
	dir := filepath.Join(e.Game, "Mods", "Gone")
	e.WriteMod(dir, testkit.Sample("tester.gone", "Gone"))
	scanNow(t, e)
	orig = one(t, e, "Gone").ID
	e.Remove(dir)
	scanNow(t, e)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Elsewhere"), testkit.Sample("tester.renamed", "Gone"))
	scanNow(t, e)
	qs, _ := e.App.Store.Questions(mustEnv(t, e), false)
	if len(qs) != 1 || qs[0].CandidateID != orig {
		t.Fatalf("questions = %+v", qs)
	}
	return e, qs[0].ID, orig, qs[0].InstanceID
}

// 04 §2.4: answering copy puts the new Instance in the candidate's Lineage, confirmed;
// answering unrelated closes the question and changes no Lineage.
func TestRule04W3aCopyAndUnrelatedAnswers(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{"copy", "unrelated"} {
		e, qid, orig, newID := rule04w3aQuestion(t)
		ix, _ := e.App.Index()
		origLineage, newLineage := ix.ByID[orig].LineageID, ix.ByID[newID].LineageID
		if _, err := e.App.ResolveQuestion(qid, answer); err != nil {
			t.Fatal(err)
		}
		ix, _ = e.App.Index()
		m := ix.ByID[newID]
		if answer == "copy" && (m.LineageID != origLineage || m.LineageBasis != identity.BasisConfirmed) {
			t.Errorf("copy: lineage %s basis %q, want %s confirmed", m.LineageID, m.LineageBasis, origLineage)
		}
		if answer == "unrelated" && (m.LineageID != newLineage || m.LineageBasis != identity.BasisRoot) {
			t.Errorf("unrelated: lineage %s basis %q, want %s unchanged", m.LineageID, m.LineageBasis, newLineage)
		}
		if q, err := e.App.Store.QuestionByID(qid); err != nil || q.Status != "resolved" || q.Resolution != answer {
			t.Errorf("%s: question %+v err %v", answer, q, err)
		}
	}
}

// 04 §2.5: an Instance that disappears becomes a tombstone that keeps its Lineage and its
// snapshots, and keeps them when it comes back.
func TestRule04W3aTombstoneKeepsLineage(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	dir := e.AddWorkshop("1018", testkit.Sample("tester.keep", "Keeps"))
	e.CopyTree(dir, filepath.Join(e.Game, "Mods", "Keeps Local")) // a second Lineage member
	scanNow(t, e)
	var before *store.Mod
	for _, m := range named(t, e, "Keeps") {
		if m.Kind == source.Workshop {
			before = m
		}
	}
	backup := filepath.Join(e.Root, "backup")
	e.Move(dir, backup)
	scanNow(t, e)
	for _, m := range named(t, e, "Keeps") {
		if m.ID != before.ID {
			continue
		}
		if m.Status != identity.Tombstone || m.LineageID != before.LineageID || m.SnapID != before.SnapID {
			t.Fatalf("tombstone %s lineage %s snapshot %d, want lineage %s snapshot %d", m.Status, m.LineageID, m.SnapID, before.LineageID, before.SnapID)
		}
	}
	e.Move(backup, dir)
	scanNow(t, e)
	for _, m := range named(t, e, "Keeps") {
		if m.LineageID != before.LineageID {
			t.Fatalf("%s back in lineage %s, want %s", m.ID, m.LineageID, before.LineageID)
		}
	}
}

// 04 §3: lineage split moves an Instance to a new Lineage and a rescan keeps it apart;
// merge moves the second Lineage into the first, which keeps its ID.
func TestRule04W3aSplitKeptMergeIntoFirst(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	src := e.AddWorkshop("3011", testkit.Sample("tester.fam2", "Family2"))
	e.CopyTree(src, filepath.Join(e.Game, "Mods", "Family2 Copy"))
	scanNow(t, e)
	var ws, local *store.Mod
	for _, m := range named(t, e, "Family2") {
		if m.Kind == source.Local {
			local = m
		} else {
			ws = m
		}
	}
	ix, _ := e.App.Index()
	e.MustRun("lineage", "split", ix.Ref(local.ID))
	scanNow(t, e)
	lineages := map[string]string{}
	for _, m := range named(t, e, "Family2") {
		lineages[m.ID] = m.LineageID
	}
	if lineages[ws.ID] == lineages[local.ID] {
		t.Fatal("a rescan undid the split")
	}
	ix, _ = e.App.Index()
	first := lineages[local.ID]
	e.MustRun("lineage", "merge", ix.LRef(first), ix.Ref(ws.ID))
	scanNow(t, e)
	for _, m := range named(t, e, "Family2") {
		if m.LineageID != first {
			t.Fatalf("%s in lineage %s after merge, want the first Lineage %s", m.ID, m.LineageID, first)
		}
	}
}

// 04 §2.4: answering same supersedes the other open questions about the same candidate.
func TestRule04W3aSameSupersedesOtherQuestions(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	dir := filepath.Join(e.Game, "Mods", "Gone")
	e.WriteMod(dir, testkit.Sample("tester.gone", "Gone"))
	scanNow(t, e)
	orig := one(t, e, "Gone")
	e.Remove(dir)
	scanNow(t, e)
	e.WriteMod(filepath.Join(e.Game, "Mods", "Elsewhere"), testkit.Sample("tester.renamed", "Gone"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Third"), testkit.Sample("tester.third", "Third"))
	sid := scanNow(t, e)
	qs, _ := e.App.Store.Questions(mustEnv(t, e), false)
	if len(qs) != 1 || qs[0].CandidateID != orig.ID {
		t.Fatalf("questions = %+v", qs)
	}
	third := one(t, e, "Third")
	r, err := e.App.Store.DB.Exec(`INSERT INTO identity_question(game_id,scan_id,instance_id,observation_snapshot_id,candidate_instance_id,score)
		VALUES(?,?,?,?,?,1)`, mustEnv(t, e), sid, third.ID, third.SnapID, orig.ID)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := r.LastInsertId()
	if err := e.App.Store.ResolveSame(qs[0], e.Now()); err != nil {
		t.Fatal(err)
	}
	q, err := e.App.Store.QuestionByID(other)
	if err != nil {
		t.Fatal(err)
	}
	if q.Status != "resolved" || q.Resolution != "superseded" {
		t.Fatalf("other question %s %q, want resolved superseded", q.Status, q.Resolution)
	}
}
