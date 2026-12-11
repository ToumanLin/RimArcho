package gui

import (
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
