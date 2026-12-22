package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// SubscribeWorkshopBatch changes no existing subscription policy. Only explicitly
// forced, non-preview SteamCMD bulk downloads create a credit batch.
func (a *App) SubscribeWorkshopBatch(inputs []string, steamcmd, batch, dryRun bool, calls ...WorkshopCalls) (*SubscribeOp, error) {
	op, err := a.SubscribeWorkshop(inputs, steamcmd, dryRun, calls...)
	if !steamcmd || !batch || dryRun || op == nil {
		return op, err
	}
	var items []store.CreditItem
	for _, it := range op.Items {
		if !managedWorkshopDownload(it.Result) || it.ID == "" || it.Record == nil {
			continue
		}
		m, e := a.Store.Mod(it.ID)
		if e != nil {
			return op, errors.Join(err, e)
		}
		if m != nil && m.Kind == source.SteamCMD && m.Status == identity.Live {
			items = append(items, store.CreditItem{WorkshopID: it.Record.WorkshopID, InstanceID: m.ID, Name: m.DisplayName()})
		}
	}
	_, e := a.Store.CreateCreditBatch(a.Now(), items)
	return op, errors.Join(err, e)
}

// CreditPromptData is nil when asking must be deferred. Querying never consumes it;
// only a committed answer leaves prompt state.
type CreditPromptData struct {
	CanSeed  bool     `json:"canSeed,omitempty"`
	BatchIDs []int64  `json:"batchIDs"`
	ModCount int      `json:"modCount"`
	Examples []string `json:"examples"`
}

func (a *App) CreditPrompt() (*CreditPromptData, error) {
	if g, err := a.RunningGame(); err != nil || g != nil {
		return nil, err
	}
	bs, err := a.Store.CreditBatches("prompt")
	if err != nil {
		return nil, err
	}
	held, err := a.switchHolds()
	if err != nil {
		return nil, err
	}
	p := &CreditPromptData{BatchIDs: []int64{}, Examples: []string{}}
	seen := map[string]bool{}
	var probe string
	for _, b := range bs {
		if held[b.ID] {
			continue // the Steam switch queue is answering it
		}
		items, err := a.Store.CreditItems(b.ID)
		if err != nil {
			return nil, err
		}
		p.BatchIDs = append(p.BatchIDs, b.ID)
		for _, it := range items {
			m, err := a.Store.Mod(it.InstanceID)
			if err != nil {
				return nil, err
			}
			if m == nil || m.Kind != source.SteamCMD || m.Status != identity.Live || seen[it.WorkshopID] {
				continue
			}
			seen[it.WorkshopID] = true
			probe = it.WorkshopID
			p.ModCount++
			if len(p.Examples) < 3 {
				p.Examples = append(p.Examples, m.DisplayName())
			}
		}
	}
	if len(p.BatchIDs) == 0 || probe == "" {
		return nil, nil
	}
	// the probe starts the worker, which suspends Steam's Workshop work (GitHub #67): ask later
	if a.steamWorkshopBusy() {
		return nil, nil
	}
	if _, err := a.runSteam(steamworks.State, []string{probe}); err != nil {
		if errors.Is(err, ErrSteamUnavailable) {
			return nil, nil
		}
		return nil, err
	}
	if g, err := a.RunningGame(); err != nil || g != nil {
		return nil, err
	}
	if p.ModCount <= 50 && a.ConnectorIssue() == nil {
		items, e := a.switchItems(nil, p.BatchIDs)
		p.CanSeed = e == nil && len(items) == p.ModCount
	}
	return p, nil
}

func (a *App) CreditAnswer(ids []int64, replace bool) error {
	held, err := a.switchHolds()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if held[id] {
			return fmt.Errorf("credit batch %d waits for Steam in Background tasks", id)
		}
	}
	return a.Store.AnswerCredit(ids, replace)
}

