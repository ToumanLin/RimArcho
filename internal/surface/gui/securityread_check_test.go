package gui

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 05 §5.7: a scan that ends while a check runs leaves the window's security read of new Mods
// until the check ends: the check reads the list's new Mods itself, and both reading them at
// once made each slower (#34). When the check ends, the read starts.
func TestSecurityReadWaitsForTheCheck(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	api.ScanChild = func(exe, home, env string, progress func(app.ScanProgress), f ...string) (string, error) {
		return "", nil
	}
	var reads atomic.Int32
	read := make(chan struct{}, 1)
	api.SecurityChild = func(exe, home, env string, progress func(app.ScanProgress)) (string, error) {
		reads.Add(1)
		read <- struct{}{}
		return "", nil
	}
	ran, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	let := func() { once.Do(func() { close(release) }) }
	t.Cleanup(let) // a failure still ends the check, which the fixture's Close waits for
	e.App.AnalyzeRunner = func(*app.App, func(string)) error { close(ran); <-release; return nil }
	if !api.Analyze() {
		t.Fatal("the check did not start")
	}
	<-ran
	if !api.Scan() {
		t.Fatal("the scan did not start")
	}
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		api.mu.Lock()
		waiting, scanning := api.securityAfterCheck, api.busy["scan"]
		api.mu.Unlock()
		if waiting && !scanning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the scan did not end, or did not leave the read for after the check")
		}
	}
	if n := reads.Load(); n != 0 {
		t.Fatalf("%d security reads beside the check", n)
	}
	let()
	select {
	case <-read:
	case <-time.After(10 * time.Second):
		t.Fatal("no security read after the check")
	}
}

// 05 §5.7 (#34): the window's check does not wait for its whole security scan, so when it
// says it left Mods unread, the window reads them right after it; otherwise it does not.
func TestSecurityReadFinishesTheCheck(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	read := make(chan struct{}, 4)
	api.SecurityChild = func(exe, home, env string, progress func(app.ScanProgress)) (string, error) {
		read <- struct{}{}
		return "", nil
	}
	check := func(line string) {
		t.Helper()
		done := make(chan bool, 1)
		e.App.AnalyzeRunner = func(a *app.App, progress func(string)) error {
			progress(line)
			done <- a.SecurityLater
			return nil
		}
		api.mu.Lock()
		api.analyzedKey = "" // not "just checked"
		api.mu.Unlock()
		if !api.Analyze() {
			t.Fatal("the check did not start")
		}
		if !<-done {
			t.Error("the window's check waits for the whole security scan")
		}
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			api.mu.Lock()
			busy := api.busy["analyze"]
			api.mu.Unlock()
			if !busy {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("the check did not end")
			}
		}
	}
	check("Security: reading what the enabled mods can do")
	select {
	case <-read:
		t.Fatal("a security read after a check that left nothing")
	case <-time.After(300 * time.Millisecond):
	}
	check("progress: Security: 7 enabled mods not read yet · the next check or scan reads them")
	select {
	case <-read:
	case <-time.After(10 * time.Second):
		t.Fatal("no security read after a check that left Mods")
	}
}

// 05 §5.7 (#34): what the read after a check finds joins the open list's findings when it
// ends, with no visit to the page and no further check (VM 2026-12-23: 6 of 21 until then).
func TestSecurityReadRenewsTheFindings(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	api.Needs()
	state := func() (key, now string) {
		api.mu.Lock()
		defer api.mu.Unlock()
		c, now := api.cachedNeedsLocked()
		if c == nil {
			return "", now
		}
		return c.key, now
	}
	settled := func(what string, was string) string {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			key, now := state()
			if key != "" && key == now && key != was {
				return key
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: the findings are not read again", what)
			}
		}
	}
	before := settled("at first", "")
	api.SecurityChild = func(exe, home, env string, progress func(app.ScanProgress)) (string, error) {
		progress(app.ScanProgress{Security: true, Done: 1, Total: 1})
		e.WriteFile(filepath.Join(e.App.Home, "cache", "security", "stamp"), "read")
		return "", nil
	}
	api.readSecurity()
	settled("after the security read", before)
}
