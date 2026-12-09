package app_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/corpus"
	"github.com/ToumanLin/RimArcho/internal/knownbad"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// putMonitorList writes s's current list and signature into a Monitor folder's Corpus/.
func putMonitorList(t *testing.T, e *testkit.Env, modDir string, s *signedList) {
	t.Helper()
	e.WriteFile(filepath.Join(modDir, corpus.Dir, knownbad.ListName), string(s.list))
	e.WriteFile(filepath.Join(modDir, corpus.Dir, knownbad.SigName), string(s.sig))
}

// rechoose makes RimArcho choose its corpus data again, as after a scan (05 §4.6).
func rechoose(t *testing.T, e *testkit.Env) {
	t.Helper()
	e.MustRun("scan")
	e.App.Corpus()
}

func storedPublished(t *testing.T, e *testkit.Env) time.Time {
	t.Helper()
	return e.App.KnownBadLists().Published
}

// TestRule05KnownBadFromMonitor: Archo Monitor's Corpus/ folder carries the signed known-bad
// list (known-bad.json and known-bad.json.sig). When the corpus choice is made again, RimArcho
// reads it from a Workshop Monitor the environment sees and from its own Monitor folders, and
// stores a copy whose signature checks with the embedded key and that was published after the
// stored list, exactly as a download; `archo security` names where the list came from
// (05 §5.7, 19 §6).
func TestRule05KnownBadFromMonitor(t *testing.T) {
	t.Parallel()
	e := knownBadEnv(t)
	s := newSignedList(t)
	e.App.KnownBadKey = s.pub
	// Taking a Monitor copy never goes online.
	e.App.KnownBadBase = s.srv.URL + "/known-bad/"
	e.App.HTTP = s.srv.Client()

	ws := e.AddWorkshop("9999", testkit.Mod{PackageID: app.MonitorPackage, Name: monName})
	s.publish("2026-12-09T08:00:00Z", "3000000601")
	putMonitorList(t, e, ws, s)
	rechoose(t, e)
	if got := knownBadCodes(t, e); !strings.Contains(got, "runs a hidden program") {
		t.Fatalf("the Workshop Monitor's list is not matched:\n%s", got)
	}
	if u := e.App.KnownBadLists(); u.Signed != 1 || u.From != "Workshop Archo Monitor" {
		t.Fatalf("lists in use = %+v", u)
	}
	if out := e.MustRun("security"); !strings.Contains(out, "signed list of 2026-12-09, 1 entries, from Workshop Archo Monitor") {
		t.Fatalf("archo security does not name the source:\n%s", out)
	}
	stored, _ := os.ReadFile(filepath.Join(e.Home, app.KnownBadSignedFile))
	if string(stored) != string(s.list) {
		t.Fatal("the stored list is not the exact verified bytes")
	}
	if ents, _ := filepath.Glob(filepath.Join(e.Home, app.KnownBadSignedFile+"*.tmp")); len(ents) > 0 {
		t.Fatalf("a temporary file is left: %v", ents)
	}

	// RimArcho's own Monitor folder with a later list.
	own := filepath.Join(e.App.MonitorDir(), "ArchoMonitor-0.12.0")
	s.publish("2026-12-09T12:00:00Z", "3000000602")
	putMonitorList(t, e, own, s)
	rechoose(t, e)
	if u := e.App.KnownBadLists(); !u.Published.Equal(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)) || u.From != "Archo Monitor folder ArchoMonitor-0.12.0" {
		t.Fatalf("the own Monitor folder's later list was not taken: %+v", u)
	}

	if hits := s.hits.Load(); hits != 0 {
		t.Fatalf("taking a Monitor copy went online %d times", hits)
	}
}

