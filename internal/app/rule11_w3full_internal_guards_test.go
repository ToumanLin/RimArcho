package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// 11 §1: the credit handover takes a Workshop copy only when Steam reports it Subscribed and
// Installed with no update, download or pending download.
func TestRule11CreditHandoverWaitsForIdleInstall(t *testing.T) {
	ready := uint32(steamworks.ItemSubscribed | steamworks.ItemInstalled)
	if !creditInstalled(ready) {
		t.Fatal("subscribed and installed is not ready")
	}
	for name, s := range map[string]uint32{
		"not subscribed":   steamworks.ItemInstalled,
		"not installed":    steamworks.ItemSubscribed,
		"needs update":     ready | steamworks.ItemNeedsUpdate,
		"downloading":      ready | steamworks.ItemDownloading,
		"download pending": ready | steamworks.ItemDownloadPending,
	} {
		if creditInstalled(s) {
			t.Errorf("%s: handed over", name)
		}
	}
}

// 11 §2.1: during a cooldown a request fails at once with SteamBusy naming the cooldown's end.
func TestRule11CooldownAnswersSteamBusy(t *testing.T) {
	until := time.Now().Add(time.Hour)
	g := &steamGate{slots: make(chan struct{}, 1), tokens: steamBurst, refilled: time.Now(), until: until}
	err := g.wait(context.Background())
	var busy *SteamBusy
	if !errors.As(err, &busy) || !busy.Until.Equal(until) {
		t.Fatalf("wait during a cooldown: %v", err)
	}
}

// 11 §2: a refused resubscribe whose result a retry cannot change (9, 15, 24, 26, 41) is a
// final refusal, kept in workshop:resubscribe-refused; other results are not.
func TestRule11ResubscribeFinalRefusalCodes(t *testing.T) {
	for _, code := range []string{"9", "15", "24", "26", "41"} {
		if _, final := refusedResult("failed:" + code); !final {
			t.Errorf("failed:%s is not a final refusal", code)
		}
	}
	for _, r := range []string{"failed:2", "failed:3", "failed:16", "ok", "timeout"} {
		if _, final := refusedResult(r); final {
			t.Errorf("%s is a final refusal", r)
		}
	}
}
