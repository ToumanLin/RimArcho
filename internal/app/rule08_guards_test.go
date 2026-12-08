package app_test

// Guards for 08 rules that had no test of their own (docs/prune/rules/08.tsv).

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 08 §1.2 step 2, §2.1: `archo sort` marks the constraint a cycle drops `[broken]`, and a
// two-Mod rule whose references are one Lineage is refused.
func TestRule08SortMarksBrokenAndRefusesSameLineage(t *testing.T) {
	t.Parallel()
	e := setup(t, false)
	for _, n := range []string{"X", "Y"} {
		other := map[string]string{"X": "tester.y", "Y": "tester.x"}[n]
		m := testkit.Sample("tester."+strings.ToLower(n), n)
		e.WriteMod(filepath.Join(e.Game, "Mods", n), m)
		e.WriteFile(filepath.Join(e.Game, "Mods", n, "About", "About.xml"),
			strings.Replace(m.AboutXML(), "</ModMetaData>", "<loadAfter><li>"+other+"</li></loadAfter></ModMetaData>", 1))
	}
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.x", "tester.y")
	scanNow(t, e)
	if out := e.MustRun("sort", "--dry-run"); strings.Count(out, "[broken]") != 1 {
		t.Fatalf("one dropped constraint should be marked [broken]:\n%s", out)
	}
	x := refOf(t, e, "X", "")
	if out, code := e.Run("rule", "add", "after", x, "pkg:tester.x"); code == 0 || !strings.Contains(out, "same lineage") {
		t.Fatalf("same-Lineage rule: exit %d\n%s", code, out)
	}
}

// 08 §2.3: `archo data status` calls a dataset old once its download is more than 30 days
// old, and then suggests `archo data update`.
func TestRule08DataStatusOldAfter30Days(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	payloads := map[string]string{
		"rules":            `{"timestamp":1,"rules":{}}`,
		"steamdb":          `{"version":1,"database":{}}`,
		"replacements":     `{"version":"v","rules":[]}`,
		"noversionwarning": `<ModIdsToFix><li>tester.a</li></ModIdsToFix>`,
	}
	for _, d := range app.Datasets {
		path := filepath.Join(e.Root, "sources", d.File)
		e.WriteFile(path, payloads[d.Key])
		e.MustRun("config", "set", "data."+d.Key+".url", path)
	}
	t0 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	e.App.Now = func() time.Time { return t0 }
	e.MustRun("data", "update")
	e.App.Now = func() time.Time { return t0.Add(29 * 24 * time.Hour) }
	if out := e.MustRun("data", "status"); strings.Contains(out, "older than 30 days") || strings.Contains(out, "archo data update") {
		t.Fatalf("29 days: called old:\n%s", out)
	}
	e.App.Now = func() time.Time { return t0.Add(31 * 24 * time.Hour) }
	if out := e.MustRun("data", "status"); strings.Count(out, "[older than 30 days]") != len(app.Datasets) || !strings.Contains(out, "archo data update") {
		t.Fatalf("31 days: not called old:\n%s", out)
	}
}
