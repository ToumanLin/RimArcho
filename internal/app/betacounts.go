package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
)

const betaExpected = "usage:beta-expected"
const betaErrors = "usage:beta-errors"

func (a *App) trackBeta() bool {
	return a.NetworkBetaChosen() && a.UsagePingChosen()
}

// Count only an actual attempt after a candidate was found, not a cancelled
// download, a busy game, an unavailable version list or a later retry route.
func (a *App) betaFailure(err error) {
	if err == nil || errors.Is(err, ErrUpdateBusy) || errors.Is(err, context.Canceled) || !a.trackBeta() {
		return
	}
	_, _ = a.Store.DB.Exec("INSERT INTO meta(key,value) VALUES(?, '1') ON CONFLICT(key) DO UPDATE SET value=CAST(value AS INTEGER)+1", betaErrors)
}

// The next running executable acknowledges the target. Counters are snapshots,
// not deltas on the wire: retrying a ping cannot double count an upgrade.
func (a *App) betaCounts(p UsagePing) *feedback.BetaCounts {
	if !a.ResearchChosen() || !a.UsagePingChosen() {
		return nil
	}
	n, _ := strconv.Atoi(a.Store.Meta(betaErrors))
	base, ok := p.Failed, 0
	if p.Last == a.Now().UTC().Format(time.DateOnly) {
		base, ok = p.Base, p.OK
	}
	if v := a.Store.Meta(betaExpected); v != "" && v == strings.TrimPrefix(a.SelfVersionNow(), "v") {
		ok++
	}
	return &feedback.BetaCounts{Enabled: a.NetworkBetaChosen(), OK: min(255, ok), Failed: max(0, min(255, n-base))}
}
