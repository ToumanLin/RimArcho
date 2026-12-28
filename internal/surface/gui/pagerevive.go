//go:build windows || cgo

package gui

import (
	"sync"
	"time"
)

// WebKitGTK runs the page in a process of its own. When that process ends (it aborts now and
// then while a screen reader reads the window), WebKitGTK leaves the window blank for good
// and Wails says nothing. pageRevival decides what RimArcho does each time: load the page
// again, or, when it keeps ending, ask the player instead of reloading for ever.
type pageRevival struct {
	mu   sync.Mutex
	ends []time.Time // the reloads within reviveWithin
}

const (
	reviveLimit  = 3               // reloads without asking ...
	reviveWithin = 5 * time.Minute // ... within this time
)

// ended notes that the page's process ended at now and reports whether to load it again.
func (r *pageRevival) ended(now time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for len(r.ends) > 0 && now.Sub(r.ends[0]) >= reviveWithin {
		r.ends = r.ends[1:]
	}
	if len(r.ends) >= reviveLimit {
		return false
	}
	r.ends = append(r.ends, now)
	return true
}

// asked starts the count again: the player chose to load the page once more.
func (r *pageRevival) asked() {
	r.mu.Lock()
	r.ends = nil
	r.mu.Unlock()
}
