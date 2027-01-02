package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Workspace is the list of a plan being edited (07 §1.2).
type Workspace struct {
	PlanID  int64
	Entries string // loadout.List encoded
	Groups  string // loadout.Groups encoded; "" for none
	// OriginVersion/OriginKind: where the workspace was last loaded from ("import",
	// "external", "checkout", "edited", "save"); a save right after a checkout is recorded
	// as "undo".
	OriginVersion int
	OriginKind    string
	// Conflict is an external version that was not loaded because the workspace had
	// unsaved edits (07 §4.3); 0 when none.
	Conflict int
	Updated  time.Time
}

// WorkspaceMoved says whether plan's stored workspace is no longer entries (another process
// edited the list, or saved or loaded a version into it), with a key that names the stored
// one (its time and length). The comparison runs in SQLite: the window's live poll asks every
// two seconds and the entries of a big list need not travel.
func (s *Store) WorkspaceMoved(planID int64, entries, groups string) (string, bool) {
	var up, n int64
	err := s.DB.QueryRow(`SELECT updated_at, length(entries)+length(mod_groups) FROM workspace WHERE plan_id=? AND (entries<>? OR mod_groups<>?)`, planID, entries, groups).Scan(&up, &n)
	if err != nil {
		return "", false // unchanged, missing or unreadable: nothing to follow
	}
	return fmt.Sprintf("%d:%d:%d", planID, up, n), true
}

// Workspace returns a plan's workspace, or nil.
func (s *Store) Workspace(planID int64) (*Workspace, error) {
	var w Workspace
	var up int64
	err := s.DB.QueryRow(`SELECT plan_id, entries, mod_groups, origin_version, origin_kind, conflict_version, updated_at FROM workspace WHERE plan_id=?`, planID).
		Scan(&w.PlanID, &w.Entries, &w.Groups, &w.OriginVersion, &w.OriginKind, &w.Conflict, &up)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	w.Updated = time.Unix(up, 0).UTC()
	return &w, err
}

// SetWorkspace upserts the workspace; the plan's "Last changed" time follows it.
func (s *Store) SetWorkspace(w *Workspace) error {
	if w.PlanID == 0 {
		return fmt.Errorf("store: workspace without a plan")
	}
	return s.inTx(func(tx *sql.Tx) error {
		if err := setWorkspace(tx, w); err != nil {
			return err
		}
		raw, err := stageMeta(tx, w.PlanID)
		if err != nil {
			return err
		}
		raw, err = pruneStage(raw, w.Entries)
		if err != nil {
			return err
		}
		return setStage(tx, w.PlanID, raw)
	})
}

func setWorkspace(tx *sql.Tx, w *Workspace) error {
	if _, err := tx.Exec(`INSERT INTO workspace(plan_id, entries, mod_groups, origin_version, origin_kind, conflict_version, updated_at) VALUES(?,?,?,?,?,?,?)
	ON CONFLICT(plan_id) DO UPDATE SET entries=excluded.entries, mod_groups=excluded.mod_groups, origin_version=excluded.origin_version,
	origin_kind=excluded.origin_kind, conflict_version=excluded.conflict_version, updated_at=excluded.updated_at`,
		w.PlanID, w.Entries, w.Groups, w.OriginVersion, w.OriginKind, w.Conflict, w.Updated.Unix()); err != nil {
		return err
	}
	_, err := tx.Exec(`UPDATE plan SET updated_at=max(updated_at, ?) WHERE id=?`, w.Updated.Unix(), w.PlanID)
	return err
}

// UndoLimit bounds each undo/redo stack.
const UndoLimit = 100

// PushStep pushes a workspace state, with the plan's present groups, onto its "undo" or
// "redo" stack.
func (s *Store) PushStep(planID int64, stack, entries, op string) error {
	return s.inTx(func(tx *sql.Tx) error {
		if err := lockHistory(tx); err != nil {
			return err
		}
		stage, err := stageMeta(tx, planID)
		if err != nil {
			return err
		}
		stage, err = pruneStage(stage, entries)
		if err != nil {
			return err
		}
		groups, err := groupsOf(tx, planID)
		if err != nil {
			return err
		}
		return pushStep(tx, planID, stack, entries, groups, op, stage)
	})
}

