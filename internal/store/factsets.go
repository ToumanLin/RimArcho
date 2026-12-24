package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// ForeignAnalysisRetention is the idle lifetime of slots for a non-current version.
const ForeignAnalysisRetention = 30 * 24 * time.Hour

// PruneFacts removes unused version views and their unreferenced fact sets (05 §3).
func (s *Store) PruneFacts(now time.Time) error {
	return s.inTx(func(tx *sql.Tx) error { return pruneFacts(tx, now) })
}

func pruneFacts(tx *sql.Tx, now time.Time) error {
	return pruneFactsOn(context.Background(), tx, now)
}

// factDB is a transaction, or a connection inside an explicit BEGIN (Store.Maintain).
type factDB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func pruneFactsOn(ctx context.Context, tx factDB, now time.Time) error {
	if err := pruneFactViews(ctx, tx, now); err != nil {
		return err
	}
	for _, table := range []string{"patch_fact", "finding"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE analysis_id IN (SELECT id FROM analysis WHERE publication<0)`); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM analysis WHERE publication<0`); err != nil {
		return err
	}
	return pruneFactSetsOn(ctx, tx)
}

func pruneFactViews(ctx context.Context, tx factDB, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE analysis SET publication=-1 WHERE publication=0 AND finished_at<?`,
		time.Now().Add(-analysisStageLifetime).Unix()); err != nil {
		return err
	}
	type game struct{ id, mm string }
	var games []game
	rows, err := tx.QueryContext(ctx, `SELECT id, game_version FROM game`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var g game
		var v string
		if err := rows.Scan(&g.id, &v); err != nil {
			rows.Close()
			return err
		}
		g.mm = env.MajorMinor(v)
		games = append(games, g)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	// Unknown game versions are conservative: no time-based expiry until detected.
	for _, g := range games {
		if g.mm == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE analysis SET publication=-1 WHERE publication>0 AND game_id=? AND game_mm<>? AND finished_at<?`, g.id, g.mm, now.Add(-ForeignAnalysisRetention).Unix()); err != nil {
			return err
		}
	}
	// Materialize the small set of needed (visibility owner, mm) pairs once. Shared
	// instances can use any environment; private instances only their owning one.
	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE IF NOT EXISTS needed_fact_version(game_id TEXT NOT NULL, game_mm TEXT NOT NULL, PRIMARY KEY(game_id,game_mm)) WITHOUT ROWID; DELETE FROM needed_fact_version`); err != nil {
		return err
	}
	for _, g := range games {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO needed_fact_version VALUES(?,?)`, g.id, g.mm); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO needed_fact_version SELECT game_id,game_mm FROM analysis WHERE `+activeAnalysis); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM content_state WHERE NOT EXISTS (
 SELECT 1 FROM instance i WHERE i.id=content_state.instance_id AND EXISTS (
 SELECT 1 FROM needed_fact_version n WHERE (i.game_id='' OR n.game_id=i.game_id)
 AND (n.game_mm=content_state.game_mm OR n.game_mm='')))`); err != nil {
		return err
	}
	return nil
}

func pruneFactSets(tx *sql.Tx) error { return pruneFactSetsOn(context.Background(), tx) }

// referencedFactSet: a version view or a pending analysis uses the set.
const referencedFactSet = `(EXISTS(SELECT 1 FROM content_state c WHERE c.def_set_id=fact_set.id)
 OR EXISTS(SELECT 1 FROM content_state c WHERE c.dll_set_id=fact_set.id)
 OR EXISTS(SELECT 1 FROM analysis_stage_content c WHERE c.def_set_id=fact_set.id)
 OR EXISTS(SELECT 1 FROM analysis_stage_content c WHERE c.dll_set_id=fact_set.id))`

// keySnapshot and keyVersion are SQL expressions on the key column k: the parts of a set's
// content key before and after its folders, "<snapshot>|f<folders>|a<analyzer>|c<content>"
// (analyze.ContentState.Key) and "<snapshot>|dll<files>|a<analyzer>" (analyze.AssemblyKey).
func keySnapshot(k string) string { return `substr(` + k + `,1,instr(` + k + `,'|'))` }
func keyVersion(k string) string  { return `substr(` + k + `,instr(` + k + `,'|a'))` }

// sameContent: the keys a and b are of one snapshot, read by one analyzer; only the load
// folders may differ. sameContentKeys is the same in Go.
func sameContent(a, b string) string {
	return `(` + keySnapshot(a) + `=` + keySnapshot(b) + ` AND ` + keyVersion(a) + `=` + keyVersion(b) + `)`
}

func sameContentKeys(a, b string) bool {
	if a == b {
		return true
	}
	i, j := strings.Index(a, "|"), strings.Index(b, "|")
	k, l := strings.Index(a, "|a"), strings.Index(b, "|a")
	return i > 0 && j > 0 && k > 0 && l > 0 && a[:i] == b[:j] && a[k:] == b[l:]
}

