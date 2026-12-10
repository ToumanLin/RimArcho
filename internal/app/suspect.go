package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Reporting a suspicious Mod (16 §4.5 "Report a suspicious Mod", 05 §5.7): what is sent is
// built here from the stored scan report, shown to the player whole, and sent only when they
// press send. A report changes nothing in RimArcho; only a signed known-bad list entry does.

// ErrNotWorkshop: only a Workshop item can be reported (the relay keys reports by its ID).
var ErrNotWorkshop = errors.New("only a Steam Workshop mod can be reported")

// SuspectFor is the report of m with note: its Workshop ID, this RimArcho's version, the
// scan's level and rules with their levels (empty when it was never read) and the SHA-256 of
// each of its DLLs. Nothing else of the Mod or the player.
func (a *App) SuspectFor(m *store.Mod, note string) (feedback.Suspect, error) {
	ws := m.WorkshopID()
	if !isDigits(ws) {
		return feedback.Suspect{}, ErrNotWorkshop
	}
	s := feedback.Suspect{Format: feedback.SuspectFormat, Workshop: ws, App: a.SelfVersionNow(), Level: "unscanned",
		Rules: []feedback.SuspectRule{}, DLLs: []string{}, Note: feedback.CleanNote(note)}
	r := a.SecurityReport(m)
	if r == nil {
		return s, nil
	}
	s.Level = string(r.Level)
	for _, h := range r.Hits {
		s.Rules = append(s.Rules, feedback.SuspectRule{Rule: h.Rule, Level: string(h.Level)})
	}
	for _, d := range r.DLLs {
		if d.SHA256 != "" && !slices.Contains(s.DLLs, d.SHA256) {
			s.DLLs = append(s.DLLs, d.SHA256)
		}
	}
	return s, nil
}

// SendSuspect sends s to the relay (at most 20 seconds). The relay's receipt goes into the
// record of sent reports (feedback.ReportsFile) under the Mod's name, so Feedback › My reports
// can read the maintainer's verdict back; a relay without receipts leaves nothing to record.
// The record stays on this computer.
func (a *App) SendSuspect(ctx context.Context, s feedback.Suspect, name string) error {
	url := feedback.SuspectURL()
	if url == "" {
		return &feedback.RelayError{Status: 404, Code: "not_found"}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	r, err := feedback.SendSuspect(ctx, url, "RimArcho/"+a.SelfVersionNow(), s)
	if err != nil || r.Token == "" {
		return err
	}
	_ = feedback.AddReport(a.Home, feedback.Record{Kind: feedback.KindSuspect, Number: r.Number, Token: r.Token, Title: strings.TrimSpace(name),
		Workshop: s.Workshop, SentAt: time.Now().UTC(), Verdict: feedback.VerdictReceived})
	return nil
}