func pushStep(tx *sql.Tx, planID int64, stack, entries, groups, op, stage string) error {
	if _, err := tx.Exec(`INSERT INTO workspace_undo(plan_id, stack, entries, mod_groups, op, staging) VALUES(?,?,?,?,?,?)`, planID, stack, entries, groups, op, stage); err != nil {
		return err
	}
	_, err := tx.Exec(`DELETE FROM workspace_undo WHERE plan_id=? AND stack=? AND id NOT IN
		(SELECT id FROM workspace_undo WHERE plan_id=? AND stack=? ORDER BY id DESC LIMIT ?)`, planID, stack, planID, stack, UndoLimit)
	return err
}

// PopStep pops the newest state of a stack; ok is false when the stack is empty.
func (s *Store) PopStep(planID int64, stack string) (entries, op string, ok bool, err error) {
	var id int64
	err = s.DB.QueryRow(`SELECT id, entries, op FROM workspace_undo WHERE plan_id=? AND stack=? ORDER BY id DESC LIMIT 1`, planID, stack).Scan(&id, &entries, &op)
	if err == sql.ErrNoRows {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	_, err = s.DB.Exec(`DELETE FROM workspace_undo WHERE id=?`, id)
	return entries, op, true, err
}

// Step is one stored workspace state of an undo or redo stack.
type Step struct {
	ID      int64
	Entries string
	Groups  string
	Op      string
	Staging *string // nil: legacy entries-only step; empty string: no stage meta row
}

// PeekStep reads the newest complete state without moving either stack.
func (s *Store) PeekStep(planID int64, stack string) (*Step, error) {
	var x Step
	err := s.DB.QueryRow(`SELECT id,entries,mod_groups,op,staging FROM workspace_undo WHERE plan_id=? AND stack=? ORDER BY id DESC LIMIT 1`, planID, stack).Scan(&x.ID, &x.Entries, &x.Groups, &x.Op, &x.Staging)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &x, err
}

// NewestStep is the id of the step added last to any list's undo or redo stack; 0 without one.
func (s *Store) NewestStep() int64 {
	var id int64
	s.DB.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM workspace_undo`).Scan(&id)
	return id
}

// Steps lists a stack, newest first.
func (s *Store) Steps(planID int64, stack string) ([]Step, error) {
	rows, err := s.DB.Query(`SELECT id, entries, mod_groups, op, staging FROM workspace_undo WHERE plan_id=? AND stack=? ORDER BY id DESC`, planID, stack)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var x Step
		if err := rows.Scan(&x.ID, &x.Entries, &x.Groups, &x.Op, &x.Staging); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// StepStacks sums up a plan's undo and redo stacks: each one's size and its oldest and
// newest ids. Steps are only added at and trimmed from the ends, so it changes whenever
// what Steps reads does.
func (s *Store) StepStacks(planID int64) (string, error) {
	rows, err := s.DB.Query(`SELECT stack, count(*), min(id), max(id) FROM workspace_undo WHERE plan_id=? GROUP BY stack ORDER BY stack`, planID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var out strings.Builder
	for rows.Next() {
		var stack string
		var n, lo, hi int64
		if err := rows.Scan(&stack, &n, &lo, &hi); err != nil {
			return "", err
		}
		fmt.Fprintf(&out, "%s:%d:%d:%d;", stack, n, lo, hi)
	}
	return out.String(), rows.Err()
}

// LastStepID is the id of the newest state of a stack (0 when empty).
func (s *Store) LastStepID(planID int64, stack string) int64 {
	var id int64
	s.DB.QueryRow(`SELECT coalesce(max(id), 0) FROM workspace_undo WHERE plan_id=? AND stack=?`, planID, stack).Scan(&id)
	return id
}

// StepsAfter is how many states of a stack are newer than id.
func (s *Store) StepsAfter(planID int64, stack string, id int64) int {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM workspace_undo WHERE plan_id=? AND stack=? AND id > ?`, planID, stack, id).Scan(&n)
	return n
}

// DeleteStepsAfter removes the states of a stack newer than id.
func (s *Store) DeleteStepsAfter(planID int64, stack string, id int64) error {
	_, err := s.DB.Exec(`DELETE FROM workspace_undo WHERE plan_id=? AND stack=? AND id > ?`, planID, stack, id)
	return err
}

