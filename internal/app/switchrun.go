package app

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Why a copy left the Steam switch queue, in the interface's strings.
const (
	SwitchNotCurrent  = "Its files differ from the current Workshop version. Update the copy, then switch it again."
	SwitchUnlisted    = "The Workshop no longer offers this Mod to everyone"
	SwitchFolderTaken = "Steam's Workshop folder already has files for this Mod"
	SwitchGone        = "The SteamCMD copy is gone or no longer the only one"
	SwitchNoSpace     = "Not enough free space on the drive to prepare a copy"
	SwitchUnsubbed    = "Unsubscribed in Steam meanwhile"
)

// What the queue does or waits for (SwitchStatus.Phase).
const (
	SwitchPhaseCheck     = "check"     // copying and verifying
	SwitchPhaseExit      = "exit"      // ready: until Steam exits
	SwitchPhaseUpdates   = "updates"   // Steam had Workshop work left at its exit: until the next one
	SwitchPhaseGame      = "game"      // until the game exits
	SwitchPhaseStart     = "start"     // files in place: until Steam starts
	SwitchPhaseSubscribe = "subscribe" // Steam runs: subscribing
	SwitchPhaseInstall   = "install"   // subscribed: Steam is installing
	SwitchPhaseRetry     = "retry"     // Steam's servers did not answer: tried again later
)

// SwitchStatus is the queue after a pass: Next is when to look again (0: it is finished).
type SwitchStatus struct {
	Phase string
	Items []SwitchItem
	Next  time.Duration
	// Handed: copies went to the credit worker in this pass.
	Handed bool
}

const (
	switchWatch  = 2 * time.Second  // Steam runs, everything is ready: has it exited?
	switchReady  = time.Second      // files are in place: has Steam started, does it answer?
	switchSlow   = 5 * time.Second  // Steam has shown its sign-in window for a while
	switchSettle = 3 * time.Second  // Steam restarts itself for an update: gone means gone this long
	switchInst   = 30 * time.Second // between two questions about an item Steam installs
)

// SwitchVerified is what checking a copy against a Workshop revision found.
type SwitchVerified struct {
	Manifest uint64
	Damaged  int64
	Files    int
	Bytes    int64
}

// SwitchRunner works the Steam switch queue, one short pass at a time; it keeps what it saw
// of Steam between passes. The function fields are replaced in tests.
type SwitchRunner struct {
	a *App
	// Offline says for certain that no Steam client process is left.
	Offline func() bool
	// Remote gives the current public revision of each item; one it leaves out is not offered.
	Remote func(ctx context.Context, ids []string) (map[string]scan.ACFItem, error)
	Verify func(ctx context.Context, dir, id string, manifest uint64) (SwitchVerified, error)
	Rename func(from, to string) error
	// Hold is true while a launch is under way: a Steam worker then looks like the game.
	Hold func() bool
	// Step is told each step taken, so tests can stop there.
	Step func(name string)

	offlineSince time.Time
	onlineSince  time.Time
	missing      map[string]time.Time // when Steam first said it has no files of a placed copy
	blocked      bool                 // this exit of Steam cannot take files
	asked        time.Time            // when Steam was last asked about items it installs
	lastErr      error
	acfAt        fileStamp
	handed       bool
}

// NewSwitchRunner is a runner with the real Steam, connector and file calls.
func NewSwitchRunner(a *App) *SwitchRunner {
	r := &SwitchRunner{a: a, Offline: steamRecoveryOffline, Rename: os.Rename, missing: map[string]time.Time{}}
	if a.SwitchSetup != nil {
		a.SwitchSetup(r)
	}
	if r.Remote == nil {
		r.Remote = r.connectorRemote
	}
	if r.Verify == nil {
		r.Verify = r.connectorVerify
	}
	return r
}

func (r *SwitchRunner) offline() bool                { return !r.a.steamRunning() && r.Offline() }
func (r *SwitchRunner) rename(from, to string) error { return r.Rename(from, to) }
func (r *SwitchRunner) step(name string) {
	if r.Step != nil {
		r.Step(name)
	}
}

// connectorStage gives f the connector and a temporary folder beside it.
func (r *SwitchRunner) connectorStage(ctx context.Context, f func(exe, stage string) error) error {
	exe, err := r.a.connectorExe(ctx)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(exe), ".archo-tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	return f(exe, stage)
}

