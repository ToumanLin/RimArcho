package store

import (
	"database/sql"
	"encoding/json"
	"time"
)

// Scan is one recorded scan.
type Scan struct {
	ID       int64
	EnvID    string // GameID; legacy output field name.
	Started  time.Time
	Finished time.Time
	Full     bool
	Stats    string
}

// Scans lists an installation's scans, newest first.
func (s *Store) Scans(gameID string, limit int) ([]*Scan, error) {
	return s.scans(``, gameID, limit)
}

// LastFinishedScan is the installation's newest finished scan, or nil. A scan that failed
// or was cut short keeps its row without a finish time.
func (s *Store) LastFinishedScan(gameID string) (*Scan, error) {
	list, err := s.scans(` AND finished_at IS NOT NULL`, gameID, 1)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return list[0], nil
}

// FirstFinishedScan is the installation's oldest finished scan that read every source, or
// nil. A scan that left sources out (stats "partial": a game-only scan) does not count: the
// Mods it did not read were not found yet.
func (s *Store) FirstFinishedScan(gameID string) (*Scan, error) {
	var id int64
	err := s.DB.QueryRow(`SELECT id FROM scan WHERE game_id=? AND finished_at IS NOT NULL
		AND coalesce(json_extract(stats, '$.partial'), 0)=0 ORDER BY id LIMIT 1`, gameID).Scan(&id)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.ScanByID(id)
}

