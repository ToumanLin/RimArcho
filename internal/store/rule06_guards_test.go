package store_test

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// 06 §5: a log report is stored gzip-compressed and read back as it was; a stored report
// that cannot be decompressed is a cache miss.
func TestRule06LogCacheGzipAndUnreadableMiss(t *testing.T) {
	t.Parallel()
	s, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	report := bytes.Repeat([]byte(`{"clusters":[]}`), 100)
	if err := s.PutLogCache(&store.LogCache{Path: "p.log", Size: 1, MTime: 2, Version: "v", InputKey: "k", Report: report}); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := s.DB.QueryRow(`SELECT report FROM log_cache WHERE path='p.log'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) < 2 || raw[0] != 0x1f || raw[1] != 0x8b || len(raw) >= len(report) {
		t.Errorf("stored report is not gzip (%d bytes of %d)", len(raw), len(report))
	}
	c, err := s.LogCache("p.log")
	if err != nil || c == nil || !bytes.Equal(c.Report, report) {
		t.Fatalf("read back: %v %v", c, err)
	}
	if _, err := s.DB.Exec(`UPDATE log_cache SET report=? WHERE path='p.log'`, []byte{0x1f, 0x8b, 1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	if c, err := s.LogCache("p.log"); c != nil || err != nil {
		t.Errorf("undecodable report: %v %v, want a miss", c, err)
	}
}
