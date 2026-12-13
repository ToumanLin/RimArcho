package view

import (
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/finding"
)

// TestRule10PackImportTextIsSentences: 10 §4: what unpacking a pack did is one status line whose
// parts are separated as the language separates clauses ("; ", the Chinese full-width comma),
// never by two spaces (1.1.11 VM round V3, nit 14: three Chinese sentences ran together).
func TestRule10PackImportTextIsSentences(t *testing.T) {
	m := &app.PackMatch{Pack: &app.Pack{Name: "vmpack"}, Verified: true,
		Check: &app.PackCheck{PackGame: "1.6.4871 rev590", Game: "1.7.5028", Items: []app.PackCheckItem{{Part: "game", Level: finding.Warning}}}}
	en := PackImportText(m)
	if strings.Contains(en, "  ") || !strings.Contains(en, "Play it from the home page. Every mod's files match the pack; built for 1.6.4871 rev590") {
		t.Errorf("en: %q", en)
	}
	SetLang("zh")
	defer SetLang("en")
	zh := PackImportText(m)
	if strings.Contains(zh, "  ") || !strings.Contains(zh, "\u3002"+T("Every mod's files match the pack")+T("; ")) {
		t.Errorf("zh: %q", zh)
	}
}