// previousFolders keeps two other sets of each kind for an Instance's current snapshot
// (05 §3 "Set cleanup"): a Mod whose LoadFolders conditions follow the list (IfModActive …)
// gets another key when the list changes and its old key back when the list changes back.
// The newest written is read from the cache then, instead of its files being read, written
// and deleted again (#34); the one of the most files is what the Mod has with the list that
// loads the most of it, for the saves of that list (keptSets). Both are kept only while a
// version view uses another set of the same snapshot and analyzer: a Mod update or a new
// analyzer version drops them.
var previousFolders = `(` + previousSets("def") + ` OR ` + previousSets("dll") + `)`

func previousSets(kind string) string {
	other := ` NOT EXISTS(SELECT 1 FROM fact_set n WHERE n.instance_id=fact_set.instance_id AND n.kind='` + kind + `'
  AND ` + sameContent("n.content_key", "fact_set.content_key") + `
  AND NOT EXISTS(SELECT 1 FROM content_state c WHERE c.` + kind + `_set_id=n.id)
  AND NOT EXISTS(SELECT 1 FROM analysis_stage_content c WHERE c.` + kind + `_set_id=n.id) AND `
	return `(fact_set.kind='` + kind + `' AND instr(fact_set.content_key,'|')>1
 AND EXISTS(SELECT 1 FROM content_state c JOIN fact_set cur ON cur.id=c.` + kind + `_set_id
  WHERE c.instance_id=fact_set.instance_id AND cur.id<>fact_set.id AND ` + sameContent("cur.content_key", "fact_set.content_key") + `)
 AND (` + other + `n.id>fact_set.id)
  OR ` + other + `(length(n.files)>length(fact_set.files) OR length(n.files)=length(fact_set.files) AND n.id>fact_set.id))))`
}

// keptJoin joins a version view c to the Instance's kept sets d of a kind (previousFolders):
// what the Mod has with another list. A set another game version's view uses is not one.
// keptByName is the same starting from the facts f, for lookups by name.
func keptJoin(kind string) string {
	return ` CROSS JOIN fact_set v ON v.id=c.` + kind + `_set_id CROSS JOIN fact_set d ON d.instance_id=c.instance_id AND ` + keptWhere(kind) + ` `
}

func keptByName(kind string) string {
	return ` CROSS JOIN fact_set d ON d.id=f.set_id CROSS JOIN content_state c ON c.instance_id=d.instance_id
 CROSS JOIN fact_set v ON v.id=c.` + kind + `_set_id AND ` + keptWhere(kind) + ` `
}

func keptWhere(kind string) string {
	return `d.kind='` + kind + `' AND d.id<>v.id AND ` + sameContent("d.content_key", "v.content_key") + `
 AND NOT EXISTS(SELECT 1 FROM content_state o WHERE o.` + kind + `_set_id=d.id)`
}

// unusedFactSet: a set cleanup may delete (fact_set in the query is the set).
var unusedFactSet = `NOT ` + referencedFactSet + ` AND NOT ` + previousFolders

func pruneFactSetsOn(ctx context.Context, tx factDB) error {
	// The child tables have set_id indexes for these cascading deletes.
	_, err := tx.ExecContext(ctx, `DELETE FROM fact_set WHERE `+unusedFactSet)
	return err
}

// ensureFactSet on a chunk's prepared statements: the set is looked up first, as nearly
// every set a save links is already stored (the chunk holds the write lock, so it cannot
// appear between the two).
func (t *stageTx) ensureFactSet(instance, kind, key string) (id int64, fresh bool, err error) {
	err = t.queryRow(`SELECT id FROM fact_set WHERE instance_id=? AND kind=? AND content_key=?`, instance, kind, key).Scan(&id)
	if err != sql.ErrNoRows {
		return id, false, err
	}
	res, err := t.exec(`INSERT INTO fact_set(instance_id,kind,content_key) VALUES(?,?,?)`, instance, kind, key)
	if err != nil {
		return 0, false, err
	}
	id, err = res.LastInsertId()
	return id, err == nil, err
}

func ensureFactSet(tx *sql.Tx, instance, kind, key string) (id int64, fresh bool, err error) {
	res, err := tx.Exec(`INSERT INTO fact_set(instance_id,kind,content_key) VALUES(?,?,?) ON CONFLICT DO NOTHING`, instance, kind, key)
	if err != nil {
		return 0, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	err = tx.QueryRow(`SELECT id FROM fact_set WHERE instance_id=? AND kind=? AND content_key=?`, instance, kind, key).Scan(&id)
	return id, n > 0, err
}

// deleteInstanceFacts also supports migrations that predate fact sets.
func deleteInstanceFacts(tx *sql.Tx, instance string) error {
	var modern int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='fact_set'`).Scan(&modern); err != nil {
		return err
	}
	if modern == 0 {
		for _, table := range []string{"def_fact", "assembly_fact", "type_fact", "harmony_fact", "harmony_id"} {
			if _, err := tx.Exec(`DELETE FROM `+table+` WHERE instance_id=?`, instance); err != nil {
				return fmt.Errorf("delete %s: %w", table, err)
			}
		}
	}
	if _, err := tx.Exec(`DELETE FROM content_state WHERE instance_id=?`, instance); err != nil {
		return err
	}
	if modern != 0 {
		return pruneFactSets(tx)
	}
	return nil
}
