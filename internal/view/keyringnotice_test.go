package view

import "testing"

// The first LoversLab login says, on Linux only, that the desktop may ask for a keyring
// password (Linux VM round 2026-12-15: GNOME's "Choose password for new keyring" came with no
// word first). Translated in every interface language.
func TestKeyringNoticeOnLinuxOnly(t *testing.T) {
	defer SetLang("en")
	if keyringNotice("windows") != "" || keyringNotice("darwin") != "" {
		t.Fatal("a keyring word outside Linux")
	}
	k := keyringNotice("linux")
	if k == "" {
		t.Fatal("no keyring word on Linux")
	}
	for _, lang := range []string{"zh", "zh-TW", "ja", "ko", "ru"} {
		SetLang(lang)
		if T(k) == k {
			t.Errorf("no %s translation", lang)
		}
	}
}
