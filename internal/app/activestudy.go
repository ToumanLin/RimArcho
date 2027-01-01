package app

import (
	"context"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/netstudy"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"os"
	"sync"
	"testing"
	"time"
)

type studyIdleKey struct{}

func WithStudyIdle(ctx context.Context, fn func() bool) context.Context {
	return context.WithValue(ctx, studyIdleKey{}, fn)
}

const activeDay = "network:active-study-day"

func (a *App) sampleBetaStudy(parent context.Context) {
	if testing.Testing() || os.Getenv("RIMARCHO_MEMPROBE") != "" || parent.Err() != nil || a.Store == nil {
		return
	}
	build := operationBuild(a.SelfVersionNow())
	if !selfupdate.NetworkBuild(build) || !a.NetworkBetaChosen() || !a.researchEnabled() {
		return
	}
	now := a.Now().UTC()
	if !studyDue(a.Store.Meta(activeDay), now) {
		return
	}
	idle, _ := parent.Value(studyIdleKey{}).(func() bool)
	var mu sync.Mutex
	var next time.Time
	may := func() bool {
		mu.Lock()
		defer mu.Unlock()
		if !a.NetworkBetaChosen() || !a.researchEnabled() || !feedback.TransportResearchIsDirect() || idle != nil && !idle() {
			return false
		}
		if time.Now().After(next) {
			if a.anyGameRunning() {
				return false
			}
			next = time.Now().Add(time.Second)
		}
		return true
	}
	if !may() {
		return
	}
	ctx, release, ok := netcfg.IdleStudy(parent)
	if !ok {
		return
	}
	defer release()
	took := false
	if err := a.Store.UpdateMeta(activeDay, func(old string) (string, error) {
		took = studyDue(old, now)
		if !took {
			return old, nil
		}
		return now.Format(time.RFC3339), nil
	}); err != nil || !took {
		return
	}
	ctx, allowed, stop := watchResearch(ctx, may)
	defer stop()
	netstudy.Sample(ctx, build, feedback.NetworkLanguageGroup(), allowed)
}
func studyDue(old string, now time.Time) bool {
	last, e := time.Parse(time.RFC3339, old)
	return e != nil || now.Sub(last) >= 24*time.Hour
}
