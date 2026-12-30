package store

import (
	"database/sql"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"time"
)

// What Mod updates removed (12 §4.9): the Defs and types a Mod had when it was last analysed
// and no longer has after its files changed. The old version's facts are deleted once the new
// ones are published, so publishAnalysis compares the two while both are stored. A save that
// still names one of them loses it, and only this table says which Mod it came from.

const updateLossSchema = `
CREATE TABLE IF NOT EXISTS update_loss(
 instance_id TEXT NOT NULL, game_mm TEXT NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('def','class')),
 type TEXT NOT NULL, name TEXT NOT NULL, updated_at INTEGER NOT NULL, seen_at INTEGER NOT NULL,
 PRIMARY KEY(instance_id,game_mm,kind,name,type)) WITHOUT ROWID;
`

// upgradeUpdateLoss adds the table (schema 51); it fills from the next Mod update on.
func upgradeUpdateLoss(tx *sql.Tx, _ func(int64, int64)) error {
	_, err := tx.Exec(updateLossSchema)
	return err
}

// Kinds of Loss.
const (
	LossDef   = "def"
	LossClass = "class"
)

// Loss is one thing an update removed from a Mod.
type Loss struct {
	Instance string
	Kind     string // LossDef or LossClass
	Type     string // the Def's type; "" for a class
	Name     string
	Updated  int64 // when the Workshop (else RimArcho) had the update, Unix seconds
	Seen     int64 // when the analysis noticed it, Unix seconds
}

type lossKey struct{ kind, typ, name string }

// recordUpdateLoss compares each Instance the run staged, and whose files changed since its
// current view, with that view. It runs before publishContent replaces the views.
func recordUpdateLoss(tx *sql.Tx, run int64, mm string, now time.Time) error {
	type change struct {
		inst, oldFolders, newFolders string
		oldDef, newDef               int64
		oldDLL, newDLL               sql.NullInt64
		snap, updated                int64
	}
	var changes []change
	err := eachRow(tx, `SELECT stage.instance_id,current.folders,stage.folders,current.def_set_id,stage.def_set_id,current.dll_set_id,stage.dll_set_id,
		coalesce(i.current_snapshot_id,0),coalesce(s.acf_time_updated,0)
		FROM analysis_stage_content stage JOIN content_state current ON current.instance_id=stage.instance_id AND current.game_mm=?
		LEFT JOIN instance i ON i.id=stage.instance_id LEFT JOIN snapshot s ON s.id=i.current_snapshot_id
		WHERE stage.analysis_id=? AND `+keySnapshot("current.content_key")+`<>`+keySnapshot("stage.content_key"), func(r *sql.Rows) error {
		var c change
		if err := r.Scan(&c.inst, &c.oldFolders, &c.newFolders, &c.oldDef, &c.newDef, &c.oldDLL, &c.newDLL, &c.snap, &c.updated); err != nil {
			return err
		}
		changes = append(changes, c)
		return nil
	}, mm, run)
	if err != nil {
		return err
	}
	for _, c := range changes {
		old, err := lossFacts(tx, c.oldDef, c.oldDLL)
		if err != nil {
			return err
		}
		cur, err := lossFacts(tx, c.newDef, c.newDLL)
		if err != nil {
			return err
		}
		// Load folders that follow the list (IfModActive …) can change with the same save of an
		// update: a file still there but no longer loaded was not removed by its author.
		kept := map[string]bool{}
		if c.oldFolders != c.newFolders && slices.Equal(versionFolders(c.oldFolders), versionFolders(c.newFolders)) {
			oldFolders, newFolders := strings.Split(lossPath(c.oldFolders), "\n"), strings.Split(lossPath(c.newFolders), "\n")
			if err := eachRow(tx, `SELECT rel_path FROM snapshot_file WHERE snapshot_id=?`, func(r *sql.Rows) error {
				var p string
				if err := r.Scan(&p); err != nil {
					return err
				}
				if p = lossPath(p); !slices.Contains(newFolders, lossFolder(oldFolders, p)) {
					kept[p] = true
				}
				return nil
			}, c.snap); err != nil {
				return err
			}
		}
		if c.updated == 0 {
			c.updated = now.Unix()
		}
		var back []lossKey // removed by an earlier update, there again
		if err := eachRow(tx, `SELECT kind,type,name FROM update_loss WHERE instance_id=? AND game_mm=?`, func(r *sql.Rows) error {
			var k lossKey
			if err := r.Scan(&k.kind, &k.typ, &k.name); err != nil {
				return err
			}
			if _, ok := cur[k]; ok {
				back = append(back, k)
			}
			return nil
		}, c.inst, mm); err != nil {
			return err
		}
		for _, k := range back {
			if _, err := tx.Exec(`DELETE FROM update_loss WHERE instance_id=? AND game_mm=? AND kind=? AND name=? AND type=?`, c.inst, mm, k.kind, k.name, k.typ); err != nil {
				return err
			}
		}
		for k, file := range old {
			if _, ok := cur[k]; ok || kept[file] {
				continue
			}
			if k.kind == LossClass && !c.newDLL.Valid {
				continue // the Mod is disabled now: its new assemblies were not read
			}
			if _, err := tx.Exec(`INSERT OR REPLACE INTO update_loss(instance_id,game_mm,kind,type,name,updated_at,seen_at) VALUES(?,?,?,?,?,?,?)`,
				c.inst, mm, k.kind, k.typ, k.name, c.updated, now.Unix()); err != nil {
				return err
			}
		}
	}
	return nil
}

