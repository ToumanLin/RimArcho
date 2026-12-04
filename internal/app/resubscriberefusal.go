package app

import (
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// When Steam will not give a resubscribed item back (11 §2.3, 16 §2.9): the unsubscribe went
// through, then SubscribeItem answered a refusal (result 15 access denied, 9 removed, and
// the account's privileges 24, 26, 41). The reason is the result in words, with where the
// old copy went; the item leaves the "cut short" record (resubscribePendingKey), whose
// "subscribe again" cannot succeed, for the refused record, which Can it run shows as what
// happened. An item whose last download Steam's own log denied is not unsubscribed at all.

const (
	resubscribeRefusedKey = "workshop:resubscribe-refused"

	// resubscribeDeniedWindow: how far back Steam's Workshop log is read for a denied download
	// before a resubscribe (the latest answer for the item counts).
	resubscribeDeniedWindow = 30 * 24 * time.Hour

	// refusedKept: how long Can it run shows a refusal the player has not dismissed.
	refusedKept = 30 * 24 * time.Hour

	refusedHead     = "Steam refused to subscribe again"
	notAgainHead    = "Steam did not subscribe it again" // a refusal a retry may change (offline, limits)
	refusedDeleted  = "Steam deleted the previous copy"
	refusedRestore  = "restore it from the recycle bin to keep using it"
	knownDeniedText = "Steam denied this item's last download (the author may have removed it or made it private); RimArcho did not unsubscribe it, so your copy stays"
)

// refusedResult: a subscribe answer that a retry cannot change.
func refusedResult(result string) (int, bool) {
	code, err := strconv.Atoi(strings.TrimPrefix(result, "failed:"))
	if err != nil || !strings.HasPrefix(result, "failed:") {
		return 0, false
	}
	switch code {
	case 9, 15, 24, 26, 41:
		return code, true
	}
	return code, false
}

// skipKnownDenied leaves alone the items whose latest download Steam's Workshop log denied:
// unsubscribing them would lose the copy, and Steam would refuse it again.
func (a *App) skipKnownDenied(op *WorkshopOp) {
	var ids []string
	for _, it := range op.Items {
		if it.Folder != "" {
			ids = append(ids, it.WorkshopID)
		}
	}
	if len(ids) == 0 {
		return
	}
	denied := a.steamDownloadDenied(ids, time.Now().Add(-resubscribeDeniedWindow)) // Steam writes its log by the wall clock
	for k := range op.Items {
		it := &op.Items[k]
		if it.Folder != "" && denied[it.WorkshopID] {
			it.Result, it.Reason = "failed:denied", knownDeniedText
		}
	}
}

// recordRefusals words each failed subscribe answer, and moves the refused items from the
// "cut short" record to the refused one. Only the items sent to subscribe (sent) count: one
// whose unsubscribe failed keeps its copy and its plain result.
func (a *App) recordRefusals(op *WorkshopOp, sent []string) {
	refused := map[string]RefusedResubscribe{}
	var ids []string
	for k := range op.Items {
		it := &op.Items[k]
		if !slices.Contains(sent, it.WorkshopID) {
			continue
		}
		code, final := refusedResult(it.Result)
		if code == 0 {
			continue
		}
		parts := []string{WorkshopResultText(code)}
		if code == 15 { // what an access denied subscribe means: the item is gone or private
			parts[0] = stallDenied
		}
		switch {
		case it.recycled:
			parts = append(parts, stallRecycle, refusedRestore)
		case it.Folder != "":
			parts = append(parts, refusedDeleted)
		}
		it.Reason = strings.Join(parts, "; ")
		if final {
			refused[it.WorkshopID] = RefusedResubscribe{WorkshopID: it.WorkshopID, Name: it.Name, Reason: it.Reason, Recycled: it.recycled, At: a.Now().Unix()}
			ids = append(ids, it.WorkshopID)
		}
	}
	if len(refused) == 0 {
		return
	}
	a.settleResubscribePending(ids)
	refusedMu.Lock()
	defer refusedMu.Unlock()
	m := a.readRefused()
	for id, r := range refused {
		m[id] = r
	}
	a.writeRefused(m)
}

// resubscribeFailure is a failed item's error for its task row and the CLI's progress.
func resubscribeFailure(it WorkshopItem) error {
	switch {
	case it.Reason == knownDeniedText:
		return errors.New(knownDeniedText)
	case it.Reason != "":
		if _, final := refusedResult(it.Result); final {
			return errors.New(refusedHead + "; " + it.Reason)
		}
		return errors.New(notAgainHead + "; " + it.Reason)
	}
	return errors.New("Steam did not confirm it (" + it.Result + ")")
}

// refusedMu serializes the read-modify-write of the refused record (a resubscribe finishing
// while the player dismisses another item).
var refusedMu sync.Mutex

// RefusedResubscribe is an item Steam would not subscribe again after a resubscribe.
type RefusedResubscribe struct {
	WorkshopID string `json:"workshopId"`
	Name       string `json:"name"`
	Reason     string `json:"reason"`             // the refusal in words, and where the old copy went
	Recycled   bool   `json:"recycled,omitempty"` // the old copy is in the recycle bin
	At         int64  `json:"at"`                 // when, Unix seconds: shown for 30 days (refusedKept)
}

func (a *App) readRefused() map[string]RefusedResubscribe {
	m := map[string]RefusedResubscribe{}
	if v := a.Store.Meta(resubscribeRefusedKey); v != "" {
		json.Unmarshal([]byte(v), &m)
	}
	return m
}

func (a *App) writeRefused(m map[string]RefusedResubscribe) error {
	if len(m) == 0 {
		_, err := a.Store.DB.Exec(`DELETE FROM meta WHERE key=?`, resubscribeRefusedKey)
		return err
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return a.Store.SetMeta(resubscribeRefusedKey, string(b))
}

// settleRefused forgets refused items: subscribed since, or the player dismissed them.
func (a *App) settleRefused(ids []string) error {
	refusedMu.Lock()
	defer refusedMu.Unlock()
	m := a.readRefused()
	n := len(m)
	for _, id := range ids {
		delete(m, id)
	}
	if len(m) == n {
		return nil
	}
	return a.writeRefused(m)
}

// ForgetRefusedResubscribe dismisses refused items from Can it run (the player has seen it).
func (a *App) ForgetRefusedResubscribe(ids ...string) error { return a.settleRefused(ids) }

// RefusedResubscribes lists the items Steam refused to subscribe again in the last 30 days,
// leaving out those back since in another way (a live, non-residue Workshop copy).
func (a *App) RefusedResubscribes(st *LoadoutState) []RefusedResubscribe {
	m := a.readRefused()
	if len(m) == 0 {
		return nil
	}
	old := a.Now().Add(-refusedKept).Unix()
	for id, r := range m {
		if r.At < old {
			delete(m, id)
		}
	}
	if st != nil && st.Ix != nil {
		for _, mod := range st.Ix.Mods {
			if mod.Kind == source.Workshop && mod.Status == identity.Live && !mod.Residue {
				delete(m, mod.WorkshopID())
			}
		}
	}
	out := make([]RefusedResubscribe, 0, len(m))
	for _, r := range m {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
