// Package store is RimArcho's SQLite fact store (04 §4), using modernc.org/sqlite in WAL mode
// with synchronous=NORMAL and a WAL size limit.
package store

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"

	_ "modernc.org/sqlite"
)

// SchemaVersion is the version schema creates. A schema change bumps it, extends
// the fresh schema and appends the step that upgrades the previous version to upgrades.
const SchemaVersion = 52

// FirstReleaseSchema is the schema of the first public release (1.0.0). Databases from
// development builds before it are not upgraded (04 §4).
const FirstReleaseSchema = 29

//go:embed schema.sql
var baseSchema string

var schema = baseSchema + saveReviewSchema + saveReviewCatalogSchema + saveReviewCatalogReference + lineageFunctionalSchema + opLogSchema + analysisStageSchema + looksSchema + stylesSchema + autoTagSchema + updateLossSchema + tagParentSchema

// upgrades[i] upgrades schema FirstReleaseSchema+i to the next version, inside one
// transaction; report gives progress for slow steps (Done of Total rows). Each step's
// comment says "N → N+1: what it adds, the section that owns it" (TestSpecSchemaUpgrades).
var upgrades = []func(tx *sql.Tx, report func(done, total int64)) error{
	upgradeGameTypes,         // 29 → 30: game type index, 05 §5.3
	upgradeSaveCache,         // 30 → 31: save full-read cache, 12 §1.7
	upgradeTagNotes,          // 31 → 32: tag notes, 07 §6.1
	upgradeColonyNames,       // 32 → 33: colony names, 12 §4.1
	upgradeTagOrder,          // 33 → 34: tag order, 07 §6.1
	upgradeDefContent,        // 34 → 35: Def content fields, 12 §2
	upgradeSaveReview,        // 35 → 36: persistent per-save review results
	upgradeSaveReviewCatalog, // 36 → 37: shared content-addressed review catalogs, 12 §3.4
	upgradeGameEnvironment,   // 37 → 38: game/environment identities, 03 §6.1
	upgradeLaunchContext,     // 38 → 39: installation, user-data root and environment name of launch records, 09 §1
	upgradeCreditRoots,       // 39 → 40: credit deployments keyed by user-data root, 11 §1
	upgradeLineageFunctional, // 40 → 41: the player's functional-Mod marks, 12 §3.3
	upgradeDataFolders,       // 41 → 42: packs and the source library keep a data-directory folder they had as their folder setting, 17 §3
	upgradeOpLog,             // 42 → 43: the operation log op_log, 13 §1.3
	upgradeLineageCategory,   // 43 → 44: the player's Mod category, lineage_data.category, 07 §6.1
	upgradeAnalysisStage,     // 44 → 45: staged analysis publication, 05 §3
	upgradeLooks,             // 45 → 46: look choices look_choice and look_file, 21 §3.1, §4
	upgradeStyles,            // 46 → 47: look_style and style_file, 21 §5
	upgradeOpLogDuration,     // 47 → 48: how long an operation-log action took, op_log.ms, 13 §1.3
	upgradeAutoTags,          // 48 → 49: suggested tags (Patches targets, cache, the player's answers), 07 §6.1
	upgradeModGroups,         // 49 → 50: a list's groups beside its entries, mod_groups, 07 §1.1
	upgradeUpdateLoss,        // 50 → 51: what Mod updates removed, update_loss, 12 §4.9
	upgradeTagParent,         // 51 → 52: sub-tags, tag_parent, 07 §6.1
}

// ErrPreRelease: the database was created by a development build before 1.0.0.
var ErrPreRelease = errors.New("store: database from a pre-1.0 development build")

// ErrNewerSchema: the database was written by a newer RimArcho than this program (04 §4).
// Every surface prints it as it is: the CLI and MCP on stderr, the window in its message box.
type ErrNewerSchema struct{ Have, Max int }

func (e *ErrNewerSchema) Error() string {
	prog := "this program"
	if exe, err := os.Executable(); err == nil {
		prog = "this " + filepath.Base(exe)
	}
	return fmt.Sprintf("this data was written by a newer RimArcho (schema %d); %s supports schema %d at most, so update it (or use the RimArcho that wrote the data)", e.Have, prog, e.Max)
}

// Shared is the environment ID of what every environment shares (03 §2): the mod folders
// and their instances, the lineages, the player's data on lineages and the user rules.
const Shared = ""

// Store wraps the database handle.
type Store struct {
	DB   *sql.DB
	Path string
	// MM is the game major.minor whose analysis facts the fact queries read (the app sets
	// it from the Loadout it works on).
	MM string

	setFiles *setFileCache // fact sets' file lists (setfiles.go); nil: read every time
	open     atomic.Bool   // opened by open and not yet closed: counted in openStores
	pinned   atomic.Bool   // inside ReadSnapshot: no write may start (read.go)
}

