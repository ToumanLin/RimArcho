package app

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/steamworks"
)

// residueAskTTL is how long the Steam client's answer about one item is reused across
// scans: a later unsubscribe in Steam shows within it.
const residueAskTTL = 10 * time.Minute

// residueKeep is how long an answer is kept at all: one older than residueAskTTL still
// stands in while asking is held back (steamWorkshopBusy, autoWorkerGap).
const residueKeep = 7 * 24 * time.Hour

// residueAnswersKey holds the Steam client's subscription answers (GitHub #59) in the
// database, so every process and read session reuses them: the window's automatic rescans
// run as child processes (04 §1.6), and an answer kept in one App was lost with it (GitHub
// #67: a worker every 20 s).
const residueAnswersKey = "steamworker:residue"

// residueAnswer is one item's answer: when Steam gave it (Unix nanoseconds) and whether it
// called the item subscribed.
type residueAnswer struct {
	At  int64 `json:"at"`
	Sub bool  `json:"sub"`
}

// confirmResidue asks the running Steam client about the Workshop folders the manifest lists
// as installed but not subscribed (04 §1.2, GitHub #59). Steam's manifest can leave a
// subscribed item out of WorkshopItemDetails, and the game goes by the client, not the
// manifest: an item the client calls subscribed is no residue. When the client cannot be
// asked (Steam is not running, a game is running, the call fails), the residue stays,
// marked unconfirmed, and Can it run says so as a warning. The worker makes Steam see
// RimWorld running and suspend its Workshop work, so the ask is held back while Steam has
// Workshop work of the game (steamWorkshopBusy) and, in a background scan, to one automatic
// worker start per autoWorkerGap (GitHub #67); while held back, the last answer stands.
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
	now := a.Now()
	known := a.residueAnswers()
	fresh := func(id string) bool {
		ans, ok := known[id]
		return ok && now.Sub(time.Unix(0, ans.At)) <= residueAskTTL
	}
	var ids []string
	for _, ob := range ask {
		if !fresh(ob.WorkshopID) {
			ids = append(ids, ob.WorkshopID)
		}
	}
	held := false
	if len(ids) > 0 && a.canAskSteam() {
		if held = a.steamWorkshopBusy() || a.Background > 0 && !a.claimAutoWorker(); !held {
			if rep, err := a.runSteam(steamworks.State, ids); err == nil {
				got := map[string]residueAnswer{}
				for _, it := range rep.Items {
					id := strconv.FormatUint(it.ID, 10)
					got[id] = residueAnswer{At: now.UnixNano(), Sub: it.State&steamworks.ItemSubscribed != 0}
					known[id] = got[id]
				}
				a.storeResidueAnswers(got)
			}
		}
	}
	for _, ob := range ask {
		ans, ok := known[ob.WorkshopID]
		switch {
		case !ok || !held && !fresh(ob.WorkshopID):
			ob.ResidueUnconfirmed = true
		case ans.Sub:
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

// residueAnswers reads the stored answers (empty when there are none or they do not parse).
func (a *App) residueAnswers() map[string]residueAnswer {
	out := map[string]residueAnswer{}
	if a.Store != nil {
		json.Unmarshal([]byte(a.Store.Meta(residueAnswersKey)), &out)
	}
	return out
}

// storeResidueAnswers merges got into the stored answers, dropping ones older than
// residueKeep; another process's answers written meanwhile stay.
func (a *App) storeResidueAnswers(got map[string]residueAnswer) {
	if a.Store == nil || len(got) == 0 {
		return
	}
	now := a.Now()
	a.Store.UpdateMeta(residueAnswersKey, func(old string) (string, error) {
		all := map[string]residueAnswer{}
		json.Unmarshal([]byte(old), &all)
		for id, ans := range all {
			if now.Sub(time.Unix(0, ans.At)) > residueKeep {
				delete(all, id)
			}
		}
		for id, ans := range got {
			all[id] = ans
		}
		b, err := json.Marshal(all)
		return string(b), err
	})
}
