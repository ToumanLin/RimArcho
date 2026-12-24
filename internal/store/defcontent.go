package store

import (
	"database/sql"
	"encoding/json"

	"github.com/ToumanLin/RimArcho/internal/analyze"
)

func upgradeDefContent(tx *sql.Tx, _ func(int64, int64)) error {
	_, err := tx.Exec(`ALTER TABLE def_fact ADD COLUMN content_fields TEXT NOT NULL DEFAULT '';
ALTER TABLE fact_set ADD COLUMN def_content_version INTEGER NOT NULL DEFAULT 0`)
	return err
}

// ContentReady checks extraction version per Mod, including Mods with no Defs.
// Existing views remain valid for all other fact readers during the background rebuild.
func (s *Store) ContentReady(instances []string) (map[string]bool, error) {
	out := map[string]bool{}
	err := chunked(instances, func(part []string) error {
		rows, err := s.DB.Query(`SELECT c.instance_id,f.def_content_version FROM content_state c JOIN fact_set f ON f.id=c.def_set_id WHERE c.game_mm=? AND c.instance_id IN (`+placeholders(len(part))+`)`, append([]any{s.MM}, anys(part)...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var v int
			if err := rows.Scan(&id, &v); err != nil {
				return err
			}
			out[id] = v == analyze.DefContentVersion
		}
		return rows.Err()
	})
	return out, err
}

// ContentDefs reads selected names in batches. Parent lookup is Name-keyed; this is
// intentionally distinct from defName and includes abstract nodes (12 §2.2).
func (s *Store) ContentDefs(instances, names []string, parent bool) ([]analyze.DefFact, error) {
	var out []analyze.DefFact
	if len(instances) == 0 {
		return out, nil
	}
	col := "f.def_name"
	if parent {
		col = "f.name"
	}
	err := chunked(instances, func(insts []string) error {
		return chunked(names, func(part []string) error {
			args := append(anys(part), s.MM)
			args = append(args, anys(insts)...)
			where := `WHERE ` + col + ` IN (` + placeholders(len(part)) + `) AND c.game_mm=? AND c.instance_id IN (` + placeholders(len(insts)) + `) ORDER BY f.rowid`
			fs, err := s.withKept(`SELECT `+defCols+defByName+where, `SELECT `+defCols+` FROM def_fact f`+keptByName("def")+where, args)
			out = append(out, fs...)
			return err
		})
	})
	return out, err
}

// DefsOfTypes reads the Defs of the given types that instances provide for the current
// game version.
func (s *Store) DefsOfTypes(instances, types []string) ([]analyze.DefFact, error) {
	var out []analyze.DefFact
	err := chunked(instances, func(part []string) error {
		args := append([]any{s.MM}, anys(part)...)
		where := `WHERE c.game_mm=? AND c.instance_id IN (` + placeholders(len(part)) + `) AND f.def_type IN (` + placeholders(len(types)) + `) ORDER BY c.instance_id, f.rowid`
		fs, err := s.withKept(`SELECT `+defCols+defView+where, `SELECT `+defCols+keptDefs+where, append(args, anys(types)...))
		out = append(out, fs...)
		return err
	})
	return out, err
}

// ContentDefsAll reads every Def instances provide for the current game version, by
// instance and then in file order.
func (s *Store) ContentDefsAll(instances []string) ([]analyze.DefFact, error) {
	var out []analyze.DefFact
	err := chunked(instances, func(part []string) error {
		where := `WHERE c.game_mm=? AND c.instance_id IN (` + placeholders(len(part)) + `) ORDER BY c.instance_id, f.rowid`
		fs, err := s.withKept(`SELECT `+defCols+defView+where, `SELECT `+defCols+keptDefs+where, append([]any{s.MM}, anys(part)...))
		out = append(out, fs...)
		return err
	})
	return out, err
}

// DefsLite reads the Defs of one type that instances provide for the current game version,
// without their files, and with their content fields only where those mention field: enough
// to walk ParentName chains for one inherited field over tens of thousands of Defs.
func (s *Store) DefsLite(instances []string, typ, field string) ([]analyze.DefFact, error) {
	var out []analyze.DefFact
	err := chunked(instances, func(part []string) error {
		args := append(append([]any{"%" + field + "%", s.MM}, anys(part)...), typ)
		cols := `SELECT c.instance_id,f.def_name,f.name,f.parent,f.abstract,f.may_require,f.may_require_any,CASE WHEN f.content_fields LIKE ? THEN f.content_fields ELSE '' END`
		where := `WHERE c.game_mm=? AND c.instance_id IN (` + placeholders(len(part)) + `) AND f.def_type=? ORDER BY c.instance_id, f.rowid`
		fs, err := s.scanDefsLite(typ, cols+defView+where, args)
		if err != nil {
			return err
		}
		kept, err := s.scanDefsLite(typ, cols+keptDefs+where, args)
		out = append(out, addKept(fs, kept)...)
		return err
	})
	return out, err
}

func (s *Store) scanDefsLite(typ, query string, args []any) ([]analyze.DefFact, error) {
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []analyze.DefFact
	for rows.Next() {
		f := analyze.DefFact{Type: typ}
		var abs int
		var fields string
		if err := rows.Scan(&f.Instance, &f.DefName, &f.Name, &f.Parent, &abs, &f.MayRequire, &f.MayRequireAny, &fields); err != nil {
			return nil, err
		}
		if fields != "" && json.Unmarshal([]byte(fields), &f.Content) != nil {
			f.Content = nil
		}
		f.Abstract = abs != 0
		out = append(out, f)
	}
	return out, rows.Err()
}

// The Defs of this file are read for saves (12 §4.6, §4.7), and a save is of its own list,
// not of the one checked last: a Def only a kept set has (previousFolders: what the Mod
// loads with another list) counts too, after those of the version view.
var keptDefs = ` FROM content_state c` + keptJoin("def") + `CROSS JOIN def_fact f ON f.set_id=d.id `

func (s *Store) withKept(view, kept string, args []any) ([]analyze.DefFact, error) {
	var got [2][]analyze.DefFact
	for i, q := range []string{view, kept} {
		rows, err := s.DB.Query(q, args...)
		if err != nil {
			return nil, err
		}
		if got[i], err = s.scanDefs(rows); err != nil {
			return nil, err
		}
	}
	return addKept(got[0], got[1]), nil
}

// addKept appends the Defs of kept sets that fs does not have, each once.
func addKept(fs, kept []analyze.DefFact) []analyze.DefFact {
	if len(kept) == 0 {
		return fs
	}
	id := func(f *analyze.DefFact) [4]string { return [4]string{f.Instance, f.Type, f.DefName, f.Name} }
	have := map[[4]string]bool{}
	for i := range fs {
		have[id(&fs[i])] = true
	}
	for i := range kept {
		if k := id(&kept[i]); !have[k] {
			have[k] = true
			fs = append(fs, kept[i])
		}
	}
	return fs
}