// openStores counts the Stores open on each database file (Open, OpenSession), so a test
// can wait for the ones a background goroutine still holds before its folder is removed:
// Windows cannot delete a file a connection has open.
var openStores struct {
	sync.Mutex
	n map[string]int
}

func countOpen(path string, d int) {
	openStores.Lock()
	defer openStores.Unlock()
	if openStores.n == nil {
		openStores.n = map[string]int{}
	}
	path = filepath.Clean(path)
	if openStores.n[path] += d; openStores.n[path] <= 0 {
		delete(openStores.n, path)
	}
}

// OpenCount is how many Stores are open on the database file at path.
func OpenCount(path string) int {
	openStores.Lock()
	defer openStores.Unlock()
	return openStores.n[filepath.Clean(path)]
}

// Open opens (creating if needed) the database at path and applies migrations.
func Open(path string) (*Store, error) {
	return open(path, true, nil)
}

// UpgradeProgress is what OpenUpgrading reports while it upgrades an existing database
// from schema From to To (04 §4): Done of Total rows of the slow steps (v28), both 0 while
// the count is not known.
type UpgradeProgress struct {
	From, To    int
	Done, Total int64
}

// OpenUpgrading is Open that calls progress, on the opening goroutine, while it upgrades an
// existing database. A database that is new or already current makes no call.
func OpenUpgrading(path string, progress func(UpgradeProgress)) (*Store, error) {
	return open(path, true, progress)
}

// OpenSession connects to a database already initialised by Open. Page/worker
// sessions do not run migrations or negotiate the journal mode while a writer runs. It never
// makes one: a window left open after an uninstall made an empty archo.db in the data folder
// that was gone (VM round 13, finding 2).
func OpenSession(path string) (*Store, error) {
	return open(path, false, nil)
}

// PeekMeta reads one meta value without upgrading or writing anything ("" when there is no
// database or no value). An upgrade on another connection does not block it (WAL).
func PeekMeta(path, key string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro&_pragma=busy_timeout(1000)")
	if err != nil {
		return ""
	}
	defer db.Close()
	var v string
	db.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	return v
}

// busyTimeoutMS: how long a write waits for another connection's or process's write before
// SQLITE_BUSY (04 §4). TruncateWAL sets it back after its nonwaiting checkpoint.
const busyTimeoutMS = "5000"

func open(path string, initialise bool, progress func(UpgradeProgress)) (*Store, error) {
	mode := "rw"
	if initialise {
		mode = "rwc"
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
	} else if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	// Per-connection settings go in the DSN so every connection the pool opens gets them.
	// journal_size_limit: after a large write the WAL file is cut back to 16 MB when it is
	// next reset, instead of keeping its largest size while any connection is open (04 §4).
	// _txlock=immediate: every transaction takes the write lock when it begins, waiting
	// busy_timeout for another process's write. A deferred one that reads first and writes
	// later gets SQLITE_BUSY at once when another process committed in between, whatever
	// busy_timeout says (a scan's ApplyScan while the window saved an analysis). Every
	// transaction RimArcho begins writes; reads outside transactions are unaffected.
	dsn := "file:" + filepath.ToSlash(path) + "?mode=" + mode + "&_pragma=busy_timeout(" + busyTimeoutMS + ")&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)&_pragma=journal_size_limit(16777216)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if initialise {
		for _, p := range []string{"PRAGMA journal_mode=WAL"} {
			if _, err := db.Exec(p); err != nil {
				db.Close()
				return nil, fmt.Errorf("store: %s: %w", p, err)
			}
		}
	}
	s := &Store{DB: db, Path: path, setFiles: &setFileCache{}}
	if initialise {
		if err := s.migrate(progress); err != nil {
			db.Close()
			return nil, err
		}
	}
	if initialise {
		if err := s.installIndexTriggers(); err != nil {
			db.Close()
			return nil, fmt.Errorf("store: index generation: %w", err)
		}
	}
	s.open.Store(true)
	countOpen(path, 1)
	return s, nil
}

func (s *Store) Close() error {
	if s.setFiles != nil {
		s.setFiles.close()
	}
	err := s.DB.Close()
	if s.open.CompareAndSwap(true, false) {
		countOpen(s.Path, -1)
	}
	return err
}

