package l10ndata

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// A stored claim that begins with a count of 1 reads as one in the command line (VM round
// 13: "1 operations not simulated"); any other line stays as it is.
func TestEnglishOneLine(t *testing.T) {
	for in, want := range map[string]string{
		"1 operations not simulated: their XPath takes too long on this list · effect unknown":  "1 operation not simulated: its XPath takes too long on this list · effect unknown",
		"1 operations use mod-defined classes that cannot be simulated · effect unknown":        "1 operation uses a mod-defined class that cannot be simulated · effect unknown",
		"21 operations not simulated: their XPath takes too long on this list · effect unknown": "21 operations not simulated: their XPath takes too long on this list · effect unknown",
		"1 thing nobody counts": "1 thing nobody counts",
	} {
		if got := EnglishOneLine(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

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
		{"Ignore these %d mods' %s warnings", []any{1, "1.6"}, "Ignore this %d mod's %s warnings"},
		{"RimArcho forgets this game config's %d launch records, settings and finding ignores; lists stay", []any{1}, "RimArcho forgets this game config's %d launch record, settings and finding ignores; lists stay"},
		{"%d same-named folders · left alone", []any{1}, "%d same-named folder · left alone"},
		{"%d same-named folders · left alone", []any{2}, "%d same-named folders · left alone"},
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
		"%d XML in Defs": true, "%d error, %d warning from this log; not counted": true, "%d kept as is": true,
		"Copied %d settings file from %s": true, "Make revision %d of this pack": true, "Move %d settings file to the recycle bin?": true,
		"Moved %d settings file to the recycle bin": true, "Only patches: %d XML in Patches, no Defs or DLL": true, "slowest %s, %d ms": true, "v%d kept": true,
		// the target ticks per second of a game speed (60, 180): never one
		"/ %d ticks/s": true,
		// the usage count's retention period (feedback.PingRetentionDays, 180): never one
		"Sent once a day to %s with the header RimArcho/%s. The relay keeps each day's record under the ID for %d days, then only totals without it. It sees the IP address and uses it only to allow at most 50 a day from one address.":                                                                                                                                                                                                                           true,
		"Once a day while it is open, RimArcho would send the author a random ID made on this computer, its version, interface and system language, Windows version and game versions. The ID only counts this copy once: it is not your Steam account, your computer or your name, and Settings can reset it or have everything deleted. No Mod list, no paths. The relay keeps the records %d days; your IP address is used only for a daily limit and not kept.": true,
		// gui.loverFilesTimeout (60 s): never one
		"LoversLab did not answer in %d seconds. Try again, or open the page.": true,
		// view.leftOut names one Mod by its name; this is for two or more
		"%d Mods (%s…)": true,
		// at most feedback.FactsPerDay (5) facts: never one
		"Sent once a day, at most %d facts, to %s under the usage count's ID. The relay keeps them %d days and deletes them with \"delete my data\".":                        true,
		"Once a day while RimArcho is open: a random ID made on this computer, version, interface and system language, system, game versions. The relay keeps them %d days.": true,
	}
	for k := range zh.Text {
		// an error made by fmt.Errorf: the interface shows its English as it comes
		if counted.MatchString(k) && rules[k] == nil && !singular[k] && !zh.IsError(k) {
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

// A count of 1 changes the whole sentence that refers back to it: its pronouns and verbs
// too, not only the word after the number (review of 2026-12-04).
func TestEnglishOneWholeSentence(t *testing.T) {
	for _, c := range []struct {
		key  string
		args []any
		want string
	}{
		{"%d operations not simulated: their XPath takes too long on this list · effect unknown", []any{1}, "1 operation not simulated: its XPath takes too long on this list · effect unknown"},
		{"%d problems still break the game. Fix them first. The load order is sorted when the pack is created.", []any{1}, "1 problem still breaks the game. Fix it first. The load order is sorted when the pack is created."},
		{"Delete %d links in the games' Mods folders · their targets stay", []any{1}, "Delete 1 link in the games' Mods folders · its target stays"},
		{"%d patches of %s inactive · target %s is disabled", []any{1, "Alpha", "Beta"}, "1 patch of Alpha inactive · target Beta is disabled"},
		{"Disabled %s · %d mods that need it now lack it", []any{"Alpha", 1}, "Disabled Alpha · 1 mod that needs it now lacks it"},
		{"Delete %d links in the games' Mods folders · their targets stay", []any{2}, "Delete 2 links in the games' Mods folders · their targets stay"},
	} {
		if got := fmt.Sprintf(EnglishOne(c.key, c.key, c.args), c.args...); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.key, got, c.want)
		}
	}
}
