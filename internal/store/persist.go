package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// BeginScan records the start of a scan and returns its ID.
func (s *Store) BeginScan(gameID string, started time.Time, full bool) (int64, error) {
	f := 0
	if full {
		f = 1
	}
	res, err := s.DB.Exec(`INSERT INTO scan(game_id, started_at, full) VALUES(?,?,?)`, gameID, started.Unix(), f)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// FinishScan records the end of a scan with its statistics (JSON).
func (s *Store) FinishScan(scanID int64, finished time.Time, stats any) error {
	b, _ := json.Marshal(stats)
	_, err := s.DB.Exec(`UPDATE scan SET finished_at=?, stats=? WHERE id=?`, finished.Unix(), string(b), scanID)
	return err
}

// declReparsed: unchanged files whose dependencies now read differently, because the parser
// learned a field (alternativePackageIds). The stored declaration is brought up to date in
// place; a new snapshot would record an update the mod never had. The same files give the
// same declaration, so this happens once after an upgrade.
func declReparsed(prev, now scan.Decl) bool {
	if now.ParseError != "" || prev.ParseError != "" || now.PackageID != prev.PackageID {
		return false
	}
	return !reflect.DeepEqual(prev.Dependencies, now.Dependencies) || !reflect.DeepEqual(prev.DependenciesByVersion, now.DependenciesByVersion)
}

// refreshDecl brings an unchanged snapshot's stored declaration up to date in place after a
// parser or derivation upgrade (declReparsed, derivedMoved), adding a changed derived ID to
// moved.
func refreshDecl(tx *sql.Tx, a *identity.Assignment, moved []derivedMove) ([]derivedMove, error) {
	prev, now := a.Prev.Decl, a.Obs.Decl
	switch {
	case derivedMoved(prev, now):
		blob, _ := json.Marshal(now)
		if _, err := tx.Exec(`UPDATE snapshot SET decl_blob=?, package_id=? WHERE id=?`, string(blob), now.PackageID, a.Prev.ID); err != nil {
			return moved, err
		}
		return append(moved, derivedMove{old: prev.PackageID, new: now.PackageID, instance: a.InstanceID}), nil
	case declReparsed(prev, now):
		blob, _ := json.Marshal(now)
		_, err := tx.Exec(`UPDATE snapshot SET decl_blob=? WHERE id=?`, string(blob), a.Prev.ID)
		return moved, err
	}
	return moved, nil
}

// keepSnapshot brings the unchanged snapshot of a matched instance up to date in place: its
// declaration after a parser upgrade (refreshDecl), Steam's ACF time and size after a page-only
// edit (identity.Assignment.RefreshACF, #57), and the file cache when only mtimes moved.
func keepSnapshot(tx *sql.Tx, a *identity.Assignment, moved []derivedMove) ([]derivedMove, error) {
	ob, snapID := a.Obs, a.Prev.ID
	moved, err := refreshDecl(tx, a, moved)
	if err != nil {
		return moved, err
	}
	if a.RefreshACF {
		if _, err = tx.Exec(`UPDATE snapshot SET acf_time_updated=?, acf_size=? WHERE id=?`, ob.ACF.TimeUpdated, ob.ACF.Size, snapID); err != nil {
			return moved, err
		}
	}
	if ob.FP.Hashed > 0 && ob.FP.Files != nil {
		// Same content, newer mtimes: refresh the cache so the next scan can skip hashing.
		if _, err = deleteFiles(tx, `=?`, snapID); err != nil {
			return moved, err
		}
		err = insertFiles(tx, snapID, ob.FP.Files)
	}
	return moved, err
}

// insertSnapshot writes a snapshot and its manifest; returns the snapshot ID. A released
// manifest (unchanged content, new external state) is copied from prevSnap.
func insertSnapshot(tx *sql.Tx, instanceID string, scanID int64, ob *scan.Observation, prevSnap int64) (int64, error) {
	d := ob.Decl
	blob, _ := json.Marshal(d)
	origin := ""
	if ob.Origin != nil {
		b, _ := json.Marshal(ob.Origin)
		origin = string(b)
	}
	var manifest string
	var acfTime, acfSize int64
	if ob.ACF != nil {
		manifest, acfTime, acfSize = ob.ACF.Manifest, ob.ACF.TimeUpdated, ob.ACF.Size
	}
	h := ob.FP.SnapshotHash
	copied := ob.FP.Files == nil && ob.FP.Count > 0
	var kinds int
	var langs string
	if copied { // same paths as prevSnap
		if err := tx.QueryRow(`SELECT kinds, langs FROM snapshot WHERE id=?`, prevSnap).Scan(&kinds, &langs); err != nil && err != sql.ErrNoRows {
			return 0, err
		}
	} else {
		rels := make([]string, len(ob.FP.Files))
		for i, f := range ob.FP.Files {
			rels[i] = f.Rel
		}
		kinds, langs = deriveContent(rels)
	}
	res, err := tx.Exec(`INSERT INTO snapshot(instance_id, scan_id, snapshot_hash, package_id, package_id_raw, name, authors,
		workshop_id_declared, supported_versions, decl_blob, acf_manifest, acf_time_updated, acf_size, git_head, origin,
		file_count, total_size, semantic_count, kinds, langs) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		instanceID, scanID, h[:], d.PackageID, d.PackageIDRaw, d.Name, strings.Join(d.Authors, ", "), d.PublishedFileID,
		strings.Join(d.SupportedVersions, " "), string(blob), manifest, acfTime, acfSize, ob.GitHead, origin,
		ob.FP.Count, ob.FP.TotalSize, len(ob.FP.Semantic), kinds, langs)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if copied {
		return id, copyFiles(tx, id, prevSnap)
	}
	return id, insertFiles(tx, id, ob.FP.Files)
}

// ApplyScan persists one reconciliation result in a single transaction.
func (s *Store) ApplyScan(gameID string, scanID int64, now time.Time, res *identity.Result, scanned []string) (err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()
	if err = scannedMeanwhile(tx, res); err != nil {
		return err
	}
	ts := now.Unix()
	// An instance belongs where its source does: a shared mod folder's to every environment
	// (game_id ''), Data/ and Mods/ to the installation (03 §2).
	srcEnv := map[string]string{}
	if err = eachRow(tx, `SELECT id, game_id FROM source`, func(r *sql.Rows) error {
		var id, e string
		if err := r.Scan(&id, &e); err != nil {
			return err
		}
		srcEnv[id] = e
		return nil
	}); err != nil {
		return err
	}
	instEnv := map[string]string{}
	snapOf := map[*identity.Assignment]int64{}
	var moved []derivedMove
	// Refresh aliases only in the sources actually enumerated. This also drops
	// vanished links of shared instances that did not appear in this partial scan.
	if len(scanned) > 0 {
		args := make([]any, len(scanned))
		for i, id := range scanned {
			args[i] = id
		}
		if _, err = tx.Exec(`DELETE FROM instance_alias WHERE source_id IN (`+placeholders(len(scanned))+`)`, args...); err != nil {
			return err
		}
	}
	for _, a := range res.Assignments {
		ob := a.Obs
		instEnv[a.InstanceID] = srcEnv[ob.Loc.SourceID]
		if a.NewLineage {
			if _, err = tx.Exec(`INSERT INTO lineage(id, environment_id, primary_instance_id, created_at) VALUES(?,?,?,?)`,
				a.LineageID, Shared, a.InstanceID, ts); err != nil {
				return err
			}
		}
		residue := 0
		if ob.Residue {
			residue = 1
			if ob.ResidueUnconfirmed {
				residue = ResidueUnconfirmed
			}
		}
		unloadable := ob.Unloadable
		if a.Known == nil {
			if _, err = tx.Exec(`INSERT INTO instance(id, game_id, lineage_id, lineage_basis, source_id, rel_path, real_path, status,
				residue, unloadable, first_seen, last_seen) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
				a.InstanceID, instEnv[a.InstanceID], a.LineageID, a.LineageBasis, ob.Loc.SourceID, ob.Loc.Rel, ob.RealPath, identity.Live, residue, unloadable, ts, ts); err != nil {
				return err
			}
		} else {
			// An unreadable workshop manifest says nothing about subscriptions: keep the stored residue.
			if _, err = tx.Exec(`UPDATE instance SET game_id=?, source_id=?, rel_path=?, real_path=?, status=?,
				residue=CASE WHEN ? THEN residue ELSE ? END, unloadable=?, last_seen=?, tombstone_at=NULL WHERE id=?`,
				instEnv[a.InstanceID], ob.Loc.SourceID, ob.Loc.Rel, ob.RealPath, identity.Live, ob.ResidueUnknown, residue, unloadable, ts, a.InstanceID); err != nil {
				return err
			}
		}
		var snapID int64
		switch {
		case a.NeedSnapshot:
			var prevSnap int64
			if a.Prev != nil {
				prevSnap = a.Prev.ID
			}
			if snapID, err = insertSnapshot(tx, a.InstanceID, scanID, ob, prevSnap); err != nil {
				return err
			}
			moved = append(moved, changedMove(a)...)
			if _, err = tx.Exec(`UPDATE instance SET current_snapshot_id=? WHERE id=?`, snapID, a.InstanceID); err != nil {
				return err
			}
		default:
			snapID = a.Prev.ID
			if moved, err = keepSnapshot(tx, a, moved); err != nil {
				return err
			}
		}
		snapOf[a] = snapID
		for _, al := range ob.Aliases {
			if _, err = tx.Exec(`INSERT OR REPLACE INTO instance_alias(instance_id, source_id, rel_path, real_path) VALUES(?,?,?,?)`,
				a.InstanceID, al.SourceID, al.Rel, ob.RealPath); err != nil {
				return err
			}
		}
	}
	if err = remapDerivedIDs(tx, moved); err != nil {
		return err
	}
	for _, k := range res.Disappeared {
		if _, err = tx.Exec(`UPDATE instance SET status=?, tombstone_at=? WHERE id=?`, identity.Tombstone, ts, k.ID); err != nil {
			return err
		}
	}
	for _, e := range res.Events {
		var before, after any
		if e.Before != 0 {
			before = e.Before
		}
		if e.After != nil {
			after = snapOf[e.After]
		}
		if _, err = tx.Exec(`INSERT INTO change_event(scan_id, instance_id, kind, before_snapshot, after_snapshot, detail) VALUES(?,?,?,?,?,?)`,
			scanID, e.InstanceID, e.Kind, before, after, e.Detail); err != nil {
			return err
		}
	}
	questionIDs := map[*identity.Question]int64{}
	for _, q := range res.Questions {
		var inserted sql.Result
		if inserted, err = tx.Exec(`INSERT INTO identity_question(game_id, scan_id, instance_id, observation_snapshot_id, candidate_instance_id, score)
			VALUES(?,?,?,?,?,?)`, instEnv[q.New.InstanceID], scanID, q.New.InstanceID, snapOf[q.New], q.Candidate.ID, q.Score); err != nil {
			return err
		}
		questionIDs[q], err = inserted.LastInsertId()
		if err != nil {
			return err
		}
		if err := saveQuestionSummary(tx, &Question{ID: questionIDs[q], ScanID: scanID, InstanceID: q.New.InstanceID, SnapshotID: snapOf[q.New], CandidateID: q.Candidate.ID}); err != nil {
			return err
		}
	}
	removed, checkErr := recheckQuestions(tx, gameID)
	if checkErr != nil {
		return checkErr
	}
	res.Questions = slices.DeleteFunc(res.Questions, func(q *identity.Question) bool { return removed[questionIDs[q]] })
	if err = recomputePrimaries(tx, gameID); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrScannedMeanwhile: another scan recorded a folder this one also found new, after this one
