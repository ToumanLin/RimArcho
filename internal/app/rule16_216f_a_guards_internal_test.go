package app

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule162161FAStopFileChecksHalfSecondApart: P04 a pack build looks for its stop file at
// most once every 500 ms (16 §2.16.1).
func TestRule162161FAStopFileChecksHalfSecondApart(t *testing.T) {
	dir := t.TempDir()
	b := &buildState{dir: dir}
	if err := b.stopRequested(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, StopFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.stopRequested(); err != nil {
		t.Fatal("looked for the stop file again within 500 ms")
	}
	b.stopAsked = b.stopAsked.Add(-500 * time.Millisecond)
	if err := b.stopRequested(); err != errStopped {
		t.Fatal("did not look for the stop file again after 500 ms", err)
	}
}

// TestRule162161FASteamCooldowns: S13 a 403 starts a Steam cooldown like a 429; cooldowns start
// at 1 min and double up to 30 min; a 200 resets the doubling (16 §2.16.1).
func TestRule162161FASteamCooldowns(t *testing.T) {
	g := &steamGate{}
	answer := func(code int) bool {
		g.until = time.Time{} // the previous cooldown ended
		_, started := g.observe(&http.Response{StatusCode: code, Header: http.Header{}})
		return started
	}
	if !answer(http.StatusForbidden) || g.last != time.Minute {
		t.Fatalf("403: cooldown %v, want 1m", g.last)
	}
	for _, want := range []time.Duration{2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute} {
		if !answer(http.StatusTooManyRequests) || g.last != want {
			t.Fatalf("429: cooldown %v, want %v", g.last, want)
		}
	}
	answer(http.StatusOK)
	if !answer(http.StatusTooManyRequests) || g.last != time.Minute {
		t.Fatalf("after a 200: cooldown %v, want 1m again", g.last)
	}
}

// TestRule162161FAUninstallSizeCacheOneMinute: C03 an uninstall-preview size is cached for 1 min
// (16 §2.16.1).
func TestRule162161FAUninstallSizeCacheOneMinute(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	var c UninstallSizeCache
	before := time.Now()
	c.sizeOf(dir)
	after := time.Now()
	e, ok := c.entries[env.PathKey(dir)]
	if !ok || e.until.Before(before.Add(time.Minute)) || e.until.After(after.Add(time.Minute)) {
		t.Fatalf("size kept until %v, want 1 min after the read (%v)", e.until, before)
	}
}

// TestRule162161FACreditBackoff: Q06 a temporary credit-replacement failure waits 5 s, doubling
// with each failure up to 30 min (16 §2.16.1).
func TestRule162161FACreditBackoff(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	var it store.CreditItem
	want := 5 * time.Second
	for i := 1; i <= 14; i++ {
		creditRetry(&it, now, "offline")
		if got := time.Duration(it.NextAttempt-now.Unix()) * time.Second; got != want {
			t.Fatalf("failure %d waits %v, want %v", i, got, want)
		}
		want = min(2*want, 30*time.Minute)
	}
}
