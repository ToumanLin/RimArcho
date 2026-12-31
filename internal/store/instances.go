package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/identity"
	"github.com/ToumanLin/RimArcho/internal/scan"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// Mod is an Instance joined with its source and current snapshot, for queries and output.
type Mod struct {
	// Player data of the lineage (07 §6.1), filled by the app's index.
	Alias, Note string
	Category    string // the player's category (app.CategoryKeys), "" for the automatic one
	Tags        []string
	TagsUp      []string // the parents of its sub-tags it does not carry (InTags)

	ID           string
	LineageID    string
	LineageBasis string
	SourceID     string
	SourceLabel  string
	Kind         source.Kind
	Rel          string
	RealPath     string
	Status       string
	Residue      bool
	// ResidueUnconfirmed: only Steam's manifest says the folder is no longer subscribed;
	// the Steam client was not running to confirm it (stored as residue = 2, GitHub #59).
	ResidueUnconfirmed bool
	Unloadable         string // "about-disabled" etc.
	FirstSeen          time.Time
	LastSeen           time.Time
	TombstoneAt        time.Time

	SnapID            int64
	SnapHash          []byte
	PackageID         string
	PackageIDRaw      string
	Name              string
	Authors           string
	DeclaredWorkshop  string
	SupportedVersions string
	DeclBlob          string // set by full queries; others load it on demand (Decl, LoadDecls)
	ACFManifest       string
	ACFTimeUpdated    int64
	ACFSize           int64
	GitHead           string // observed HEAD fingerprint, including Workshop uploads; not a source kind
	Origin            string
	FileCount         int
	TotalSize         int64
	SemanticCount     int

	// An index's Mods can be shared by several sessions of one process (17 §7.3), so the
	// lazily loaded declaration and the connection it is read from are atomic. Nothing
	// else in a Mod changes once its index is built.
	lazy  atomic.Pointer[string] // declaration loaded on demand
	store atomic.Pointer[Store]  // where Decl loads it; must stay open while the Mod is used
}

// BindMods makes later lazy declaration reads of mods use s, for example when the
// connection they came from is about to close.
func (s *Store) BindMods(mods []*Mod) {
	for _, m := range mods {
		if m.store.Load() != s {
			m.store.Store(s)
		}
	}
}

// declBlob is the declaration loaded so far ("" when not yet loaded).
func (m *Mod) declBlob() string {
	if m.DeclBlob != "" {
		return m.DeclBlob
	}
	if p := m.lazy.Load(); p != nil {
		return *p
	}
	return ""
}

// DeclLoaded reports whether the declaration is in memory.
func (m *Mod) DeclLoaded() bool { return m.declBlob() != "" }

// ForgetDecl drops a declaration loaded on demand (tests and memory measurements).
func (m *Mod) ForgetDecl() { m.lazy.Store(nil) }

// WorkshopID is the folder name under workshop-like sources, else the declared ID.
func (m *Mod) WorkshopID() string {
	if m.Kind.WorkshopLike() {
		return m.Rel
	}
	return m.DeclaredWorkshop
}

// DisplayName falls back to the folder name when About.xml has no <name>.
func (m *Mod) DisplayName() string {
	if m.Alias != "" {
		return m.Alias // the player's name for it comes first (07 §6.1)
	}
	if m.Name != "" {
		return m.Name
	}
	return m.Rel
}

// Decl decodes the stored declaration, loading it first if the Mod came from a lite query.
func (m *Mod) Decl() scan.Decl {
	blob := m.declBlob()
	if s := m.store.Load(); blob == "" && s != nil && m.SnapID != 0 {
		if s.DB.QueryRow(`SELECT decl_blob FROM snapshot WHERE id=?`, m.SnapID).Scan(&blob) == nil && blob != "" {
			m.lazy.Store(&blob) // a scan rewrites one only after a parser upgrade, and the index reloads then
		}
	}
	var d scan.Decl
	json.Unmarshal([]byte(blob), &d)
	return d
}

