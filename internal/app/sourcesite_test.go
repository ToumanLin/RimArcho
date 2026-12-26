package app_test

import (
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// TestRule16SourceSite: 16 §2.5, §2.9 (GitHub #113): source: also names the site a Git or
// download page subscription comes from: LoversLab, GitHub, GitGud, by the host of the
// address its record keeps (a Git Mod's repository, else its page), with or without www. No
// other host has a value of its own, a look-alike host and a Workshop item have none, and the
// values of the copy's folder stay beside the site.
func TestRule16SourceSite(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		r    *subscribe.Record
		want string
	}{
		{nil, ""},
		{&subscribe.Record{Kind: "page", URL: "https://www.loverslab.com/files/file/1-x/"}, app.SiteLoversLab},
		{&subscribe.Record{Kind: "page", URL: "https://LoversLab.com/files/file/1-x/"}, app.SiteLoversLab},
		{&subscribe.Record{Kind: "page", URL: "https://github.com/a/b/releases"}, app.SiteGitHub},
		{&subscribe.Record{Kind: "git", URL: "https://github.com/a/b.git"}, app.SiteGitHub},
		{&subscribe.Record{Kind: "git", URL: "https://www.loverslab.com/x", Repo: "https://gitgud.io/a/b.git"}, app.SiteGitGud},
		{&subscribe.Record{Kind: "git", URL: "https://codeberg.org/a/b"}, ""},
		{&subscribe.Record{Kind: "git", URL: "https://github.com.example.invalid/a/b"}, ""},
		{&subscribe.Record{Kind: "page", URL: "https://notloverslab.com/"}, ""},
		{&subscribe.Record{Kind: "steamcmd", WorkshopID: "1", URL: "https://github.com/a/b"}, ""},
		{&subscribe.Record{Kind: "git", URL: "://"}, ""},
	} {
		if got := app.SubscriptionSite(c.r); got != c.want {
			t.Errorf("%+v: %q, want %q", c.r, got, c.want)
		}
	}
	dir := []string{"other", "subscribed"}
	if got := app.SourceValues(dir, &subscribe.Record{Kind: "git", URL: "https://github.com/a/b"}); !slices.Equal(got, []string{"other", "subscribed", "github"}) || len(dir) != 2 {
		t.Errorf("values: %v", got)
	}
	if got := app.SourceValues(dir, &subscribe.Record{Kind: "git", URL: "https://codeberg.org/a/b"}); !slices.Equal(got, dir) {
		t.Errorf("an unknown site keeps today's values: %v", got)
	}
}
