package app

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"os"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// ResearchOn is consent to the current terms. SteamCMD download records (17 §2.2) came under
// on:2 without a new version (the player's decision, 2026-12-12), and so did the sampled page
// and file operations (the player's decision, 2026-12-17: keep the consent, don't ask again).
// The GitHub study, the first target that is not RimArcho's own, came under it too (the
// player's decision, 2026-12-21).
const ResearchOn = "on:2"
const researchScheduleKey = "network:research-schedule"

// researchUnsentKey counts automatic studies that could not be sent since the last one that
// was: a number only, never a study (17 §2.2). Each study carries it as a bucket (Unsent).
const researchUnsentKey = "network:research-unsent"

func unsentBucket(n int) string {
	switch {
	case n <= 0:
		return "0"
	case n == 1:
		return "1"
	}
	return "2+"
}

type researchSchedule struct {
	Normal, Fallback string
	Last             time.Time
}

func (a *App) ResearchChosen() bool { return a.Store.Meta("cfg:network.research") == ResearchOn }

func (a *App) researchEnabled() bool {
	return a.ResearchChosen() && a.AutomaticEnabled() && a.usagePingRelease()
}

// SampleTransportResearch runs only the paired service study and one GitGud
// HEAD. GitHub is measured by normal user operations, not a separate job.
func (a *App) SampleTransportResearch(ctx context.Context) {
	a.sampleTransportResearch(ctx, netcfg.RecentResearchFallback(a.Now()), rand.IntN,
		feedback.RunTransportStudies, feedback.UploadTransportStudy, sampleGitGud)
}

// watchResearch gives work under parent that ends when may turns false, asked every 250 ms and
// whenever the work asks allowed itself. stop ends it and waits for the watcher.
func watchResearch(parent context.Context, may func() bool) (context.Context, func() bool, func()) {
	ctx, cancel := context.WithCancel(parent)
	allowed := func() bool {
		if ctx.Err() == nil && !may() {
			cancel() // a no is final: consent given again starts nothing half done
		}
		return ctx.Err() == nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if !allowed() {
					return
				}
			}
		}
	}()
	return feedback.WithResearchConsent(ctx, allowed), allowed, func() { cancel(); <-done }
}

// researchInstallID is asked at each upload: the player may turn the daily count off meanwhile.
func (a *App) researchInstallID() string {
	if a.UsagePingChosen() {
		return a.UsageID()
	}
	return ""
}

func (a *App) sampleTransportResearch(ctx context.Context, fallback bool, pick func(int) int,
	probe func(context.Context) []feedback.TransportStudy,
	send func(context.Context, feedback.TransportStudy) error, extra ...func(context.Context, func() bool)) {
	if ctx.Err() != nil || !a.researchEnabled() {
		return
	}
	// Do not bypass a configured proxy for a background test of the direct path.
	if !feedback.TransportResearchIsDirect() {
		return
	}
	now := a.Now().UTC()
	day := now.Format(time.DateOnly)
	due := func(s researchSchedule) bool {
		if !s.Last.IsZero() && now.Sub(s.Last) < 7*24*time.Hour {
			return false
		}
		if fallback {
			return s.Fallback != day
		}
		return s.Normal != day
	}
	var current researchSchedule
	_ = json.Unmarshal([]byte(a.Store.Meta(researchScheduleKey)), &current)
	if !due(current) {
		return
	}
	won := false
	err := a.Store.UpdateMeta(researchScheduleKey, func(old string) (string, error) {
		var s researchSchedule
		_ = json.Unmarshal([]byte(old), &s)
		if !due(s) {
			return old, nil
		}
		odds := 10
		if fallback {
			odds, s.Fallback = 2, day
		} else {
			s.Normal = day
		}
		if won = pick(odds) == 0; won {
			s.Last = now
		}
		b, err := json.Marshal(s)
		return string(b), err
	})
	if err != nil || !won || ctx.Err() != nil || !a.researchEnabled() {
		return
	}
	// No shared deadline: each target's study and each upload has its own budget
	// (feedback.studyBudget, uploadTransportStudy), so one slow target never starves the
	// next. This context only stops the round when consent or the direct path goes away.
	q, allowed, stop := watchResearch(ctx, func() bool {
		return a.researchEnabled() && feedback.TransportResearchIsDirect()
	})
	defer stop()
	// One draw studies every target; each study is sent on its own, so the collector never
	// adds one target's results to another's (17 §2.2). Each carries how many studies of
	// earlier rounds were not sent; one that goes up settles those.
	unsent, _ := strconv.Atoi(a.Store.Meta(researchUnsentKey))
	failed, sentOne := 0, false
	defer func() {
		if failed > 0 || sentOne {
			n := failed
			if !sentOne {
				n += unsent
			}
			_ = a.Store.SetMeta(researchUnsentKey, strconv.Itoa(n))
		}
	}()
	studies := probe(q)
	for _, s := range studies {
		if !allowed() {
			return
		}
		s.Unsent = unsentBucket(unsent)
		s.Sample = "normal"
		if fallback {
			s.Sample = "fallback"
		}
		s.InstallID = a.researchInstallID()
		s.Build = operationBuild(a.SelfVersionNow())
		err := a.sendStudy(q, allowed, s, send)
		switch {
		case err == nil:
			sentOne = true
		case q.Err() == nil && !errors.Is(err, context.Canceled):
			failed++
		}
	}
	for _, run := range extra {
		if allowed() {
			run(q, allowed)
		}
	}
}

// Withdraw just this identified upload if counting stops or the ID changes.
// Never retry its serialized body. Later studies can still go without an ID.
func (a *App) sendStudy(ctx context.Context, allowed func() bool, s feedback.TransportStudy,
	send func(context.Context, feedback.TransportStudy) error) error {
	if s.InstallID == "" {
		return send(ctx, s)
	}
	q, valid, stop := watchResearch(ctx, func() bool {
		return allowed() && a.UsagePingChosen() && a.Store.Meta(UsageIDKey) == s.InstallID
	})
	defer stop()
	if !valid() {
		return context.Canceled
	}
	err := send(q, s)
	if err != nil && q.Err() != nil {
		return q.Err()
	}
	return err
}

func sampleGitGud(ctx context.Context, allowed func() bool) {
	if !allowed() {
		return
	}
	probe, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	probe, free, err := feedback.BeginResearch(probe)
	if err != nil {
		return
	}
	p, ok := netcfg.GitGudReachability(probe)
	free()
	if !ok || !allowed() {
		return
	}
	send, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	_ = feedback.UploadOperation(send, p)
}

// SaveTransportResearch creates only the new file the player picked (02 §1).
func SaveTransportResearch(ctx context.Context, path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	s := feedback.RunTransportStudy(ctx)
	s.Build = operationBuild(buildinfo.Version)
	return errors.Join(enc.Encode(s), f.Close())
}
