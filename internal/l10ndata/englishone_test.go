package l10ndata

import (
	"regexp"
	"strings"
	"testing"
)

// English counts of 1 (16 §9; VM rounds 12-03: "1 launch records", "1 mods do not list…",
// "ignore these 1 mods'…", "1 problems").
func TestEnglishOne(t *testing.T) {
	for _, c := range []struct {
		key  string
		args []any
		want string
	}{
		{"%d mods do not list %s as supported", []any{1, "1.6"}, "%d mod does not list %s as supported"},
		{"%d mods do not list %s as supported", []any{2, "1.6"}, "%d mods do not list %s as supported"},
		{"ignore these %d mods' %s warnings", []any{1, "1.6"}, "ignore this %d mod's %s warnings"},
		{"RimArcho forgets this Game Config's %d launch records, settings and finding ignores; lists stay", []any{1}, "RimArcho forgets this Game Config's %d launch record, settings and finding ignores; lists stay"},
		{"%d problems", []any{1}, "%d problem"},
		{"%d matches in %d files of %d mods", []any{3, 1, 1}, "%d matches in %d file of %d mod"},
		{"%d mods in the list are not installed", []any{1}, "%d mod in the list is not installed"},
		{"%d patches of %s do not take effect", []any{1, "X"}, "%d patch of %s does not take effect"},
	} {
		if got := EnglishOne(c.key, c.key, c.args); got != c.want {
			t.Errorf("%q %v: %q, want %q", c.key, c.args, got, c.want)
		}
	}
}

// Every interface string that counts something has its English singular in
// english-one.json (a new "%d things" string needs a rule), and every rule still fits its
// string.
func TestEnglishOneCoversCounts(t *testing.T) {
	zh := Locales["zh"]()
	rules := EnglishOneRules()
	counted := regexp.MustCompile(`%d (?:[A-Za-z-]+ ){0,2}[A-Za-z-]+s'?(?:[^A-Za-z]|$)`)
	singular := map[string]bool{ // counted, but the same for one: units, XML, "settings file"
		"%d XML in Defs": true, "%d error, %d warning from this log; not counted": true, "%d kept yours": true,
		"copied %d settings file from %s": true, "make revision %d of this pack": true, "move %d settings file to the recycle bin?": true,
		"moved %d settings file to the recycle bin": true, "only patches: %d XML in Patches, no Defs or DLL": true, "slowest %s, %d ms": true, "v%d is kept": true,
	}
	for k := range zh.Text {
		if counted.MatchString(k) && rules[k] == nil && !singular[k] {
			t.Errorf("%q counts something: add what changes for 1 to english-one.json (or list it here if nothing does)", k)
		}
	}
	for k, rs := range rules {
		if _, ok := zh.Text[k]; !ok {
			t.Errorf("english-one.json: %q is no interface string", k)
			continue
		}
		args := make([]any, 8)
		for i := range args {
			args[i] = 1
		}
		if got := EnglishOne(k, k, args); got == k {
			t.Errorf("english-one.json: no rule of %q fits it (%+v)", k, rs)
		}
		if strings.Contains(EnglishOne(k, k, args), "1 mods") {
			t.Errorf("%q still reads 1 mods", k)
		}
	}
}
