package app

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// ResearchOn is consent to the current terms. SteamCMD download records (17 §2.2) came under
// on:2 without a new version (the player's decision, 2026-12-12), and so did the sampled page
// and file operations (the player's decision, 2026-12-17: keep the consent, don't ask again).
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

// SampleTransportResearch is called only by desktop maintenance (17 §2.2). It
// checks consent again before upload and never writes a queued report to disk.
func (a *App) SampleTransportResearch(ctx context.Context) {
	a.sampleTransportResearch(ctx, netcfg.RecentResearchFallback(a.Now()), rand.IntN,
		feedback.RunTransportStudies, feedback.UploadTransportStudy,
		githubResearch{feedback.GitHubResearchIsDirect, feedback.RunGitHubStudy, feedback.UploadGitHubStudy})
}

// githubResearch is the round's GitHub study (17 §2.2 "GitHub study"); the zero value runs none.
type githubResearch struct {
	direct func() bool
	run    func(ctx context.Context, failedAt time.Time) feedback.GitHubStudy
	send   func(ctx context.Context, s feedback.GitHubStudy, relay feedback.TransportStudy) error
}

// sample runs last, after the relay's studies are sent: it may wait minutes between legs, and
// closing RimArcho then loses only it. A fallback round follows failed GitHub requests, so the
// first leg waits them out. One that could not be sent is dropped and not counted as unsent.
func (g githubResearch) sample(ctx context.Context, allowed func() bool, began time.Time, fallback bool, installID func() string, relay feedback.TransportStudy) {
	if g.run == nil || !allowed() {
		return
	}
	var failedAt time.Time
	if fallback {
		failedAt = began
	}
	s := g.run(ctx, failedAt)
	if !s.Worth() || !allowed() {
		return
	}
	s.Sample, s.InstallID = "normal", installID()
	if fallback {
		s.Sample = "fallback"
	}
	_ = g.send(ctx, s, relay)
}

func (a *App) sampleTransportResearch(ctx context.Context, fallback bool, pick func(int) int,
	probe func(context.Context) []feedback.TransportStudy,
	send func(context.Context, feedback.TransportStudy) error, github githubResearch) {
	began := time.Now()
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
	q, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	var onGitHub atomic.Bool
	allowed := func() bool {
		return q.Err() == nil && a.researchEnabled() && feedback.TransportResearchIsDirect() &&
			(!onGitHub.Load() || github.direct())
	}
	go func() {
		defer close(done)
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-q.Done():
				return
			case <-t.C:
				if !allowed() {
					cancel()
					return
				}
			}
		}
	}()
	// One draw studies every target; each study is sent on its own, so the collector never
	// adds one target's results to another's (17 §2.2). Each carries how many studies of
	// earlier rounds were not sent; one that goes up settles those.
	unsent, _ := strconv.Atoi(a.Store.Meta(researchUnsentKey))
	failed, sentOne := 0, false
	settle := func() {
		if failed > 0 || sentOne {
			n := failed
			if !sentOne {
				n += unsent
			}
			_ = a.Store.SetMeta(researchUnsentKey, strconv.Itoa(n))
		}
		failed, sentOne = 0, false
	}
	defer settle()
	// Asked again at each upload: the player may turn the daily count off meanwhile.
	installID := func() string {
		if a.UsagePingChosen() {
			return a.UsageID()
		}
		return ""
	}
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
		s.InstallID = installID()
		switch err := send(q, s); {
		case err == nil:
			sentOne = true
		case q.Err() == nil:
			failed++
		}
	}
	if github.run != nil && len(studies) > 0 {
		settle() // the GitHub study can take minutes, and RimArcho may close meanwhile
		onGitHub.Store(true)
		github.sample(q, allowed, began, fallback, installID, studies[0])
	}
}

// SaveTransportResearch creates only the new file the player picked (02 §1).
func SaveTransportResearch(ctx context.Context, path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return errors.Join(enc.Encode(feedback.RunTransportStudy(ctx)), f.Close())
}
