package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/oplog"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/subscribe"
)

const workshopMissing = "removed from the Workshop (the author deleted it or made it private)"

// WorkshopCalls observes one subscription operation, regardless of its internal batches.
type WorkshopCalls struct {
	Context context.Context
	Changed func([]TaskItem)
	// Wait: through the Steam client, follow each confirmed subscription's download until
	// Steam has installed it, then read the Workshop folder again (11 §2.2).
	Wait bool
	// AddTo: then enable what was installed in this plan, where the sort constraints put it
	// (07 §2.1); Add limits that to these Workshop IDs; with Collection, a collection the
	// plan follows, its order places them instead (07 §7.6).
	AddTo, Collection string
	Add               []string
}

type workshopDetail struct {
	ID     string      `json:"publishedfileid"`
	Result int         `json:"result"`
	AppID  int         `json:"consumer_app_id"`
	Title  string      `json:"title"`
	Size   json.Number `json:"file_size"`
}

// A failed request supplies no classification. Missing entries are also unknown.
func (a *App) preflightWorkshop(ctx context.Context, ids []string) map[string]workshopDetail {
	details := map[string]workshopDetail{}
	endpoint := a.SteamAPI
	if endpoint == "" {
		endpoint = SteamAPI
	}
	for start := 0; start < len(ids) && ctx.Err() == nil; start += 100 {
		part := ids[start:min(start+100, len(ids))]
		form := url.Values{"itemcount": {strconv.Itoa(len(part))}}
		for i, id := range part {
			form.Set(fmt.Sprintf("publishedfileids[%d]", i), id)
		}
		chunk, cancel := context.WithTimeout(ctx, 3*time.Second)
		req, err := http.NewRequestWithContext(chunk, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			cancel()
			break
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", UserAgent)
		resp, err := a.steamDo(req) // a cooldown leaves the items unknown, like a failure
		if err != nil {
			cancel()
			break
		}
		var body struct {
			Response struct {
				Details []workshopDetail `json:"publishedfiledetails"`
			} `json:"response"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&body)
		resp.Body.Close()
		cancel()
		if resp.StatusCode != http.StatusOK || err != nil {
			break
		}
		for _, d := range body.Response.Details {
			if slices.Contains(part, d.ID) {
				details[d.ID] = d
			}
		}
	}
	return details
}

type workshopTransfer struct {
	ctx     context.Context
	wait    bool // WorkshopCalls.Wait
	items   []TaskItem
	changed func([]TaskItem)
	// confirmed is told when SteamCMD's output confirms an item and moves on to the next
	// one (a success line can still be followed by an error for the same item), or when
	// its batch ends; downloadWorkshopGroup finishes the item then.
	confirmed func(id string)
	okPending string // the item whose success line came last, not yet passed on
	// landed is where each success line said its item went (Workshop ID → folder).
	landed map[string]string
	// settled receives each item downloadWorkshopGroup has finished, success or not.
	settled func(SubscribeItem)
	// untyped: the last signed-in run in SteamCMD's own window was refused before a password
	// can have been typed (steamRefusedUntyped, set by runWorkshopSteamCMD).
	untyped bool
	// status is SteamCMD's progress for the running item (workshopprogress.go); step is told
	// each change of it with the item (an update's task, whose items are its own); now stands
	// in for the clock in tests.
	status steamCMDStatus
	step   func(id string, it TaskItem)
	now    func() time.Time
	// rec records the SteamCMD run under way (steamcmdrecord.go), set by runWorkshopBatches
	rec *steamCMDRecorder
}

func workshopObserver(transfers []*workshopTransfer) *workshopTransfer {
	if len(transfers) > 0 && transfers[0] != nil {
		return transfers[0]
	}
	return &workshopTransfer{ctx: context.Background()}
}

func (w *workshopTransfer) publish() {
	if w != nil && w.changed != nil {
		w.changed(slices.Clone(w.items))
	}
}

func (w *workshopTransfer) line(line string) {
	if w == nil {
		return
	}
	id, state, kind := "", ItemRun, ""
	if m := workshopSuccess.FindStringSubmatch(line); m != nil {
		id, state = m[1], ItemOK
		w.land(id, m[2])
	} else if m := workshopFailure.FindStringSubmatch(line); m != nil {
		id, state, kind = m[1], ItemFail, workshopErrorKind(strings.ToLower(m[0]))
	} else if m := workshopCurrent.FindStringSubmatch(line); m != nil {
		id = m[1]
	}
	if id == "" {
		return
	}
	if state == ItemRun {
		for i := range w.items {
			if w.items[i].State == ItemRun {
				w.items[i].State, w.items[i].Step = ItemWait, ""
			}
		}
		w.nextItem(line)
	}
	for i := range w.items {
		it := &w.items[i]
		if it.Ref != "ws:"+id {
			continue
		}
		it.State = state
		it.FailureKind, it.Permanent = kind, workshopPermanent(kind)
		if state == ItemFail {
			it.Why = (workshopOutcome{kind: kind}).why()
		}
		if state == ItemOK {
			it.Why, it.Got = "", it.Size
		}
		if state != ItemRun {
			it.Step = ""
			for j := i + 1; j < len(w.items); j++ {
				if w.items[j].State == ItemWait {
					w.items[j].State = ItemRun
					w.nextItem(line)
					break
				}
			}
		}
		break
	}
	w.applyStatus(true)
	switch {
	case state == ItemOK:
		w.passOn(id)
		w.okPending = id
	case state == ItemFail && w.okPending == id:
		w.okPending = ""
	case state == ItemRun:
		w.passOn(id)
	}
}

// passOn confirms the item whose success line came last unless it is next (the same item
// again); its output is complete once SteamCMD reports another one.
// land records where SteamCMD said it put item id; "" (a line naming no folder) records
// nothing.
func (w *workshopTransfer) land(id, folder string) {
	if folder == "" {
		return
	}
	if w.landed == nil {
		w.landed = map[string]string{}
	}
	w.landed[id] = folder
}

func (w *workshopTransfer) passOn(next string) {
	if id := w.okPending; id != "" && id != next {
		w.okPending = ""
		if w.confirmed != nil {
			w.confirmed(id)
		}
	}
}

func (w *workshopTransfer) outcome(id string, outcome workshopOutcome) {
	for i := range w.items {
		it := &w.items[i]
		if it.Ref != "ws:"+id {
			continue
		}
		it.State, it.Why, it.Step = ItemFail, outcome.why(), ""
		if outcome.confirmed {
			it.State, it.Why, it.Got = ItemOK, "", it.Size
		}
		it.FailureKind, it.Permanent = outcome.kind, workshopPermanent(outcome.kind)
		break
	}
	w.publish()
}

func workshopPermanent(kind string) bool {
	return kind == "missing" || kind == "permission" || kind == "ownership" || kind == "disk" || kind == "account"
}

// A broken pipe releases both lanes for fallback. Cancellation also
// stops earlier retries and later batches, never a settled installation.
func (w *workshopTransfer) releaseConnectorBatch(batch, all []string, done map[string]workshopOutcome) {
	if w.ctx.Err() != nil && len(all) > 0 {
		batch = all
	}
	var unfinished []string
	for _, id := range batch {
		if _, settled := done[id]; !settled {
			unfinished = append(unfinished, id)
		}
	}
	w.again(unfinished)
}

// again ends an attempt, not the item. Keep its weight but never carry bytes
// or a stall timestamp into another provider or a signed-in retry (11 §3).
func (w *workshopTransfer) again(ids []string) {
	if len(ids) == 0 {
		return
	}
	state, why := ItemWait, ""
	if w.ctx.Err() != nil {
		state, why = ItemSkip, "cancelled"
	}
	changed := false
	for i := range w.items {
		it := &w.items[i]
		id := strings.TrimPrefix(it.Ref, "ws:")
		if !slices.Contains(ids, id) || (it.State == state && it.Step == "" && it.Got == 0 && it.Moved == 0) {
			continue
		}
		active := it.State == ItemRun
		it.State, it.Why, it.FailureKind, it.Permanent = state, why, "", false
		it.Step, it.Got, it.Moved = "", 0, 0
		if active && w.step != nil {
			w.step(id, *it)
		}
		changed = true
	}
	if changed {
		w.publish()
	}
}

// SubscribeWorkshop prechecks both download routes and reports titles and live results.
// The observer receives provisional output; the returned operation uses final parsing.
func (a *App) SubscribeWorkshop(inputs []string, forceSteamCMD, dryRun bool, calls ...WorkshopCalls) (result *SubscribeOp, subscribeErr error) {
	ids, err := workshopIDs(inputs)
	if err != nil {
		return nil, err
	}
	if _, err = a.Env(); err != nil {
		return nil, err
	}
	if dryRun {
		return a.subscribeWorkshop(ids, forceSteamCMD, true, nil)
	}
	// One operation-log row per subscribe, however it ends (13 §1.3).
	h := a.subscribeLog(oplog.SubscriptionAdd, ids)
	defer func() { a.endSubscribe(h, oplog.SubscriptionAdd, result, subscribeErr) }()
	w := &workshopTransfer{ctx: context.Background()}
	var c WorkshopCalls
	if len(calls) > 0 {
		c = calls[0]
		w.changed, w.wait = c.Changed, c.Wait || c.AddTo != ""
		if calls[0].Context != nil {
			w.ctx = calls[0].Context
		}
	}
	details := a.preflightWorkshop(w.ctx, ids)
	op := &SubscribeOp{Action: "workshop"}
	var valid []string
	for _, id := range ids {
		it := SubscribeItem{Name: "Workshop " + id, Record: &subscribe.Record{WorkshopID: id}}
		ti := TaskItem{Ref: "ws:" + id, Name: it.Name, State: ItemWait}
		if d, ok := details[id]; ok {
			if strings.TrimSpace(d.Title) != "" {
				it.Name, ti.Name = d.Title, d.Title
			}
			ti.Size, _ = d.Size.Int64()
			if d.Result != 1 || d.AppID != 294100 {
				it.Result, it.FailureKind, it.Permanent = "failed: "+workshopMissing, "missing", true
				ti.State, ti.Why, ti.FailureKind, ti.Permanent = ItemFail, workshopMissing, "missing", true
			}
		}
		if !it.Permanent {
			valid = append(valid, id)
		}
		op.Items, w.items = append(op.Items, it), append(w.items, ti)
	}
	w.publish()
	var run *SubscribeOp
	if len(valid) > 0 && w.ctx.Err() == nil {
		run, err = a.subscribeWorkshop(valid, forceSteamCMD, false, w)
	}
	if w.ctx.Err() != nil {
		err = errors.Join(err, w.ctx.Err())
	}
	byID := map[string]SubscribeItem{}
	if run != nil {
		op.Notes = run.Notes
		for _, it := range run.Items {
			byID[it.Record.WorkshopID] = it
		}
	}
	var failures []error
	for i, id := range ids {
		it := &op.Items[i]
		name := it.Name
		if got, ok := byID[id]; ok {
			*it = got
			it.Name = name
		}
		ti := &w.items[i]
		ti.Step, ti.Moved = "", 0
		switch {
		case it.Result == "ok" || managedWorkshopDownload(it.Result):
			ti.State, ti.Why, ti.Got = ItemOK, "", ti.Size
		case w.ctx.Err() != nil && !it.Permanent:
			// stopped before it went: not done, not failed (13 §1.3)
			it.Result, it.FailureKind = cancelledResult, ""
			ti.State, ti.Why, ti.Got = ItemSkip, "cancelled", 0
		default:
			if it.Result == "" {
				it.Result = "failed: download was not confirmed"
				if err != nil {
					it.Result = "failed: " + itemFailure(err)
				}
			}
			ti.State, ti.Why = ItemFail, strings.TrimPrefix(it.Result, "failed: ")
			failures = append(failures, fmt.Errorf("Workshop %s: %s; %s", id, ti.Why, workshopURL(id)))
		}
		ti.FailureKind, ti.Permanent = it.FailureKind, it.Permanent
	}
	w.publish()
	if c.AddTo != "" && w.ctx.Err() == nil {
		var got []string
		for i, id := range ids {
			if w.items[i].State == ItemOK {
				got = append(got, id)
			}
		}
		if addErr := a.addSubscribed(op, c, got); addErr != nil {
			failures = append(failures, addErr)
		}
	}
	if len(failures) > 0 {
		return op, errors.Join(append(failures, w.ctx.Err())...)
	}
	return op, err
}

// SetWorkshopProgress keeps one monotonic progress bar across batches and retries.
func (t *Task) SetWorkshopProgress(items []TaskItem) {
	// A continuation reports only its remaining IDs; retain earlier outcomes and
	// weights so it is still the same operation in the task page.
	if len(t.Items) > len(items) {
		merged := slices.Clone(t.Items)
		for _, next := range items {
			for i := range merged {
				if merged[i].Ref == next.Ref {
					merged[i] = next
					break
				}
			}
		}
		items = merged
	}
	previousDone := t.Done
	t.Items, t.Total, t.Done, t.Phase = slices.Clone(items), len(items), 0, ""
	var known, count float64
	for _, it := range items {
		if it.Size > 0 {
			known += float64(it.Size)
			count++
		}
	}
	unit := 1.0
	if count > 0 {
		unit = known / count
	}
	var done, total float64
	for _, it := range items {
		weight := unit
		if it.Size > 0 {
			weight = float64(it.Size)
		}
		total += weight
		// A transient failure may still be retried. Counting it as complete here
		// would jump the entire bar to 99% before the retry has downloaded it.
		if it.State == ItemOK || it.State == ItemFail && it.Permanent {
			t.Done++
			done += weight
		}
		if it.State == ItemRun {
			t.Phase = it.Name
			// the Steam client's bytes, or SteamCMD's written for the item (TaskItem.Step)
			if (it.Steam || it.Step != "") && it.Size > 0 {
				done += weight * min(float64(it.Got)/float64(it.Size), 0.99)
			}
		}
	}
	steam := false
	for _, it := range items {
		steam = steam || it.Steam && it.State == ItemRun
	}
	if steam {
		t.Phase = fmt.Sprintf("Steam is downloading %d of %d", min(t.Done+1, t.Total), t.Total)
	}
	if total > 0 {
		t.Frac = max(t.Frac, done/total)
	}
	t.Done = max(t.Done, previousDone)
}
