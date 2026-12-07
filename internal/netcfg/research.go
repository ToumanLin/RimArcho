package netcfg

import (
	"sync/atomic"
	"time"
)

var researchFallback atomic.Int64

func markResearchFallback() { researchFallback.Store(time.Now().UnixNano()) }

// RecentResearchFallback is a process-local sampling hint, not a report or an identifier.
func RecentResearchFallback(now time.Time) bool {
	at := researchFallback.Load()
	return at != 0 && now.UnixNano() >= at && now.Sub(time.Unix(0, at)) <= 15*time.Minute
}
