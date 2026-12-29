package app_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"golang.org/x/sys/windows"
)

// 07 §7.3, 10 §1: a readable settings class does not hide another that failed.
// The list and the pack name the omissions without sharing local paths or values.
func TestSharedSettingsReportUnreadableClass(t *testing.T) {
	e := packEnv(t)
	e.MustRun("disable", "pkg:gone.mod")
	e.MustRun("save")
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_1001_First.xml"), "<SettingsBlock>kept</SettingsBlock>")
	held := filepath.Join(cfg, "Mod_1001_Second.xml")
	e.WriteFile(held, "<SettingsBlock>private</SettingsBlock>")
	e.WriteFile(filepath.Join(e.UserData, "HugsLib", "ModSettings.xml"), "<settings><tester.a>")
	ptr, err := windows.UTF16PtrFromString(held)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	list := filepath.Join(e.Root, "partial.archolist.json")
	for _, op := range []string{"list", "pack"} {
		var out, path string
		if op == "list" {
			out = e.MustRun("loadout", "export", "--format", "archo", "--settings", "--out", list)
			path = list
		} else {
			out = e.MustRun("pack", "build", "partial")
			path = filepath.Join(e.App.PacksDir(), "partial", "pack.json")
		}
		for _, want := range []string{"A (Second)", "HugsLib/ModSettings.xml"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: no %s in %s", op, want, out)
			}
		}
		raw := readFile(t, path)
		if !strings.Contains(raw, "kept") || strings.Contains(raw, "private") || strings.Contains(raw, "AppData") {
			t.Errorf("%s: wrong settings content", op)
		}
		if _, err := app.ParseList([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
}
