package app_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// TestRule16215DownloadAccountFallsBackToSettings: 16 §2.15 download account: anonymous by
// default; a blank field uses the settings account (steamcmd.account); an explicit
// "anonymous" overrides a saved one.
func TestRule16215DownloadAccountFallsBackToSettings(t *testing.T) {
	e := testkit.New(t)
	for _, c := range []struct{ saved, field, want string }{
		{"", "", "anonymous"},
		{"player", "", "player"},
		{"player", "anonymous", "anonymous"},
		{"player", "other", "other"},
	} {
		if err := e.App.Store.SetMeta("cfg:steamcmd.account", c.saved); err != nil {
			t.Fatal(err)
		}
		got, err := e.App.SteamCMDAccount(c.field)
		if err != nil || got != c.want {
			t.Errorf("saved %q, field %q: %q %v, want %q", c.saved, c.field, got, err, c.want)
		}
	}
}
