package app

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

const operationKey = "network:operation-schedule"

// downloadTransport shares connections, not clients or sessions. The default
// is netcfg's live proxy-aware pool; detached readers inherit any override.
func (a *App) downloadTransport() http.RoundTripper {
	if a.HTTP != nil && a.HTTP.Transport != nil {
		return a.HTTP.Transport
	}
	return http.DefaultTransport
}

// OperationClient keeps redirects and progress local to the task. Only the
// authenticated site client attaches its own restricted cookie jar.
func (a *App) OperationClient(op string) *http.Client {
	c := *a.httpClient()
	c.Jar = nil
	base := netcfg.TransferTransport{Base: a.downloadTransport(), Operation: op, Emit: a.operationObserver()}
	c.Transport = base
	if op == "file" || op == "archive" {
		c.Timeout = 20 * time.Minute
	}
	if op == "readme" && a.Home != "" {
		c.Transport = readmeTransport{base, a.cacheDir("network-readme")}
	}
	return &c
}

func (a *App) operationObserver() func(netcfg.Performance) {
	if a.SelfUpdateAPI != "" || a.Store == nil || a.Now == nil || !a.researchEnabled() {
		return nil
	}
	return func(p netcfg.Performance) {
		if !prioritySample(p) && rand.IntN(5) != 0 {
			return
		}
		go a.sendOperation(p, feedback.UploadOperation)
	}
}
func (a *App) sendOperation(p netcfg.Performance, send func(context.Context, netcfg.Performance) error) {
	if !a.researchEnabled() {
		return
	}
	now := a.Now().UTC()
	allowed := false
	err := a.Store.UpdateMeta(operationKey, func(old string) (string, error) {
		var budget struct {
			Day   string
			Count int
			Last  int64
			Lanes map[string]int
		}
		_ = json.Unmarshal([]byte(old), &budget)
		day := now.Format(time.DateOnly)
		if budget.Day != day {
			budget.Day = day
			budget.Count = 0
			budget.Lanes = nil
		}
		lane := sampleLane(p)
		allowed = (lane == "" || budget.Lanes[lane] < 2) && budget.Count < 6 && now.Unix()-budget.Last >= 60
		if !allowed {
			return old, nil
		}
		if lane != "" {
			if budget.Lanes == nil {
				budget.Lanes = make(map[string]int)
			}
			budget.Lanes[lane]++
		}
		budget.Count++
		budget.Last = now.Unix()
		raw, err := json.Marshal(budget)
		return string(raw), err
	})
	if err != nil || !allowed || !a.researchEnabled() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		// not scheduled: cancel an in-flight upload if the player revokes consent.
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if !a.researchEnabled() {
					cancel()
					return
				}
			}
		}
	}()
	p.Build = operationBuild(a.SelfVersionNow())
	_ = send(ctx, p)
	cancel()
	<-done
}
func (a *App) remoteCommit(ctx context.Context, raw, kind, ref string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ctx, free, err := netcfg.BeginTransfer(ctx, false)
	if err != nil {
		return "", err
	}
	defer free()
	end := netcfg.Work(raw, "refs", "network", a.operationObserver())
	sha, err := subscribe.RemoteCommit(subscribe.WithGitTransport(ctx, a.downloadTransport()), raw, kind, ref)
	end(err)
	return sha, err
}
func (a *App) cloneSubscription(raw, kind, ref, dir string) (string, error) {
	ctx, cancel := context.WithTimeout(a.subscriptionContext(), 20*time.Minute)
	defer cancel()
	ctx, free, err := netcfg.BeginTransfer(ctx, true)
	if err != nil {
		return "", err
	}
	defer free()
	end := netcfg.Work(raw, "clone", "network", a.operationObserver())
	sha, err := subscribe.Clone(subscribe.WithGitTransport(ctx, a.downloadTransport()), raw, kind, ref, dir)
	end(err)
	return sha, err
}

func (a *App) updateGitTree(ctx context.Context, dir string, r *subscribe.Record) (string, error) {
	ctx, free, err := netcfg.BeginTransfer(ctx, true)
	if err != nil {
		return "", err
	}
	defer free()
	return subscribe.Update(subscribe.WithGitTransport(ctx, a.downloadTransport()), dir, r)
}