// StepCount returns the size of a stack.
func (s *Store) StepCount(planID int64, stack string) int {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM workspace_undo WHERE plan_id=? AND stack=?`, planID, stack).Scan(&n)
	return n
}

// ClearSteps empties a stack.
func (s *Store) ClearSteps(planID int64, stack string) error {
	_, err := s.DB.Exec(`DELETE FROM workspace_undo WHERE plan_id=? AND stack=?`, planID, stack)
	return err
}

// Version is a saved version v<n> of a plan (07 §3); numbers count per plan.
type Version struct {
	N           int
	Created     time.Time
	Source      string // import | external | user | undo | launch
	Entries     string
	Groups      string // loadout.Groups encoded; "" for none
	GameVersion string // the version string the list was written with / read from
	Note        string
}

// AddVersion appends a version to a plan and returns its number.
func (s *Store) AddVersion(planID int64, v *Version) (int, error) {
	var n int
	s.DB.QueryRow(`SELECT coalesce(max(n), 0) FROM loadout_version WHERE plan_id=?`, planID).Scan(&n)
	n++
	_, err := s.DB.Exec(`INSERT INTO loadout_version(plan_id, n, created_at, source, entries, mod_groups, game_version, note) VALUES(?,?,?,?,?,?,?,?)`,
		planID, n, v.Created.Unix(), v.Source, v.Entries, v.Groups, v.GameVersion, v.Note)
	v.N = n
	return n, err
}

const versionCols = `n, created_at, source, entries, mod_groups, game_version, note`

func scanVersion(row interface{ Scan(...any) error }) (*Version, error) {
	var v Version
	var c int64
	if err := row.Scan(&v.N, &c, &v.Source, &v.Entries, &v.Groups, &v.GameVersion, &v.Note); err != nil {
		return nil, err
	}
	v.Created = time.Unix(c, 0).UTC()
	return &v, nil
}

// HistoryKey is the meta key of the version a plan's history starts at since it was cleared
// (ClearHistory).
func HistoryKey(plan int64) string { return fmt.Sprintf("history-from:%d", plan) }

// sinceCleared leaves out the versions from before the history was cleared.
const sinceCleared = ` AND n >= coalesce((SELECT CAST(value AS INTEGER) FROM meta WHERE key='history-from:'||plan_id), 0)`

// Versions lists a plan's versions, newest first, without those from before its history was
// cleared.
func (s *Store) Versions(planID int64) ([]*Version, error) { return s.versions(planID, sinceCleared) }

// AllVersions are also the older ones a cleared history left for what refers to them: the
// lists of games played, and questions still open.
func (s *Store) AllVersions(planID int64) ([]*Version, error) { return s.versions(planID, "") }

// ClearHistory empties a plan's undo and redo steps and removes its versions but the newest.
// An older one that keep names, or that a launch was played with (Mods' last played dates and
// that game's log read it), stays in the database and is no longer listed.
func (s *Store) ClearHistory(planID int64, keep []int) error {
	return s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM workspace_undo WHERE plan_id=?`, planID); err != nil {
			return err
		}
		var newest int
		if err := tx.QueryRow(`SELECT coalesce(max(n), 0) FROM loadout_version WHERE plan_id=?`, planID).Scan(&newest); err != nil || newest == 0 {
			return err
		}
		q, args := `DELETE FROM loadout_version WHERE plan_id=?1 AND n NOT IN (SELECT version_n FROM launch WHERE plan_id=?1) AND n NOT IN (?2`, []any{planID, newest}
		for _, n := range keep {
			q, args = q+`,?`, append(args, n)
		}
		if _, err := tx.Exec(q+`)`, args...); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, HistoryKey(planID), fmt.Sprint(newest))
		return err
	})
}

