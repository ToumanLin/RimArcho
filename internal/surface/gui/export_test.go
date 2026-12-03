//go:build windows || cgo

package gui

import "time"

// SetAnalyzeSettle sets how long after an edit the automatic check starts. A test that also
// calls the App directly sets it beyond its own run: the App is not safe for concurrent use,
// and the API's settled check reads it on a timer.
func SetAnalyzeSettle(s *API, d time.Duration) {
	s.mu.Lock()
	s.analyzeSettle = d
	s.mu.Unlock()
}
