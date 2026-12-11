package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/vdf"
)

// While the Steam worker runs, the Steam client sees RimWorld running and suspends the game's
// Workshop work; a full validation then starts again from its first item (11 §2, GitHub #67:
// a worker every 20 s kept a 550-Mod validation from ever reaching its downloads). A worker
// RimArcho starts on its own, with no player action behind it, therefore waits while Steam has
// Workshop work, and starts at most once per autoWorkerGap.

// autoWorkerGap is the least time between two worker starts no player action asked for, in
// every process together. Steam needs minutes, not seconds, for a full validation of a few
// hundred Mods before it downloads anything; 30 minutes leaves it that room even when it
// has work steamWorkshopBusy cannot see, and is three times residueAskTTL, so an automatic
// rescan re-asks about a doubtful folder at most twice an hour. What the answer changes is a
// warning; a player's own rescan still asks once an answer is older than residueAskTTL.
const autoWorkerGap = 30 * time.Minute

// autoWorkerKey holds when the last automatic worker started (Unix nanoseconds).
const autoWorkerKey = "steamworker:auto-at"

// claimAutoWorker takes the one automatic worker start of the current autoWorkerGap; false
// when one was taken within it (by any process: the stamp is in the database). A clock that
// went back since frees the start.
func (a *App) claimAutoWorker() bool {
	if a.Store == nil {
		return false
	}
	now := a.Now()
	ok := false
	err := a.Store.UpdateMeta(autoWorkerKey, func(old string) (string, error) {
		if n, err := strconv.ParseInt(old, 10, 64); err == nil {
			if at := time.Unix(0, n); !at.After(now) && now.Sub(at) < autoWorkerGap {
				return old, nil
			}
		}
		ok = true
		return strconv.FormatInt(now.UnixNano(), 10), nil
	})
	return err == nil && ok
}

// steamWorkshopBusy says whether the Steam client has work on RimWorld or its Workshop items:
// the game's appmanifest_294100.acf flags anything but "fully installed" (an update queued,
// running or validating), the Workshop manifest says NeedsUpdate or NeedsDownload, Steam's
// Workshop downloads folder holds an item, or a subscribed item is not on disk yet
// (WorkshopPending). A worker started then would suspend that work.
func (a *App) steamWorkshopBusy() bool {
	e, err := a.Env()
	if err != nil || e == nil {
		return false
	}
	if gameUpdateBusy(e.GameRoot) {
		return true
	}
	srcs, err := a.watchedSources(e)
	if err != nil {
		return false
	}
	for _, s := range srcs {
		if s.Kind != source.Workshop {
			continue
		}
		if acf := scan.ReadACF(s.Root); acf != nil && (acf.NeedsUpdate || acf.NeedsDownload) {
			return true
		}
		if des, err := os.ReadDir(workshopDownloads(s.Root)); err == nil && len(des) > 0 {
			return true
		}
	}
	return len(a.WorkshopPending()) > 0
}

// appFullyInstalled is StateFlags' "fully installed" bit; any other bit is Steam work on the
// game (update required, queued, running, validating, paused).
const appFullyInstalled = 4

// gameUpdateBusy reads StateFlags of the game's Steam manifest
// (…/steamapps/appmanifest_294100.acf for a game in …/steamapps/common/<folder>); false
// without one (a game outside a Steam library).
func gameUpdateBusy(gameRoot string) bool {
	if gameRoot == "" {
		return false
	}
	common := filepath.Dir(filepath.Clean(gameRoot))
	if !strings.EqualFold(filepath.Base(common), "common") {
		return false
	}
	b, err := os.ReadFile(filepath.Join(filepath.Dir(common), "appmanifest_"+env.WorkshopAppID+".acf"))
	if err != nil {
		return false
	}
	n, err := vdf.Parse(b)
	if err != nil {
		return false
	}
	flags, err := strconv.Atoi(n.Str("AppState", "StateFlags"))
	return err == nil && flags&^appFullyInstalled != 0
}
