package cmds

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/buildinfo"
)

// The registry is the CLI's documentation: `archo help` and `archo <command> --help` print
// it (13 §4.1, §4.2). Every command is registered once, says what it does and runs; every flag
// name is kebab-case, unique within its command, and says what it does.
func TestSpecCommandHelp(t *testing.T) {
	t.Parallel()
	kebab := regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	names := map[string]bool{}
	for _, c := range allCommands() {
		if names[c.Name] {
			t.Errorf("command %q is registered twice", c.Name)
		}
		names[c.Name] = true
		if strings.TrimSpace(c.Summary) == "" {
			t.Errorf("command %q has no Summary", c.Name)
		}
		if c.Run == nil {
			t.Errorf("command %q has no Run", c.Name)
		}
		flags := map[string]bool{}
		for _, f := range c.Flags {
			if !kebab.MatchString(f.Name) || flags[f.Name] {
				t.Errorf("command %q: flag --%s is not kebab-case or is listed twice", c.Name, f.Name)
			}
			flags[f.Name] = true
			if strings.TrimSpace(f.Help) == "" {
				t.Errorf("command %q: flag --%s has no Help; `archo %s --help` is its only description", c.Name, f.Name, c.Name)
			}
		}
	}
	for _, n := range commandOrder {
		if !names[n] {
			t.Errorf("commandOrder names %q, which is not registered", n)
		}
	}
}

// jsonCommands are the commands whose --json prints JSON instead of outline text (13 §3.1
// rule 1). Output is outline text everywhere else: a new --json flag is a decision to record
// here.
var jsonCommands = []string{"lag", "links check", "links repair", "log", "mcp config", "mod-settings record", "perf run", "perf show", "plan cost", "sort", "test run", "test session list", "test session start", "test session stop"}

// 13 §3.1 rule 1: the commands that print JSON are exactly jsonCommands.
func TestSpecJSONCommands(t *testing.T) {
	t.Parallel()
	var got []string
	for _, c := range allCommands() {
		if slices.ContainsFunc(c.Flags, func(f Flag) bool { return f.Name == "json" }) {
			got = append(got, c.Name)
		}
	}
	sort.Strings(got)
	if !slices.Equal(got, jsonCommands) {
		t.Errorf("commands with --json: %v; jsonCommands (13 §3.1 rule 1): %v", got, jsonCommands)
	}
}

// analysisCommands take --game-version to analyse for another major/minor game version (13
// §4.2 "Analysis parameter").
var analysisCommands = []string{"analyze", "def", "harmony", "log", "patches", "problems", "why"}

// 13 §4.2 "Analysis parameter": the analysis commands take gameVersionFlag.
func TestSpecAnalysisParameter(t *testing.T) {
	t.Parallel()
	for _, n := range analysisCommands {
		c, rest := lookup(strings.Fields(n))
		if c == nil || len(rest) > 0 {
			t.Errorf("analysis command %q is not registered", n)
			continue
		}
		if !slices.ContainsFunc(c.Flags, func(f Flag) bool { return f == gameVersionFlag }) {
			t.Errorf("`%s` does not take --game-version (13 §4.2 \"Analysis parameter\")", n)
		}
	}
}

var settingHelpRe = regexp.MustCompile(`(?:^|[(;,] ?)([a-z][a-z0-9_-]*(?:\.[a-z0-9_-]+)+)(?:, [a-z][a-z0-9_-]*(?:\.[a-z0-9_-]+)+)*: ([^;()]*)`)

// 13 §4.2 "Settings keys": `archo config set --help` describes every key of configKeys and
// freeKeys (the Archo Agent keys only in a build that offers them), and the values it offers
// for a key with named choices are among those choices.
func TestSpecSettingsKeys(t *testing.T) {
	t.Parallel()
	c, _ := lookup([]string{"config", "set"})
	if c == nil {
		t.Fatal("config set is not registered")
	}
	help := c.Summary + " " + strings.Join(c.Notes, " ")
	var keys []string
	for k := range configKeys {
		keys = append(keys, k)
	}
	for k := range freeKeys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.HasPrefix(k, "agent.") && !buildinfo.AgentOn() {
			continue
		}
		if !regexp.MustCompile(`(^|[ (;,])` + regexp.QuoteMeta(k) + `[:,]`).MatchString(help) {
			t.Errorf("settings key %s (internal/cmds/config.go) is missing from `archo config set --help`", k)
		}
	}
	pipe := regexp.MustCompile(`^[a-z0-9-]+(\|[a-z0-9-]+)+`)
	for _, m := range settingHelpRe.FindAllStringSubmatch(help, -1) {
		choices, ok := configKeys[m[1]]
		vals := pipe.FindString(m[2])
		if !ok || vals == "" {
			continue
		}
		for _, v := range strings.Split(vals, "|") {
			if !slices.Contains(choices, v) {
				t.Errorf("`archo config set --help` offers %s %s, which configKeys does not allow (%v)", m[1], v, choices)
			}
		}
	}
}
