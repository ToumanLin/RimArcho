package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.4 "The conclusion": the first state that applies wins: the running game, counted
// items ("(so far)" while the files are checked), checking, never checked, check failed,
// files changed, the last save; "ready to play" only when none applies. Not parallel: the
// interface language is the process's.
func TestRule1621ConclusionOrder(t *testing.T) {
	SetLang("en")
	for _, c := range []struct {
		in    ConclusionIn
		text  string
		level string
	}{
		{ConclusionIn{Running: true, Counted: 2, Checking: true, Never: true, Save: "error"}, "the game is running; 2 to handle before you play", ConcludeOK},
		{ConclusionIn{Running: true, Never: true}, "the game is running", ConcludeOK},
		{ConclusionIn{Counted: 1, Start: true, Checking: true}, "1 to handle before you play (so far)", ConcludeErr},
		{ConclusionIn{Counted: 3, Never: true, Save: "error"}, "3 to handle before you play", ConcludeWarn},
		{ConclusionIn{Checking: true, Never: true, Failed: true}, "the list is fine so far", ConcludeMuted},
		{ConclusionIn{Never: true, Failed: true, Stale: true}, "the list is fine; the mods' files are not checked yet", ConcludeHint},
		{ConclusionIn{Failed: true, Stale: true, Save: "error"}, "the list is fine; the file check did not finish", ConcludeWarn},
		{ConclusionIn{Stale: true, Save: "error"}, "the list is fine; mod files changed since the last check", ConcludeHint},
		{ConclusionIn{Save: "error"}, "the list can run; your last save will not load cleanly", ConcludeWarn},
		{ConclusionIn{Save: "warning"}, "the list can run; your last save will lose content", ConcludeWarn},
		{ConclusionIn{Save: "ok"}, "ready to play", ConcludeOK},
	} {
		if text, level := Conclusion(c.in); text != c.text || level != c.level {
			t.Errorf("Conclusion(%+v) = %q, %q; want %q, %q", c.in, text, level, c.text, c.level)
		}
	}
}

// 16 §2.3: a plan row's state on Launch: "not checked yet" without a check; "N problems in
// this list" from its counted items, even when the check is older than the list; with none
// and a stale check "the files changed since the last check", never "ready to play".
func TestRule1621PlanStateWording(t *testing.T) {
	SetLang("en")
	for _, c := range []struct {
		k              int
		checked, stale bool
		text, level    string
	}{
		{0, false, false, "not checked yet", ""},
		{5, false, true, "not checked yet", ""},
		{1, true, false, "1 problem in this list", LevelBad},
		{2, true, true, "2 problems in this list", LevelBad},
		{0, true, true, "the files changed since the last check", ""},
		{0, true, false, "ready to play", HomeOK},
	} {
		if text, level := planState(c.k, c.checked, c.stale); text != c.text || level != c.level {
			t.Errorf("planState(%d, %v, %v) = %q, %q; want %q, %q", c.k, c.checked, c.stale, text, level, c.text, c.level)
		}
	}
}

// 16 §2.3: the Launch page's problem line is the first kind of app.LaunchChecks that has a
// counted item of the list's own groups on Can it run: that item's title, with "N more like
// it"; uncounted items and items of other groups never choose it; with none there is no hint.
func TestRule1621LaunchHintFirstCountedCheck(t *testing.T) {
	SetLang("en")
	if len(app.LaunchChecks) < 2 {
		t.Fatal("LaunchChecks has fewer than two kinds")
	}
	first, second := app.LaunchChecks[0].Code, app.LaunchChecks[1].Code
	items := []Need{
		{code: second, Counted: true, Group: GroupDeps, Title: "later kind"},
		{code: first, Counted: false, Group: GroupList, Title: "uncounted"},
		{code: first, Counted: true, Group: GroupLastRun, Title: "a run's item"},
	}
	h := launchHint(items)
	if h == nil || h.Code != second || h.Text != "later kind" || h.Count != 1 {
		t.Fatalf("only the later kind is counted in the list's groups: %+v", h)
	}
	items = append(items,
		Need{code: first, Counted: true, Group: GroupList, Title: "Core is not in the list"},
		Need{code: first, Counted: true, Group: GroupList, Title: "second of its kind"},
		Need{code: first, Counted: true, Group: GroupList, Text: "third, no title"},
	)
	h = launchHint(items)
	if h == nil || h.Code != first || h.Count != 3 || h.Text != "Core is not in the list, and 2 more like it" {
		t.Fatalf("the first kind wins, named by its first item: %+v", h)
	}
	if h := launchHint([]Need{{code: "order.violated", Counted: true, Group: GroupList, Title: "x"}}); h != nil {
		t.Fatalf("a kind outside LaunchChecks gives no hint: %+v", h)
	}
}

// 16 §2.4 "The last run": the run's counted error groups add up per Mod, most errors first
// (errors without a Mod are "unknown source"); uncounted and dimmed groups are left out; the
// summary carries 60 Mods and counts the rest as More.
func TestRule1621RunSummaryByModCapped(t *testing.T) {
	SetLang("en")
	name := func(id string) string { return "Mod " + id }
	items := []Need{
		{Group: GroupLastRun, Counted: true, Errors: 3, Mods: []string{"a"}},
		{Group: GroupLastRun, Counted: true, Errors: 5, Mods: []string{"b"}},
		{Group: GroupLastRun, Counted: true, Errors: 4, Mods: []string{"a"}},
		{Group: GroupLastRun, Counted: true, Errors: 1},
		{Group: GroupLastRun, Counted: false, Errors: 50, Mods: []string{"c"}},
		{Group: GroupLastRun, Counted: true, Dim: true, Errors: 50, Mods: []string{"d"}},
		{Group: GroupList, Counted: true, Errors: 50, Mods: []string{"e"}},
	}
	s := runSummary(items, name)
	var got []string
	for _, m := range s.Mods {
		got = append(got, m.Name+"="+itoaRule1621(m.Errors))
	}
	if s.Errors != 13 || strings.Join(got, ",") != "Mod a=7,Mod b=5,unknown source=1" || s.More != 0 {
		t.Fatalf("summary %d errors, %v, more %d", s.Errors, got, s.More)
	}
	var many []Need
	for i := range 65 {
		many = append(many, Need{Group: GroupLastRun, Counted: true, Errors: 100 - i, Mods: []string{"m" + itoaRule1621(i)}})
	}
	s = runSummary(many, name)
	if len(s.Mods) != 60 || s.More != 5 || s.Mods[0].Name != "Mod m0" {
		t.Fatalf("cap: %d Mods, more %d, first %q", len(s.Mods), s.More, s.Mods[0].Name)
	}
}

func itoaRule1621(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}