func (r *SwitchRunner) connectorRemote(ctx context.Context, ids []string) (map[string]scan.ACFItem, error) {
	var out workshopSnapshot
	err := r.connectorStage(ctx, func(exe, stage string) (err error) {
		if out, err = seedRemote(ctx, exe, stage, ids); err == nil || len(ids) == 1 {
			return err
		}
		// One item the Workshop no longer offers may refuse the whole request.
		out = workshopSnapshot{}
		for _, id := range ids {
			one, e := seedRemote(ctx, exe, stage, []string{id})
			if e == nil {
				maps.Copy(out, one)
			}
		}
		if len(out) == 0 {
			return err
		}
		return nil
	})
	return out, err
}

func (r *SwitchRunner) connectorVerify(ctx context.Context, dir, id string, pin uint64) (v SwitchVerified, err error) {
	err = r.connectorStage(ctx, func(exe, stage string) error {
		rec, err := verifyPinned(ctx, exe, stage, dir, id, pin, true)
		v = SwitchVerified{Manifest: rec.report.Manifest, Damaged: rec.report.Damaged, Files: rec.report.Files, Bytes: rec.report.Bytes}
		return err
	})
	return v, err
}

// Pass takes the queue as far as it goes now. progress hears of longer work under way.
func (r *SwitchRunner) Pass(ctx context.Context, progress func(SwitchStatus)) (SwitchStatus, error) {
	a := r.a
	if progress == nil {
		progress = func(SwitchStatus) {}
	}
	unlock, err := a.switchLock()
	if err != nil {
		if sourceLockBusy(err) {
			return r.status(SwitchPhaseExit, switchWatch) // another window works on it
		}
		return SwitchStatus{}, err
	}
	defer unlock()
	r.handed = false
	q, err := a.switchQueue()
	if err != nil {
		return SwitchStatus{}, err
	}
	if !q.live() {
		return r.status("", 0)
	}
	root, err := a.switchRoot()
	if err != nil {
		r.lastErr = err
		return r.status(SwitchPhaseRetry, switchInst)
	}
	if err := r.settleRoot(q, root); err != nil {
		return SwitchStatus{}, err
	}
	if err := r.letGo(q); err != nil {
		return SwitchStatus{}, err
	}
	if err := r.settlePlacing(root); err != nil {
		r.lastErr = err
		return r.status(SwitchPhaseRetry, switchInst)
	}
	now := a.Now()
	switch {
	case a.steamRunning():
		if r.onlineSince.IsZero() {
			r.onlineSince = now
		}
		r.offlineSince, r.blocked = time.Time{}, false
		return r.online(ctx, root, progress)
	case r.Offline():
		if r.offlineSince.IsZero() {
			r.offlineSince, r.onlineSince = now, time.Time{}
			clear(r.missing)
		}
		if now.Sub(r.offlineSince) < switchSettle {
			return r.status(SwitchPhaseExit, switchReady)
		}
		return r.closed(ctx, root, progress)
	}
	return r.status(SwitchPhaseExit, switchWatch) // cannot tell: treat Steam as running
}

func (r *SwitchRunner) status(phase string, next time.Duration) (SwitchStatus, error) {
	items, err := r.a.SwitchQueue()
	if next > 0 && !slices.ContainsFunc(items, func(it SwitchItem) bool { return !it.Ended() }) {
		phase, next = "", 0
	}
	return SwitchStatus{Phase: phase, Items: items, Next: next, Handed: r.handed}, err
}

// settleRoot follows the Workshop folder: copies prepared for another one start over.
func (r *SwitchRunner) settleRoot(q *switchQueue, root string) error {
	if q.Root == root {
		return nil
	}
	if q.Root != "" {
		r.dropStage(q, func(SwitchItem) bool { return true })
	}
	return r.a.updateSwitchQueue(func(q *switchQueue) error {
		old := q.Root
		q.Root, q.Backup, q.Written, q.Next = root, "", "", ""
		for i := range q.Items {
			if it := &q.Items[i]; old != "" && slices.Contains([]string{SwitchStaged, SwitchPlacing, SwitchPlaced}, it.State) {
				it.State, it.Cached = SwitchQueued, false
			}
		}
		return nil
	})
}

