package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.5 "Translation packs": a pack hangs under its Mod only when it follows it with
// nothing but other packs of it in between; a pack elsewhere in Enabled is a plain row.
func TestRule1625PackElsewhereIsPlainRow(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>ChineseSimplified</langFolderName></PlayerPrefs>")
	e.AddWorkshop("1001", testkit.Sample("tester.content", "Big Content"))
	e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content Chinese", LoadAfter: []string{"tester.content"},
		Files: map[string]string{"Languages/ChineseSimplified/Keyed/a.xml": "<LanguageData/>"}})
	e.AddWorkshop("1004", testkit.Sample("tester.plain", "Plain"))
	// Plain stands between the Mod and its pack.
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.plain", "tester.content.zh")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range b.Cols[view.Active] {
		if it.Name == "Big Content Chinese" {
			if it.Pack == nil {
				t.Fatal("the pack is not recognised as one")
			}
			if it.Pack.Under {
				t.Fatalf("a pack with another Mod between it and its original hangs under it: %+v", it.Pack)
			}
			return
		}
	}
	t.Fatal("the pack is not in Enabled")
}
