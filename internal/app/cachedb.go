package app

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// cacheDB keeps many small cached values in one SQLite file. One file per value, each written
// as *.tmp and renamed, looks like ransomware to an antivirus: a first check of a large list
// made thousands within seconds (05 §5.7 "Storage"). Each value is its own transaction, so a
// process that is stopped loses nothing it stored, and several processes may read and write
// at once. A cache: every failure only costs reading the source again.
//
// It opens on first use; close ends it. One connection: the values are small, and a second
// one would only cost memory.
type cacheDB struct {
	path  string
	write bool          // may create the file and store values; without it only times are refreshed
	touch time.Duration // a value in use gets a new time at most once per touch

	mu      sync.Mutex
	db      *sql.DB
	closed  bool // or could not be opened
	broken  bool // damaged: removed at close
	touched map[string]bool
}

const cacheDBSchema = `CREATE TABLE IF NOT EXISTS entry(id INTEGER PRIMARY KEY, key TEXT NOT NULL UNIQUE, used INTEGER NOT NULL, value BLOB NOT NULL)`

// open returns the database, or nil when there is none. Called with mu held.
func (c *cacheDB) open() *sql.DB {
	if c.db != nil || c.closed {
		return c.db
	}
	if _, err := os.Stat(c.path); err != nil && !c.write {
		return nil // nothing stored yet; a scan may still make it
	}
	// Only one opener negotiates the initial journal mode at a time. Do not
	// hold this during normal reads or writes. SQLite still arbitrates older clients.
	unlock := accounts.Lock(c.path + ".open")
	defer unlock()
	// Two processes that make the file at once: the switch to WAL answers "busy" at once, not
	// after busy_timeout. On a computer under full load one try can take longer than the whole
	// wait, so the tries count too.
	for until, tries, removed := time.Now().Add(cacheDBBusy), 1, false; ; tries++ {
		db, err := c.connect()
		if err == nil {
			c.db, c.touched = db, map[string]bool{}
			return db
		}
		if busy(err) && (tries < cacheDBTries || time.Now().Before(until)) {
			time.Sleep(5 * time.Millisecond)
			continue
		}
		if removed || !c.write || !damaged(err) || os.Remove(c.path) != nil {
			break
		}
		removed = true
	}
	c.closed = true
	return nil
}

func (c *cacheDB) connect() (*sql.DB, error) {
	mode := "rw"
	if c.write {
		mode = "rwc"
		if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
			return nil, err
		}
	}
	// auto_vacuum comes before the first table; NORMAL: a power cut loses at most the last values.
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(c.path)+"?mode="+mode+
		"&_pragma=busy_timeout(2000)&_pragma=auto_vacuum(2)&_pragma=synchronous(NORMAL)&_pragma=cache_size(-1024)&_pragma=journal_size_limit(4194304)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if c.write {
		if _, err = db.Exec("PRAGMA journal_mode=WAL"); err == nil {
			_, err = db.Exec(cacheDBSchema)
		}
	} else {
		var n int
		err = db.QueryRow("SELECT count(*) FROM (SELECT 1 FROM entry LIMIT 1)").Scan(&n)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Opening waits for another process that is making the file at least cacheDBBusy, and
// cacheDBTries tries.
const (
	cacheDBBusy  = 2 * time.Second
	cacheDBTries = 20
)

func busy(err error) bool {
	e, ok := errors.AsType[*sqlite.Error](err)
	return ok && e.Code()&0xff == sqlite3.SQLITE_BUSY
}

func damaged(err error) bool {
	e, ok := errors.AsType[*sqlite.Error](err)
	return ok && (e.Code()&0xff == sqlite3.SQLITE_CORRUPT || e.Code()&0xff == sqlite3.SQLITE_NOTADB)
}

func (c *cacheDB) note(err error) {
	if damaged(err) {
		c.broken = true
	}
}

// get returns the value under key; ok with an empty value: the key was dropped (drop).
func (c *cacheDB) get(key string) (v []byte, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	db := c.open()
	if db == nil {
		return nil, false
	}
	var used int64
	if err := db.QueryRow("SELECT used, value FROM entry WHERE key = ?", key).Scan(&used, &v); err != nil {
		c.note(err)
		return nil, false
	}
	if time.Since(time.Unix(used, 0)) > c.touch {
		c.touched[key] = true
	}
	return v, true
}

func (c *cacheDB) put(key string, v []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.write {
		return
	}
	if db := c.open(); db != nil {
		_, err := db.Exec("INSERT INTO entry(key, used, value) VALUES(?, ?, ?) ON CONFLICT(key) DO UPDATE SET used = excluded.used, value = excluded.value",
			key, time.Now().Unix(), v)
		c.note(err)
		delete(c.touched, key)
	}
}

// drop forgets key. With keep an empty value stays in its place, so the file an earlier
// version kept for it is not read again: those files are never removed many at once.
func (c *cacheDB) drop(key string, keep bool) {
	if keep {
		c.put(key, []byte{})
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if db := c.open(); db != nil && c.write {
		_, err := db.Exec("DELETE FROM entry WHERE key = ?", key)
		c.note(err)
		delete(c.touched, key)
	}
}

// each calls f with the rest of each key that begins with prefix, and whether it was dropped.
func (c *cacheDB) each(prefix string, f func(rest string, dropped bool)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	db := c.open()
	if db == nil {
		return
	}
	rows, err := db.Query("SELECT key, length(value) FROM entry WHERE key >= ? AND key < ?", prefix, prefix+"\U0010FFFF")
	if err != nil {
		c.note(err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var n int
		if rows.Scan(&k, &n) == nil {
			f(k[len(prefix):], n == 0)
		}
	}
	c.note(rows.Err())
}

// refresh gives the values that were used a new time. Called with mu held.
func (c *cacheDB) refresh() {
	if c.db == nil || len(c.touched) == 0 {
		return
	}
	tx, err := c.db.Begin()
	if err != nil {
		c.note(err)
		return
	}
	defer tx.Rollback()
	st, err := tx.Prepare("UPDATE entry SET used = ? WHERE key = ?")
	if err != nil {
		return
	}
	defer st.Close()
	now := time.Now().Unix()
	for k := range c.touched {
		if _, err := st.Exec(now, k); err != nil {
			c.note(err)
			return
		}
	}
	if tx.Commit() == nil {
		clear(c.touched)
	}
}

// prune removes the values nothing used for unused and returns their keys.
func (c *cacheDB) prune(unused time.Duration) (gone []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	db := c.open()
	if db == nil || !c.write {
		return nil
	}
	c.refresh()
	if len(c.touched) > 0 {
		return nil // the times could not be refreshed: what is in use looks unused
	}
	rows, err := db.Query("DELETE FROM entry WHERE used < ? RETURNING key", time.Now().Add(-unused).Unix())
	if err != nil {
		c.note(err)
		return nil
	}
	for rows.Next() {
		var k string
		if rows.Scan(&k) == nil {
			gone = append(gone, k)
		}
	}
	c.note(rows.Err())
	rows.Close()
	if len(gone) > 0 {
		db.Exec("PRAGMA incremental_vacuum")
	}
	return gone
}

// close refreshes the times and closes the file; nothing is read or stored after it.
func (c *cacheDB) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db != nil {
		c.refresh()
		c.db.Close()
		c.db = nil
	}
	if c.broken && c.write {
		os.Remove(c.path)
	}
	c.closed = true
}

// oldFilesAtOnce is how many files of earlier versions one check or scan removes, one per
// cached value: a mass removal, like their mass creation, is what an antivirus takes for
// ransomware. The rest goes at the next ones.
const oldFilesAtOnce = 200