// ResidueUnconfirmed is the residue column's value for a folder only the manifest calls
// unsubscribed (1: Steam's word, or the manifest with no client to ask).
const ResidueUnconfirmed = 2

const modCols = `i.id, i.lineage_id, i.lineage_basis, i.source_id, s.label, s.kind, i.rel_path, i.real_path, i.status, i.residue, i.unloadable,
	i.first_seen, i.last_seen, coalesce(i.tombstone_at, 0),
	coalesce(n.id, 0), coalesce(n.snapshot_hash, x''), coalesce(n.package_id, ''), coalesce(n.package_id_raw, ''), coalesce(n.name, ''),
	coalesce(n.authors, ''), coalesce(n.workshop_id_declared, ''), coalesce(n.supported_versions, ''), %s,
	coalesce(n.acf_manifest, ''), coalesce(n.acf_time_updated, 0), coalesce(n.acf_size, 0), coalesce(n.git_head, ''), coalesce(n.origin, ''),
	coalesce(n.file_count, 0), coalesce(n.total_size, 0), coalesce(n.semantic_count, 0)`

const modFrom = ` FROM instance i JOIN source s ON s.id = i.source_id LEFT JOIN snapshot n ON n.id = i.current_snapshot_id `

func scanMod(row interface{ Scan(...any) error }) (*Mod, error) {
	var m Mod
	var kind string
	var first, last, tomb int64
	var residue int
	err := row.Scan(&m.ID, &m.LineageID, &m.LineageBasis, &m.SourceID, &m.SourceLabel, &kind, &m.Rel, &m.RealPath, &m.Status, &residue, &m.Unloadable,
		&first, &last, &tomb, &m.SnapID, &m.SnapHash, &m.PackageID, &m.PackageIDRaw, &m.Name, &m.Authors, &m.DeclaredWorkshop,
		&m.SupportedVersions, &m.DeclBlob, &m.ACFManifest, &m.ACFTimeUpdated, &m.ACFSize, &m.GitHead, &m.Origin,
		&m.FileCount, &m.TotalSize, &m.SemanticCount)
	if err != nil {
		return nil, err
	}
	m.Kind = source.Kind(kind)
	m.Residue = residue != 0
	m.ResidueUnconfirmed = residue == ResidueUnconfirmed
	m.FirstSeen, m.LastSeen = time.Unix(first, 0).UTC(), time.Unix(last, 0).UTC()
	if tomb != 0 {
		m.TombstoneAt = time.Unix(tomb, 0).UTC()
	}
	return &m, nil
}

var (
	modColsFull = fmt.Sprintf(modCols, "coalesce(n.decl_blob, '{}')")
	// modColsLite leaves out decl_blob: listing every instance with its declaration churns
	// SQLite's allocator, which never returns memory, so the TUI only loads it on demand.
	modColsLite = fmt.Sprintf(modCols, "''")
)

// Mods returns every Instance an environment sees (live and tombstones): those of the shared
// mod folders and those of its own Data/ and Mods/ (03 §2). Declarations are
// loaded on demand by Mod.Decl (see LoadDecls for a batch).
func (s *Store) Mods(gameID string) ([]*Mod, error) { return s.mods(gameID, modColsLite) }

