package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule164W3CHome is one small scanned home for the 16 §5 table rows: a list saved for 1.5,
// an old library that is missing, and enabled Mods that do or do not look like its
// continuation.
func rule164W3CHome(t *testing.T) (*testkit.Env, *app.LoadoutState) {
	t.Helper()
	SetLang("en")
	e := testkit.New(t)
	e.AddWorkshop("3001", testkit.Mod{PackageID: "tester.a", Name: "Alpha"})
	e.AddWorkshop("3002", testkit.Mod{PackageID: "tester.b", Name: "Beta"})
	// candidates for the missing "Old Library" (packageId oldauthor.oldlibrary)
	e.AddWorkshop("3003", testkit.Mod{PackageID: "fan.oldlibrarycont", Name: "Old Library [1.6] Continued v2.1"}) // same name
	e.AddWorkshop("3004", testkit.Mod{PackageID: "fan.biggerthing", Name: "The Old Library Expanded"})            // name inside
	e.AddWorkshop("3005", testkit.Mod{PackageID: "other.oldlibrary", Name: "Shelves"})                            // packageId part
	e.AddWorkshop("3006", testkit.Mod{PackageID: "fan.oldlibraryzh", Name: "Old Library", Deps: []string{"oldauthor.oldlibrary"}})
	e.AddWorkshop("3007", testkit.Mod{PackageID: "tester.unrelated", Name: "Gardening"})
	e.WriteModsConfig("1.5.4409 rev1", "ludeon.rimworld", "tester.a", "tester.b", "other.oldlibrary", "fan.oldlibraryzh", "fan.biggerthing", "fan.oldlibrarycont", "tester.unrelated")
	e.AddEnv(false)
	extra := filepath.Join(t.TempDir(), "extra")
	if err := os.MkdirAll(extra, 0o755); err != nil {
		t.Fatal(err)
	}
	e.MustRun("folder", "add", "extra", extra)
	e.MustRun("scan")
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	return e, st
}

// 16 §5 table: pkg.duplicate-active offers space to choose the copy to keep, mod.unloadable
// offers space to disable it, a list saved for an older version offers w to save it; all
// three are handle before launch.
func rule164W3CTableRows(t *testing.T, e *testkit.Env, st *app.LoadoutState) {
	a, _ := st.Ix.ResolveOne("pkg:tester.a")
	b, _ := st.Ix.ResolveOne("pkg:tester.b")
	ps := &app.ProblemSet{List: []*app.Problem{
		{Finding: &finding.Finding{Code: "pkg.duplicate-active", Severity: finding.Error, Subjects: []string{finding.Inst(a.ID), finding.Inst(b.ID)}}},
		{Finding: &finding.Finding{Code: "mod.unloadable", Severity: finding.Error, Subjects: []string{finding.Inst(b.ID)}}},
	}}
	want := map[string]struct{ kind, key string }{
		"Alpha is enabled twice":                                      {ActChooseDisable, "space"},
		"The game cannot load Beta":                                   {ActDisable, "space"},
		"The list was saved for 1.5, and the game resets it on start": {ActSave, "w"},
	}
	found := map[string]bool{}
	for _, it := range BuildNeeds(e.App, st, ps).Items {
		for prefix, w := range want {
			if len(it.Text) < len(prefix) || it.Text[:len(prefix)] != prefix {
				continue
			}
			found[prefix] = true
			if len(it.Actions) == 0 || it.Actions[0].Kind != w.kind || it.Actions[0].Key != w.key {
				t.Errorf("%q: first action %+v, want %s on %s", it.Text, it.Actions, w.kind, w.key)
			}
			if SectionTitles[it.Section] != "Fix before launch" || !it.Counted {
				t.Errorf("%q: section %q counted %v, want handle before launch, counted", it.Text, SectionTitles[it.Section], it.Counted)
			}
		}
	}
	for prefix := range want {
		if !found[prefix] {
			t.Errorf("no item %q", prefix)
		}
	}
}

// 16 §5 (view.Action stand-in, dep.missing R): stand-in candidates for a missing package are
// enabled Mods with the same name once bracketed tags, version numbers and words such as
// Continued are dropped, then one name inside the other, then a shared distinctive packageId
// part, best first, at most 3; never a Mod that itself requires the package.
func rule164W3CStandIns(t *testing.T, st *app.LoadoutState) {
	var got []string
	for _, m := range standInCandidates(st, "oldauthor.oldlibrary", "Old Library") {
		got = append(got, m.PackageID)
	}
	want := []string{"fan.oldlibrarycont", "fan.biggerthing", "other.oldlibrary"}
	if len(got) != len(want) {
		t.Fatalf("candidates %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("candidates %v, want %v (same name, then name inside, then packageId part; never the Mod requiring it)", got, want)
		}
	}
}