func (s *Store) scans(where, gameID string, limit int) ([]*Scan, error) {
	rows, err := s.DB.Query(`SELECT id, game_id, started_at, coalesce(finished_at, 0), full, stats FROM scan
		WHERE game_id=?`+where+` ORDER BY id DESC LIMIT ?`, gameID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Scan
	for rows.Next() {
		var sc Scan
		var st, fin int64
		var full int
		if err := rows.Scan(&sc.ID, &sc.EnvID, &st, &fin, &full, &sc.Stats); err != nil {
			return nil, err
		}
		sc.Started, sc.Full = time.Unix(st, 0).UTC(), full != 0
		if fin != 0 {
			sc.Finished = time.Unix(fin, 0).UTC()
		}
		out = append(out, &sc)
	}
	return out, rows.Err()
}

// ScanByID returns a scan, or nil.
func (s *Store) ScanByID(id int64) (*Scan, error) {
	var sc Scan
	var st, fin int64
	var full int
	err := s.DB.QueryRow(`SELECT id, game_id, started_at, coalesce(finished_at, 0), full, stats FROM scan WHERE id=?`, id).
		Scan(&sc.ID, &sc.EnvID, &st, &fin, &full, &sc.Stats)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sc.Started, sc.Full = time.Unix(st, 0).UTC(), full != 0
	if fin != 0 {
		sc.Finished = time.Unix(fin, 0).UTC()
	}
	return &sc, nil
}

// DecodeStats unmarshals a scan's stats JSON into v.
func (sc *Scan) DecodeStats(v any) { json.Unmarshal([]byte(sc.Stats), v) }

// Event is a stored change event.
type Event struct {
	ID         int64
	ScanID     int64
	ScanTime   time.Time
	InstanceID string
	Kind       string
	Before     int64
	After      int64
	Detail     string
}

// EventFilter selects change events.
type EventFilter struct {
	EnvID       string   // GameID; legacy output field name.
	InstanceIDs []string // empty = all
	MinScan     int64    // inclusive
	MaxScan     int64    // inclusive, 0 = no bound
	SinceTime   time.Time
}

// Events returns matching change events, oldest scan first, in insertion order.
func (s *Store) Events(f EventFilter) ([]*Event, error) {
	q := `SELECT e.id, e.scan_id, sc.started_at, e.instance_id, e.kind, coalesce(e.before_snapshot, 0), coalesce(e.after_snapshot, 0), e.detail
		FROM change_event e JOIN scan sc ON sc.id = e.scan_id JOIN instance i ON i.id = e.instance_id
		WHERE i.game_id IN ('', ?) AND e.scan_id >= ?`
	args := []any{f.EnvID, f.MinScan}
	if f.MaxScan != 0 {
		q += ` AND e.scan_id <= ?`
		args = append(args, f.MaxScan)
	}
	if !f.SinceTime.IsZero() {
		q += ` AND sc.started_at >= ?`
		args = append(args, f.SinceTime.Unix())
	}
	if len(f.InstanceIDs) > 0 {
		q += ` AND e.instance_id IN (` + placeholders(len(f.InstanceIDs)) + `)`
		for _, id := range f.InstanceIDs {
			args = append(args, id)
		}
	}
	q += ` ORDER BY e.scan_id, e.id`
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Event
	for rows.Next() {
		var e Event
		var t int64
		if err := rows.Scan(&e.ID, &e.ScanID, &t, &e.InstanceID, &e.Kind, &e.Before, &e.After, &e.Detail); err != nil {
			return nil, err
		}
		e.ScanTime = time.Unix(t, 0).UTC()
		out = append(out, &e)
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	b := make([]byte, 0, 2*n)
	for i := 0; i < n; i++ {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, '?')
	}
	return string(b)
}

// Question is a stored identity question.
type Question struct {
	ID          int64
	EnvID       string // GameID; legacy output field name.
	ScanID      int64
	InstanceID  string
	SnapshotID  int64
	CandidateID string
	Summary     string // compact comparison recorded at question creation
	Score       float64
	Status      string // open | resolved
	Resolution  string // same | copy | unrelated
	ResolvedAt  time.Time
}

// Questions lists an environment's identity questions (open first unless all is false).
func (s *Store) Questions(gameID string, all bool) ([]*Question, error) {
	q := `SELECT id, game_id, scan_id, instance_id, observation_snapshot_id, candidate_instance_id, score, status, resolution,
		coalesce(resolved_at, 0), summary FROM identity_question WHERE game_id IN ('', ?)`
	if !all {
		q += ` AND status='open'`
	}
	q += ` ORDER BY id`
	rows, err := s.DB.Query(q, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Question
	for rows.Next() {
		var x Question
		var ra int64
		if err := rows.Scan(&x.ID, &x.EnvID, &x.ScanID, &x.InstanceID, &x.SnapshotID, &x.CandidateID, &x.Score, &x.Status, &x.Resolution, &ra, &x.Summary); err != nil {
			return nil, err
		}
		if ra != 0 {
			x.ResolvedAt = time.Unix(ra, 0).UTC()
		}
		out = append(out, &x)
	}
	return out, rows.Err()
}

// QuestionByID returns a question, or nil.
func (s *Store) QuestionByID(id int64) (*Question, error) {
	var x Question
	var ra int64
	err := s.DB.QueryRow(`SELECT id, game_id, scan_id, instance_id, observation_snapshot_id, candidate_instance_id, score, status, resolution,
		coalesce(resolved_at, 0), summary FROM identity_question WHERE id=?`, id).
		Scan(&x.ID, &x.EnvID, &x.ScanID, &x.InstanceID, &x.SnapshotID, &x.CandidateID, &x.Score, &x.Status, &x.Resolution, &ra, &x.Summary)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if ra != 0 {
		x.ResolvedAt = time.Unix(ra, 0).UTC()
	}
	return &x, err
}

// Lineage is a stored lineage.
type Lineage struct {
	ID        string
	PrimaryID string
	CreatedAt time.Time
}

// Lineages returns the lineages of the instances an environment sees, keyed by ID.
func (s *Store) Lineages(gameID string) (map[string]*Lineage, error) {
	rows, err := s.DB.Query(`SELECT id, coalesce(primary_instance_id, ''), created_at FROM lineage
		WHERE id IN (SELECT lineage_id FROM instance WHERE game_id IN ('', ?))`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*Lineage{}
	for rows.Next() {
		var l Lineage
		var c int64
		if err := rows.Scan(&l.ID, &l.PrimaryID, &c); err != nil {
			return nil, err
		}
		l.CreatedAt = time.Unix(c, 0).UTC()
		out[l.ID] = &l
	}
	return out, rows.Err()
}

// LocalUpdateTimes returns the scan that last observed a content update to
// each copy, in one read for the editor. As in Events, scan order determines
// recency even when the system clock moved backwards. A first sighting, a
// move or a change to the Workshop page is not a local update.
func (s *Store) LocalUpdateTimes(gameID string) (map[string]int64, error) {
	rows, err := s.DB.Query(`SELECT u.instance_id, sc.started_at FROM (
		SELECT e.instance_id, max(e.scan_id) AS scan_id
		FROM change_event e JOIN instance i ON i.id=e.instance_id
		WHERE e.kind='updated' AND i.game_id IN ('', ?) GROUP BY e.instance_id
	) u JOIN scan sc ON sc.id=u.scan_id WHERE sc.started_at>0`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var at int64
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		out[id] = at
	}
	return out, rows.Err()
}

// LastUpdate is the snapshots of Instance id's newest "updated" event.
func (s *Store) LastUpdate(id string) (before, after int64, ok bool) {
	err := s.DB.QueryRow(`SELECT coalesce(before_snapshot, 0), coalesce(after_snapshot, 0) FROM change_event
		WHERE instance_id = ? AND kind = 'updated' ORDER BY id DESC LIMIT 1`, id).Scan(&before, &after)
	return before, after, err == nil && after != 0
}

// Update is one "updated" change event's Instance and snapshots.
type Update struct {
	InstanceID    string
	Before, After int64
}

// RecentUpdates is the newest n "updated" events, one per Instance, newest first.
func (s *Store) RecentUpdates(n int) ([]Update, error) {
	rows, err := s.DB.Query(`SELECT instance_id, coalesce(before_snapshot, 0), coalesce(after_snapshot, 0) FROM change_event
		WHERE kind = 'updated' ORDER BY id DESC LIMIT ?`, 4*n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Update
	seen := map[string]bool{}
	for rows.Next() && len(out) < n {
		var u Update
		if err := rows.Scan(&u.InstanceID, &u.Before, &u.After); err != nil {
			return nil, err
		}
		if !seen[u.InstanceID] && u.After != 0 {
			seen[u.InstanceID] = true
			out = append(out, u)
		}
	}
	return out, rows.Err()
}