// WrittenVersions are the versions of a plan that a game's ModsConfig.xml was last written
// with.
func (s *Store) WrittenVersions(planID int64) ([]int, error) {
	rows, err := s.DB.Query(`SELECT writer_version FROM modsconfig_state WHERE writer_plan=?`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Store) versions(planID int64, where string) ([]*Version, error) {
	rows, err := s.DB.Query(`SELECT `+versionCols+` FROM loadout_version WHERE plan_id=?`+where+` ORDER BY n DESC`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Version
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Version returns v<n> of a plan, or nil.
func (s *Store) Version(planID int64, n int) (*Version, error) {
	v, err := scanVersion(s.DB.QueryRow(`SELECT `+versionCols+` FROM loadout_version WHERE plan_id=? AND n=?`, planID, n))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return v, err
}

// LatestVersion returns a plan's newest version, or nil.
func (s *Store) LatestVersion(planID int64) (*Version, error) {
	v, err := scanVersion(s.DB.QueryRow(`SELECT `+versionCols+` FROM loadout_version WHERE plan_id=? ORDER BY n DESC LIMIT 1`, planID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return v, err
}

// VersionCount is the number of versions Versions lists.
func (s *Store) VersionCount(planID int64) int {
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM loadout_version WHERE plan_id=?`+sinceCleared, planID).Scan(&n)
	return n
}

// UserRule is a stored user rule (08 §2.1); A and B are lineage IDs.
type UserRule struct {
	ID      int64
	Kind    string
	A, B    string
	Target  string
	Note    string
	Created time.Time
}

// AddRule stores a rule and returns its ID. IDs are never reused (r:<n> stays unambiguous
// in notes and scripts after a rule is removed).
func (s *Store) AddRule(envID string, r *UserRule) (int64, error) {
	var seq, maxID int64
	fmt.Sscan(s.Meta("rule_seq"), &seq)
	s.DB.QueryRow(`SELECT coalesce(max(id), 0) FROM user_rule`).Scan(&maxID)
	r.ID = max(seq, maxID) + 1
	if _, err := s.DB.Exec(`INSERT INTO user_rule(id, environment_id, kind, a_lineage, b_lineage, target, note, created_at) VALUES(?,?,?,?,?,?,?,?)`,
		r.ID, Shared, r.Kind, r.A, r.B, r.Target, r.Note, r.Created.Unix()); err != nil {
		return 0, err
	}
	return r.ID, s.SetMeta("rule_seq", fmt.Sprint(r.ID))
}

// Rules lists the user rules. They are global (03 §2 item 6): envID is kept for the callers.
func (s *Store) Rules(envID string) ([]*UserRule, error) {
	rows, err := s.DB.Query(`SELECT id, kind, a_lineage, b_lineage, target, note, created_at FROM user_rule ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*UserRule
	for rows.Next() {
		var r UserRule
		var c int64
		if err := rows.Scan(&r.ID, &r.Kind, &r.A, &r.B, &r.Target, &r.Note, &c); err != nil {
			return nil, err
		}
		r.Created = time.Unix(c, 0).UTC()
		out = append(out, &r)
	}
	return out, rows.Err()
}

// UpdateRule replaces a rule's kind, mods, target and note; its ID and creation time
// stay, so r:<n> keeps naming it. It reports whether the rule exists.
func (s *Store) UpdateRule(r *UserRule) (bool, error) {
	res, err := s.DB.Exec(`UPDATE user_rule SET kind=?, a_lineage=?, b_lineage=?, target=?, note=? WHERE id=?`, r.Kind, r.A, r.B, r.Target, r.Note, r.ID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RestoreRule puts a removed rule back with its own ID (the GUI's undo after a removal):
// r:<n> still names that rule only.
func (s *Store) RestoreRule(r *UserRule) error {
	_, err := s.DB.Exec(`INSERT INTO user_rule(id, environment_id, kind, a_lineage, b_lineage, target, note, created_at) VALUES(?,?,?,?,?,?,?,?)`,
		r.ID, Shared, r.Kind, r.A, r.B, r.Target, r.Note, r.Created.Unix())
	return err
}

// RemoveRule deletes a rule; it reports whether one was deleted.
func (s *Store) RemoveRule(envID string, id int64) (bool, error) {
	res, err := s.DB.Exec(`DELETE FROM user_rule WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// AllAliases maps instance ID → alias locations for an environment.
func (s *Store) AllAliases(gameID string) (map[string][]Alias, error) {
	rows, err := s.DB.Query(`SELECT a.instance_id, a.source_id, s.label, a.rel_path, a.real_path FROM instance_alias a
		JOIN source s ON s.id=a.source_id JOIN instance i ON i.id=a.instance_id WHERE i.game_id IN ('', ?) ORDER BY s.label, a.rel_path`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Alias{}
	for rows.Next() {
		var id string
		var a Alias
		if err := rows.Scan(&id, &a.SourceID, &a.SourceLabel, &a.Rel, &a.RealPath); err != nil {
			return nil, err
		}
		out[id] = append(out[id], a)
	}
	return out, rows.Err()
}

// LaunchBefore returns the newest launch at or before t: its method ("steam", "direct",
// "pack:<name>") and time; "" when there is none.
func (s *Store) LaunchBefore(envID string, t time.Time) (string, time.Time) {
	var m sql.NullString
	var at sql.NullInt64
	s.DB.QueryRow(`SELECT method, started_at FROM launch WHERE environment_id=? AND started_at<=? ORDER BY started_at DESC, rowid DESC LIMIT 1`, envID, t.Unix()).Scan(&m, &at)
	if !m.Valid || !at.Valid {
		return "", time.Time{}
	}
	return m.String, time.Unix(at.Int64, 0).UTC()
}
