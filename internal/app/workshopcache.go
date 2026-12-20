package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/ToumanLin/RimArcho/internal/source"
)

const historySize = 30
const maxIndexRows = 3000
const maxIndexBytes = 128 << 20

type WorkshopRevision struct {
	Manifest, Notes string
	Updated         time.Time
	Current         bool
}

// Offsets count change entries, not unique manifests. Indexed means every
// offset is available locally. Stale is a freshness hint, never a deletion rule.
type WorkshopHistoryPage struct {
	Item, Current          string
	Offset, Next, Total    uint32
	Rows                   []WorkshopRevision
	Fetched                time.Time
	Cached, Indexed, Stale bool
	// First page only. Share its backing array, never read a second (possibly
	// newer) index to locate an installed version or send the tail to the UI.
	indexRows []WorkshopRevision
}

// OffPageRevision locates the newest occurrence in this page's saved index.
// A match on the first page needs no extra row, even if repeated later.
func (p WorkshopHistoryPage) OffPageRevision(manifest string) (*WorkshopRevision, uint32, int) {
	if manifest != "" {
		for i := range p.indexRows {
			if p.indexRows[i].Manifest != manifest {
				continue
			}
			if i < len(p.Rows) {
				break
			}
			row := p.indexRows[i]
			return &row, uint32(i / historySize * historySize), i % historySize
		}
	}
	return nil, 0, 0
}

type historyCache struct {
	base, id string
	now      time.Time
	write    func(string, []byte) error
}
type historyFetch func(full bool, offset uint32) (WorkshopHistoryPage, error)

func historyID(s string) bool {
	n, e := strconv.ParseUint(s, 10, 64)
	return e == nil && n != 0 && n != ^uint64(0) && strconv.FormatUint(n, 10) == s
}

func (c historyCache) path() string {
	dir := filepath.Join(c.base, c.id)
	path := filepath.Join(dir, "index-v1.bin")
	if !historyID(c.id) || source.IsLink(c.base) || source.IsLink(dir) || source.IsLink(path) {
		return ""
	}
	return path
}

func (c historyCache) complete(p WorkshopHistoryPage) bool {
	if !historyID(p.Current) || p.Item != c.id || p.Offset != 0 || p.Next != 0 || p.Total > maxIndexRows || len(p.Rows) != int(p.Total) {
		return false
	}
	for _, r := range p.Rows {
		if r.Updated.IsZero() || (r.Manifest != "" && !historyID(r.Manifest)) {
			return false
		}
	}
	return true
}

// A checksum covers the entire snapshot, including order, notes and count.
func (c historyCache) read() (WorkshopHistoryPage, bool) {
	var p WorkshopHistoryPage
	path := c.path()
	if path == "" {
		return p, false
	}
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 32 || fi.Size() > maxIndexBytes {
		return p, false
	}
	f, err := os.Open(path)
	if err != nil {
		return p, false
	}
	defer f.Close()
	var sum [32]byte
	if _, err = io.ReadFull(f, sum[:]); err != nil {
		return p, false
	}
	data, err := io.ReadAll(io.LimitReader(f, maxIndexBytes))
	if err != nil || sha256.Sum256(data) != sum || json.Unmarshal(data, &p) != nil || !c.complete(p) || p.Fetched.IsZero() {
		return WorkshopHistoryPage{}, false
	}
	p.Cached, p.Indexed = true, true
	p.Stale = p.Fetched.After(c.now) || c.now.Sub(p.Fetched) >= 15*time.Minute
	return p, true
}

func (c historyCache) save(p WorkshopHistoryPage) (WorkshopHistoryPage, error) {
	if !c.complete(p) {
		return WorkshopHistoryPage{}, fmt.Errorf("incomplete Workshop index")
	}
	p.Fetched, p.Cached, p.Stale, p.Indexed = c.now, false, false, false
	current := false
	for i, r := range p.Rows {
		p.Rows[i].Current = !current && r.Manifest == p.Current
		current = current || p.Rows[i].Current
	}
	path := c.path()
	if path == "" || os.MkdirAll(filepath.Dir(path), 0700) != nil || c.path() != path {
		return p, nil
	}
	b, err := json.Marshal(p)
	if err != nil || len(b)+32 > maxIndexBytes {
		return p, nil
	}
	sum := sha256.Sum256(b)
	p.Indexed = c.write(path, append(sum[:], b...)) == nil
	return p, nil
}

func historySlice(p WorkshopHistoryPage, offset uint32) (WorkshopHistoryPage, error) {
	if offset > p.Total {
		return WorkshopHistoryPage{}, fmt.Errorf("out-of-range Workshop history offset")
	}
	end := min(offset+historySize, p.Total)
	if p.Indexed && offset == 0 && end < p.Total {
		p.indexRows = p.Rows
	}
	p.Rows = p.Rows[offset:end]
	p.Offset, p.Next = offset, 0
	if end < p.Total {
		p.Next = end
	}
	return p, nil
}

// Count growth predicts the overlap position. Require the entire visible
// overlap, including timestamps and notes: many releases repeat a manifest.
func (c historyCache) update(ctx context.Context, old WorkshopHistoryPage, fetch historyFetch) (WorkshopHistoryPage, error) {
	if err := ctx.Err(); err != nil {
		return WorkshopHistoryPage{}, err
	}
	rebuild := func() (WorkshopHistoryPage, error) {
		p, err := fetch(true, 0)
		if err != nil {
			return WorkshopHistoryPage{}, err
		}
		if err = ctx.Err(); err != nil {
			return WorkshopHistoryPage{}, err
		}
		return c.save(p)
	}
	if !old.Indexed {
		return rebuild()
	}
	var head WorkshopHistoryPage
	for {
		offset := uint32(len(head.Rows))
		p, err := fetch(false, offset)
		if err != nil {
			return WorkshopHistoryPage{}, err
		}
		if err = ctx.Err(); err != nil {
			return WorkshopHistoryPage{}, err
		}
		if p.Item != c.id || p.Offset != offset || !historyID(p.Current) || len(p.Rows) > historySize || p.Total > maxIndexRows || offset+uint32(len(p.Rows)) > p.Total {
			return WorkshopHistoryPage{}, fmt.Errorf("invalid Workshop refresh")
		}
		if offset == 0 {
			head = p
			head.Rows = nil
			head.Next = 0
		} else if p.Total != head.Total || p.Current != head.Current {
			return rebuild()
		}
		head.Rows = append(head.Rows, p.Rows...)
		if uint32(len(head.Rows)) == head.Total {
			return c.save(head)
		}
		if len(p.Rows) == 0 || p.Next != uint32(len(head.Rows)) {
			return WorkshopHistoryPage{}, fmt.Errorf("incomplete Workshop refresh")
		}
		if head.Total < old.Total {
			return rebuild()
		}
		delta := int(head.Total - old.Total)
		overlap := len(head.Rows) - delta
		if overlap < min(3, len(old.Rows)) || overlap <= 0 {
			if len(head.Rows) >= 90 {
				return rebuild()
			}
			continue
		}
		for i, r := range head.Rows[delta:] {
			prev := old.Rows[i]
			if r.Manifest != prev.Manifest || !r.Updated.Equal(prev.Updated) || r.Notes != prev.Notes {
				return rebuild()
			}
		}
		head.Rows = append(head.Rows, old.Rows[overlap:]...)
		return c.save(head)
	}
}
