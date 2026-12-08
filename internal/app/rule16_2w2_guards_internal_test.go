package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/logs"
)

// 16 §2.9 "Mod settings": the HugsLib record is kept per save-data root, one entry per pack
// (the newest record wins; an older one never replaces it), at most 200 packs (the newest).
func TestRule162W2HugsLibRecordNewestPerPackCapped(t *testing.T) {
	var s settingsSeen
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	s.mergePack(logs.HugsLibPack{ID: "APack", Title: "new"}, "1.6", t0.Add(time.Hour))
	s.mergePack(logs.HugsLibPack{ID: "apack", Title: "old"}, "1.6", t0)
	if len(s.HugsLib) != 1 || s.HugsLib[0].Title != "new" {
		t.Fatalf("an older record replaced the newer one: %+v", s.HugsLib)
	}
	for i := range 210 {
		s.mergePack(logs.HugsLibPack{ID: fmt.Sprintf("Pack%03d", i)}, "1.6", t0.Add(time.Duration(i+2)*time.Hour))
	}
	if len(s.HugsLib) != 200 {
		t.Fatalf("%d packs kept, want 200", len(s.HugsLib))
	}
	for _, p := range s.HugsLib {
		if p.ID == "APack" || p.ID == "Pack000" {
			t.Errorf("an old pack %s was kept over newer ones", p.ID)
		}
	}
}
