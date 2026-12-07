package workshoppublish_test

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/workshoppublish"
)

// 13 §4.4: the retired item 3835688284 is refused as a target however it is named, by
// --item as well as by the Mod's PublishedFileId.txt.
func TestRule13RetiredItemRefusedByItemFlag(t *testing.T) {
	_, err := workshoppublish.ReadMod(modFixture(t, nil), "", workshoppublish.ModOptions{ID: workshoppublish.RetiredItem})
	if err == nil || !strings.Contains(err.Error(), "retired") {
		t.Fatalf("--item %d: %v, want a refusal", workshoppublish.RetiredItem, err)
	}
}
