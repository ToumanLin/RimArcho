package store

import (
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/analyze"
	"github.com/ToumanLin/RimArcho/internal/autotag"
)

// Suggested tags (07 §6.1): the facts they are worked out from that the store did not keep
// before (patch_target), the worked-out suggestions per fact set (auto_tag_cache), and the
// player's answers (auto_tag: a suggestion switched off everywhere or shown under a tag of
// theirs; auto_tag_hide: one suggestion hidden for one Mod). A suggestion is never a player
// tag: adopting one writes lineage_tag, as the player's own tag would.
const autoTagSchema = `
CREATE TABLE IF NOT EXISTS patch_target(
 set_id INTEGER NOT NULL REFERENCES fact_set(id) ON DELETE CASCADE,
 def_type TEXT NOT NULL, def_key TEXT NOT NULL, field TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS patch_target_set ON patch_target(set_id);
CREATE TABLE IF NOT EXISTS auto_tag_cache(
 def_set_id INTEGER NOT NULL, dll_set_id INTEGER NOT NULL, version INTEGER NOT NULL, data TEXT NOT NULL,
 PRIMARY KEY(def_set_id, dll_set_id));
CREATE TABLE IF NOT EXISTS auto_tag(id TEXT PRIMARY KEY, off INTEGER NOT NULL DEFAULT 0, mapped TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS auto_tag_hide(lineage_id TEXT NOT NULL, id TEXT NOT NULL, PRIMARY KEY(lineage_id, id));
`

// upgradeAutoTags adds the suggested-tag tables (schema 49).
func upgradeAutoTags(tx *sql.Tx, _ func(int64, int64)) error {
	_, err := tx.Exec(autoTagSchema)
	return err
}

func savePatchTargets(exec factExec, defID int64, ts []analyze.PatchTarget) error {
	for _, t := range ts {
		if err := exec(`INSERT INTO patch_target(set_id,def_type,def_key,field) VALUES(?,?,?,?)`, defID, t.Type, t.Key, t.Field); err != nil {
			return err
		}
	}
	return nil
}

