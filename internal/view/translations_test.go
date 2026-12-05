package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestEnabledPackMarks: in Enabled a sure pack after its Mod hangs under it, a maybe pack is
// dimmed, and the rows carry their lang: values (16 §2.5, §3.7; 05 §5.8).
func TestEnabledPackMarks(t *testing.T) {
	t.Parallel()
	view.SetLang("en")
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.UserData, "Config", "Prefs.xml"), "<PlayerPrefs><langFolderName>ChineseSimplified</langFolderName></PlayerPrefs>")
	zh := func(extra map[string]string) map[string]string {
		m := map[string]string{"Languages/ChineseSimplified/Keyed/a.xml": "<LanguageData/>"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	e.AddWorkshop("1001", testkit.Sample("tester.content", "Big Content"))
	e.AddWorkshop("1002", testkit.Mod{PackageID: "tester.content.zh", Name: "Big Content Chinese", LoadAfter: []string{"tester.content"}, Files: zh(nil)})
	e.AddWorkshop("1003", testkit.Mod{PackageID: "tester.content.zhcode", Name: "Big Content Chinese (code)", LoadAfter: []string{"tester.content"},
		Files: zh(map[string]string{"Assemblies/S.dll": "MZ"})})
	e.AddWorkshop("1004", testkit.Sample("tester.plain", "Plain"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.content", "tester.content.zh", "tester.content.zhcode", "tester.plain")
	e.AddEnv(false)
	e.MustRun("scan")
	b, err := view.BuildBoard(e.App)
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]view.Item{}
	for _, it := range b.Cols[view.Active] {
		rows[it.Name] = it
	}
	if p := rows["Big Content Chinese"].Pack; p == nil || !p.Under || p.Maybe || p.Of != "Big Content" {
		t.Errorf("sure pack: %+v", p)
	}
	if p := rows["Big Content Chinese (code)"].Pack; p == nil || !p.Under || !p.Maybe {
		t.Errorf("maybe pack: %+v", p)
	}
	if rows["Plain"].Pack != nil || rows["Plain"].Lang != "none" || rows["Big Content"].Lang != "pack" {
		t.Errorf("lang: plain %q content %q", rows["Plain"].Lang, rows["Big Content"].Lang)
	}
}
