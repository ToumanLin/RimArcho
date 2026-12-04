package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// derivedMoved: unchanged files whose derived packageId now reads differently, because the
// derivation learned what the game does (GitHub #50: a Mod with no <name> is named after its
// folder before its ID is derived). Like declReparsed the declaration is brought up to date
// in place, and what was keyed by the old ID follows it (remapDerivedIDs).
func derivedMoved(prev, now scan.Decl) bool {
	if !now.PackageIDDerived || prev.PackageIDRaw != "" || now.PackageIDRaw != "" {
		return false
	}
	return prev.PackageID != now.PackageID || prev.DerivedPrefix != now.DerivedPrefix
}

// changedMove: a Mod whose content changed in the scan that also corrects its old derived
// ID follows the correction too (its new snapshot carries the new ID).
func changedMove(a *identity.Assignment) []derivedMove {
	prev, now := a.Prev, a.Obs.Decl
	if prev == nil || !prev.Decl.Stale(a.Obs.Loc.Kind == source.Official) || !now.PackageIDDerived || prev.Decl.PackageID == now.PackageID {
		return nil
	}
	return []derivedMove{{old: prev.Decl.PackageID, new: now.PackageID, instance: a.InstanceID}}
}

// derivedMove is one instance whose derived packageId changed from old to new.
type derivedMove struct{ old, new, instance string }

// remapDerivedIDs carries what the database keyed by an old derived packageId over to the
// new one: ignore keys (exact, and the pack forms ending in |<pkg>), version mutes and
// their times, list entries that matched nothing under it (now the instance) with the
// launch records' fingerprints, and a package alias (id_alias kind 'package') that packs
// built with the old ID are read through. Only an old ID one Mod ever held follows: the
// holders are every instance with a snapshot of it, those this scan moved off it, and
// those earlier scans moved (meta derived-held:<old>), so the anonymousnone. of GitHub #50,
// or <author>none. shared by two Mods of one author, names none of them, whichever scan
// moves them and in what order.
func remapDerivedIDs(tx *sql.Tx, moves []derivedMove) error {
	by := map[string][]derivedMove{}
	for _, m := range moves {
		if m.old != "" && m.old != m.new {
			by[m.old] = append(by[m.old], m)
		}
	}
	olds := make([]string, 0, len(by))
	for o := range by {
		olds = append(olds, o)
	}
	sort.Strings(olds)
	inst := map[string]string{}
	for _, old := range olds {
		holders, err := derivedHolders(tx, old, by[old])
		if err != nil {
			return err
		}
		if len(holders) != 1 {
			continue
		}
		m := by[old][0]
		inst[old] = m.instance
		for _, q := range []string{
			`UPDATE OR IGNORE finding_ignore SET key=?2 WHERE key=?1`,
			`DELETE FROM finding_ignore WHERE key=?1`,
			`UPDATE OR IGNORE finding_ignore SET key=substr(key, 1, length(key)-length(?1))||?2 WHERE key LIKE 'pack|%|'||?1 AND substr(key, -length(?1))=?1`,
			`DELETE FROM finding_ignore WHERE key LIKE 'pack|%|'||?1 AND substr(key, -length(?1))=?1`,
			`UPDATE OR IGNORE version_mute SET package_id=?2 WHERE package_id=?1`,
			`DELETE FROM version_mute WHERE package_id=?1`,
			`INSERT OR REPLACE INTO id_alias(old_id, new_id, kind) VALUES(?1, ?2, 'package')`,
		} {
			if _, err := tx.Exec(q, old, m.new); err != nil {
				return fmt.Errorf("%s: %w", q, err)
			}
		}
		if err := remapMuteTimes(tx, old, m.new); err != nil {
			return err
		}
	}
	if len(inst) == 0 {
		return nil
	}
	return resolveMissing(tx, inst)
}

