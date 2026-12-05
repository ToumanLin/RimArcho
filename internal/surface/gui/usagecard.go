//go:build windows || cgo

package gui

import "github.com/ToumanLin/RimArcho/internal/view"

// UsageChoice is the one-time card's answer (16 §2.14 "Usage count"): count it or no thanks.
// Closing the card sends nothing: the card already recorded that it asked.
func (s *API) UsageChoice(on bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := view.SetUsagePing(s.a, on); err != nil {
		return err.Error()
	}
	return ""
}
