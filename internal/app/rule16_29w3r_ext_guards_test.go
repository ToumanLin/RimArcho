package app_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule1629w3rSettingsFileLongestFolderPrefix guards 16 §2.9: a Config/Mod_*.xml file
// belongs to the library folder whose name is its longest prefix (Mod_B_Extra_X.xml is
// B_Extra's class X, not B's class Extra_X).
func TestRule1629w3rSettingsFileLongestFolderPrefix(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	e.WriteMod(filepath.Join(e.Game, "Mods", "B_Extra"), testkit.Sample("tester.bextra", "B Extra"))
	scanNow(t, e)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Mod_B_Extra_XMod.xml"), "<SettingsBlock/>")
	cf, err := e.App.ModSettingsFiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range cf.Files {
		if f.File == "Mod_B_Extra_XMod.xml" {
			if f.Folder != "B_Extra" || f.Class != "XMod" {
				t.Fatalf("owner folder %q class %q, want B_Extra / XMod", f.Folder, f.Class)
			}
			return
		}
	}
	t.Fatal("the file is not listed")
}
