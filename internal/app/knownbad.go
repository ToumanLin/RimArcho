package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The known-bad list (05 §5.7 "Known-bad list"): Mods others have confirmed malicious, by
// Workshop ID and by file SHA-256. RimArcho matches against a local file; how a signed list
// reaches players through the update channel is designed in docs/design/2026-11-28_mod-
// security-scan.md and not implemented.

// KnownBadFile is the local list in the data directory.
const KnownBadFile = "known-bad.json"

// BadEntry is one listed Mod or file.
type BadEntry struct {
	SHA256   string `json:"sha256,omitempty"`
	Workshop string `json:"workshop,omitempty"`
	Name     string `json:"name,omitempty"`
	Reason   string `json:"reason"`
	Source   string `json:"source,omitempty"` // who confirmed it (a link)
}

type badList struct {
	stamp       string
	bySHA, byWS map[string]*BadEntry
	err         error // the file is there but could not be read: nothing is matched against it
}

// KnownBadError says why known-bad.json is there but matches nothing (nil when it reads, or
// when there is none). A list that protects nobody must not look like one that found nothing.
func (a *App) KnownBadError() error { return a.knownBad().err }

// knownBad reads the list once per change of the file.
func (a *App) knownBad() *badList {
	if a.Home == "" {
		return &badList{}
	}
	p := filepath.Join(a.Home, KnownBadFile)
	stamp := ""
	if fi, err := os.Stat(p); err == nil {
		stamp = fi.ModTime().String() + fi.Name()
	}
	a.secMu.Lock()
	defer a.secMu.Unlock()
	if a.badList != nil && a.badList.stamp == stamp {
		return a.badList
	}
	l := &badList{stamp: stamp, bySHA: map[string]*BadEntry{}, byWS: map[string]*BadEntry{}}
	var doc struct {
		Entries []*BadEntry `json:"entries"`
	}
	b, err := os.ReadFile(p)
	if err == nil {
		// Notepad and PowerShell 5's Out-File save UTF-8 with a byte order mark,
		// which encoding/json refuses as an invalid character.
		err = json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &doc)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		l.err = fmt.Errorf("%s: %w", KnownBadFile, err)
	default:
		for _, e := range doc.Entries {
			if e.SHA256 != "" {
				l.bySHA[strings.ToLower(e.SHA256)] = e
			}
			if e.Workshop != "" {
				l.byWS[e.Workshop] = e
			}
		}
	}
	a.badList = l
	return l
}

// match is the entry naming m or one of its files (nil when none does).
func (l *badList) match(m *store.Mod, r *modsec.Report) *BadEntry {
	if l == nil {
		return nil
	}
	if ws := m.WorkshopID(); ws != "" && l.byWS[ws] != nil {
		return l.byWS[ws]
	}
	if r == nil {
		return nil
	}
	for _, d := range r.DLLs {
		if e := l.bySHA[d.SHA256]; e != nil {
			return e
		}
	}
	return nil
}

// knownBadFinding is the finding of a listed Mod (nil when it is not listed).
func knownBadFinding(m *store.Mod, r *modsec.Report, l *badList) *finding.Finding {
	e := l.match(m, r)
	if e == nil {
		return nil
	}
	f := &finding.Finding{Code: "security." + modsec.RuleKnownBad, Severity: finding.Error, Layer: SecurityLayer, Confidence: finding.Certain,
		Key: modsec.RuleKnownBad, Subjects: []string{finding.Inst(m.ID)}, Claim: finding.Inst(m.ID) + " is on the known-bad list: " + e.Reason,
		Suggestions: []string{"archo disable " + finding.Inst(m.ID), "archo trash " + finding.Inst(m.ID)}}
	if e.Source != "" {
		f.Evidence = append(f.Evidence, finding.Evidence{Source: finding.Community, Ref: finding.Inst(m.ID), Text: "listed by " + e.Source})
	}
	return f
}
