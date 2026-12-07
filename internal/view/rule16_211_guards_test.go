package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// rule16211Mods is n save Mods named <prefix> 1 … <prefix> n.
func rule16211Mods(prefix string, n int) []app.SaveMod {
	var out []app.SaveMod
	for i := 1; i <= n; i++ {
		out = append(out, app.SaveMod{Name: fmt.Sprintf("%s %d", prefix, i), PackageID: fmt.Sprintf("tester.%s%d", strings.ToLower(prefix), i)})
	}
	return out
}

// 16 §2.11 "Can it load?": rows come by group, the file first, then the last load and game
// changes, then Mod list changes; the Mods not installed are one row naming 6 then how many
// more; the Mods added since the save are one row naming 8 then how many more; past 4
// installed Mods not in the list, the rest fold into one row with one fix for all of them.
func TestRule16211CanItLoadGroupsAndFolds(t *testing.T) {
	var issues []app.SaveIssue
	for _, m := range rule16211Mods("Off", 7) {
		issues = append(issues, app.SaveIssue{Kind: app.IssueDisabled, Level: app.LevelWarning, Mods: []app.SaveMod{m},
			Fixes: []app.SaveFix{{Action: app.FixEnable, Label: "enable", Target: m.PackageID}}})
	}
	for _, m := range rule16211Mods("Gone", 9) {
		issues = append(issues, app.SaveIssue{Kind: app.IssueNotInstalled, Level: app.LevelWarning, Mods: []app.SaveMod{m}})
	}
	issues = append(issues,
		app.SaveIssue{Kind: app.IssueAdded, Level: app.LevelInfo, Mods: rule16211Mods("New", 10)},
		app.SaveIssue{Kind: app.IssueGameVersion, Level: app.LevelWarning, Text: "1.5 → 1.6"},
		app.SaveIssue{Kind: app.IssueCutOff, Level: app.LevelError},
	)
	views := issueViews(&app.SaveCheck{Issues: issues}, &app.Save{Ref: "s1"})

	var groups []string
	for _, v := range views {
		groups = append(groups, v.Group)
	}
	last := -1
	for i, g := range groups {
		if r := groupRank(g); r < last {
			t.Fatalf("row %d group %q after a later group: %v", i, g, groups)
		} else {
			last = r
		}
	}
	if groups[0] != SaveGroupFile || groups[1] != SaveGroupGame {
		t.Fatalf("the file first, then game changes: %v", groups)
	}

	var disabled, gone, added []SaveIssueView
	for _, v := range views {
		switch v.Kind {
		case app.IssueDisabled:
			disabled = append(disabled, v)
		case app.IssueNotInstalled:
			gone = append(gone, v)
		case app.IssueAdded:
			added = append(added, v)
		}
	}
	if len(disabled) != ModRowsShown+1 || ModRowsShown != 4 {
		t.Fatalf("installed Mods not in the list: %d rows (ModRowsShown %d), want 4 and one folded row", len(disabled), ModRowsShown)
	}
	for _, v := range disabled[:4] {
		if len(v.Mods) != 1 {
			t.Fatalf("one of the first four rows names %v", v.Mods)
		}
	}
	fold := disabled[4]
	if len(fold.Mods) != 3 || !strings.HasPrefix(fold.Head, "3 more Mods") || len(fold.Fixes) != 1 || fold.Fixes[0].Action != "mods" ||
		fold.Fixes[0].Target != "tester.off5 tester.off6 tester.off7" {
		t.Fatalf("the folded row: %+v", fold)
	}
	if len(gone) != 1 || len(gone[0].Mods) != 9 || gone[0].Head != "Gone 1, Gone 2, Gone 3, Gone 4, Gone 5, Gone 6 and 3 more" {
		t.Fatalf("the Mods not installed are one row naming six: %+v", gone)
	}
	if len(added) != 1 || added[0].Sign != "+" ||
		added[0].Head != "New 1, New 2, New 3, New 4, New 5, New 6, New 7, New 8 and 2 more" {
		t.Fatalf("the Mods added are one row naming eight: %+v", added)
	}
}

// 16 §2.11 "Over time": each line of the save's records is thinned to 120 values, evenly
// spaced, the first and last kept.
func TestRule16211TimelineThin(t *testing.T) {
	v := make([]float32, 1000)
	for i := range v {
		v[i] = float32(i)
	}
	got := thin(v)
	if len(got) != 120 || TimelineValues != 120 || got[0] != 0 || got[len(got)-1] != 999 {
		t.Fatalf("thinned to %d values, first %d last %d", len(got), got[0], got[len(got)-1])
	}
	if short := thin(v[:50]); len(short) != 50 || short[49] != 49 {
		t.Fatalf("a short series is kept whole: %d", len(short))
	}
}
