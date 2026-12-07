package app_test

// Wave-2 guards for 07 rules that were kept as text (docs/prune/rules/07.tsv): player data
// and the cached plan read.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule07Mods returns the index entries named name.
func rule07Mods(t *testing.T, e *testkit.Env, name string) []*store.Mod {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	var out []*store.Mod
	for _, m := range ix.Mods {
		if m.Name == name {
			out = append(out, m)
		}
	}
	return out
}

// 07 §6.1: alias, note, tags and category belong to the Lineage: set on one copy, every
// copy shows them; find matches the alias and the Mod's own name; tags are case-insensitive
// and keep the order they were added in; list --filter tag:<tag> filters by them; a
// category must be one of 16 §2.5's.
func TestRule07PlayerDataPerLineage(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	src := e.AddWorkshop("3001", testkit.Sample("tester.fam", "Family"))
	e.CopyTree(src, filepath.Join(e.Game, "Mods", "Family Copy"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Other"), testkit.Sample("tester.other", "Other"))
	scanNow(t, e)
	ws := refOf(t, e, "Family", source.Workshop)
	e.MustRun("alias", ws, "Rule07 Alias")
	e.MustRun("note", ws, "rule07 note")
	e.MustRun("tag", "add", ws, "Zeta", "alpha")
	e.MustRun("tag", "add", ws, "ZETA")
	e.MustRun("category", ws, "library")
	ms := rule07Mods(t, e, "Family")
	if len(ms) != 2 {
		t.Fatalf("copies: %d", len(ms))
	}
	for _, m := range ms {
		if m.Alias != "Rule07 Alias" || m.Note != "rule07 note" || m.Category != "library" || strings.Join(m.Tags, ",") != "Zeta,alpha" {
			t.Fatalf("%s (%s): alias %q note %q category %q tags %v", m.ID, m.Kind, m.Alias, m.Note, m.Category, m.Tags)
		}
	}
	for _, q := range []string{"Rule07 Alias", "Family"} {
		if out := e.MustRun("find", q); strings.Count(out, "Family") < 1 && strings.Count(out, "Rule07 Alias") < 1 || strings.Contains(out, "Other") {
			t.Fatalf("find %q:\n%s", q, out)
		}
		if out := e.MustRun("find", q); !strings.Contains(out, ws) {
			t.Fatalf("find %q does not list %s:\n%s", q, ws, out)
		}
	}
	out := e.MustRun("list", "--filter", "tag:ALPHA")
	if !strings.Contains(out, ws) || strings.Contains(out, "Other") {
		t.Fatalf("tag filter:\n%s", out)
	}
	if out, code := e.Run("category", ws, "weapons"); code == 0 {
		t.Fatalf("unknown category accepted:\n%s", out)
	}
}

// 07 §6.1: a Lineage split copies the alias, note, category and tags to the new Lineage.
func TestRule07LineageSplitCopiesPlayerData(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	src := e.AddWorkshop("3001", testkit.Sample("tester.fam", "Family"))
	e.CopyTree(src, filepath.Join(e.Game, "Mods", "Family Copy"))
	scanNow(t, e)
	ws, local := refOf(t, e, "Family", source.Workshop), refOf(t, e, "Family", source.Local)
	e.MustRun("alias", ws, "Fam")
	e.MustRun("note", ws, "kept")
	e.MustRun("category", ws, "library")
	e.MustRun("tag", "add", ws, "t1", "t2")
	e.MustRun("lineage", "split", local)
	ms := rule07Mods(t, e, "Family")
	if len(ms) != 2 || ms[0].LineageID == ms[1].LineageID {
		t.Fatal("split did not separate")
	}
	for _, m := range ms {
		if m.Alias != "Fam" || m.Note != "kept" || m.Category != "library" || strings.Join(m.Tags, ",") != "t1,t2" {
			t.Fatalf("%s after split: %q %q %q %v", m.Kind, m.Alias, m.Note, m.Category, m.Tags)
		}
	}
}

// 07 §2.1: the plan read is cached, but a change of ModsConfig.xml outside RimArcho is
// seen on the next read.
func TestRule07LoadoutCacheSeesModsConfigChange(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	if got := joined(active(t, e)); got != "Core, Harmony, A, ?gone.mod" {
		t.Fatalf("start: %s", got)
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.b")
	if got := joined(active(t, e)); got != "Core, B" {
		t.Fatalf("after the game changed ModsConfig.xml: %s", got)
	}
}
