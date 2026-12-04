package view_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// What a start did to a broken link reads in the interface language, the unknown Mod too,
// with the link by its name in Mods/ so the status line has room (09 §3 "Broken links
// before a start").
func TestLinkWarningsInZh(t *testing.T) {
	view.SetLang("zh")
	defer view.SetLang("en")
	got := view.WarningTexts([]app.Warning{
		{Kind: app.WarnLinkRemoved, Args: []string{`D:\Steam\RimWorld\Mods\_Archo_env_x`, "the Mod behind it"}},
		{Kind: app.WarnLinkMoved, Args: []string{`D:\Steam\RimWorld\Mods\Mine`, "VM Stand", `D:\Steam\RimWorld\_ArchoMovedLinks\Mine`}},
		{Kind: app.WarnLinkOut, Args: []string{`Mods\_Archo_locked_y`, "the Mod behind it"}},
	})
	want := []string{`已删掉坏链接 Mods/_Archo_env_x（有它游戏启动不了）：游戏看不到 它背后的 Mod`,
		`已把坏链接 Mods/Mine 挪到 _ArchoMovedLinks/Mine`, "启动前会先把它移出 Mods/"}
	for i, w := range want {
		if !strings.Contains(got[i], w) || strings.Contains(got[i], "behind it") {
			t.Fatalf("%d: %q", i, got[i])
		}
	}
}
