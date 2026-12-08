package app

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

// 11 §1 rule 4: a SteamCMD item without .rimarcho/source.json (downloaded without a record)
// reads as kind steamcmd with its folder name as the Workshop ID; so does one whose
// source.json is the author's own Git record shipped in the upload.
func TestRule11SteamCMDItemWithoutRecord(t *testing.T) {
	t.Parallel()
	a := &App{}
	dir := filepath.Join(t.TempDir(), "2009463077")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	m := &store.Mod{Status: identity.Live, Kind: source.SteamCMD}
	r, err := a.subscriptionRecord(m, dir)
	if err != nil || r == nil || r.Kind != "steamcmd" || r.WorkshopID != "2009463077" {
		t.Fatalf("no record: %+v %v", r, err)
	}
	if err := subscribe.Write(dir, &subscribe.Record{Kind: "git", URL: "https://example.invalid/author"}); err != nil {
		t.Fatal(err)
	}
	if r, err := a.subscriptionRecord(m, dir); err != nil || r.Kind != "steamcmd" || r.WorkshopID != "2009463077" {
		t.Fatalf("the author's Git record: %+v %v", r, err)
	}
}

// 11 §3 "Branches": app_info_print's branches are listed without password-required ones,
// as public, unstable, version-* newest first, then the others (alpha*, beta*).
func TestRule11BranchOrderAndPasswords(t *testing.T) {
	t.Parallel()
	branch := func(name, extra string) string {
		return "\t\t\t\"" + name + "\"\n\t\t\t{\n\t\t\t\t\"buildid\"\t\t\"1\"\n" + extra + "\t\t\t}\n"
	}
	out := "Steam Console Client\n\"294100\"\n{\n\t\"depots\"\n\t{\n\t\t\"branches\"\n\t\t{\n" +
		branch("beta18", "") +
		branch("version-1.5", "") +
		branch("secret", "\t\t\t\t\"pwdrequired\"\t\t\"1\"\n") +
		branch("unstable", "") +
		branch("version-1.6.4633", "") +
		branch("alpha17", "") +
		branch("public", "") +
		"\t\t}\n\t}\n}\nUnloading Steam API...OK\n"
	var names []string
	for _, b := range ParseBranches(out) {
		names = append(names, b.Name)
	}
	want := []string{"public", "unstable", "version-1.6.4633", "version-1.5"}
	if len(names) != 6 || !slices.Equal(names[:4], want) || slices.Contains(names, "secret") ||
		!slices.Contains(names[4:], "beta18") || !slices.Contains(names[4:], "alpha17") {
		t.Fatalf("branches %v", names)
	}
}

// 11 §2.1: a 429 or 403 starts a cooldown of the longer of Retry-After and 1 minute,
// doubling per cooldown up to 30 minutes and reset by a 200; GitHub's reset time (hold) is
// not capped.
func TestRule11SteamCooldownDoublesToCap(t *testing.T) {
	t.Parallel()
	g := &steamGate{}
	next := func(code int, retry string) time.Duration {
		g.until = time.Time{} // the previous cooldown is over
		h := http.Header{}
		if retry != "" {
			h.Set("Retry-After", retry)
		}
		until, started := g.observe(&http.Response{StatusCode: code, Header: h})
		if !started {
			t.Fatalf("%d did not start a cooldown", code)
		}
		return time.Until(until).Round(time.Minute)
	}
	var got []string
	for i := 0; i < 7; i++ {
		got = append(got, next(http.StatusTooManyRequests, "").String())
	}
	if s := strings.Join(got, " "); s != "1m0s 2m0s 4m0s 8m0s 16m0s 30m0s 30m0s" {
		t.Fatalf("cooldowns %s", s)
	}
	g.observe(&http.Response{StatusCode: http.StatusOK})
	if d := next(http.StatusForbidden, ""); d != time.Minute {
		t.Fatalf("after a 200 the cooldown starts again at 1 minute: %v", d)
	}
	g.observe(&http.Response{StatusCode: http.StatusOK})
	if d := next(http.StatusTooManyRequests, "300"); d != 5*time.Minute {
		t.Fatalf("Retry-After 300: %v", d)
	}
	g.observe(&http.Response{StatusCode: http.StatusOK})
	if d := next(http.StatusTooManyRequests, "7200"); d != 30*time.Minute {
		t.Fatalf("Retry-After 2 h is capped at 30 minutes: %v", d)
	}
	g.until = time.Time{}
	if d := time.Until(g.hold(time.Now().Add(50 * time.Minute))).Round(time.Minute); d != 50*time.Minute {
		t.Fatalf("hold: %v", d)
	}
}
