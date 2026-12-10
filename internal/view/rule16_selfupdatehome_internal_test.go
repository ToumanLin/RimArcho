package view

import (
	"strings"
	"testing"
)

// TestRule16SelfUpdateHomeTextIsOneSentence: 16 §2.3: Start's RimArcho card for a release this
// install cannot take itself (an AppImage, a package) is the version and what to do in one
// sentence, the language's "; " between them and no release page address (VM 2026-12-10
// recheck-r1: the address split it, "RimArcho 1.1.12 available;", the link, "; download …").
// TestRule16SelfUpdateHomeIsOneSentence checks the card itself where the platform has such
// installs.
func TestRule16SelfUpdateHomeTextIsOneSentence(t *testing.T) {
	got := selfUpdateHomeText("1.1.12", "download the new RimArcho AppImage from the release page and replace this AppImage file with it")
	if got != "RimArcho 1.1.12 available; download the new RimArcho AppImage from the release page and replace this AppImage file with it" {
		t.Errorf("en: %q", got)
	}
	SetLang("zh")
	defer SetLang("en")
	zh := selfUpdateHomeText("1.1.12", "download the new RimArcho AppImage from the release page and replace this AppImage file with it")
	if !strings.HasPrefix(zh, Tf("RimArcho %s available", "1.1.12")+T("; ")) || strings.Contains(zh, "AppImage file with it") {
		t.Errorf("zh: %q", zh)
	}
}
