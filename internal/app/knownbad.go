package app

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/finding"
	"github.com/ToumanLin/RimArcho/internal/knownbad"
	"github.com/ToumanLin/RimArcho/internal/modsec"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// The known-bad list (05 §5.7 "Known-bad list"): Mods others have confirmed malicious, by
// Workshop ID and by file SHA-256. Two files are matched: the signed list RimArcho downloads
// (knownbadfetch.go) or takes from Archo Monitor (knownbadmonitor.go), checked against the embedded key every time it is read, and the
// player's own known-bad.json. The signed list's entry wins where both name the same Mod.

// KnownBadFile is the player's own list in the data directory; KnownBadSignedFile and
// KnownBadSignedSig are the signed list and its signature, written only by FetchKnownBad and
// takeMonitorKnownBad.
const (
	KnownBadFile       = "known-bad.json"
	KnownBadSignedFile = "known-bad.signed.json"
	KnownBadSignedSig  = KnownBadSignedFile + ".sig"
)

// BadEntry is one listed Mod or file.
type BadEntry = knownbad.Entry

type badList struct {
	stamp       string
	bySHA, byWS map[string]*BadEntry
	err         error // the local file is there but could not be read: nothing in it is matched
	signedErr   error // the signed list is there but not valid: nothing in it is matched
	signed      *knownbad.List
	local       int // entries of the player's own file
}

// KnownBadError says why a known-bad file is there but matches nothing (nil when both read,
// or when there are none). A list that protects nobody must not look like one that found nothing.
func (a *App) KnownBadError() error {
	l := a.knownBad()
	return errors.Join(l.signedErr, l.err)
}

// KnownBadInUse says which lists are matched: the signed list's publication time and size
// (zero without one) and the number of entries in the player's own file.
type KnownBadInUse struct {
	Published time.Time
	Signed    int
	Local     int
	// From names where the signed list came from: "GitHub", "Lanzou", "Workshop Archo
	// Monitor", … ("" when unknown, as for a list stored before RimArcho recorded it).
	From string
}

// KnownBadLists reports the lists in use.
func (a *App) KnownBadLists() KnownBadInUse {
	l := a.knownBad()
	u := KnownBadInUse{Local: l.local}
	if l.signed != nil {
		u.Published, u.Signed = l.signed.Published, len(l.signed.Entries)
		if a.Store != nil {
			u.From = a.Store.Meta(knownBadFromMeta)
		}
	}
	return u
}

// knownBadKey is the key the signed list must carry (nil when this build has none).
func (a *App) knownBadKey() ed25519.PublicKey {
	if a.KnownBadKey != nil {
		return a.KnownBadKey
	}
	k, _ := knownbad.Key(knownbad.PublicKey)
	return k
}

// knownBadStamp changes with either file (part of SecurityStamp, so the problem cache
// follows the lists).
func (a *App) knownBadStamp() string {
	stamp := ""
	for _, n := range []string{KnownBadFile, KnownBadSignedFile, KnownBadSignedSig} {
		if fi, err := os.Stat(filepath.Join(a.Home, n)); err == nil {
			stamp += n + fi.ModTime().String() + strconv.FormatInt(fi.Size(), 10) + ";"
		}
	}
	return stamp
}

// readSignedKnownBad reads the stored signed list; nil, nil when there is none.
func (a *App) readSignedKnownBad() (*knownbad.List, error) {
	b, err := os.ReadFile(filepath.Join(a.Home, KnownBadSignedFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sig, err := os.ReadFile(filepath.Join(a.Home, KnownBadSignedSig))
	if err != nil {
		return nil, err
	}
	return knownbad.Verify(b, sig, a.knownBadKey())
}

// knownBad reads the lists once per change of their files.
func (a *App) knownBad() *badList {
	if a.Home == "" {
		return &badList{}
	}
	stamp := a.knownBadStamp()
	a.secMu.Lock()
	defer a.secMu.Unlock()
	if a.badList != nil && a.badList.stamp == stamp {
		return a.badList
	}
	l := &badList{stamp: stamp, bySHA: map[string]*BadEntry{}, byWS: map[string]*BadEntry{}}
	add := func(e *BadEntry) {
		if e.SHA256 != "" && l.bySHA[strings.ToLower(e.SHA256)] == nil {
			l.bySHA[strings.ToLower(e.SHA256)] = e
		}
		if e.Workshop != "" && l.byWS[e.Workshop] == nil {
			l.byWS[e.Workshop] = e
		}
	}
	signed, err := a.readSignedKnownBad()
	if err != nil {
		l.signedErr = fmt.Errorf("%s: %w", KnownBadSignedFile, err)
	} else if signed != nil {
		l.signed = signed
		for i := range signed.Entries {
			add(&signed.Entries[i])
		}
	}
	var doc struct {
		Entries []*BadEntry `json:"entries"`
	}
	b, err := os.ReadFile(filepath.Join(a.Home, KnownBadFile))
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
			if e != nil {
				l.local++
				add(e)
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
