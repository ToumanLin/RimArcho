package menubg

import (
	"context"
	"path/filepath"
	"testing"
)

// 16 §2.14 "Start page background": the cells are named by the ExpansionDef label from the
// game's own Languages folder for zh, ja, ru and ko alike; any other language keeps the def's own (English) label, or its defName without one.
func TestRule16214LabelsInEveryGameLanguage(t *testing.T) {
	for lang, folder := range map[string]string{"ja": "Japanese", "ru": "Russian (Russkiy)", "ko": "Korean"} {
		game := gameFixture(t)
		fixtureZIP(t, game, 93, false)
		text := []byte(`<LanguageData><Core.label>core-` + lang + `</Core.label><Royalty.label>royalty-` + lang + `</Royalty.label></LanguageData>`)
		put(t, filepath.Join(game, "Data/Core/Languages", folder, "DefInjected/ExpansionDef/ExpansionDefs.xml"), text)
		items, err := Prepare(context.Background(), game, t.TempDir(), lang)
		if err != nil || len(items) != 2 || items[0].Label != "core-"+lang || items[1].Label != "royalty-"+lang {
			t.Fatalf("%s labels: %+v %v", lang, items, err)
		}
		items, err = Prepare(context.Background(), game, t.TempDir(), "de")
		if err != nil || len(items) != 2 || items[0].Label != "Core label" || items[1].Label != "Royalty label" {
			t.Fatalf("de keeps the def's own label: %+v %v", items, err)
		}
	}
}