func (a *App) CreditPending() ([]store.CreditItem, error) {
	bs, err := a.Store.CreditBatches("replacing")
	if err != nil {
		return nil, err
	}
	out := []store.CreditItem{}
	for _, b := range bs {
		items, err := a.Store.CreditItems(b.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
	}
	return out, nil
}

// CreditCallbacks report checkpoint progress and stop at each safe item boundary.
type CreditCallbacks struct {
	Context  context.Context
	Stopped  func() bool
	Progress func(store.CreditItem)
	// Paused holds the exact manual checkpoints already checked by this
	// task. A new task starts empty so an explicit resume probes immediately.
	Paused map[store.CreditItem]bool
}

// CreditStep performs a bounded pass. Network failures and backoff are durable;
// shutdown loses no obligation. replace lets the GUI serialize mutations with launches
// while Steam workers run without its page lock. nil uses the same core implementation.
func (a *App) CreditStep(replace func(store.CreditItem) (string, error), callbacks ...CreditCallbacks) error {
	items, err := a.CreditPending()
	if err != nil {
		return err
	}
	if replace == nil {
		replace = a.ReplaceCreditItem
	}
	c := &creditRun{a: a, replace: replace}
	if len(callbacks) > 0 {
		c.hooks = callbacks[0]
	}
	c.ctx = c.hooks.Context
	if c.ctx == nil {
		c.ctx = context.Background()
	}
	processed := 0
	for _, it := range items {
		if c.stop() {
			return nil
		}
		if it.Terminal() || c.hooks.Paused[it] {
			continue
		}
		if it.NextAttempt > a.Now().Unix() && (c.hooks.Paused == nil || !CreditNeedsManualSubscription(it)) {
			continue
		}
		if processed >= 10 {
			break
		}
		processed++
		// Check each pass, rather than retaining the process-table snapshot in probe().
		if g, err := a.RunningGame(); err != nil {
			return err
		} else if g != nil {
			return nil
		}
		c.progress(it)
		halt, err := c.step(&it)
		if err == nil && c.hooks.Paused != nil && CreditNeedsManualSubscription(it) {
			c.hooks.Paused[it] = true
		}
		if err != nil || halt {
			return err
		}
	}
	return a.Store.FinishCreditBatches()
}

// creditRun is one CreditStep pass.
type creditRun struct {
	a       *App
	ctx     context.Context
	hooks   CreditCallbacks
	replace func(store.CreditItem) (string, error)
}

// stop reports whether the caller asked to stop.
func (c *creditRun) stop() bool { return c.hooks.Stopped != nil && c.hooks.Stopped() }

// progress reports an item's new state.
func (c *creditRun) progress(it store.CreditItem) {
	if c.hooks.Progress != nil {
		c.hooks.Progress(it)
	}
}

// step takes one item as far as it goes now: a peer's outcome, the subscribe, then the
// replacement once Steam has installed it. halt ends the pass.
func (c *creditRun) step(it *store.CreditItem) (halt bool, err error) {
	unlock, err := c.a.lockHandoff(c.ctx)
	if err != nil {
		if c.ctx.Err() != nil {
			return true, nil
		}
		return true, err
	}
	defer unlock()
	// Another session may have advanced this item while this pass was
	// waiting. Never replay a subscription or overwrite a newer checkpoint.
	if c.stop() || c.ctx.Err() != nil {
		return true, nil
	}
	batch, err := c.a.Store.CreditItems(it.BatchID)
	if err != nil {
		return true, err
	}
	current := false
	for _, saved := range batch {
		if saved == *it {
			current = true
			break
		}
	}
	if !current {
		return false, nil
	}
	done, err := c.takePeer(it)
	if err != nil || done {
		return false, err
	}
	if it.State == "pending" {
		var next bool
		if halt, next, err = c.subscribe(it, false); err != nil || halt || !next {
			return halt, err
		}
	}
	if it.State == "confirming" || it.State == "subscribed" || it.State == "switching" {
		return c.install(it)
	}
	return false, nil
}

// takePeer takes over what another batch's item for the same Workshop copy reached.
// Shared confirmation is refreshed even after this item's subscribed checkpoint: another
// batch may have completed the same physical handoff since the last pass. done: the item
// is finished.
func (c *creditRun) takePeer(it *store.CreditItem) (done bool, err error) {
	a := c.a
	peer, err := a.Store.CreditPeer(*it)
	if err != nil {
		return false, err
	}
	if peer == nil {
		return false, nil
	}
	changed := false
	if it.State == "pending" {
		if peer.State == "failed" {
			code, _, _ := strings.Cut(peer.Result, ";")
			if !creditPermanent(code) {
				return false, nil
			}
		}
		it.State, it.Result, changed = "subscribed", "Waiting for Steam installation", true
		if peer.State == "failed" || peer.State == "confirming" {
			it.State, it.Result = peer.State, peer.Result
		}
	}
	if peer.InstanceID == it.InstanceID && peer.State == "done" && peer.TargetID != "" {
		old, err := a.Store.Mod(it.InstanceID)
		if err != nil {
			return false, err
		}
		if old == nil || old.Status != identity.Live {
			it.State, it.Result, it.TargetID, it.NextAttempt, changed = "done", "already replaced with Workshop", peer.TargetID, 0, true
		}
	}
	if !changed {
		return false, nil
	}
	if err := a.Store.SaveCreditItem(*it); err != nil {
		return false, err
	}
	c.progress(*it)
	return it.Terminal(), nil
}

const creditConfirming = "Subscription unconfirmed. Local copy kept. Subscribe manually in Steam if needed, then resume the task or run workshop handoff again with --apply."

// CreditNeedsManualSubscription bounds unattended retries without discarding
// the journal. Resuming checks Steam again, never repeats an uncertain call.
func CreditNeedsManualSubscription(it store.CreditItem) bool {
	return it.State == "confirming" && it.Attempts >= 3
}

// Only the owner of a fresh reservation may send. A crash on either side of
// the call leaves confirming: later passes query state, never replay the call.
func (c *creditRun) subscribe(it *store.CreditItem, direct bool) (halt, next bool, err error) {
	a := c.a
	if !direct {
		it.State, it.Result = "confirming", creditConfirming
		if err := a.Store.SaveCreditItem(*it); err != nil {
			return false, false, err
		}
	}
	rep, callErr := a.runSteamContext(c.ctx, steamworks.Subscribe, []string{it.WorkshopID})
	result := creditConfirming
	if callErr != nil {
		result = callErr.Error()
	} else if len(rep.Items) == 1 && strconv.FormatUint(rep.Items[0].ID, 10) == it.WorkshopID {
		result = rep.Items[0].Result
		if result == "ok" && rep.Items[0].State&steamworks.ItemSubscribed == 0 {
			result = creditConfirming
		}
	}
	var unavailable *SteamUnavailable
	code, numeric := strings.CutPrefix(result, "failed:")
	n, parseErr := strconv.Atoi(code)
	rejected := numeric && parseErr == nil && n > 0 || result == "failed:no-call" ||
		errors.As(callErr, &unavailable) && !unavailable.incomplete
	switch {
	case result == "ok":
		it.State, it.Result, it.NextAttempt = "subscribed", "Waiting for Steam installation", 0
	case !rejected:
		creditRetry(it, a.Now(), creditConfirming)
	case direct || creditPermanent(result):
		it.State, it.Result = "failed", result+"; SteamCMD copy retained; "+workshopURL(it.WorkshopID)
	default:
		it.State = "pending"
		creditRetry(it, a.Now(), result)
		if it.Attempts >= 3 {
			it.State, it.Result = "confirming", creditConfirming
		}
	}
	if err := a.Store.SaveCreditItem(*it); err != nil {
		if direct {
			return false, false, fmt.Errorf("%s %w", creditConfirming, err)
		}
		return false, false, err
	}
	c.progress(*it)
	if direct && it.State != "subscribed" {
		if it.State == "confirming" {
			if callErr != nil {
				return false, false, fmt.Errorf("%s %w", creditConfirming, callErr)
			}
			return false, false, errors.New(creditConfirming)
		}
		if it.Terminal() {
			if err := a.Store.FinishCreditBatches(); err != nil {
				return false, false, err
			}
		}
		if callErr != nil {
			return false, false, callErr
		}
		return false, false, errors.New(it.Result)
	}
	if c.stop() || errors.Is(callErr, ErrSteamUnavailable) {
		return true, false, nil
	}
	return false, it.State == "subscribed", nil
}

// install replaces a subscribed item once Steam has installed it. halt ends the pass.
func (c *creditRun) install(it *store.CreditItem) (halt bool, err error) {
	a := c.a
	rep, callErr := a.runSteamContext(c.ctx, steamworks.State, []string{it.WorkshopID})
	ready := false
	if callErr == nil && len(rep.Items) == 1 {
		r := rep.Items[0]
		if strconv.FormatUint(r.ID, 10) == it.WorkshopID && r.Result == "" {
			ready = creditInstalled(r.State)
			if it.State == "confirming" && r.State&steamworks.ItemSubscribed != 0 {
				it.State = "subscribed"
			}
		}
	}
	if it.State == "confirming" {
		it.Attempts++
		it.Result = creditConfirming
		it.NextAttempt = a.Now().Add(30 * time.Second).Unix()
	} else if callErr != nil {
		creditRetry(it, a.Now(), callErr.Error())
	} else if !ready {
		it.Result = "Waiting for Steam installation"
		it.NextAttempt = a.Now().Add(30 * time.Second).Unix()
	} else if err := c.replaceItem(it); err != nil {
		return false, err
	}
	if err := a.Store.SaveCreditItem(*it); err != nil {
		return false, err
	}
	c.progress(*it)
	return errors.Is(callErr, ErrSteamUnavailable), nil
}

// replaceItem replaces an installed item's SteamCMD copy with the Workshop one and records
// the outcome in it.
func (c *creditRun) replaceItem(it *store.CreditItem) error {
	a := c.a
	result, e := c.replace(*it)
	// ReplaceCreditItem journals target and deployments before any plan edits.
	// Reload that checkpoint before saving a retry, including after partial failure.
	saved, e2 := a.Store.CreditItems(it.BatchID)
	if e2 != nil {
		return e2
	}
	for _, x := range saved {
		if x.WorkshopID == it.WorkshopID {
			*it = x
			break
		}
	}
	if e != nil {
		var wait CreditWait
		if errors.As(e, &wait) {
			it.NextAttempt, it.Result = a.Now().Add(5*time.Second).Unix(), e.Error()
		} else {
			creditRetry(it, a.Now(), e.Error())
		}
	} else {
		it.State, it.Result, it.NextAttempt = "done", result, 0
		if strings.HasPrefix(result, "retained:") {
			it.State = "retained"
		}
	}
	return nil
}

func creditInstalled(state uint32) bool {
	return state&(steamworks.ItemSubscribed|steamworks.ItemInstalled) == steamworks.ItemSubscribed|steamworks.ItemInstalled &&
		state&(steamworks.ItemNeedsUpdate|steamworks.ItemDownloading|steamworks.ItemDownloadPending) == 0
}

func creditPermanent(result string) bool {
	code, _ := strconv.Atoi(strings.TrimPrefix(result, "failed:"))
	switch code {
	case 9, 15, 17, 24, 26, 41:
		return true
	}
	return false
}
func creditRetry(i *store.CreditItem, now time.Time, why string) {
	i.Attempts++
	delay := min(30*time.Minute, 5*time.Second*time.Duration(1<<min(i.Attempts-1, 9)))
	i.NextAttempt = now.Add(delay).Unix()
	i.Result = fmt.Sprintf("waiting to retry: %s", why)
}

// CreditWait is a scheduler/readiness wait, not a failed subscription attempt.
// Recheck soon without growing the durable exponential retry counter.
type CreditWait string

func (w CreditWait) Error() string { return string(w) }
