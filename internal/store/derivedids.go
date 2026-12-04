package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/scan"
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

// derivedMove is one instance whose derived packageId changed from old to new.
type derivedMove struct{ old, new, instance string }

// remapDerivedIDs carries what the database keyed by an old derived packageId over to the
// new one: ignore keys (exact, and the pack forms ending in |<pkg>), version mutes, list
// entries that matched nothing under the old ID (now the instance), and a package alias
// (id_alias kind 'package') that packs built with the old ID are read through. An old ID
// that several instances shared (the anonymousnone. of GitHub #50) names none of them, so
// nothing follows it.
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
		ms := by[old]
		var others int
		if err := tx.QueryRow(`SELECT count(*) FROM instance i JOIN snapshot s ON s.id=i.current_snapshot_id
			WHERE s.package_id=? AND i.status='live'`, old).Scan(&others); err != nil {
			return err
		}
		if len(ms) != 1 || others > 0 {
			continue
		}
		m := ms[0]
		inst[old] = m.instance
		for _, q := range []string{
			`UPDATE OR IGNORE finding_ignore SET key=?2 WHERE key=?1`,
			`UPDATE OR IGNORE finding_ignore SET key=substr(key, 1, length(key)-length(?1))||?2 WHERE key LIKE 'pack|%|'||?1 AND substr(key, -length(?1))=?1`,
			`UPDATE OR IGNORE version_mute SET package_id=?2 WHERE package_id=?1`,
			`INSERT OR REPLACE INTO id_alias(old_id, new_id, kind) VALUES(?1, ?2, 'package')`,
		} {
			if _, err := tx.Exec(q, old, m.new); err != nil {
				return fmt.Errorf("%s: %w", q, err)
			}
		}
	}
	if len(inst) == 0 {
		return nil
	}
	return resolveMissing(tx, inst)
}

// resolveMissing turns list entries that matched nothing under a token in m ({"m": token})
// into the instance m names, in workspaces, undo stacks and list versions.
func resolveMissing(tx *sql.Tx, m map[string]string) error {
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
			if _, err := tx.Exec(`UPDATE `+t.table+` SET entries=? WHERE `+t.key+`=?`, out, x.k); err != nil {
				return err
			}
		}
	}
	return nil
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
