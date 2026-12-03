package view

import "testing"

// VM round 2026-12-02 (V3 #10): History showed the raw source "launch" for a version saved
// by launching, untranslated in every language.
func TestVersionSourceLaunch(t *testing.T) {
	t.Cleanup(func() { SetLang("en") })
	SetLang("zh")
	if got := versionSource("launch"); got != T("launched") || got == "launch" {
		t.Fatalf("launch: %q", got)
	}
	if got := versionSource("user"); got != T("saved") {
		t.Fatalf("user: %q", got)
	}
	if got := versionSource("odd"); got != "odd" {
		t.Fatalf("unknown source: %q", got)
	}
}
