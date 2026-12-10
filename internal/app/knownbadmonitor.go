package app

// The signed known-bad list from Archo Monitor (05 §5.7 "Known-bad list", 19 §6): Monitor's
// Corpus/ folder carries known-bad.json and its signature beside the weekly corpus data, so a
// player who reaches neither GitHub nor Lanzou still gets the list through Steam Workshop.
// RimArcho's own Monitor folders and every Workshop Monitor the environment sees are read
// when the corpus choice is made again (after a scan, a Monitor install or fetch). A copy is
// taken under the same rules as a download: its signature checks with the embedded key and it
// was published after the stored list. Nothing here goes online.

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/ToumanLin/RimArcho/internal/corpus"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/knownbad"
)

// knownBadFromMeta names where the stored signed list came from ("GitHub", "Lanzou",
// "Workshop Archo Monitor", …): the status line says it.
const knownBadFromMeta = "known-bad-from"

// monitorCopy is a Monitor folder that may carry the list, and how status names it.
type monitorCopy struct{ dir, from string }

// monitorCopies are RimArcho's own Monitor folders and the environment's Workshop Monitors.
func (a *App) monitorCopies(e *env.Environment) []monitorCopy {
	var out []monitorCopy
	dir := a.MonitorDir()
	for _, v := range installedMonitors(dir) {
		out = append(out, monitorCopy{filepath.Join(dir, monitorFolder+v), "Archo Monitor folder " + monitorFolder + v})
	}
	if e != nil {
		for _, p := range a.workshopMonitorPaths(e) {
			out = append(out, monitorCopy{p, "Workshop Archo Monitor"})
		}
	}
	return out
}

// readMonitorKnownBad reads a Monitor folder's list and signature, within the download limits.
func readMonitorKnownBad(dir string) (list, sig []byte, err error) {
	read := func(name string, limit int64) ([]byte, error) {
		f, err := os.Open(filepath.Join(dir, corpus.Dir, name))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err == nil && int64(len(b)) > limit {
			err = errors.New(name + " is too large")
		}
		return b, err
	}
	if list, err = read(knownbad.ListName, knownbad.MaxList); err != nil {
		return nil, nil, err
	}
	sig, err = read(knownbad.SigName, knownbad.MaxSig)
	return list, sig, err
}

// monitorKnownBadPublished is the publication time a Monitor folder's list claims, unverified
// (zero without a readable one): enough to decide whether a folder copy is worth refreshing,
// since every reader verifies the signature again.
func monitorKnownBadPublished(dir string) time.Time {
	list, _, err := readMonitorKnownBad(dir)
	if err != nil {
		return time.Time{}
	}
	l, err := knownbad.Parse(list)
	if err != nil {
		return time.Time{}
	}
	return l.Published
}

// takeMonitorKnownBad stores the newest valid Monitor copy of the signed list when it was
// published after the stored one. Invalid, older or missing copies change nothing and fail
// nothing. It reports whether a copy was taken.
func (a *App) takeMonitorKnownBad(e *env.Environment) bool {
	if a.Home == "" || a.Store == nil {
		return false
	}
	key := a.knownBadKey()
	if key == nil {
		return false
	}
	var best struct {
		list, sig []byte
		l         *knownbad.List
		from      string
	}
	for _, c := range a.monitorCopies(e) {
		list, sig, err := readMonitorKnownBad(c.dir)
		if err != nil {
			continue
		}
		l, err := knownbad.Verify(list, sig, key)
		if err != nil {
			continue
		}
		if best.l == nil || l.Published.After(best.l.Published) {
			best.list, best.sig, best.l, best.from = list, sig, l, c.from
		}
	}
	if best.l == nil {
		return false
	}
	a.knownBadStoreMu.Lock()
	defer a.knownBadStoreMu.Unlock()
	// The same rule as a download (FetchKnownBad): only a later list replaces a readable one.
	if cur, err := a.readSignedKnownBad(); err == nil && cur != nil && !best.l.Published.After(cur.Published) {
		return false
	}
	if a.storeKnownBad(best.list, best.sig) != nil {
		return false
	}
	_ = a.Store.SetMeta(knownBadFromMeta, best.from)
	log.Print(knownBadLogLine(KnownBadFetch{State: "updated", Source: best.from}, best.l))
	return true
}
