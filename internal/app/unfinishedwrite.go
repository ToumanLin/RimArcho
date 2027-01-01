package app

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// A write of ModsConfig.xml is a file and then several records (the version, who wrote the
// file, the list's origin). What it is about to write is noted first, so a RimArcho that ended
// in between does not take its own file for a change made outside it (07 §4.3): that became a
// version nobody made, and a launch of an edited list was refused until the player had
// answered for it.

// begunWrite is a write of ModsConfig.xml before its file is there.
type begunWrite struct {
	Hash []byte `json:"hash"` // of the file it writes
	Plan int64  `json:"plan"`
	Env  string `json:"env"`
	// N is the version the list already is; 0: Version is made.
	N       int            `json:"n,omitempty"`
	Version *store.Version `json:"version,omitempty"`
	InRun   bool           `json:"inRun,omitempty"`  // while the game runs (markWriteInRun)
	Credit  bool           `json:"credit,omitempty"` // a credit handoff: the workspace is not written
}

func begunWriteKey(root string) string { return "modsconfig-write:" + store.UserDataKey(root) }

// beginGameWrite notes the write of b to root's ModsConfig.xml.
func (a *App) beginGameWrite(root string, b *begunWrite) error {
	raw, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return a.Store.SetMeta(begunWriteKey(root), string(raw))
}

// recordBegunWrite stores the version of b, when it makes one, and the write record, and
// returns the version's number. A version an ended process had stored already is kept.
func (a *App) recordBegunWrite(root string, b *begunWrite, now time.Time) (int, *store.ModsConfigState, error) {
	n := b.N
	if n == 0 {
		v, err := a.Store.LatestVersion(b.Plan)
		if err != nil {
			return 0, nil, err
		}
		if v != nil && v.Created.Unix() == b.Version.Created.Unix() && v.Source == b.Version.Source && v.Entries == b.Version.Entries && v.Groups == b.Version.Groups {
			n = v.N
		} else if n, err = a.Store.AddVersion(b.Plan, b.Version); err != nil {
			return 0, nil, err
		}
	}
	// The write record is per user data folder and names the writer (07 §4.3).
	mcs := &store.ModsConfigState{Written: b.Hash, Seen: b.Hash, WrittenAt: now, WriterPlan: b.Plan, WriterVersion: n, WriterEnv: b.Env}
	if err := a.Store.SetModsConfigStateAt(root, mcs); err != nil {
		return 0, nil, err
	}
	return n, mcs, a.markWriteInRun(root, now, b.InRun)
}

// finishGameWrite completes the records of a write that ended after its file was there: h is
// the hash of the file now. A note whose file was never written is dropped. mcs follows. The
// caller holds the list lock.
func (a *App) finishGameWrite(root string, mcs *store.ModsConfigState, h []byte, now time.Time) error {
	key := begunWriteKey(root)
	raw := a.Store.Meta(key)
	if raw == "" {
		return nil
	}
	var b begunWrite
	if json.Unmarshal([]byte(raw), &b) != nil || !bytes.Equal(b.Hash, h) || b.N == 0 && b.Version == nil {
		return a.Store.DeleteMeta(key)
	}
	if p, err := a.Store.PlanByID(b.Plan); err != nil {
		return err
	} else if p == nil {
		return a.Store.DeleteMeta(key)
	}
	n, state, err := a.recordBegunWrite(root, &b, now)
	if err != nil {
		return err
	}
	*mcs = *state
	if !b.Credit {
		if err := a.settleReset(b.Plan, root); err != nil {
			return err
		}
		ws, err := a.Store.Workspace(b.Plan)
		if err != nil {
			return err
		}
		v, err := a.Store.Version(b.Plan, n)
		if err != nil {
			return err
		}
		if ws != nil && v != nil && loadout.Decode(ws.Entries).Equal(loadout.Decode(v.Entries)) {
			ws.OriginVersion, ws.OriginKind, ws.Conflict, ws.Updated = n, "save", 0, now
			if err := a.Store.SetWorkspace(ws); err != nil {
				return err
			}
		}
		if a.Store.CurrentPlanID(b.Env) != b.Plan {
			if err := a.Store.SetCurrentPlan(b.Env, b.Plan); err != nil {
				return err
			}
		}
	}
	return a.Store.DeleteMeta(key)
}