// closed is a pass while Steam is closed.
func (r *SwitchRunner) closed(ctx context.Context, root string, progress func(SwitchStatus)) (SwitchStatus, error) {
	a := r.a
	acf := scan.ReadACF(root)
	if acf == nil {
		return r.status(SwitchPhaseExit, switchWatch)
	}
	if err := r.reconcile(root, acf); err != nil {
		return SwitchStatus{}, err
	}
	if g, err := a.RunningGame(); err != nil || g != nil {
		return r.status(SwitchPhaseGame, switchWatch)
	}
	q, err := a.switchQueue()
	if err != nil {
		return SwitchStatus{}, err
	}
	if staged := q.in(SwitchStaged); len(staged) > 0 && !r.blocked {
		if err := r.recheck(ctx, staged); err != nil {
			return SwitchStatus{}, err
		}
		if err := r.place(ctx, root); errors.Is(err, errSwitchBlocked) {
			g, gameErr := a.RunningGame()
			r.lastErr, r.blocked = err, r.offline() && g == nil && gameErr == nil
		} else if err != nil {
			return SwitchStatus{}, err
		}
	} else if worked, err := r.prepareNext(ctx, root, progress); err != nil {
		return SwitchStatus{}, err
	} else if worked {
		return r.status(SwitchPhaseCheck, time.Millisecond)
	}
	if q, err = a.switchQueue(); err != nil {
		return SwitchStatus{}, err
	}
	switch {
	case len(q.in(SwitchPlaced, SwitchSubscribed)) > 0:
		return r.status(SwitchPhaseStart, switchReady)
	case r.blocked:
		return r.status(SwitchPhaseUpdates, switchReady)
	case len(q.in(SwitchQueued)) > 0:
		return r.status(SwitchPhaseRetry, switchReady)
	}
	return r.status(SwitchPhaseExit, switchReady)
}

