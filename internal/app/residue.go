package app

import (
	"strconv"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// residueAskTTL is how long the Steam client's answer about one item is reused across
// scans: a later unsubscribe in Steam shows within it.
const residueAskTTL = 10 * time.Minute

// residueAsked remembers the Steam client's subscription answers (GitHub #59).
type residueAsked struct {
	mu  sync.Mutex
	at  map[string]time.Time
	sub map[string]bool
}

// confirmResidue asks the running Steam client about the Workshop folders the manifest lists
// as installed but not subscribed (04 §1.2, GitHub #59). Steam's manifest can leave a
// subscribed item out of WorkshopItemDetails, and the game goes by the client, not the
// manifest: an item the client calls subscribed is no residue. When the client cannot be
// asked (Steam is not running, a game is running, the call fails), the residue stays,
// marked unconfirmed, and Can it run says so as a warning.
func (a *App) confirmResidue(obs []*scan.Observation) {
	var ask []*scan.Observation
	for _, ob := range obs {
		// only a folder Steam still lists as installed is in doubt; one its manifest does not
		// know at all is residue
		if ob.Residue && !ob.ResidueUnknown && ob.ACF != nil && ob.Loc.Kind == source.Workshop && isDigits(ob.WorkshopID) {
			ask = append(ask, ob)
		}
	}
	if len(ask) == 0 {
		return
	}
	r := a.residueAsk()
	now := a.Now()
	fresh := func(id string) bool { t, ok := r.at[id]; return ok && now.Sub(t) <= residueAskTTL }
	r.mu.Lock()
	var ids []string
	for _, ob := range ask {
		if !fresh(ob.WorkshopID) {
			ids = append(ids, ob.WorkshopID)
		}
	}
	r.mu.Unlock()
	if len(ids) > 0 && a.canAskSteam() {
		if rep, err := a.runSteam(steamworks.State, ids); err == nil {
			r.mu.Lock()
			for _, it := range rep.Items {
				id := strconv.FormatUint(it.ID, 10)
				r.at[id], r.sub[id] = now, it.State&steamworks.ItemSubscribed != 0
			}
			r.mu.Unlock()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, ob := range ask {
		switch {
		case !fresh(ob.WorkshopID):
			ob.ResidueUnconfirmed = true
		case r.sub[ob.WorkshopID]:
			ob.Residue = false
		}
	}
}

// canAskSteam: the Steam client runs and no game does (the worker would start as RimWorld
// beside it).
func (a *App) canAskSteam() bool {
	if !a.steamRunning() {
		return false
	}
	g, err := a.RunningGame()
	return err == nil && g == nil
}

func (a *App) residueAsk() *residueAsked {
	a.residueOnce.Do(func() { a.residueAnswers = &residueAsked{at: map[string]time.Time{}, sub: map[string]bool{}} })
	return a.residueAnswers
}