// AutoTagSets are the fact sets of the given instances for game version mm:
// instance → [def set, dll set (0: none)].
func (s *Store) AutoTagSets(mm string, instances []string) (map[string][2]int64, error) {
	out := map[string][2]int64{}
	err := chunked(instances, func(part []string) error {
		rows, err := s.DB.Query(`SELECT instance_id, def_set_id, coalesce(dll_set_id, 0) FROM content_state WHERE game_mm=? AND instance_id IN (`+placeholders(len(part))+`)`, append([]any{mm}, anys(part)...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var d, l int64
			if err := rows.Scan(&id, &d, &l); err != nil {
				return err
			}
			out[id] = [2]int64{d, l}
		}
		return rows.Err()
	})
	return out, err
}

// CachedAutoTags is the cached suggestion data per set pair, of the current rule version.
func (s *Store) CachedAutoTags(pairs [][2]int64) (map[[2]int64]string, error) {
	out := map[[2]int64]string{}
	if len(pairs) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(`SELECT def_set_id, dll_set_id, data FROM auto_tag_cache WHERE version=?`, autotag.Version)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	want := make(map[[2]int64]bool, len(pairs))
	for _, p := range pairs {
		want[p] = true
	}
	for rows.Next() {
		var p [2]int64
		var data string
		if err := rows.Scan(&p[0], &p[1], &data); err != nil {
			return nil, err
		}
		if want[p] {
			out[p] = data
		}
	}
	return out, rows.Err()
}

// SaveAutoTags caches worked-out suggestion data per set pair.
func (s *Store) SaveAutoTags(data map[[2]int64]string) error {
	if len(data) == 0 {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for p, d := range data {
		if _, err := tx.Exec(`INSERT INTO auto_tag_cache(def_set_id, dll_set_id, version, data) VALUES(?,?,?,?)
			ON CONFLICT(def_set_id, dll_set_id) DO UPDATE SET version=excluded.version, data=excluded.data`, p[0], p[1], autotag.Version, d); err != nil {
			return err
		}
	}
	// sets no Mod uses any more
	if _, err := tx.Exec(`DELETE FROM auto_tag_cache WHERE def_set_id NOT IN (SELECT id FROM fact_set)`); err != nil {
		return err
	}
	return tx.Commit()
}

// AutoTagFacts reads what autotag.Suggest needs from one pair of fact sets. Name, PackageID,
// content kinds and Dependents are the caller's.
func (s *Store) AutoTagFacts(defSet, dllSet int64) (autotag.Facts, error) {
	f := autotag.Facts{DefTypes: map[string]int{}, Abstracts: map[string]autotag.Thing{}}
	rows, err := s.DB.Query(`SELECT def_type, def_name, name, parent, abstract, content_fields FROM def_fact WHERE set_id=?`, defSet)
	if err != nil {
		return f, err
	}
	for rows.Next() {
		var typ, defName, name, parent, fields string
		var abstract bool
		if err := rows.Scan(&typ, &defName, &name, &parent, &abstract, &fields); err != nil {
			rows.Close()
			return f, err
		}
		thingish := typ == "TerrainDef" || typ == "FactionDef" || strings.HasSuffix(typ, "ThingDef") || strings.HasSuffix(typ, "ThingDef_AlienRace")
		if abstract {
			if thingish && name != "" {
				f.Abstracts[name] = autotag.Thing{Type: typ, Name: name, Parent: parent, Fields: contentFieldMap(fields)}
			}
			continue
		}
		f.DefTypes[typ]++
		if !thingish {
			continue
		}
		t := autotag.Thing{Type: typ, Name: defName, Parent: parent, Fields: contentFieldMap(fields)}
		switch typ {
		case "TerrainDef":
			f.Terrains = append(f.Terrains, t)
		case "FactionDef":
			f.Factions = append(f.Factions, t)
		default:
			f.Things = append(f.Things, t)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return f, err
	}
	if err := s.autoTagPatched(defSet, &f); err != nil {
		return f, err
	}
	if dllSet == 0 {
		return f, nil
	}
	hr, err := s.DB.Query(`SELECT target_type, target_method FROM harmony_fact WHERE set_id=? AND target_type<>''`, dllSet)
	if err != nil {
		return f, err
	}
	for hr.Next() {
		var a, b string
		if err := hr.Scan(&a, &b); err != nil {
			hr.Close()
			return f, err
		}
		f.Harmony = append(f.Harmony, [2]string{a, b})
	}
	hr.Close()
	tr, err := s.DB.Query(`SELECT type_name FROM type_fact WHERE set_id=? LIMIT 3000`, dllSet)
	if err != nil {
		return f, err
	}
	defer tr.Close()
	for tr.Next() {
		var t string
		if err := tr.Scan(&t); err != nil {
			return f, err
		}
		f.Types = append(f.Types, t)
	}
	return f, tr.Err()
}

// autoTagPatched reads the set's Patches targets and the facts of the Defs they name, from
// any Mod's or the game's stored Defs (the first found).
func (s *Store) autoTagPatched(defSet int64, f *autotag.Facts) error {
	rows, err := s.DB.Query(`SELECT p.def_type, p.def_key, p.field,
		coalesce((SELECT d.def_type||char(31)||d.parent||char(31)||d.content_fields FROM def_fact d WHERE d.def_name=p.def_key AND d.def_name<>'' AND (p.def_type='*' OR d.def_type=p.def_type) LIMIT 1), '')
		FROM patch_target p WHERE p.set_id=?`, defSet)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var typ, key, field, found string
		if err := rows.Scan(&typ, &key, &field, &found); err != nil {
			return err
		}
		t := autotag.Thing{Type: typ, Name: key}
		if parts := strings.SplitN(found, "\x1f", 3); len(parts) == 3 {
			t.Type, t.Parent, t.Fields = parts[0], parts[1], contentFieldMap(parts[2])
		}
		f.Patched = append(f.Patched, autotag.Patched{Thing: t, Field: field})
	}
	return rows.Err()
}

// contentFieldMap flattens stored content fields (analyze.DefContent) to name → value.
func contentFieldMap(s string) map[string]string {
	if s == "" {
		return nil
	}
	var c analyze.DefContent
	if json.Unmarshal([]byte(s), &c) != nil || len(c.Fields) == 0 {
		return nil
	}
	out := make(map[string]string, len(c.Fields))
	for _, fl := range c.Fields {
		out[fl.Name] = fl.Value
	}
	return out
}

// AutoTagChoices are the player's answers to suggestions.
type AutoTagChoices struct {
	Off    map[string]bool            // id → never suggested
	Mapped map[string]string          // id → the player's tag it shows under
	Hidden map[string]map[string]bool // lineage → ids hidden for that Mod
}

// AutoTagChoices reads the player's answers.
func (s *Store) AutoTagChoices() (AutoTagChoices, error) {
	c := AutoTagChoices{Off: map[string]bool{}, Mapped: map[string]string{}, Hidden: map[string]map[string]bool{}}
	rows, err := s.DB.Query(`SELECT id, off, mapped FROM auto_tag`)
	if err != nil {
		return c, err
	}
	for rows.Next() {
		var id, mapped string
		var off bool
		if err := rows.Scan(&id, &off, &mapped); err != nil {
			rows.Close()
			return c, err
		}
		if off {
			c.Off[id] = true
		}
		if mapped != "" {
			c.Mapped[id] = mapped
		}
	}
	rows.Close()
	hr, err := s.DB.Query(`SELECT lineage_id, id FROM auto_tag_hide`)
	if err != nil {
		return c, err
	}
	defer hr.Close()
	for hr.Next() {
		var l, id string
		if err := hr.Scan(&l, &id); err != nil {
			return c, err
		}
		if c.Hidden[l] == nil {
			c.Hidden[l] = map[string]bool{}
		}
		c.Hidden[l][id] = true
	}
	return c, hr.Err()
}

// SetAutoTagOff switches a suggestion off everywhere, or back on.
func (s *Store) SetAutoTagOff(id string, off bool) error {
	_, err := s.DB.Exec(`INSERT INTO auto_tag(id, off) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET off=excluded.off`, id, off)
	return err
}

// SetAutoTagMap shows a suggestion under the player's tag ("": its own name again).
func (s *Store) SetAutoTagMap(id, tag string) error {
	_, err := s.DB.Exec(`INSERT INTO auto_tag(id, mapped) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET mapped=excluded.mapped`, id, strings.TrimSpace(tag))
	return err
}

// HideAutoTag hides one suggestion for one Mod (all its copies), or shows it again.
func (s *Store) HideAutoTag(lineage, id string, hide bool) error {
	if hide {
		_, err := s.DB.Exec(`INSERT OR IGNORE INTO auto_tag_hide(lineage_id, id) VALUES(?,?)`, lineage, id)
		return err
	}
	_, err := s.DB.Exec(`DELETE FROM auto_tag_hide WHERE lineage_id=? AND id=?`, lineage, id)
	return err
}