// UninstallMods reads only the inputs needed to clean ModsConfig.xml. It always queries
// the current database; full snapshot metadata and declarations are not needed here.
func (s *Store) UninstallMods(gameID string) ([]*Mod, error) {
	rows, err := s.DB.Query(`SELECT i.status, s.kind, i.rel_path, coalesce(n.package_id, '')`+modFrom+` WHERE i.game_id IN ('', ?)`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Mod
	for rows.Next() {
		m := &Mod{}
		if err := rows.Scan(&m.Status, &m.Kind, &m.Rel, &m.PackageID); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ModsFull is Mods with declarations included.
func (s *Store) ModsFull(gameID string) ([]*Mod, error) { return s.mods(gameID, modColsFull) }

// InstanceWorkshopID is an installed copy's Workshop ID ("" for none), whichever game has it.
func (s *Store) InstanceWorkshopID(id string) (string, error) {
	m := &Mod{}
	err := s.DB.QueryRow(`SELECT s.kind, i.rel_path, coalesce(n.workshop_id_declared, '')`+modFrom+` WHERE i.id=?`, id).Scan(&m.Kind, &m.Rel, &m.DeclaredWorkshop)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return m.WorkshopID(), err
}

// LinkMod contains only ownership evidence; a full Mod retains hundreds of unused
// bytes per row in every page's link cache.
type LinkMod struct {
	ID, SourceLabel, Rel, RealPath, Status string
}

// LinkMods reads all known games once, including shared instances once (no snapshot join).
func (s *Store) LinkMods() ([]*LinkMod, error) {
	rows, err := s.DB.Query(`SELECT i.id, s.label, i.rel_path, i.real_path, i.status FROM instance i
		JOIN source s ON s.id = i.source_id
		WHERE i.game_id='' OR i.game_id IN (SELECT id FROM game) ORDER BY i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*LinkMod
	for rows.Next() {
		m := &LinkMod{}
		if err := rows.Scan(&m.ID, &m.SourceLabel, &m.Rel, &m.RealPath, &m.Status); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) mods(gameID, cols string) ([]*Mod, error) {
	rows, err := s.DB.Query(`SELECT `+cols+modFrom+` WHERE i.game_id IN ('', ?) ORDER BY i.id`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Mod
	for rows.Next() {
		m, err := scanMod(rows)
		if err != nil {
			return nil, err
		}
		m.store.Store(s)
		out = append(out, m)
	}
	return out, rows.Err()
}

// LoadDecls fills DeclBlob for many instances in a few queries.
func (s *Store) LoadDecls(ms []*Mod) error {
	need := map[int64][]*Mod{}
	var ids []any
	for _, m := range ms {
		if !m.DeclLoaded() && m.SnapID != 0 {
			if need[m.SnapID] == nil {
				ids = append(ids, m.SnapID)
			}
			need[m.SnapID] = append(need[m.SnapID], m)
		}
	}
	for len(ids) > 0 {
		n := min(len(ids), 400)
		rows, err := s.DB.Query(`SELECT id, decl_blob FROM snapshot WHERE id IN (`+placeholders(n)+`)`, ids[:n]...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var blob string
			rows.Scan(&id, &blob)
			if blob == "" {
				continue
			}
			for _, m := range need[id] {
				m.lazy.Store(&blob)
			}
		}
		rows.Close()
		ids = ids[n:]
	}
	return nil
}

// SnapshotsNaming returns the ids of the snapshots whose declarations have this text anywhere, in
// any case: the few to read when it is asked who depends on a package ID.
func (s *Store) SnapshotsNaming(text string) (map[int64]bool, error) {
	rows, err := s.DB.Query(`SELECT id FROM snapshot WHERE decl_blob LIKE ?`, "%"+text+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// ModVersions reads About.xml's modVersion of these snapshots (snapshot id → version; a
// snapshot without one is left out), parsing only that field and keeping no declaration in
// memory: Mod library's column asks for every copy at once.
func (s *Store) ModVersions(snaps []int64) (map[int64]string, error) {
	out := map[int64]string{}
	err := s.eachDecl(snaps, func(id int64, blob []byte) {
		var d struct {
			ModVersion string `json:"mod_version"`
		}
		if json.Unmarshal(blob, &d) == nil && strings.TrimSpace(d.ModVersion) != "" {
			out[id] = strings.TrimSpace(d.ModVersion)
		}
	})
	return out, err
}

// Declared calls read with the declaration of each of these snapshots, keeping none in memory.
func (s *Store) Declared(snaps []int64, read func(snap int64, d *scan.Decl)) error {
	return s.eachDecl(snaps, func(id int64, blob []byte) {
		var d scan.Decl
		if json.Unmarshal(blob, &d) == nil {
			read(id, &d)
		}
	})
}

func (s *Store) eachDecl(snaps []int64, read func(id int64, blob []byte)) error {
	ids := make([]any, 0, len(snaps))
	for _, id := range snaps {
		ids = append(ids, id)
	}
	for len(ids) > 0 {
		n := min(len(ids), 400)
		rows, err := s.DB.Query(`SELECT id, decl_blob FROM snapshot WHERE id IN (`+placeholders(n)+`)`, ids[:n]...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			var blob string
			if rows.Scan(&id, &blob) == nil && blob != "" {
				read(id, []byte(blob))
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		ids = ids[n:]
	}
	return nil
}

// Mod returns one Instance, or nil.
func (s *Store) Mod(id string) (*Mod, error) {
	m, err := scanMod(s.DB.QueryRow(`SELECT `+modColsFull+modFrom+` WHERE i.id=?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return m, err
}

// Alias is an extra location of an Instance (03 §4.3).
type Alias struct {
	SourceID, SourceLabel, Rel, RealPath string
}

// Aliases lists an Instance's alias locations.
func (s *Store) Aliases(instanceID string) ([]Alias, error) {
	rows, err := s.DB.Query(`SELECT a.source_id, s.label, a.rel_path, a.real_path FROM instance_alias a JOIN source s ON s.id=a.source_id
		WHERE a.instance_id=? ORDER BY s.label, a.rel_path`, instanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Alias
	for rows.Next() {
		var a Alias
		if err := rows.Scan(&a.SourceID, &a.SourceLabel, &a.Rel, &a.RealPath); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AliasCount counts alias rows per instance in an environment.
func (s *Store) AliasCount(gameID string) (int, error) {
	var n int
	err := s.DB.QueryRow(`SELECT count(*) FROM instance_alias a JOIN instance i ON i.id=a.instance_id WHERE i.game_id IN ('', ?)`, gameID).Scan(&n)
	return n, err
}

// Known loads every Instance of an environment in the shape reconciliation needs.
func (s *Store) Known(gameID string) ([]*identity.Known, error) {
	mods, err := s.ModsFull(gameID)
	if err != nil {
		return nil, err
	}
	out := make([]*identity.Known, 0, len(mods))
	for _, m := range mods {
		k := &identity.Known{ID: m.ID, LineageID: m.LineageID, SourceID: m.SourceID, Kind: m.Kind, Label: m.SourceLabel, Rel: m.Rel, RealPath: m.RealPath, Status: m.Status}
		if m.SnapID != 0 {
			sn := &identity.Snap{ID: m.SnapID, Decl: m.Decl(), WorkshopID: m.WorkshopID(), ACFManifest: m.ACFManifest, ACFTime: m.ACFTimeUpdated, ACFSize: m.ACFSize, GitHead: m.GitHead}
			copy(sn.Hash[:], m.SnapHash)
			if m.Origin != "" {
				var og scan.Origin
				if json.Unmarshal([]byte(m.Origin), &og) == nil {
					sn.Origin = &og
				}
			}
			k.Snap = sn
		}
		out = append(out, k)
	}
	return out, nil
}

// LineageIDs returns the set of lineage IDs (lineages are shared by every environment).
func (s *Store) LineageIDs(gameID string) (map[string]bool, error) {
	rows, err := s.DB.Query(`SELECT id FROM lineage`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		rows.Scan(&id)
		out[id] = true
	}
	return out, rows.Err()
}

// SemanticSet loads the semantic layer of a snapshot.
func (s *Store) SemanticSet(snapshotID int64) (scan.SemanticSet, error) {
	return semanticSet(s.DB, snapshotID)
}

func semanticSet(db questionReader, snapshotID int64) (scan.SemanticSet, error) {
	rows, err := db.Query(`SELECT lower(rel_path), hash FROM snapshot_file WHERE snapshot_id=? AND hash IS NOT NULL`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := scan.SemanticSet{}
	for rows.Next() {
		var p string
		var h []byte
		if err := rows.Scan(&p, &h); err != nil {
			return nil, err
		}
		var hh scan.Hash
		copy(hh[:], h)
		out[p] = hh
	}
	return out, rows.Err()
}

// CurrentHashes returns the current snapshot hash of every Instance, keyed by location.
func (s *Store) CurrentHashes(gameID string) (map[string]scan.Hash, error) {
	rows, err := s.DB.Query(`SELECT i.source_id, i.rel_path, n.snapshot_hash FROM instance i
		JOIN snapshot n ON n.id = i.current_snapshot_id WHERE i.game_id IN ('', ?)`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]scan.Hash{}
	for rows.Next() {
		var src, rel string
		var h []byte
		if err := rows.Scan(&src, &rel, &h); err != nil {
			return nil, err
		}
		var hh scan.Hash
		copy(hh[:], h)
		out[scan.LocKey(src, rel)] = hh
	}
	return out, rows.Err()
}

// CurrentFiles loads the current semantic files (the only ones with hashes to reuse) of all
// Instances of an environment, keyed by location (scan.LocKey) and lower-cased file path.
func (s *Store) CurrentFiles(gameID string) (map[string]map[string]scan.File, error) {
	rows, err := s.DB.Query(`SELECT i.source_id, i.rel_path, f.rel_path, f.size, f.mtime, f.hash FROM instance i
		JOIN snapshot_file f ON f.snapshot_id = i.current_snapshot_id WHERE i.game_id IN ('', ?) AND f.hash IS NOT NULL`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]scan.File{}
	for rows.Next() {
		var src, irel string
		var f scan.File
		var h []byte
		if err := rows.Scan(&src, &irel, &f.Rel, &f.Size, &f.MTime, &h); err != nil {
			return nil, err
		}
		if h != nil {
			copy(f.Hash[:], h)
			f.HasHash = true
		}
		k := scan.LocKey(src, irel)
		m := out[k]
		if m == nil {
			m = map[string]scan.File{}
			out[k] = m
		}
		m[strings.ToLower(f.Rel)] = f
	}
	return out, rows.Err()
}

// CurrentKept loads what the current snapshot of every live Instance of an environment
// recorded, keyed by location (scan.LocKey): what a rescan keeps for a folder that has not
// changed (04 §1.6). Semantic file hashes come from CurrentFiles.
func (s *Store) CurrentKept(gameID string) (map[string]scan.Kept, error) {
	rows, err := s.DB.Query(`SELECT i.source_id, i.rel_path, n.snapshot_hash, n.file_count, n.total_size, n.decl_blob,
		coalesce(n.origin, ''), coalesce(n.git_head, '') FROM instance i
		JOIN snapshot n ON n.id = i.current_snapshot_id WHERE i.game_id IN ('', ?) AND i.status = 'live'`, gameID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]scan.Kept{}
	for rows.Next() {
		var src, rel, decl, origin string
		var h []byte
		var k scan.Kept
		if err := rows.Scan(&src, &rel, &h, &k.FP.Count, &k.FP.TotalSize, &decl, &origin, &k.GitHead); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(decl), &k.Decl) != nil {
			continue // read the folder again
		}
		if origin != "" {
			var og scan.Origin
			if json.Unmarshal([]byte(origin), &og) != nil {
				continue
			}
			k.Origin = &og
		}
		copy(k.FP.SnapshotHash[:], h)
		out[scan.LocKey(src, rel)] = k
	}
	return out, rows.Err()
}
