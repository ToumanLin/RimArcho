package looks

import (
	"maps"
	"sync"
	"time"
)

// ScanCache keeps what each Mod contributed to the last Build that used it, by Mod.Stamp,
// so that the next Build reads only the Mods whose stamp changed. Saving a list with a
// generated Mod builds its index again after every edit: without the cache a 1,143-Mod list
// read every Mod's textures and Defs again, 1–3.6 s of each save (18 §2 "Common
// operations"). It holds only the last Build's Mods and drops them after Idle without a
// Build (16 §10: no data stays in memory for good).
type ScanCache struct {
	Idle    time.Duration // how long the scans stay after the last Build; 0 = 5 minutes
	Dropped func()        // called after an idle drop (returns the memory to the OS)

	mu    sync.Mutex
	scans map[string]*modScan
	timer *time.Timer
}

// Len is how many Mods' scans the cache holds.
func (c *ScanCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.scans)
}

// Drop forgets every scan.
func (c *ScanCache) Drop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scans = nil
	if c.timer != nil {
		c.timer.Stop()
	}
}

// get returns a copy of the scan kept for m, positioned for m, or nil.
func (c *ScanCache) get(m Mod) *modScan {
	if c == nil || m.Stamp == "" {
		return nil
	}
	c.mu.Lock()
	s := c.scans[m.Stamp]
	c.mu.Unlock()
	if s == nil {
		return nil
	}
	return s.copyFor(m)
}

// keep replaces the cache with this Build's scans. Each is kept as a copy: the Build's own
// go on into an index whose files and Defs later stages change by position.
func (c *ScanCache) keep(mods []Mod, scans []*modScan) {
	if c == nil {
		return
	}
	next := make(map[string]*modScan, len(scans))
	for i, s := range scans {
		if s != nil && mods[i].Stamp != "" {
			next[mods[i].Stamp] = s.copyFor(mods[i])
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scans = next
	idle := c.Idle
	if idle <= 0 {
		idle = 5 * time.Minute
	}
	if c.timer == nil {
		c.timer = time.AfterFunc(idle, c.expire) // not scheduled: an idle cache drop (16 §10), as the page readers expire
	} else {
		c.timer.Reset(idle)
	}
}

func (c *ScanCache) expire() {
	c.mu.Lock()
	had := c.scans != nil
	c.scans = nil
	c.mu.Unlock()
	if had && c.Dropped != nil {
		c.Dropped()
	}
}

// copyFor is s for m (the same Mod at m's position): what later stages of a Build set on
// files (SameAs, Hash) and Defs (position, resolved fields) is per Build, so files, Defs and
// the cache entries are copied; what they hold is shared and never changed.
func (s *modScan) copyFor(m Mod) *modScan {
	n := &modScan{mod: m, keys: s.keys, next: maps.Clone(s.next), warnings: append([]string(nil), s.warnings...)}
	n.tex = make(map[string]*File, len(s.tex))
	for k, f := range s.tex {
		n.tex[k] = f.copyChain()
	}
	n.defs = make([]*rawDef, len(s.defs))
	for i, d := range s.defs {
		c := *d
		c.pos, c.modIdx, c.res, c.resolving = m.Pos, 0, nil, false
		n.defs[i] = &c
	}
	return n
}

// copyChain copies f and its second format; Under holds files no stage changes.
func (f *File) copyChain() *File {
	c := *f
	c.Hash, c.SameAs = "", -1
	if f.Alt != nil {
		c.Alt = f.Alt.copyChain()
	}
	return &c
}