// derivedHolders are the instances that ever held the derived packageId old, and records
// them for later scans (meta derived-held:<old>).
func derivedHolders(tx *sql.Tx, old string, moved []derivedMove) (map[string]bool, error) {
	key := "derived-held:" + old
	holders := map[string]bool{}
	var stored string
	if err := tx.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&stored); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	var ids []string
	json.Unmarshal([]byte(stored), &ids)
	for _, id := range ids {
		holders[id] = true
	}
	for _, m := range moved {
		holders[m.instance] = true
	}
	if err := eachRow(tx, `SELECT DISTINCT instance_id FROM snapshot WHERE package_id=?`, func(r *sql.Rows) error {
		var id string
		if err := r.Scan(&id); err != nil {
			return err
		}
		holders[id] = true
		return nil
	}, old); err != nil {
		return nil, err
	}
	ids = ids[:0]
	for id := range holders {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// once no snapshot holds the old ID, no later scan can move a Mod off it: nothing to
	// remember (each query is a scan of snapshot, about 0.1 ms on 1,356 Mods, and runs only
	// for a move, once per Mod: no index)
	var left int
	if err := tx.QueryRow(`SELECT count(*) FROM snapshot WHERE package_id=?`, old).Scan(&left); err != nil {
		return nil, err
	}
	var err error
	if left == 0 {
		_, err = tx.Exec(`DELETE FROM meta WHERE key=?`, key)
	} else {
		_, err = tx.Exec(`INSERT OR REPLACE INTO meta(key, value) VALUES(?, ?)`, key, mustJSON(ids))
	}
	return holders, err
}

// remapMuteTimes moves version-mute times (meta version_mute.at, "<mm>|<pkg>") to the new ID.
func remapMuteTimes(tx *sql.Tx, old, new string) error {
	var v string
	if err := tx.QueryRow(`SELECT value FROM meta WHERE key='version_mute.at'`).Scan(&v); err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	at := map[string]int64{}
	if json.Unmarshal([]byte(v), &at) != nil {
		return nil
	}
	changed := false
	for k, t := range at {
		if mm, pkg, ok := strings.Cut(k, "|"); ok && pkg == old {
			delete(at, k)
			if _, ok := at[mm+"|"+new]; !ok {
				at[mm+"|"+new] = t
			}
			changed = true
		}
	}
	if !changed {
		return nil
	}
	_, err := tx.Exec(`UPDATE meta SET value=? WHERE key='version_mute.at'`, mustJSON(at))
	return err
}

// resolveMissing turns list entries that matched nothing under a token in m ({"m": token})
// into the instance m names, in workspaces, undo stacks and list versions.
func resolveMissing(tx *sql.Tx, m map[string]string) error {
	fps := map[string]string{}
	for _, t := range []struct{ table, key string }{{"workspace", "plan_id"}, {"workspace_undo", "id"}, {"loadout_version", "id"}} {
		type row struct {
			k       int64
			entries string
		}
		var rows []row
		if err := eachRow(tx, `SELECT `+t.key+`, entries FROM `+t.table, func(r *sql.Rows) error {
			var x row
			if err := r.Scan(&x.k, &x.entries); err != nil {
				return err
			}
			rows = append(rows, x)
			return nil
		}); err != nil {
			return err
		}
		for _, x := range rows {
			if !strings.Contains(x.entries, `"m"`) {
				continue
			}
			var items []map[string]any
			if json.Unmarshal([]byte(x.entries), &items) != nil {
				continue
			}
			changed := false
			for _, it := range items {
				tok, _ := it["m"].(string)
				if id := m[strings.ToLower(strings.TrimSpace(tok))]; id != "" {
					delete(it, "m")
					it["i"] = id
					changed = true
				}
			}
			if !changed {
				continue
			}
			out, _ := remapEntries(mustJSON(items), nil)
			fps[EntriesFingerprint(x.entries)] = EntriesFingerprint(out)
			if _, err := tx.Exec(`UPDATE `+t.table+` SET entries=? WHERE `+t.key+`=?`, out, x.k); err != nil {
				return err
			}
		}
	}
	// a launch record keeps its list's fingerprint; it follows the rewritten list
	for old, n := range fps {
		if _, err := tx.Exec(`UPDATE launch SET fingerprint=? WHERE fingerprint=?`, n, old); err != nil {
			return err
		}
	}
	return nil
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