func lossPath(p string) string { return strings.ToLower(strings.ReplaceAll(p, `\`, "/")) }

// lossFolder is which of a view's load folders (absolute) loaded the file (relative to the
// Mod): the one ending in the file's deepest directory, else the shortest, the Mod's own root.
func lossFolder(folders []string, file string) string {
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		for _, f := range folders {
			if strings.HasSuffix(f, "/"+dir) {
				return f
			}
		}
	}
	return slices.MinFunc(folders, func(a, b string) int { return len(a) - len(b) })
}

// lossFacts are the Defs and types of a view's sets, each with its file.
func lossFacts(tx *sql.Tx, defSet int64, dllSet sql.NullInt64) (map[lossKey]string, error) {
	out := map[lossKey]string{}
	read := func(set int64, kind, query string) error {
		var raw string
		if err := tx.QueryRow(`SELECT files FROM fact_set WHERE id=?`, set).Scan(&raw); err != nil {
			return err
		}
		var files []string
		if err := json.Unmarshal([]byte(raw), &files); err != nil {
			return err
		}
		return eachRow(tx, query, func(r *sql.Rows) error {
			k := lossKey{kind: kind}
			var ix int
			if err := r.Scan(&k.typ, &k.name, &ix); err != nil {
				return err
			}
			if ix >= 0 && ix < len(files) {
				out[k] = lossPath(files[ix])
			} else {
				out[k] = ""
			}
			return nil
		}, set)
	}
	if err := read(defSet, LossDef, `SELECT def_type,def_name,file_ix FROM def_fact WHERE set_id=? AND abstract=0 AND def_name<>''`); err != nil {
		return nil, err
	}
	if dllSet.Valid {
		// a compiler-made type (<>c, <Tick>d__3) has another name in every build
		if err := read(dllSet.Int64, LossClass, `SELECT '',type_name,file_ix FROM type_fact WHERE set_id=? AND instr(type_name,'<')=0`); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// UpdateLosses is what updates removed from the instances, for Store.MM, by instance, kind,
// name and type.
func (s *Store) UpdateLosses(instances []string) ([]Loss, error) {
	var out []Loss
	err := chunked(instances, func(part []string) error {
		rows, err := s.DB.Query(`SELECT instance_id,kind,type,name,updated_at,seen_at FROM update_loss WHERE game_mm=? AND instance_id IN (`+placeholders(len(part))+`)
			ORDER BY instance_id,kind,name,type`, append([]any{s.MM}, anys(part)...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l Loss
			if err := rows.Scan(&l.Instance, &l.Kind, &l.Type, &l.Name, &l.Updated, &l.Seen); err != nil {
				return err
			}
			out = append(out, l)
		}
		return rows.Err()
	})
	return out, err
}

// LastUpdateLoss is when an analysis last noticed that an update removed something from the
// instance, for any game version (0: never).
func (s *Store) LastUpdateLoss(instance string) (int64, error) {
	var at int64
	err := s.DB.QueryRow(`SELECT coalesce(max(seen_at),0) FROM update_loss WHERE instance_id=?`, instance).Scan(&at)
	return at, err
}
