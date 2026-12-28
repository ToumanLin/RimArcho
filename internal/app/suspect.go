package app

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Reporting a suspicious Mod (16 §4.5 "Report a suspicious Mod", 05 §5.7): what is sent is
// built here from the stored scan report, shown to the player whole, and sent only when they
// press send. A report changes nothing in RimArcho; only a signed known-bad list entry does.

// ErrNotWorkshop: only a Workshop item can be reported (the relay keys reports by its ID).
var ErrNotWorkshop = errors.New("Only Steam Workshop mods can be reported")

var suspectCode = regexp.MustCompile("^[a-z0-9-]{1,48}$")
var suspectHash = regexp.MustCompile("^[a-f0-9]{64}$")

// SuspectFor builds the preview from the stored scan and verifies its warning files.
func (a *App) SuspectFor(m *store.Mod, note string) (feedback.Suspect, error) {
	ws := m.WorkshopID()
	if !isDigits(ws) || len(ws) > 20 {
		return feedback.Suspect{}, ErrNotWorkshop
	}
	s := feedback.Suspect{Format: feedback.SuspectFormat, Workshop: ws, App: a.SelfVersionNow(), Level: "unscanned",
		Rules: []feedback.SuspectRule{}, DLLs: []string{}, Note: feedback.CleanNote(note), Updated: max(0, m.ACFTimeUpdated)}
	r := a.SecurityReport(m)
	if r == nil {
		return fitSuspect(s)
	}
	s.Level = string(r.Level)
	seen := map[string]bool{}
	for _, h := range r.Hits {
		if len(s.Rules) >= 40 || !suspectCode.MatchString(h.Rule) {
			s.Truncated = true
			continue
		}
		s.Rules = append(s.Rules, feedback.SuspectRule{Rule: h.Rule, Level: string(h.Level)})
		if !h.Level.AtLeast(modsec.Medium) {
			continue
		}
		// Hits are ordered by severity. Keep the strongest rule once per file.
		for _, rel := range h.Files {
			if seen[rel] {
				continue
			}
			if len(seen) >= 12 {
				s.Truncated = true
				break
			}
			seen[rel] = true
			kind, size, sha := r.WarningFile(m.RealPath, rel, h.Rule)
			if sha == "" || !suspectCode.MatchString(kind) {
				s.Truncated = true
				continue
			}
			s.Files = append(s.Files, feedback.SuspectFile{Path: rel, Kind: kind, Size: size, SHA256: sha, Rule: h.Rule})
		}
	}
	for _, d := range r.DLLs {
		if suspectHash.MatchString(d.SHA256) && !slices.Contains(s.DLLs, d.SHA256) {
			if len(s.DLLs) == 64 {
				s.Truncated = true
				break
			}
			s.DLLs = append(s.DLLs, d.SHA256)
		}
	}
	return fitSuspect(s)
}

// fitSuspect budgets the actual POST encoding, including JSON escapes. Drop
// background DLL hashes before warning evidence, never silently cut the note.
func fitSuspect(s feedback.Suspect) (feedback.Suspect, error) {
	for {
		// Reserve the largest escaped note before preview so typing cannot change
		// the evidence set, or send a different record than the one displayed.
		budget := s
		budget.Note = strings.Repeat("<", feedback.MaxSuspectNote)
		b, err := json.Marshal(budget)
		if err != nil {
			return feedback.Suspect{}, err
		}
		if len(b) <= 8192 {
			return s, nil
		}
		s.Truncated = true
		switch {
		case len(s.DLLs) > 0:
			s.DLLs = s.DLLs[:len(s.DLLs)-1]
		case len(s.Files) > 0:
			s.Files = s.Files[:len(s.Files)-1]
		case len(s.Rules) > 0:
			s.Rules = s.Rules[:len(s.Rules)-1]
		default:
			return feedback.Suspect{}, errors.New("suspect report exceeds 8192 bytes")
		}
	}
}

// SendSuspect sends s to the relay (at most 20 seconds). The relay's receipt goes into the
// record of sent reports (feedback.ReportsFile) under the Mod's name, so Feedback › My reports
// can read the maintainer's verdict back; a relay without receipts leaves nothing to record.
// The record stays on this computer.
func (a *App) SendSuspect(ctx context.Context, s feedback.Suspect, name string) error {
	_, err := a.sendSuspectReceipt(ctx, s, name, feedback.SuspectURL(), false)
	return err
}

func (a *App) sendSuspectReceipt(ctx context.Context, s feedback.Suspect, name, url string, attach bool) (feedback.SuspectReceipt, error) {
	if url == "" {
		return feedback.SuspectReceipt{}, &feedback.RelayError{Status: 404, Code: "not_found"}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	send := feedback.SendSuspect
	if attach {
		send = feedback.RequestAttachment
	}
	r, err := send(ctx, url, "RimArcho/"+a.SelfVersionNow(), s)
	if err != nil || r.Token == "" {
		return r, err
	}
	_ = feedback.AddReport(a.Home, feedback.Record{Kind: feedback.KindSuspect, Number: r.Number, Token: r.Token, Title: strings.TrimSpace(name),
		Workshop: s.Workshop, SentAt: time.Now().UTC(), Verdict: feedback.VerdictReceived})
	return r, nil
}
