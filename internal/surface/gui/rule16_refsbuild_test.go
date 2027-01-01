//go:build windows || cgo

package gui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 06 §5, 16 §8.9: after a check the window shows its findings at once, though the newest log
// needs the reference index that is still being built: the log is "not read yet" and nothing
// counts as updating. When the build ends the log is read without a visit. Game log itself
// waits, and a build that fails leaves the index to whoever reads the log.
func TestRule06CheckResultBeforeTheReferenceIndex(t *testing.T) {
	t.Parallel()
	for _, fails := range []bool{false, true} {
		e := testkit.New(t)
		e.WriteMod(filepath.Join(e.Game, "Mods", "Asker"), testkit.Mod{PackageID: "tester.asker", Name: "Asker", Files: map[string]string{
			"Defs/A.xml": "<Defs><ThingDef><defName>Asker_Bench</defName><costList><Gone_Steel>5</Gone_Steel></costList></ThingDef></Defs>"}})
		e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.asker")
		e.AddEnv(false)
		e.MustRun("scan")
		e.RecordLaunch(e.Now().Add(-time.Minute))
		log := filepath.Join(e.UserData, "Player.log")
		e.WriteFile(log, "RimWorld 1.6.4633 rev1261\n\nCould not resolve cross-reference: No Verse.ThingDef named Gone_Steel found to give to Verse.ThingDefCountClass Verse.ThingDefCountClass\n\n")
		if err := os.Chtimes(log, e.Now(), e.Now()); err != nil {
			t.Fatal(err)
		}
		release := make(chan struct{})
		e.App.LazyLog, e.App.LogCacheOnly = true, true
		e.App.RefIndexRunner = func(ctx context.Context, from *app.App) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-release:
			}
			if fails {
				return os.ErrPermission
			}
			r, err := from.ReadSession()
			if err != nil {
				return err
			}
			defer r.Close()
			r.Refs = nil // the child's own App
			_, err = r.BuildRefIndex()
			return err
		}
		events := make(chan string, 256)
		s := NewAPI(e.App, func(name string, _ any) { events <- name })
		s.analyzeSettle = 10 * time.Millisecond // a refresh that began before the check ended may arm it
		defer s.Close()
		shown := func() (pending, updating, checked bool) {
			s.mu.Lock()
			defer s.mu.Unlock()
			c, _ := s.cachedNeedsLocked()
			if c == nil {
				return false, true, false
			}
			return c.n.LogPending, s.needsWorkLocked(), c.n.Checked != "" && !c.n.Stale && !c.n.Never
		}
		waitFor := func(what string, ok func() bool) {
			t.Helper()
			for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
				if time.Now().After(end) {
					p, u, c := shown()
					t.Fatalf("%s: pending %v, updating %v, checked %v", what, p, u, c)
				}
			}
		}
		s.Needs() // never checked: a check starts
		waitFor("findings while the index is built", func() bool { p, u, c := shown(); return p && !u && c })
		page := make(chan error, 1)
		go func() {
			p, err := s.LogPage("")
			if err == nil && p.Report == nil {
				err = os.ErrNotExist
			}
			page <- err
		}()
		select {
		case err := <-page:
			t.Fatalf("Game log did not wait for the index: %v", err)
		case <-time.After(300 * time.Millisecond):
		}
		close(release)
		waitFor("findings after the build", func() bool { p, u, c := shown(); return !p && !u && c })
		if err := <-page; err != nil {
			t.Fatal(err)
		}
		if fs, _ := filepath.Glob(filepath.Join(e.Home, "cache", "refindex", "*.idx")); len(fs) != 1 {
			t.Fatalf("indexes %v", fs)
		}
	}
}
