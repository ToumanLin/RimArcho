package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRuleAPICreditAnswerIsWhole: docs/api/steam-credit.md "Query and answer": empty IDs,
// unknown batches and batches not yet due reject the whole answer with nothing committed;
// a repeated dismissal is idempotent; a dismissal is never reversed.
func TestRuleAPICreditAnswerIsWhole(t *testing.T) {
	t.Parallel()
	e, batch, items := creditEnv(t, "8100")
	creditDue(t, e, items)
	notDue, err := e.App.Store.CreateCreditBatch(e.Now(), items)
	if err != nil {
		t.Fatal(err)
	}
	state := func(id int64) string {
		t.Helper()
		bs, err := e.App.Store.CreditBatches("")
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range bs {
			if b.ID == id {
				return b.State
			}
		}
		return ""
	}
	if state(batch) != "prompt" || state(notDue) != "counting" {
		t.Fatalf("fixture: %s %s", state(batch), state(notDue))
	}
	if err := e.App.CreditAnswer(nil, true); err == nil {
		t.Fatal("an empty answer was taken")
	}
	for _, ids := range [][]int64{{batch, notDue}, {batch, 99999}} {
		if err := e.App.CreditAnswer(ids, true); err == nil {
			t.Fatalf("answer %v was taken", ids)
		}
		if s := state(batch); s != "prompt" {
			t.Fatalf("answer %v committed part: the due batch is %s", ids, s)
		}
	}
	for range 2 {
		if err := e.App.CreditAnswer([]int64{batch}, false); err != nil {
			t.Fatalf("dismissing again: %v", err)
		}
	}
	if err := e.App.CreditAnswer([]int64{batch}, true); err == nil || state(batch) != "dismissed" {
		t.Fatalf("dismissal reversed: %v %s", err, state(batch))
	}
}

// TestRuleAPICreditPackRetainsCopy: docs/api/steam-credit.md "Limits and validation": the
// handoff never rewrites a fixed pack, and a pack that still uses the SteamCMD copy retains
// the item (the copy is not recycled) while the lists move to the Workshop copy.
func TestRuleAPICreditPackRetainsCopy(t *testing.T) {
	t.Parallel()
	e, batch, items := creditEnv(t, "8100")
	creditStart(t, e, batch, items)
	creditClient(t, e, items)
	e.MustRun("enable", items[0].InstanceID)
	e.MustRun("save")
	e.MustRun("pack", "build", "creditpack")
	packs, err := e.App.Packs()
	if err != nil || len(packs) != 1 {
		t.Fatalf("packs %v %v", packs, err)
	}
	usesOld := false
	for _, en := range packs[0].Entries {
		usesOld = usesOld || en.Instance == items[0].InstanceID
	}
	if !usesOld {
		t.Fatalf("fixture: the pack does not use the SteamCMD copy: %+v", packs[0].Entries)
	}
	before := ruleAPIPackFiles(t, e.App.PacksDir())
	e.App.TrashFunc = func(string) error { t.Fatal("a copy a pack uses was recycled"); return nil }
	if err := e.App.CreditStep(nil); err != nil {
		t.Fatal(err)
	}
	it := creditItem(t, e, batch)
	if it.State != "retained" || !strings.Contains(it.Result, "pack") {
		t.Fatalf("pack use: %+v", it)
	}
	if inPlan(t, e, items[0].InstanceID) || it.TargetID == "" || !inPlan(t, e, it.TargetID) {
		t.Fatalf("the list did not move to the Workshop copy: %+v", it)
	}
	if after := ruleAPIPackFiles(t, e.App.PacksDir()); after != before {
		t.Fatalf("the pack's record was rewritten:\n%s\n---\n%s", before, after)
	}
}

// ruleAPIPackFiles is every pack.json under dir, concatenated.
func ruleAPIPackFiles(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".json") && !strings.Contains(p, string(filepath.Separator)+"Mods"+string(filepath.Separator)) {
			b, _ := os.ReadFile(p)
			out = append(out, p+"\n"+string(b))
		}
		return nil
	})
	return strings.Join(out, "\n")
}
