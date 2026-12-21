package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// 16 §2.16.1 A19: network research runs only in a released build, with the player's consent and
// automatic checks on; at most one study per data directory per 7 days; a failed upload is not
// retried.
func TestRule162161ResearchScheduleGates(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	a := &App{Store: db, SelfVersion: "dev", Now: func() time.Time { return now }}
	netcfg.Configure(netcfg.Settings{Proxy: "off"})
	t.Cleanup(func() { netcfg.Configure(netcfg.Settings{}) })
	if err := db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	probes, sends := 0, 0
	probe := func(context.Context) []feedback.TransportStudy {
		probes++
		return []feedback.TransportStudy{{Version: 1}}
	}
	failSend := func(context.Context, feedback.TransportStudy) error { sends++; return errors.New("offline fixture") }
	never := func(why string) func(int) int {
		return func(int) int { t.Fatal("drew a study: " + why); return 0 }
	}
	win := func(int) int { return 0 }
	ctx := context.Background()

	a.sampleTransportResearch(ctx, false, never("development build"), probe, failSend, githubResearch{})
	a.SelfVersion = "1.2.3"
	if err := db.SetMeta("cfg:updates.auto", "off"); err != nil {
		t.Fatal(err)
	}
	a.sampleTransportResearch(ctx, false, never("automatic checks off"), probe, failSend, githubResearch{})
	if err := db.SetMeta("cfg:updates.auto", ""); err != nil {
		t.Fatal(err)
	}
	a.sampleTransportResearch(ctx, false, win, probe, failSend, githubResearch{})
	if probes != 1 || sends != 1 {
		t.Fatalf("%d probes, %d sends", probes, sends)
	}
	// The upload failed: no retry, the same day or later in the week.
	a.sampleTransportResearch(ctx, false, never("retry after a failed upload"), probe, failSend, githubResearch{})
	now = now.Add(7*24*time.Hour - time.Minute)
	a.sampleTransportResearch(ctx, false, never("within 7 days of the last study"), probe, failSend, githubResearch{})
	now = now.Add(time.Minute)
	a.sampleTransportResearch(ctx, false, win, probe, failSend, githubResearch{})
	if probes != 2 || sends != 2 {
		t.Fatalf("after 7 days: %d probes, %d sends", probes, sends)
	}
}

// 16 §2.16 (gradual replacement) and §2.16.1 W02: a launch that waits for the handoff lock says
// "waiting for background replacement" and reports an error only once its limit has passed.
func TestRule16216LaunchWaitErrsOnlyOnTimeout(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	holder := &App{Home: home}
	unlock, err := holder.lockLaunch()
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	a := &App{Home: home, Now: time.Now, launchWaitLimit: 150 * time.Millisecond}
	said := ""
	a.LaunchWait = func(text string) { said = text }
	start := time.Now()
	_, err = a.waitLaunch()
	if took := time.Since(start); err == nil || took < 150*time.Millisecond || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("after %v: %v", took, err)
	}
	if said != "Waiting for background replacement to finish" {
		t.Fatalf("the wait said %q", said)
	}
}