// reconcile compares the queue with the list Steam left at its exit. A placed copy Steam
// no longer lists was cleaned up in a start nobody used: it is queued again, quietly. So is
// a request Steam does not list; whether it arrived shows at the next start, before asking.
func (r *SwitchRunner) reconcile(root string, acf *scan.ACF) error {
	q, err := r.a.switchQueue()
	if err != nil {
		return err
	}
	for _, it := range q.in(SwitchPlaced, SwitchSubscribing) {
		rec := acf.Items[it.WorkshopID]
		listed := rec != nil && rec.Installed && !pathGone(filepath.Join(root, it.WorkshopID))
		var err error
		switch {
		case rec != nil && rec.Subscribed && acf.HasDetails:
			err = r.setState(it, SwitchSubscribed)
		case listed && it.State == SwitchPlaced:
		case listed:
			err = r.setState(it, SwitchPlaced)
		default:
			err = r.missed(root, it)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *SwitchRunner) setState(it SwitchItem, state string) error {
	return r.setItem(it.WorkshopID, it.State, func(x *SwitchItem) { x.State = state })
}

// missed returns a copy to the queue after a start of Steam nobody used.
func (r *SwitchRunner) missed(root string, it SwitchItem) error {
	staged := false
	if !it.Cached {
		var err error
		if staged, err = r.takeBack(root, it); err != nil {
			return r.later(context.Background(), it, err) // Steam may be deleting the files now
		}
	}
	return r.requeue(it, staged)
}

// recheck asks for the current revisions once more before the files go in: one that changed
// while the copy waited leaves the queue. Without an answer the checked copy still goes in,
// and Steam updates it like any subscribed Mod.
func (r *SwitchRunner) recheck(ctx context.Context, items []SwitchItem) error {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.WorkshopID
	}
	ask, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	now, err := r.Remote(ask, ids)
	if err != nil {
		return ctx.Err()
	}
	for _, it := range items {
		if rev, ok := now[it.WorkshopID]; ok && rev.Manifest != it.Manifest {
			if err := r.leave(it, SwitchNotCurrent); err != nil {
				return err
			}
			q, err := r.a.switchQueue()
			if err != nil {
				return err
			}
			r.dropStage(q, func(x SwitchItem) bool { return x.WorkshopID == it.WorkshopID })
		}
	}
	return nil
}

// prepareNext stages the first queued copy that is due. It stops when Steam starts or exits,
// so copies that are ready do not wait behind a long one.
func (r *SwitchRunner) prepareNext(ctx context.Context, root string, progress func(SwitchStatus)) (bool, error) {
	a := r.a
	q, err := a.switchQueue()
	if err != nil {
		return false, err
	}
	var next *SwitchItem
	for _, it := range q.in(SwitchQueued) {
		if it.NextAttempt <= a.Now().Unix() {
			next = &it
			break
		}
	}
	if next == nil {
		return false, nil
	}
	if st, err := r.status(SwitchPhaseCheck, switchWatch); err == nil {
		progress(st)
	}
	work, cancel := context.WithCancel(ctx)
	defer cancel()
	running, stopped := a.steamRunning(), make(chan struct{})
	go func() {
		defer close(stopped)
		for work.Err() == nil {
			select {
			case <-work.Done():
				return
			case <-time.After(switchReady):
			}
			if a.steamRunning() != running {
				cancel()
			}
		}
	}()
	defer func() { cancel(); <-stopped }()
	revs, err := r.Remote(work, []string{next.WorkshopID})
	if err == nil {
		if rev, ok := revs[next.WorkshopID]; ok {
			err = r.prepare(work, root, *next, rev)
		} else {
			err = r.leave(*next, SwitchUnlisted)
		}
	} else {
		err = r.later(work, *next, err)
	}
	if work.Err() != nil && ctx.Err() == nil {
		return true, nil // Steam started or exited: this copy is prepared again later
	}
	return true, err
}

// online is a pass while Steam runs.
func (r *SwitchRunner) online(ctx context.Context, root string, progress func(SwitchStatus)) (SwitchStatus, error) {
	a := r.a
	if err := r.readList(root); err != nil {
		return SwitchStatus{}, err
	}
	q, err := a.switchQueue()
	if err != nil {
		return SwitchStatus{}, err
	}
	if len(q.in(SwitchPlaced, SwitchSubscribing)) > 0 {
		if g, err := a.RunningGame(); err != nil || g != nil || r.Hold != nil && r.Hold() {
			return r.status(SwitchPhaseGame, switchReady)
		}
		if st, err := r.status(SwitchPhaseSubscribe, switchReady); err == nil {
			progress(st)
		}
		wait, err := r.claim(ctx, root)
		if err != nil {
			return SwitchStatus{}, err
		}
		if q, err = a.switchQueue(); err != nil {
			return SwitchStatus{}, err
		}
		if len(q.in(SwitchPlaced, SwitchSubscribing)) > 0 {
			return r.status(SwitchPhaseSubscribe, wait)
		}
	}
	if err := r.installed(ctx, root); err != nil {
		return SwitchStatus{}, err
	}
	if worked, err := r.prepareNext(ctx, root, progress); err != nil {
		return SwitchStatus{}, err
	} else if worked {
		return r.status(SwitchPhaseCheck, time.Millisecond)
	}
	if q, err = a.switchQueue(); err != nil {
		return SwitchStatus{}, err
	}
	switch {
	case len(q.in(SwitchStaged)) > 0:
		return r.status(SwitchPhaseExit, switchWatch)
	case len(q.in(SwitchQueued)) > 0:
		return r.status(SwitchPhaseRetry, switchWatch)
	}
	return r.status(SwitchPhaseInstall, switchWatch)
}

// readList looks at Steam's list when it changed: a waiting copy the player subscribed or
// Steam already has files for needs no preparation.
func (r *SwitchRunner) readList(root string) error {
	at := stampOf(scan.ACFPathFor(root))
	if at == r.acfAt {
		return nil
	}
	acf := scan.ReadACF(root)
	if acf == nil {
		return nil
	}
	r.acfAt = at
	q, err := r.a.switchQueue()
	if err != nil {
		return err
	}
	for _, it := range q.in(SwitchQueued, SwitchStaged) {
		if _, err := r.knownToSteam(it, acf); err != nil {
			return err
		}
	}
	return nil
}

// knownToSteam moves a waiting copy on when Steam's list already names it.
func (r *SwitchRunner) knownToSteam(it SwitchItem, acf *scan.ACF) (bool, error) {
	rec := acf.Items[it.WorkshopID]
	switch {
	case rec == nil:
		return false, nil
	case rec.Subscribed && acf.HasDetails:
		return true, r.setState(it, SwitchSubscribed)
	case rec.Installed:
		return true, r.setItem(it.WorkshopID, it.State, func(x *SwitchItem) { x.State, x.Cached = SwitchPlaced, true })
	}
	return false, nil
}

// claim subscribes the placed copies as soon as Steam answers. Each request is sent once:
// "subscribing" is saved before it, and only Steam's own "not subscribed" in a later run of
// the client can lead to another.
func (r *SwitchRunner) claim(ctx context.Context, root string) (time.Duration, error) {
	a := r.a
	wait := switchReady
	if a.Now().Sub(r.onlineSince) > 3*time.Minute {
		// Steam has been waiting at its sign-in window: look for the sign-in first
		if wait = switchSlow; a.SteamRunning == nil && runtime.GOOS == "windows" && env.SteamSignedInID() == 0 {
			return wait, nil
		}
	}
	unlock, err := a.lockHandoff(ctx)
	if err != nil {
		return wait, err
	}
	defer unlock()
	q, err := a.switchQueue()
	if err != nil {
		return wait, err
	}
	items := q.in(SwitchPlaced, SwitchSubscribing)
	states, err := a.seedCall(ctx, steamworks.State, switchIDs(items))
	if err != nil {
		return wait, ctx.Err() // not ready: ask again, for as long as it takes
	}
	var ask []SwitchItem
	for _, it := range items {
		ready, err := r.answered(root, it, states[it.WorkshopID])
		if err != nil {
			return wait, err
		}
		if ready && it.NextAttempt <= a.Now().Unix() {
			ask = append(ask, it)
		}
	}
	for part := range slices.Chunk(ask, 50) {
		if err := r.request(ctx, part); err != nil {
			return wait, err
		}
	}
	if len(ask) == 0 {
		return wait, nil
	}
	if states, err = a.seedCall(ctx, steamworks.State, switchIDs(ask)); err != nil {
		return wait, ctx.Err()
	}
	if q, err = a.switchQueue(); err != nil {
		return wait, err
	}
	for _, it := range q.in(SwitchSubscribing) {
		if st, ok := states[it.WorkshopID]; ok && st.State&steamworks.ItemSubscribed != 0 {
			if _, err := r.answered(root, it, st); err != nil {
				return wait, err
			}
		}
	}
	return wait, nil
}

func switchIDs(items []SwitchItem) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.WorkshopID
	}
	return ids
}

