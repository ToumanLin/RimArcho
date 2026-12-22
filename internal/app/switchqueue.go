package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The Steam switch queue (11 §1): SteamCMD copies the player asked to turn into Steam
// subscriptions without a second download. Steam takes files over only when they and their
// installation record are there before it starts, and only when somebody subscribes soon
// after. So the queue checks and copies the files while Steam runs, puts them in place once
// Steam has exited by itself, and subscribes at Steam's next start. RimArcho never exits,
// starts or restarts Steam.
//
// The queue is one JSON value in the database, so each change is one transaction. A state is
// written before the step it announces: whatever stops RimArcho, the next pass finds which
// step was under way and finishes or undoes it (switchplace.go).

const switchQueueKey = "steam:switch-queue"

// The states of a queued copy, in order.
const (
	SwitchQueued      = "queued"      // to be checked and copied to the staging folder
	SwitchStaged      = "staged"      // checked, waiting in the staging folder for Steam to exit
	SwitchPlacing     = "placing"     // moving between the staging and the Workshop folder
	SwitchPlaced      = "placed"      // in the Workshop folder, with its installation record
	SwitchSubscribing = "subscribing" // the one request was handed to Steam, not confirmed yet
	SwitchSubscribed  = "subscribed"  // Steam says subscribed; it is still installing
	SwitchDone        = "done"        // subscribed and installed; the credit worker replaces the copy
	SwitchLeft        = "left"        // out of the queue; Reason says why, the copy is kept
)

