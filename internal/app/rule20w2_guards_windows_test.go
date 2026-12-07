package app_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"golang.org/x/sys/windows"
)

// 20 §2 "Comparison with the player's log": when attributing the player's log fails,
// player_log.error says why and nothing is compared.
func TestRule20PlayerLogErrorComparesNothing(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	p := writePlayerLog(e, comparisonLog("Gone"))
	ptr, err := windows.UTF16PtrFromString(p)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	r := testRunWith(t, e, "menu", comparisonLog("New"))
	if pl := r.PlayerLog; pl == nil || pl.Error == "" || pl.Fixed != 0 || pl.Present+pl.Absent != 0 || len(r.Fixed) != 0 || r.Clusters[0].Before != "" {
		t.Fatalf("player log %+v, fixed %+v, clusters %+v", r.PlayerLog, r.Fixed, r.Clusters)
	}
}

// 20 §2 "Game-invisible Mods": a Mods/ entry of a linked Mod's packageId that cannot be moved
// aside (a file in it is open) keeps the Mod out: missing with the reason, nothing linked.
func TestRule20UnmovableEntryKeepsModOut(t *testing.T) {
	t.Parallel()
	e := rule20ClashEnv(t)
	e.MustRun("scan")
	extra := filepath.Join(e.Game, "Mods", "ClashCopy", "extra.txt")
	e.WriteFile(extra, "held")
	ptr, err := windows.UTF16PtrFromString(extra)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	e.App.TestGameStart = rule20NoGame
	r, _ := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: time.Second, Settle: time.Millisecond})
	if r == nil || slices.ContainsFunc(r.Linked, func(s string) bool { return s != "" }) || len(r.Hidden) != 0 || len(r.Missing) != 1 || r.Missing[0].PackageID != "test.clash" || !strings.Contains(r.Missing[0].Reason, "could not be moved aside") {
		t.Fatalf("linked %q hidden %d missing %+v", r.Linked, len(r.Hidden), r.Missing)
	}
	if !rule20Exists(extra) {
		t.Fatal("ClashCopy moved")
	}
}

// 20 §2: an unreadable link (its target's folder cannot be read) stays in Mods/ and is listed
// in the test run's report, unless the player ignored it on Can it run.
func TestRule20UnreadableLinkListedUnlessIgnored(t *testing.T) {
	t.Parallel()
	e := testRunEnv(t)
	target := filepath.Join(e.Root, "offline")
	e.MkdirAll(target)
	link := filepath.Join(e.Game, "Mods", app.DeployPrefix+"inaccessible")
	e.Junction(link, filepath.Join(target, "missing"))
	ptr, err := windows.UTF16PtrFromString(target)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(ptr, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	e.App.TestGameStart = rule20NoGame
	run := func() *app.TestRunReport {
		t.Helper()
		r, err := e.App.TestRun(context.Background(), app.TestRunOptions{Timeout: time.Second, Settle: time.Millisecond})
		if r == nil {
			t.Fatalf("test run: %v", err)
		}
		return r
	}
	r := run()
	if len(r.Links) != 1 || r.Links[0].Code != app.CodeLinkUnknown || r.Links[0].Action != "keep" || !source.IsLink(link) {
		t.Fatalf("links %+v", r.Links)
	}
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range ps.List {
		if p.Code == app.CodeLinkUnknown {
			e.MustRun("problems", "ignore", p.Ref)
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d unreadable-link problems", n)
	}
	if r := run(); len(r.Links) != 0 || !source.IsLink(link) {
		t.Fatalf("an ignored link listed: %+v", r.Links)
	}
}
