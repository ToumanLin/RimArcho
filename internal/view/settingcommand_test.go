package view_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// settingArgvs collects every command line a settings page offers: each object's argv and
// moveArgv wherever it sits (rows, folds, actions, sections). An action that only opens a
// page or copies text runs nothing; account rows and the agent key have their own calls in
// the GUI (API.AccountAction, API.SetAgentKey), not ApplySetting; pageArgv are pages the
// window opens itself (screens.js, the settings actions).
func settingArgvs(t *testing.T, page any) [][]string {
	t.Helper()
	b, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	var tree any
	if err := json.Unmarshal(b, &tree); err != nil {
		t.Fatal(err)
	}
	var out [][]string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, y := range x {
				walk(y)
			}
		case map[string]any:
			_, url := x["url"]
			_, copy := x["copy"]
			for _, k := range []string{"argv", "moveArgv"} {
				raw, ok := x[k].([]any)
				if !ok || len(raw) == 0 || k == "argv" && (url || copy) {
					continue
				}
				argv := make([]string, len(raw))
				for i, s := range raw {
					argv[i], _ = s.(string)
				}
				if argv[0] == "account" || len(argv) > 1 && argv[0] == "agent" && argv[1] == "key" ||
					pageArgv[argv[0]] || len(argv) > 1 && argv[0] == "env" && argv[1] == "remove" {
					continue
				}
				out = append(out, argv)
			}
			for _, y := range x {
				walk(y)
			}
		}
	}
	walk(tree)
	return out
}

// pageArgv are the actions the GUI turns into a page instead of a command.
var pageArgv = map[string]bool{"import-managers": true, "game-page": true, "guide-preview": true, "uninstall": true, "feedback": true}

// 16 §8: Settings runs only commands view.SettingCommand allows, so every command a
// Settings or Game Config row offers must be one of them (VM round 2026-12-06 V3: the
// privacy section's "what the relay holds", "delete my data" and "new ID" each answered
// "not a settings command").
func TestEverySettingCommandIsAllowed(t *testing.T) {
	e := testkit.New(t)
	view.SetLang("en")
	argvs := settingArgvs(t, view.SettingsPage(e.App, nil))
	argvs = append(argvs, settingArgvs(t, view.BuildEnvPage(e.App, nil))...)
	seen := map[string]bool{}
	for _, argv := range argvs {
		line := strings.Join(argv, " ")
		seen[line] = true
		if err := view.SettingCommand(argv); err != nil {
			t.Errorf("a settings row offers %q: %v", line, err)
		}
	}
	// the walk reaches the privacy section's ID row, so the test sees what broke there
	for _, want := range []string{"usage held", "usage forget", "usage reset-id"} {
		if !seen[want] {
			t.Errorf("no settings row offers %q; offered: %v", want, slices.Sorted(func(yield func(string) bool) {
				for k := range seen {
					if !yield(k) {
						return
					}
				}
			}))
		}
	}
}