// read what is known. Reconciling again with what is known now gives the folder one record.
var ErrScannedMeanwhile = errors.New("another scan recorded the same new Mod folders")

// scannedMeanwhile takes the write lock, then refuses res when a folder it calls new has a
// live record res knows nothing of.
func scannedMeanwhile(tx *sql.Tx, res *identity.Result) error {
	if _, err := tx.Exec(`UPDATE meta SET value=value WHERE key='schema_version'`); err != nil {
		return err
	}
	fresh, handled := map[string]bool{}, map[string]bool{}
	for _, a := range res.Assignments {
		if a.Known == nil {
			fresh[a.Obs.Loc.Key()] = true
		} else {
			handled[a.InstanceID] = true
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	for _, k := range res.Disappeared {
		handled[k.ID] = true
	}
	return eachRow(tx, `SELECT id, source_id, rel_path FROM instance WHERE tombstone_at IS NULL`, func(r *sql.Rows) error {
		var id, src, rel string
		if err := r.Scan(&id, &src, &rel); err != nil {
			return err
		}
		if fresh[scan.LocKey(src, rel)] && !handled[id] {
			return ErrScannedMeanwhile
		}
		return nil
	})
}

// recomputePrimaries sets each lineage's primary instance (04 §3): a live instance before a
// tombstone, then a workshop-like source, then the earliest first_seen. Empty lineages are
// deleted. Lineages are shared by every environment (03 §2), so this runs over all of them;
// gameID is kept for the callers.
func recomputePrimaries(tx *sql.Tx, gameID string) error { return recomputeAllPrimaries(tx) }

func recomputeAllPrimaries(tx *sql.Tx) error {
	return recomputePrimary(tx, "")
}

func recomputePrimary(tx *sql.Tx, lineage string) error {
	q := `SELECT i.id, i.lineage_id, i.status, s.kind, i.first_seen, coalesce(l.primary_instance_id, '')
		FROM instance i JOIN source s ON s.id=i.source_id JOIN lineage l ON l.id=i.lineage_id`
	var args []any
	if lineage != "" {
		q += ` WHERE i.lineage_id=?`
		args = append(args, lineage)
	}
	rows, err := tx.Query(q, args...)
	if err != nil {
		return err
	}
	type row struct {
		id, lineage, status string
		kind                source.Kind
		first               int64
	}
	byLineage := map[string][]row{}
	cur := map[string]string{}
	for rows.Next() {
		var r row
		var kind, p string
		if err := rows.Scan(&r.id, &r.lineage, &r.status, &kind, &r.first, &p); err != nil {
			rows.Close()
			return err
		}
		r.kind = source.Kind(kind)
		byLineage[r.lineage] = append(byLineage[r.lineage], r)
		cur[r.lineage] = p
	}
	rows.Close()
	for lin, rs := range byLineage {
		sort.Slice(rs, func(i, j int) bool {
			a, b := rs[i], rs[j]
			if (a.status == identity.Live) != (b.status == identity.Live) {
				return a.status == identity.Live
			}
			if a.kind.WorkshopLike() != b.kind.WorkshopLike() {
				return a.kind.WorkshopLike()
			}
			if a.first != b.first {
				return a.first < b.first
			}
			return a.id < b.id
		})
		if cur[lin] == rs[0].id {
			continue
		}
		if _, err := tx.Exec(`UPDATE lineage SET primary_instance_id=? WHERE id=?`, rs[0].id, lin); err != nil {
			return err
		}
	}
	if lineage == "" {
		_, err = tx.Exec(`DELETE FROM lineage WHERE id NOT IN (SELECT lineage_id FROM instance)`)
	}
	return err
}

// RecomputePrimaries is recomputePrimaries in its own transaction.
func (s *Store) RecomputePrimaries(gameID string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	if err := recomputePrimaries(tx, gameID); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}
