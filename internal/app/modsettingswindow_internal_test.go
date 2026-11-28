package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 16 §2.9 "Changing values": a Config file gets a value it does not store only when the
// recorded settings window names it with the key the Mod stores it under; the value goes in
// as the last child, indented like the others; the Mod's default is not written.
func TestEditConfigAddsWindowValue(t *testing.T) {
	t.Parallel()
	f := &ModSettingsFile{Window: &SeenSettingsWindow{SettingsWindow: logs.SettingsWindow{Controls: []logs.SettingsControl{
		{Kind: "checkbox", Label: "Pets", Value: "False", Field: "pets", Type: "bool", Key: "allowPets", Default: "False"},
		{Kind: "slider", Label: "Scale", Value: "1", Min: "0", Max: "3", Field: "scale", Type: "float", Key: "scale", Default: "1"},
		{Kind: "text", Label: "Count", Value: "3", Field: "count", Type: "int", Key: "count"},
		{Kind: "checkbox", Label: "No key", Value: "True", Field: "other", Type: "bool"},
		{Kind: "radio", Label: "Mode", Value: "True", Field: "mode", Type: "bool", Key: "mode"},
	}}}}
	const file = "<?xml version=\"1.0\" encoding=\"utf-8\"?>\r\n<SettingsBlock>\r\n\t<ModSettings Class=\"A.S\">\r\n\t\t<on>True</on>\r\n\t</ModSettings>\r\n</SettingsBlock>"
	out, ch, err := editConfig([]byte(file), f, SettingEdit{Name: "allowPets", Value: "on", Old: ptr("")})
	if err != nil || ch == nil || ch.From != "" || ch.To != "True" {
		t.Fatalf("add: %v %+v", err, ch)
	}
	if want := strings.Replace(file, "<on>True</on>", "<on>True</on>\r\n\t\t<allowPets>True</allowPets>", 1); string(out) != want {
		t.Fatalf("added bytes:\n%q\nwant\n%q", out, want)
	}
	if sc, err := parseSettings(strings.NewReader(string(out))); err != nil || len(sc.Values) != 2 || sc.Values[1].Key != "allowPets" || sc.Values[1].Value != "True" {
		t.Fatalf("the file reads back: %v %+v", err, sc)
	}
	// the Mod's default is what a missing value means: nothing is written
	if out, ch, err := editConfig([]byte(file), f, SettingEdit{Name: "scale", Value: "1.0"}); err != nil || ch != nil || string(out) != file {
		t.Errorf("a default is not stored: %v %+v", err, ch)
	}
	if _, ch, err := editConfig([]byte(file), f, SettingEdit{Name: "scale", Value: "2.5"}); err != nil || ch == nil || ch.To != "2.5" {
		t.Errorf("a number: %v %+v", err, ch)
	}
	if _, _, err := editConfig([]byte(file), f, SettingEdit{Name: "count", Value: "2.5"}); err == nil {
		t.Error("a fraction for a whole-number field is refused")
	}
	// no key from the Mod, a control RimArcho does not change, a name the window does not have,
	// and a stale page
	for _, ed := range []SettingEdit{{Name: "other", Value: "on"}, {Name: "mode", Value: "on"}, {Name: "nothing", Value: "1"}, {Name: "allowPets", Value: "on", Old: ptr("False")}} {
		if _, _, err := editConfig([]byte(file), f, ed); err == nil {
			t.Errorf("%+v is refused", ed)
		}
	}
	// an empty settings element
	for _, empty := range []string{"<SettingsBlock>\n  <ModSettings Class=\"A.S\" />\n</SettingsBlock>", "<SettingsBlock>\n  <ModSettings Class=\"A.S\"></ModSettings>\n</SettingsBlock>"} {
		out, _, err := editConfig([]byte(empty), f, SettingEdit{Name: "allowPets", Value: "on"})
		if err != nil {
			t.Fatalf("%q: %v", empty, err)
		}
		sc, err := parseSettings(strings.NewReader(string(out)))
		if err != nil || sc.Class != "A.S" || len(sc.Values) != 1 || sc.Values[0].Value != "True" {
			t.Errorf("into an empty element: %q: %v %+v", out, err, sc)
		}
	}
}

// 16 §2.9 "Values": a stored key is named from the Mod's Keyed translations only when one
// entry is named after it; the game's language wins over English.
func TestSettingLabelsFromKeyed(t *testing.T) {
	t.Parallel()
	dir, ud := t.TempDir(), t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Languages/English/Keyed/Settings.xml", `<LanguageData>
  <MyMod_EnableFlicker>Lamps <b>flicker</b></MyMod_EnableFlicker>
  <MyMod_EnableFlicker_Desc>Lamps flicker in the wind.</MyMod_EnableFlicker_Desc>
  <glowRadiusLabel>Glow radius</glowRadiusLabel>
  <MyMod_Speed>Speed</MyMod_Speed>
  <Other_Speed>Other speed</Other_Speed>
  <SomeColorTemperature>Not this one</SomeColorTemperature>
  <lampName>Lamp name</lampName>
</LanguageData>`)
	write("1.6/Languages/ChineseSimplified/Keyed/Settings.xml", "<LanguageData><lampName>\u706f\u5177\u540d\u79f0</lampName></LanguageData>")
	if err := os.MkdirAll(filepath.Join(ud, "Config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ud, "Config", "Prefs.xml"), []byte("<PrefsData><langFolderName>ChineseSimplified (\u7b80\u4f53\u4e2d\u6587)</langFolderName></PrefsData>"), 0o644); err != nil {
		t.Fatal(err)
	}
	sm := &ModSettingsMod{}
	sm.keyedSource(dir, "1.6.4633 rev1261", ud)
	got := sm.Labels([]string{"enableFlicker", "glowRadius", "speed", "colorTemperature", "lampName", "on"})
	if l := got["enableFlicker"]; l.Label != "Lamps flicker" || l.Tip != "Lamps flicker in the wind." {
		t.Errorf("a prefixed entry with its description: %+v", l)
	}
	if got["glowRadius"].Label != "Glow radius" || got["lampName"].Label != "\u706f\u5177\u540d\u79f0" {
		t.Errorf("a label entry, and the game's language: %+v", got)
	}
	for _, k := range []string{"speed", "colorTemperature", "on"} {
		if l, ok := got[k]; ok {
			t.Errorf("%s has no confident name, got %+v", k, l)
		}
	}
	if (&ModSettingsMod{}).Labels([]string{"x"}) != nil {
		t.Error("no Mod folder: no names")
	}
}