func (s *Store) migrate(progress func(UpgradeProgress)) error {
	if len(upgrades) != SchemaVersion-FirstReleaseSchema {
		return fmt.Errorf("store: %d upgrade steps for schema %d..%d", len(upgrades), FirstReleaseSchema, SchemaVersion)
	}
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='meta'`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(schema); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: create schema: %w", err)
		}
		if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES('schema_version', ?)`, fmt.Sprint(SchemaVersion)); err != nil {
			tx.Rollback()
			return err
		}
		return tx.Commit()
	}
	v, _ := strconv.Atoi(s.Meta("schema_version"))
	if v >= 1 && v < FirstReleaseSchema {
		return fmt.Errorf("%w (schema %d); move %s away to start with a new database", ErrPreRelease, v, s.Path)
	}
	if v > SchemaVersion {
		return &ErrNewerSchema{Have: v, Max: SchemaVersion}
	}
	if v < 1 {
		return fmt.Errorf("store: unsupported schema version %d (want %d)", v, SchemaVersion)
	}
	from := v
	report := func(done, total int64) {
		if progress != nil {
			progress(UpgradeProgress{From: from, To: SchemaVersion, Done: done, Total: total})
		}
	}
	if v < SchemaVersion {
		report(0, 0)
	}
	for ; v < SchemaVersion; v++ {
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if err := upgrades[v-FirstReleaseSchema](tx, report); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migrate to v%d: %w", v+1, err)
		}
		if _, err := tx.Exec(`UPDATE meta SET value=? WHERE key='schema_version'`, fmt.Sprint(v+1)); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Meta reads a meta value ("" if absent).
func (s *Store) Meta(key string) string {
	var v string
	s.DB.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	return v
}

// MetaWithPrefix reads every meta value whose key starts with one of prefixes.
func (s *Store) MetaWithPrefix(prefixes ...string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range prefixes {
		rows, err := s.DB.Query(`SELECT key, value FROM meta WHERE key >= ? AND key < ?`, p, p[:len(p)-1]+string(p[len(p)-1]+1))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				rows.Close()
				return nil, err
			}
			out[k] = v
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SetMeta writes a meta value.
func (s *Store) SetMeta(key, value string) error {
	_, err := s.DB.Exec(`INSERT INTO meta(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// RotateMeta saves a new value and its predecessor in one transaction.
func (s *Store) RotateMeta(key, previous, value string) error {
	return s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO meta(key,value) SELECT ?,value FROM meta WHERE key=?
   ON CONFLICT(key) DO UPDATE SET value=excluded.value`, previous, key); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
		return err
	})
}

// UpdateMeta rewrites a meta value from its current one in one transaction, so two writers
// (the window and the CLI) do not lose each other's change. The first statement writes, which
// takes the write lock (waiting as busy_timeout says) before the value is read.
func (s *Store) UpdateMeta(key string, f func(old string) (string, error)) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES(?, '') ON CONFLICT(key) DO NOTHING`, key); err != nil {
		return err
	}
	var old string
	if err := tx.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&old); err != nil {
		return err
	}
	v, err := f(old)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE meta SET value=? WHERE key=?`, v, key); err != nil {
		return err
	}
	return tx.Commit()
}

// ChoicesStamp changes when the player ignores, hides, mutes or restores something (finding
// ignores, hidden Can it run items, version mutes, rules): Can it run's cache keys include it,
// as their database change counter is each connection's own (16 §2.4).
func (s *Store) ChoicesStamp() string {
	// the rows themselves, hashed: a count or a sum of ids misses an ignore renewed in place,
	// an id reused after a delete, or one mute swapped for another (the tables are small)
	h := sha256.New()
	for _, q := range []string{
		`SELECT environment_id, id, lineage_id, code, key, snapshot_id FROM finding_ignore ORDER BY id`,
		`SELECT package_id, game_mm, '', '', '', '' FROM version_mute ORDER BY package_id, game_mm`,
		`SELECT environment_id, id, kind, a_lineage, b_lineage, target FROM user_rule ORDER BY id`,
	} {
		rows, err := s.DB.Query(q)
		if err != nil {
			fmt.Fprintf(h, "error %v\x00", err)
			continue
		}
		for rows.Next() {
			var c [6]any
			if err := rows.Scan(&c[0], &c[1], &c[2], &c[3], &c[4], &c[5]); err != nil {
				fmt.Fprintf(h, "error %v\x00", err)
				break
			}
			fmt.Fprintf(h, "%v\x00%v\x00%v\x00%v\x00%v\x00%v\x01", c[0], c[1], c[2], c[3], c[4], c[5])
		}
		rows.Close()
		h.Write([]byte{2})
	}
	h.Write([]byte(s.Meta("needs.dismissed")))
	return fmt.Sprintf("%x", h.Sum(nil)[:12])
}

// ChangeKey changes whenever the database content may have changed: this connection's
// writes (total_changes) or a commit by another connection or process (data_version).
func (s *Store) ChangeKey() string {
	var dv, tc int64
	s.DB.QueryRow(`PRAGMA data_version`).Scan(&dv)
	s.DB.QueryRow(`SELECT total_changes()`).Scan(&tc)
	return fmt.Sprintf("%d.%d", dv, tc)
}
