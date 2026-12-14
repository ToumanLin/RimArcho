package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// The subscribe preview's dry-run lines read in Chinese (VM round 2026-11-05: they were
// English in the Chinese interface). Not parallel: it sets the interface language.
func TestCLILineZh(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("zh")
	for in, want := range map[string]string{
		"dry run, nothing changed: workshop: 1 subscriptions":                             "工坊：1 个订阅",
		"result: would download with SteamCMD":                                            "结果：将用 SteamCMD 下载",
		"note: Would subscribe through Steam; use SteamCMD only if Steam is unavailable.": "备注：将通过 Steam 订阅；只在 Steam 不可用时用 SteamCMD。",
		"Workshop 1578693166": "Workshop 1578693166",
		// the Mod library's remove dialog (VM round 2026-11-10: its lines were English)
		`affected link: C:\G: C:\G\Mods\_Archo_x -> C:\t; detach link`: "\u53d7\u5f71\u54cd\u7684\u94fe\u63a5\uff1a" + `C:\G: C:\G\Mods\_Archo_x -> C:\t` + "\uff0c\u65ad\u5f00\u94fe\u63a5",
		"dry run, nothing changed: remove: 1 subscription":             "移除：1 个订阅",
		"dry run, nothing changed: would be moved to the recycle bin":  "将移到回收站",
	} {
		if got := view.CLILine(nil, in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	view.SetLang("en")
	if got := view.CLILine(nil, "result: would download with SteamCMD"); got != "result: would download with SteamCMD" {
		t.Errorf("English changed: %q", got)
	}
}

// The window's confirmations say what will happen in its own words: the CLI's "dry run,
// nothing changed: would …" headline read as jargon in the Backup and Delete dialogs (Linux
// VM 2026-12-14). The CLI keeps its line.
func TestCLILineConfirmWording(t *testing.T) {
	view.SetLang("en")
	for in, want := range map[string]string{
		"dry run, nothing changed: would copy Die for me to /home/p/locked/x": "Will copy Die for me to /home/p/locked/x",
		"dry run, nothing changed: would be moved to the recycle bin":         "Will be moved to the recycle bin",
		"Mine dry run, nothing changed: would move to the lock library":       "Mine will move to the backup library",
		"dry run, nothing changed: workshop: 1 subscriptions":                 "workshop: 1 subscriptions",
	} {
		if got := view.CLILine(nil, in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
