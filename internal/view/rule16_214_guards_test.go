package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.14: the settings page runs only the commands view.SettingCommand allows (env set,
// env rebind, folder add/remove/set/move, config set, db backup/vacuum, cache clear, data
// update, gc, deps install/remove, source clean/decompile, problems unignore, update,
// update --check, update --from <zip>, and the privacy row's usage held/forget/reset-id);
// anything else, such as removing a Game Config or uninstalling, is refused.
func TestRule16214SettingCommandAllowlist(t *testing.T) {
	allowed := [][]string{
		{"env", "set", "main", "launch", "steam"}, {"env", "rebind", "main"},
		{"folder", "add", "extra", "x"}, {"folder", "remove", "x"}, {"folder", "set", "x", "y"}, {"folder", "move", "x", "y"},
		{"config", "set", "ui.lang", "en"}, {"db", "backup"}, {"db", "vacuum"}, {"cache", "clear", "thumbs"},
		{"data", "update"}, {"gc"}, {"deps", "install", "todds"}, {"deps", "remove", "todds"},
		{"source", "clean"}, {"source", "decompile"}, {"problems", "unignore", "--all"},
		{"update"}, {"update", "--check"}, {"update", "--from", "C:/x.zip"},
		{"usage", "held"}, {"usage", "forget"}, {"usage", "reset-id"},
	}
	for _, argv := range allowed {
		if err := view.SettingCommand(argv); err != nil {
			t.Errorf("%q refused: %v", strings.Join(argv, " "), err)
		}
	}
	refused := [][]string{
		nil, {"env", "remove", "main"}, {"env", "add", "x"}, {"uninstall"}, {"uninstall", "--yes"},
		{"config", "get", "ui.lang"}, {"update", "--from"}, {"update", "--from", ""}, {"update", "now"},
		{"account", "login", "steamcmd"}, {"plan", "delete", "x"}, {"launch"}, {"usage", "send"}, {"db", "export"},
	}
	for _, argv := range refused {
		if err := view.SettingCommand(argv); err == nil {
			t.Errorf("%q allowed", strings.Join(argv, " "))
		}
	}
}

// 16 §2.14: only `archo config set`, not the settings page, changes ui.icons, ui.tui.theme
// and tags.pinned; database export has no command on the page.
func TestRule16214ConfigOnlyKeysNotOnThePage(t *testing.T) {
	e := testkit.New(t)
	view.SetLang("en")
	for _, argv := range settingArgvs(t, view.SettingsPage(e.App, nil)) {
		line := strings.Join(argv, " ")
		for _, key := range []string{"ui.icons", "ui.tui.theme", "tags.pinned"} {
			if len(argv) > 2 && argv[0] == "config" && argv[1] == "set" && argv[2] == key {
				t.Errorf("Settings offers %q", line)
			}
		}
		if strings.Contains(line, "export") && argv[0] == "db" {
			t.Errorf("Settings offers a database export: %q", line)
		}
	}
}
