package view

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.3: Launch's game line says "Steam has an update waiting" also when the appmanifest
// names a TargetBuildID other than the installed buildid, without the UpdateRequired flag.
func TestRule1621w3fTargetBuildMeansUpdateWaiting(t *testing.T) {
	SetLang("en")
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	ge, _ := e.App.Store.EnvByName("main")
	manifest := filepath.Join(filepath.Dir(filepath.Dir(e.Game)), "appmanifest_294100.acf")
	e.WriteFile(manifest, "\"AppState\"\n{\n\t\"StateFlags\"\t\"4\"\n\t\"buildid\"\t\"1\"\n\t\"TargetBuildID\"\t\"2\"\n}\n")
	if l := GameUpdateHome(e.App, ge); l == nil || l.Text != "Steam has an update waiting" {
		t.Fatalf("target build 2 over installed 1: %+v", l)
	}
	e.WriteFile(manifest, "\"AppState\"\n{\n\t\"StateFlags\"\t\"4\"\n\t\"buildid\"\t\"2\"\n\t\"TargetBuildID\"\t\"2\"\n}\n")
	if l := GameUpdateHome(e.App, ge); l != nil {
		t.Fatalf("target build installed: %+v", l)
	}
}