// SwitchItem is one copy in the queue.
type SwitchItem struct {
	WorkshopID string `json:"workshopID"`
	InstanceID string `json:"instanceID"`
	Name       string `json:"name"`
	State      string `json:"state"`
	Reason     string `json:"reason,omitempty"`
	Manifest   string `json:"manifest,omitempty"` // the verified revision
	Updated    int64  `json:"updated,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Stamp      string `json:"stamp,omitempty"` // switchStamp of the prepared copy
	// Cached: Steam already had these files and their record; they are not RimArcho's to move.
	Cached      bool  `json:"cached,omitempty"`
	Attempts    int   `json:"attempts,omitempty"`
	NextAttempt int64 `json:"nextAttempt,omitempty"`
}

// Ended reports whether the queue has nothing more to do for the copy.
func (it SwitchItem) Ended() bool { return it.State == SwitchDone || it.State == SwitchLeft }

type switchQueue struct {
	Root    string       `json:"root,omitempty"` // the Workshop content folder it prepares
	Items   []SwitchItem `json:"items,omitempty"`
	Batches []int64      `json:"batches,omitempty"` // credit prompts this queue answers
	// Backup is the Workshop list as it was before RimArcho's records; Written is the hash of
	// the list with them, and Next that of the list about to be written.
	Backup  string `json:"backup,omitempty"`
	Written string `json:"written,omitempty"`
	Next    string `json:"next,omitempty"`
}

func (q *switchQueue) item(id string) *SwitchItem {
	for i := range q.Items {
		if q.Items[i].WorkshopID == id {
			return &q.Items[i]
		}
	}
	return nil
}

func (q *switchQueue) in(states ...string) []SwitchItem {
	var out []SwitchItem
	for _, it := range q.Items {
		if slices.Contains(states, it.State) {
			out = append(out, it)
		}
	}
	return out
}

func (q *switchQueue) live() bool {
	return slices.ContainsFunc(q.Items, func(it SwitchItem) bool { return !it.Ended() })
}

func parseSwitchQueue(raw string) (*switchQueue, error) {
	q := &switchQueue{}
	if raw == "" {
		return q, nil
	}
	if err := json.Unmarshal([]byte(raw), q); err != nil {
		return nil, fmt.Errorf("unreadable Steam switch queue: %w", err)
	}
	return q, nil
}

func (a *App) switchQueue() (*switchQueue, error) {
	return parseSwitchQueue(a.Store.Meta(switchQueueKey))
}

func (a *App) updateSwitchQueue(f func(*switchQueue) error) error {
	return a.Store.UpdateMeta(switchQueueKey, func(old string) (string, error) {
		q, err := parseSwitchQueue(old)
		if err != nil {
			return "", err
		}
		if err := f(q); err != nil {
			return "", err
		}
		if len(q.Items) == 0 {
			return "", nil
		}
		b, err := json.Marshal(q)
		return string(b), err
	})
}

// SwitchQueue is the queue's copies, the ones that ended included, until ClearSwitchQueue.
func (a *App) SwitchQueue() ([]SwitchItem, error) {
	q, err := a.switchQueue()
	if err != nil {
		return nil, err
	}
	return q.Items, nil
}

// switchLock keeps one process at a time on the queue's files.
func (a *App) switchLock() (func(), error) {
	return lockSourceLibraryFile(a.Store.Path+".switch.lock", true)
}

func (a *App) waitSwitchLock(ctx context.Context) (func(), error) {
	for {
		unlock, err := a.switchLock()
		if err == nil || !sourceLockBusy(err) {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// ErrSwitchWindows: Steam's exit can be told for certain only on Windows.
var ErrSwitchWindows = errors.New("exit Steam completely before seeding Workshop files (Windows only)")

// QueueSteamSwitch adds copies (refs) or the copies of credit prompts (batches) to the
// queue. It is the player's one confirmation: nothing is asked again.
func (a *App) QueueSteamSwitch(refs []string, batches []int64) error {
	if (len(refs) == 0) == (len(batches) == 0) {
		return errors.New("choose SteamCMD copies or a credit prompt for reuse")
	}
	if a.SwitchSetup == nil { // tests bring their own Steam and connector
		if runtime.GOOS != "windows" {
			return ErrSwitchWindows
		}
		if err := a.ConnectorIssue(); err != nil {
			return err
		}
	}
	items, err := a.switchItems(refs, batches)
	if err != nil {
		return err
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.WorkshopID
	}
	if err := a.checkSwitchPending(ids); err != nil {
		return err
	}
	root, err := a.switchRoot()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(scan.ACFPathFor(root))
	if err != nil {
		return err
	}
	if err := scan.CanSeed(raw); err != nil && !errors.Is(err, scan.ErrWorkshopPending) {
		return fmt.Errorf("Steam's Workshop list cannot take prepared files: %w", err)
	}
	return a.updateSwitchQueue(func(q *switchQueue) error {
		if !q.live() {
			*q = switchQueue{}
		}
		for _, it := range items {
			next := SwitchItem{WorkshopID: it.WorkshopID, InstanceID: it.InstanceID, Name: it.Name, State: SwitchQueued}
			switch old := q.item(it.WorkshopID); {
			case old == nil:
				q.Items = append(q.Items, next)
			case old.State == SwitchLeft:
				*old = next
			}
		}
		for _, b := range batches {
			if !slices.Contains(q.Batches, b) {
				q.Batches = append(q.Batches, b)
			}
		}
		return nil
	})
}

// switchRoot is the one registered Workshop content folder.
func (a *App) switchRoot() (string, error) {
	ix, err := a.Index()
	if err != nil {
		return "", err
	}
	ref := ""
	for _, s := range ix.Sources {
		if s.Kind == source.Workshop && s.Status == source.StatusOK {
			if ref != "" {
				return "", errors.New("expected one registered Workshop root")
			}
			ref = s.ID
		}
	}
	return a.recoverySource(ref)
}

// switchStage is the staging folder: on the Workshop folder's volume, so a prepared copy
// moves into place by a rename.
func (a *App) switchStage(root string) string {
	local := filepath.Join(a.LocalDir(), "steam-switch")
	same := a.SameVolume
	if same == nil {
		same = source.SameVolume
	}
	if same(root, a.LocalDir()) {
		return local
	}
	top := a.VolumeRoot
	if top == nil {
		top = volumeRoot
	}
	return filepath.Join(top(root), "RimArcho", "steam-switch")
}

// switchHolds says which credit prompts the queue is answering: they are not asked again
// while it works.
func (a *App) switchHolds() (map[int64]bool, error) {
	q, err := a.switchQueue()
	if err != nil {
		return nil, err
	}
	held := map[int64]bool{}
	if q.live() {
		for _, b := range q.Batches {
			held[b] = true
		}
	}
	return held, nil
}

// switchSource is the live, unlinked SteamCMD folder a queued copy still has; "" when it is
// gone, moved to another source or no longer the only one.
func (a *App) switchSource(it SwitchItem) (string, error) {
	ix, err := a.Index()
	if err != nil {
		return "", err
	}
	dir := ""
	for _, m := range ix.Mods {
		if m.Kind != source.SteamCMD || m.Status != identity.Live || m.WorkshopID() != it.WorkshopID {
			continue
		}
		if dir != "" || m.ID != it.InstanceID || ix.ModIsLink(m) {
			return "", nil
		}
		dir = ix.ModDir(m)
	}
	if dir == "" || !filepath.IsAbs(dir) || source.IsLink(dir) || !dirExists(dir) {
		return "", nil
	}
	return dir, nil
}

// CancelSteamSwitch empties the queue. While Steam is closed, copies already in the Workshop
// folder and their records are taken out again; once Steam runs they are Steam's to clean up.
// Subscriptions and the SteamCMD copies stay, and an unanswered credit prompt may ask again.
func (a *App) CancelSteamSwitch(ctx context.Context) error {
	unlock, err := a.waitSwitchLock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	r := NewSwitchRunner(a)
	undoErr := r.withdraw(ctx)
	q, err := a.switchQueue()
	if err != nil {
		return err
	}
	r.dropStage(q, func(SwitchItem) bool { return true })
	return errors.Join(undoErr, a.updateSwitchQueue(func(q *switchQueue) error { q.Items = nil; return nil }))
}

// ClearSwitchQueue forgets a finished queue: its credit prompts are answered.
func (a *App) ClearSwitchQueue() error {
	q, err := a.switchQueue()
	if err != nil || q.live() {
		return err
	}
	if err := a.Store.AnsweredByQueue(q.Batches); err != nil {
		return err
	}
	return a.updateSwitchQueue(func(q *switchQueue) error {
		if !q.live() {
			q.Items = nil
		}
		return nil
	})
}

// SwitchNow gives up waiting for the copies not handed to Steam yet: the credit worker
// subscribes them like an accepted credit prompt, and Steam downloads them again.
func (a *App) SwitchNow(ctx context.Context) error {
	unlock, err := a.waitSwitchLock(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	r := NewSwitchRunner(a)
	if err := r.withdraw(ctx); err != nil {
		return err
	}
	q, err := a.switchQueue()
	if err != nil {
		return err
	}
	var items []store.CreditItem
	waits := func(it SwitchItem) bool { return it.State == SwitchQueued || it.State == SwitchStaged }
	for _, it := range q.Items {
		if waits(it) {
			items = append(items, store.CreditItem{WorkshopID: it.WorkshopID, InstanceID: it.InstanceID, Name: it.Name})
		}
	}
	// Before the queue lets go: a stop in between leaves both, and the next pass sees the
	// replacement and lets go then (letGo).
	if err := a.Store.QueueHandoffs(a.Now(), items); err != nil {
		return err
	}
	r.dropStage(q, waits)
	return a.updateSwitchQueue(func(q *switchQueue) error {
		for i := range q.Items {
			if waits(q.Items[i]) {
				q.Items[i].State = SwitchDone
			}
		}
		return nil
	})
}