// answered acts on Steam's state of a placed copy; ask: it may be subscribed now.
func (r *SwitchRunner) answered(root string, it SwitchItem, st steamworks.Item) (ask bool, err error) {
	if st.Result != "" {
		return false, nil
	}
	switch {
	case creditInstalled(st.State):
		return false, r.handOver(it)
	case st.State&steamworks.ItemSubscribed != 0:
		return false, r.setState(it, SwitchSubscribed)
	case it.State == SwitchSubscribing:
		return false, nil // the request may still arrive: never a second one in this run of Steam
	case st.State == steamworks.ItemInstalled:
		return true, nil
	}
	// Steam does not have the files: cleaned up, or not read yet. Believe it the second time.
	since, seen := r.missing[it.WorkshopID]
	if !seen {
		r.missing[it.WorkshopID] = r.a.Now()
		return false, nil
	}
	if r.a.Now().Sub(since) < switchSettle {
		return false, nil
	}
	delete(r.missing, it.WorkshopID)
	if rec := scan.ReadACF(root); rec != nil && rec.Items[it.WorkshopID] != nil {
		return false, r.requeue(it, false) // still on disk's list: Steam takes its files away itself
	}
	return false, r.missed(root, it)
}

// request sends one subscription request for the copies and records the answers.
func (r *SwitchRunner) request(ctx context.Context, items []SwitchItem) error {
	a := r.a
	if g, err := a.RunningGame(); err != nil || g != nil {
		return err
	}
	for _, it := range items {
		if err := r.setState(it, SwitchSubscribing); err != nil {
			return err
		}
	}
	r.step("requesting")
	replies, err := a.seedCall(ctx, steamworks.Subscribe, switchIDs(items))
	r.step("requested")
	var unavailable *SteamUnavailable
	unsent := errors.As(err, &unavailable) && !unavailable.incomplete
	if err != nil && !unsent {
		return ctx.Err() // no receipt: Steam's state decides from here
	}
	for _, it := range items {
		it.State = SwitchSubscribing
		result := replies[it.WorkshopID].Result
		code, refused := strings.CutPrefix(result, "failed:")
		n, _ := strconv.Atoi(code)
		var err error
		switch {
		case unsent:
			err = r.setState(it, SwitchPlaced)
		case refused && (creditPermanent(result) || it.Attempts >= 2):
			err = r.leave(it, WorkshopResultText(n))
		case refused && (n > 0 || result == "failed:no-call"):
			err = r.setItem(it.WorkshopID, SwitchSubscribing, func(x *SwitchItem) {
				x.State, x.NextAttempt = SwitchPlaced, a.Now().Add(switchSlow).Unix()
				x.Attempts++
			})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// installed looks after subscribed copies Steam still installs. The list on disk is free to
// read; the worker, which pauses Steam's downloads while it runs, only confirms the end.
func (r *SwitchRunner) installed(ctx context.Context, root string) error {
	a := r.a
	q, err := a.switchQueue()
	if err != nil {
		return err
	}
	items := q.in(SwitchSubscribed)
	if len(items) == 0 || a.Now().Sub(r.asked) < switchInst || r.Hold != nil && r.Hold() {
		return nil
	}
	acf := scan.ReadACF(root)
	if acf == nil || acf.NeedsDownload || acf.NeedsUpdate || a.steamWorkshopBusy() {
		return nil
	}
	if g, err := a.RunningGame(); err != nil || g != nil {
		return nil
	}
	r.asked = a.Now()
	states, err := a.seedCall(ctx, steamworks.State, switchIDs(items))
	if err != nil {
		return ctx.Err()
	}
	for _, it := range items {
		switch st := states[it.WorkshopID]; {
		case st.Result != "":
		case creditInstalled(st.State):
			err = r.handOver(it)
		case st.State&steamworks.ItemSubscribed == 0:
			err = r.leave(it, SwitchUnsubbed) // the player's word goes: no new request
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// handOver gives a copy Steam reports subscribed and installed to the credit worker, which
// replaces it in the lists and recycles it. It is recorded as subscribed: the worker never
// sends another request.
func (r *SwitchRunner) handOver(it SwitchItem) error {
	item := store.CreditItem{WorkshopID: it.WorkshopID, InstanceID: it.InstanceID, Name: it.Name}
	if _, err := r.a.Store.BeginHandoff(r.a.Now(), item, true); err != nil {
		return err // letGo ends it on the next pass if another transfer took it first
	}
	r.step("handed " + it.WorkshopID)
	return r.finish(it)
}

// letGo ends the copies another transfer has: a hand-over stopped before the queue heard of
// it, or the player's own switch of the same Mod.
func (r *SwitchRunner) letGo(q *switchQueue) error {
	pending, err := r.a.CreditPending()
	if err != nil {
		return err
	}
	for _, p := range pending {
		if it := q.item(p.WorkshopID); it != nil && !it.Ended() && !p.Terminal() {
			if err := r.finish(*it); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *SwitchRunner) finish(it SwitchItem) error {
	r.handed = true
	if err := r.setState(it, SwitchDone); err != nil {
		return err
	}
	q, err := r.a.switchQueue()
	if err == nil {
		r.dropStage(q, func(x SwitchItem) bool { return x.WorkshopID == it.WorkshopID })
	}
	return err
}

// gone ends a copy whose SteamCMD folder is no longer there: replaced already, or removed.
func (r *SwitchRunner) gone(it SwitchItem) error {
	peer, err := r.a.Store.CreditPeer(store.CreditItem{WorkshopID: it.WorkshopID, InstanceID: it.InstanceID})
	if err != nil {
		return err
	}
	if peer != nil && peer.InstanceID == it.InstanceID && peer.State == "done" {
		return r.finish(it)
	}
	return r.leave(it, SwitchGone)
}

// Closing is the last pass, when RimArcho closes (withdraw says why).
func (r *SwitchRunner) Closing(ctx context.Context) error {
	unlock, err := r.a.waitSwitchLock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	return r.withdraw(ctx)
}

// Why is the last reason a step has to be tried again, for the task's details.
func (r *SwitchRunner) Why() string {
	if r.lastErr == nil {
		return ""
	}
	return r.lastErr.Error()
}
