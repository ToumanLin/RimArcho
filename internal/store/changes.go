package store

import (
	"database/sql"
	"sort"
	"strings"
)

// What the change history (16 §2.9) reads of stored snapshots: the declaration and Workshop
// time of the two ends of a mod's changes, and their file lists.

// SnapInfo is a stored snapshot's declaration and size.
type SnapInfo struct {
	ID             int64
	DeclBlob       string
	ACFTimeUpdated int64
	TotalSize      int64
}

// SnapInfos loads snapshots by ID (missing ones are left out).
func (s *Store) SnapInfos(ids []int64) (map[int64]*SnapInfo, error) {
	out := map[int64]*SnapInfo{}
	var args []any
	seen := map[int64]bool{}
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			args = append(args, id)
		}
	}
	for len(args) > 0 {
		n := min(len(args), 400)
		rows, err := s.DB.Query(`SELECT id, decl_blob, acf_time_updated, total_size FROM snapshot WHERE id IN (`+placeholders(n)+`)`, args[:n]...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var x SnapInfo
			if err := rows.Scan(&x.ID, &x.DeclBlob, &x.ACFTimeUpdated, &x.TotalSize); err != nil {
				rows.Close()
				return nil, err
			}
			out[x.ID] = &x
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		args = args[n:]
	}
	return out, nil
}

// SnapFile is one file of a stored snapshot: its path as found, size, and hash (semantic
// files only).
type SnapFile struct {
	Rel  string
	Size int64
	Hash []byte
}

// SnapshotFiles lists a snapshot's files keyed by lower-cased path (nil, nil when the
// snapshot has none stored): its manifest rows and its block (04 §4), taken in path order as
// the rows alone were before v28, so paths that differ only in case resolve the same way.
func (s *Store) SnapshotFiles(id int64) (map[string]SnapFile, error) {
	rows, err := s.DB.Query(`SELECT rel_path, size, hash FROM snapshot_file WHERE snapshot_id=?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var fs []SnapFile
	for rows.Next() {
		var f SnapFile
		if err := rows.Scan(&f.Rel, &f.Size, &f.Hash); err != nil {
			return nil, err
		}
		fs = append(fs, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var data []byte
	switch err := s.DB.QueryRow(`SELECT data FROM snapshot_list WHERE snapshot_id=?`, id).Scan(&data); err {
	case nil:
		if err := decodeList(data, func(rel string, size int64) { fs = append(fs, SnapFile{Rel: rel, Size: size}) }); err != nil {
			return nil, err
		}
		sort.SliceStable(fs, func(i, j int) bool { return fs[i].Rel < fs[j].Rel })
	case sql.ErrNoRows:
	default:
		return nil, err
	}
	if len(fs) == 0 {
		return nil, nil
	}
	out := make(map[string]SnapFile, len(fs))
	for _, f := range fs {
		out[strings.ToLower(f.Rel)] = f
	}
	return out, nil
}

// PreviousSnapshotHash is the content hash of the instance's snapshot before the one with id
// (nil when there is none): what the Mod was before its latest change (05 §5.7 "Context").
func (s *Store) PreviousSnapshotHash(instance string, id int64) ([]byte, error) {
	var h []byte
	err := s.DB.QueryRow(`SELECT snapshot_hash FROM snapshot WHERE instance_id=? AND id<? ORDER BY id DESC LIMIT 1`, instance, id).Scan(&h)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return h, err
}

// SnapshotWorkshopTime is the Workshop time (the ACF's time_updated) of instance's snapshot
// with hash, and the origin marker that snapshot carried; ok is false when no such snapshot
// is kept. A local copy's origin names the snapshot it was copied from (GitHub #80).
func (s *Store) SnapshotWorkshopTime(instanceID string, hash []byte) (t int64, origin string, ok bool) {
	err := s.DB.QueryRow(`SELECT acf_time_updated, origin FROM snapshot WHERE instance_id=? AND snapshot_hash=? ORDER BY id DESC LIMIT 1`, instanceID, hash).Scan(&t, &origin)
	return t, origin, err == nil
}