// TestRule05KnownBadMonitorRefused: a Monitor copy with a bad signature, one signed by another
// key, a damaged one and one published no later than the stored list change nothing and fail
// nothing; the newest valid copy among several wins (05 §5.7).
func TestRule05KnownBadMonitorRefused(t *testing.T) {
	t.Parallel()
	e := knownBadEnv(t)
	s := newSignedList(t)
	e.App.KnownBadKey = s.pub
	ws := e.AddWorkshop("9999", testkit.Mod{PackageID: app.MonitorPackage, Name: monName})
	own := filepath.Join(e.App.MonitorDir(), "ArchoMonitor-0.12.0")

	// Another key's signature: ignored.
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	s.publish("2026-12-09T08:00:00Z", "3000000601")
	s.sig = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(other, s.list)))
	putMonitorList(t, e, ws, s)
	rechoose(t, e)
	if _, err := os.Stat(filepath.Join(e.Home, app.KnownBadSignedFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a list signed by another key was stored")
	}
	if err := e.App.KnownBadError(); err != nil {
		t.Fatalf("an ignored copy made an error: %v", err)
	}

	// A changed list under a valid signature: ignored. A signature file of garbage: ignored.
	s.publish("2026-12-09T08:00:00Z", "3000000601")
	putMonitorList(t, e, ws, s)
	e.WriteFile(filepath.Join(ws, corpus.Dir, knownbad.ListName), strings.Replace(string(s.list), "3000000601", "3000000602", 1))
	e.WriteFile(filepath.Join(own, corpus.Dir, knownbad.ListName), string(s.list))
	e.WriteFile(filepath.Join(own, corpus.Dir, knownbad.SigName), "not a signature")
	rechoose(t, e)
	if !storedPublished(t, e).IsZero() {
		t.Fatal("a damaged copy was stored")
	}

	// Two valid copies: the later one is stored.
	putMonitorList(t, e, ws, s)
	s.publish("2026-12-09T09:00:00Z", "3000000602")
	putMonitorList(t, e, own, s)
	rechoose(t, e)
	if got := storedPublished(t, e); !got.Equal(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("not the newest valid copy: %v", got)
	}

	// Older and equal copies never replace the stored list.
	s.publish("2026-12-01T09:00:00Z", "3000000777")
	putMonitorList(t, e, ws, s)
	putMonitorList(t, e, own, s)
	rechoose(t, e)
	if got := storedPublished(t, e); !got.Equal(time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("an older Monitor copy replaced the stored list: %v", got)
	}
	if got := knownBadCodes(t, e); !strings.Contains(got, "hidden program") || strings.Contains(got, "3000000777") {
		t.Fatalf("the stored list is not the one matched:\n%s", got)
	}
}

// TestRule05KnownBadMonitorAndDownload: a Monitor copy and the daily download share one rule.
// A download of the list a Monitor brought is "up to date"; a later download replaces it and
// is then named as from GitHub; a Monitor copy older than the download is ignored. A Monitor
// install of the same version refreshes its Corpus/ folder for a later list alone, without a
// new corpus week (05 §5.7, 17 §5.1, 19 §6).
func TestRule05KnownBadMonitorAndDownload(t *testing.T) {
	t.Parallel()
	e := knownBadEnv(t)
	s := newSignedList(t)
	s.use(e.App)
	e.App.KnownBadLanzou = &fakeMirror{err: errors.New("unused")}

	ws := e.AddWorkshop("9999", testkit.Mod{PackageID: app.MonitorPackage, Name: monName})
	s.publish("2026-12-09T08:00:00Z", "3000000601")
	putMonitorList(t, e, ws, s)
	rechoose(t, e)
	if f, err := e.App.FetchKnownBad(context.Background(), true); err != nil || f.State != "up to date" {
		t.Fatalf("download of the list the Monitor brought = %+v, %v", f, err)
	}
	if u := e.App.KnownBadLists(); u.From != "Workshop Archo Monitor" {
		t.Fatalf("an up-to-date download renamed the source: %+v", u)
	}
	s.publish("2026-12-09T10:00:00Z", "3000000602")
	if f, err := e.App.FetchKnownBad(context.Background(), true); err != nil || f.State != "updated" {
		t.Fatalf("a later download = %+v, %v", f, err)
	}
	if u := e.App.KnownBadLists(); u.From != "GitHub" || !u.Published.Equal(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("after the download: %+v", u)
	}
	rechoose(t, e) // the Monitor's 08:00 copy is older now
	if u := e.App.KnownBadLists(); u.From != "GitHub" || !u.Published.Equal(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("an older Monitor copy replaced the download: %+v", u)
	}

	// A data-only Monitor install: same version and corpus week, later list.
	bundled := monitorBundle(t, e, "0.12.0")
	writeCorpus(t, e, bundled, "2026-W49")
	e.App.MonitorBundle = bundled
	e.MustRun("monitor", "install")
	s.publish("2026-12-09T12:00:00Z", "3000000602")
	putMonitorList(t, e, bundled, s)
	e.MustRun("monitor", "install")
	target := filepath.Join(e.App.MonitorDir(), "ArchoMonitor-0.12.0", corpus.Dir, knownbad.ListName)
	if b, _ := os.ReadFile(target); string(b) != string(s.list) {
		t.Fatal("a later list alone did not refresh the installed Monitor's Corpus folder")
	}
	e.App.Corpus()
	if u := e.App.KnownBadLists(); !u.Published.Equal(time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("the refreshed Monitor folder's list was not taken: %+v", u)
	}
}