// 16 §5 "The following do not appear here": information-level Def overrides, patch
// contention, shared Harmony targets and Harmony warnings without log evidence are no item
// on Can it run; they stay in technical information, the CLI and MCP.
func rule164W3CTechnical(t *testing.T, e *testkit.Env, st *app.LoadoutState) {
	a, _ := st.Ix.ResolveOne("pkg:tester.a")
	b, _ := st.Ix.ResolveOne("pkg:tester.b")
	subj := []string{finding.Inst(a.ID), finding.Inst(b.ID)}
	before := len(BuildNeeds(e.App, st, &app.ProblemSet{}).Items)
	ps := &app.ProblemSet{}
	for _, f := range []*finding.Finding{
		{Code: "def.override", Severity: finding.Info, Subjects: subj},
		{Code: "patch.contested", Severity: finding.Info, Subjects: subj},
		{Code: "harmony.shared-target", Severity: finding.Info, Subjects: subj},
		{Code: "harmony.multi-transpiler", Severity: finding.Warning, Subjects: subj},
		{Code: "harmony.skip-prefix", Severity: finding.Warning, Subjects: subj},
	} {
		ps.List = append(ps.List, &app.Problem{Finding: f})
	}
	if items := BuildNeeds(e.App, st, ps).Items; len(items) != before {
		var texts []string
		for _, it := range items {
			texts = append(texts, it.Text)
		}
		t.Errorf("technical findings became items: %q", texts)
	}
}

// 16 §5: the Can it run rows above on one shared scanned home (one scan for all three).
func TestRule164W3CCanItRun(t *testing.T) {
	t.Parallel()
	e, st := rule164W3CHome(t)
	t.Run("keys", func(t *testing.T) { rule164W3CTableRows(t, e, st) })
	t.Run("standins", func(t *testing.T) { rule164W3CStandIns(t, st) })
	t.Run("technical", func(t *testing.T) { rule164W3CTechnical(t, e, st) })
	t.Run("confirmed", func(t *testing.T) { rule164W3CConfirmed(t, e, st) })
	t.Run("libpreview", rule164W3CLibPreview)
	t.Run("dryrun", func(t *testing.T) { rule164W3CDryRun(t, e) })
}

// 16 §6 "Preview": the sort, save and launch previews (view.DryRun, the CLI's --dry-run) are
// read-only: the list and ModsConfig.xml stay as they were, whatever the preview says.
func rule164W3CDryRun(t *testing.T, e *testkit.Env) {
	before, err := os.ReadFile(e.ModsConfig)
	if err != nil {
		t.Fatal(err)
	}
	st0, _ := e.App.Loadout()
	for _, what := range []string{ListSave, ListSort} {
		p, err := DryRun(e.App, what)
		if err != nil || p == nil || len(p.Lines) == 0 {
			t.Fatalf("%s preview: %v %+v", what, err, p)
		}
	}
	after, _ := os.ReadFile(e.ModsConfig)
	if string(after) != string(before) {
		t.Error("a preview wrote ModsConfig.xml")
	}
	st1, _ := e.App.Loadout()
	if len(st0.List) != len(st1.List) {
		t.Fatalf("a preview changed the list: %d → %d entries", len(st0.List), len(st1.List))
	}
	for i := range st0.List {
		if st0.List[i].Instance != st1.List[i].Instance {
			t.Fatalf("a preview changed the list at %d", i)
		}
	}
}

// 16 §6 "Confirm actions that RimArcho cannot undo": identity answers s/c/u, unhide, unpin
// and trash carry a confirmation (the TUI's second press) and a warning (the GUI's dialog);
// so do the settings' forget a folder, download the community data (about 50 MB) and gc.
func rule164W3CConfirmed(t *testing.T, e *testkit.Env, st *app.LoadoutState) {
	a, _ := st.Ix.ResolveOne("pkg:tester.a")
	b, _ := st.Ix.ResolveOne("pkg:tester.b")
	tok := finding.Inst(a.ID)
	acts := []Action{unhide(st, tok), unpin(st, tok), trash(st, tok)}
	for _, x := range questionNeed(st, &store.Question{ID: 1, InstanceID: a.ID, CandidateID: b.ID}).Actions {
		if x.Kind == ActAnswer {
			acts = append(acts, x)
		}
	}
	if len(acts) != 6 {
		t.Fatalf("%d actions, want unhide, unpin, trash and three answers", len(acts))
	}
	for _, x := range acts {
		if x.Confirm == "" || x.Warn == "" {
			t.Errorf("%s (%s): confirm %q warn %q; it cannot be undone, so it is confirmed", x.Label, x.Kind, x.Confirm, x.Warn)
		}
	}
	want := map[string]bool{"gc": false, "data update": false, "folder remove": false}
	for _, g := range []SettingGroup{CommunityDataGroup(e.App), StorageGroup(e.App), DirectoryGroup(e.App)} {
		for _, it := range g.Items {
			for _, x := range it.Actions {
				if len(x.Argv) == 0 {
					continue
				}
				k := x.Argv[0]
				if len(x.Argv) > 1 && k != "gc" {
					k += " " + x.Argv[1]
				}
				if _, ok := want[k]; ok {
					want[k] = true
					if x.Confirm == "" {
						t.Errorf("settings %q has no confirmation", strings.Join(x.Argv, " "))
					}
				}
			}
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("settings have no %q action", k)
		}
	}
}

// 16 §6 "Recycle and rename actions": in the Mod library unhide, unpin and trash (delete)
// are confirmed ops with a dry-run preview (LibPreview) before the confirmation.
func rule164W3CLibPreview(t *testing.T) {
	for _, code := range []string{OpUnhide, OpUnpin, OpDelete} {
		var op *Op
		for i := range opTable {
			if opTable[i].Code == code {
				op = &opTable[i]
			}
		}
		if op == nil || !op.Confirm || !libConfirm[code] {
			t.Errorf("%s: confirmed %v, has a preview %v; both are needed", code, op != nil && op.Confirm, libConfirm[code])
		}
	}
}
