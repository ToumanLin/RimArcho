package view_test

import (
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.9 (GitHub #80): the count reads "1 update behind", "N updates behind", and past the
// pages read "30+ updates behind"; unknown or 0 is no mark at all. A copy the Steam client
// keeps says Steam has not downloaded the update yet (maintainer, 2026-12-14); SteamCMD and
// local copies keep "behind".
func TestRule16BehindText(t *testing.T) {
	for _, c := range []struct {
		b    app.Behind
		want string
	}{
		{app.Behind{N: 1, Known: true}, "1 update behind"},
		{app.Behind{N: 3, Known: true}, "3 updates behind"},
		{app.Behind{N: 30, More: true, Known: true}, "30+ updates behind"},
		{app.Behind{N: 1, Known: true, Sync: app.SyncSteam}, "Steam hasn't downloaded 1 update"},
		{app.Behind{N: 3, Known: true, Sync: app.SyncSteam}, "Steam hasn't downloaded 3 updates"},
		{app.Behind{N: 30, More: true, Known: true, Sync: app.SyncSteam}, "Steam hasn't downloaded 30+ updates"},
		{app.Behind{N: 2, Known: true, Sync: app.SyncSteamCMD}, "2 updates behind"},
		{app.Behind{N: 2, Known: true, Sync: app.SyncLocal}, "2 updates behind"},
		{app.Behind{N: 3}, ""},              // not known
		{app.Behind{N: 0, Known: true}, ""}, // current
	} {
		got := ""
		if v := view.BuildBehind(&c.b); v != nil {
			got = v.Text
		}
		if got != c.want {
			t.Errorf("%+v: %q, want %q", c.b, got, c.want)
		}
	}
}
