package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/knownbad"
	"github.com/ToumanLin/RimArcho/internal/lanzou"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// signedList is a synthetic signed list: a test key made here, never a real one.
type signedList struct {
	priv      ed25519.PrivateKey
	pub       ed25519.PublicKey
	list, sig []byte
	hits      atomic.Int32
	down      bool
	srv       *httptest.Server
}

func newSignedList(t *testing.T) *signedList {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := &signedList{pub: pub, priv: priv}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.hits.Add(1)
		if s.down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/known-bad/" + knownbad.ListName:
			w.Write(s.list)
		case "/known-bad/" + knownbad.SigName:
			w.Write(s.sig)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *signedList) publish(published, workshop string) {
	s.list = []byte(`{"version":1,"published":"` + published + `","entries":[{"workshop":"` + workshop + `","name":"Bad","reason":"runs a hidden program","source":"https://example.test/report"}]}`)
	s.sig = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(s.priv, s.list)) + "\n")
}

func (s *signedList) use(a *app.App) {
	a.KnownBadKey = s.pub
	a.KnownBadBase = s.srv.URL + "/known-bad/"
	a.HTTP = s.srv.Client()
}

// fakeMirror is the Lanzou folder: one bundle, or a failure.
type fakeMirror struct {
	bundle []byte
	err    error
	hits   int
}

func (m *fakeMirror) DownloadNewest(_ context.Context, match func(string) bool, dir string, _ int64) (*lanzou.Package, string, error) {
	m.hits++
	if m.err != nil {
		return nil, "", m.err
	}
	if !match("known-bad-20261207-0900.zip") || match("archo-1.2.0-windows-amd64.zip") {
		return nil, "", errors.New("wrong name rule")
	}
	p := filepath.Join(dir, "bundle.zip")
	if err := os.WriteFile(p, m.bundle, 0o644); err != nil {
		return nil, "", err
	}
	return &lanzou.Package{ZipPath: p}, "known-bad-20261207-0900.zip", nil
}

func bundle(t *testing.T, list, sig []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, b := range map[string][]byte{knownbad.ListName: list, knownbad.SigName: sig} {
		f, _ := z.Create(name)
		f.Write(b)
	}
	z.Close()
	return buf.Bytes()
}

func knownBadEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.AddWorkshop("3000000601", testkit.Mod{PackageID: "tester.signedbad", Name: "Signed Bad"})
	e.AddWorkshop("3000000602", testkit.Mod{PackageID: "tester.localbad", Name: "Local Bad"})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.signedbad", "tester.localbad")
	e.AddEnv(false)
	e.MustRun("scan")
	return e
}

func knownBadCodes(t *testing.T, e *testkit.Env) string {
	t.Helper()
	ps, err := e.App.Problems(false, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range ps.List {
		if p.Code == app.CodeSecurityKnownBad {
			got = append(got, p.Claim)
		}
	}
	return strings.Join(got, "\n")
}

// The signed list (05 §5.7): downloaded with the daily check, used only with a valid
// signature, merged with the player's own known-bad.json, never replaced by an older list.
func TestKnownBadSignedListFetchAndMerge(t *testing.T) {
	t.Parallel()
	e := knownBadEnv(t)
	s := newSignedList(t)
	s.use(e.App)
	e.App.KnownBadLanzou = &fakeMirror{err: errors.New("unused")}
	e.WriteFile(filepath.Join(e.Home, app.KnownBadFile), `{"entries":[{"workshop":"3000000602","reason":"my own entry"}]}`)
	if got := knownBadCodes(t, e); !strings.Contains(got, "my own entry") || strings.Contains(got, "hidden program") {
		t.Fatalf("before the download:\n%s", got)
	}

	s.publish("2026-12-06T10:00:00Z", "3000000601")
	f, err := e.App.FetchKnownBad(context.Background(), false)
	if err != nil || f.State != "updated" || f.Source != "GitHub" {
		t.Fatalf("first download = %+v, %v", f, err)
	}
	got := knownBadCodes(t, e)
	if !strings.Contains(got, "runs a hidden program") || !strings.Contains(got, "my own entry") {
		t.Fatalf("the two lists are not both matched:\n%s", got)
	}
	if u := e.App.KnownBadLists(); u.Signed != 1 || u.Local != 1 || u.Published.IsZero() {
		t.Fatalf("lists in use = %+v", u)
	}

	// At most daily: a second check the same day does not go online.
	hits := s.hits.Load()
	if f, _ := e.App.FetchKnownBad(context.Background(), false); s.hits.Load() != hits || f.State != "updated" {
		t.Fatalf("a second check within a day went online (%+v)", f)
	}

	// Rollback: an older list, validly signed, is refused and the newer one stays.
	s.publish("2026-12-01T10:00:00Z", "3000000777")
	f, err = e.App.FetchKnownBad(context.Background(), true)
	if err == nil || f.State != "older than the list in use" {
		t.Fatalf("an older list = %+v, %v", f, err)
	}
	if got := knownBadCodes(t, e); !strings.Contains(got, "runs a hidden program") {
		t.Fatalf("the newer list was replaced:\n%s", got)
	}

	// A list signed by another key is refused; the list in use stays.
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	s.publish("2026-12-08T10:00:00Z", "3000000777")
	s.sig = []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(other, s.list)))
	if f, err := e.App.FetchKnownBad(context.Background(), true); err == nil || f.State != "failed" {
		t.Fatalf("another key's list = %+v, %v", f, err)
	}
	if u := e.App.KnownBadLists(); u.Signed != 1 || !u.Published.Equal(time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("the list in use changed: %+v", u)
	}

	// The stored list is checked when read: a changed file matches nothing and says so.
	p := filepath.Join(e.Home, app.KnownBadSignedFile)
	b, _ := os.ReadFile(p)
	os.WriteFile(p, bytes.Replace(b, []byte("3000000601"), []byte("3000000602"), 1), 0o644)
	if err := e.App.KnownBadError(); err == nil || !strings.Contains(err.Error(), app.KnownBadSignedFile) {
		t.Fatalf("a changed stored list: %v", err)
	}
	if got := knownBadCodes(t, e); strings.Contains(got, "hidden program") || !strings.Contains(got, "my own entry") {
		t.Fatalf("a changed stored list is matched, or the local one is not:\n%s", got)
	}
}

// GitHub unreachable: the newest Lanzou bundle; both failing keeps the list in use.
func TestKnownBadLanzouFallback(t *testing.T) {
	t.Parallel()
	e := knownBadEnv(t)
	s := newSignedList(t)
	s.use(e.App)
	s.down = true
	s.publish("2026-12-07T09:00:00Z", "3000000601")
	m := &fakeMirror{bundle: bundle(t, s.list, s.sig)}
	e.App.KnownBadLanzou = m
	f, err := e.App.FetchKnownBad(context.Background(), false)
	if err != nil || f.State != "updated" || f.Source != "Lanzou" {
		t.Fatalf("from Lanzou = %+v, %v", f, err)
	}
	if got := knownBadCodes(t, e); !strings.Contains(got, "hidden program") {
		t.Fatalf("the Lanzou list is not matched:\n%s", got)
	}
	m.err = errors.New("Lanzou is down")
	f, err = e.App.FetchKnownBad(context.Background(), true)
	if err == nil || f.State != "failed" || !strings.Contains(f.Error, "Lanzou is down") {
		t.Fatalf("both down = %+v, %v", f, err)
	}
	if got := knownBadCodes(t, e); !strings.Contains(got, "hidden program") {
		t.Fatal("a failed download dropped the list in use")
	}
	if _, err := os.Stat(filepath.Join(e.Home, "cache", "known-bad")); !os.IsNotExist(err) {
		t.Fatal("the download folder is left behind")
	}

	// updates.source github: Lanzou is not asked.
	e.MustRun("config", "set", "updates.source", "github")
	m.hits = 0
	e.App.FetchKnownBad(context.Background(), true)
	if m.hits != 0 {
		t.Fatal("Lanzou asked with updates.source github")
	}
}

// The update check carries the download; with automatic checks off nothing goes online, and
// a build without a key never asks.
func TestKnownBadRidesTheUpdateCheck(t *testing.T) {
	t.Parallel()
	e := knownBadEnv(t)
	s := newSignedList(t)
	s.use(e.App)
	e.App.KnownBadLanzou = &fakeMirror{err: errors.New("unused")}
	e.App.SelfUpdateAPI = s.srv.URL + "/api" // the release lookup fails: the list still comes
	e.App.SelfVersion = "0.9.0"
	e.App.SelfLanzou = failingLanzou{}
	e.App.SteamAPI = s.srv.URL + "/steam"
	s.publish("2026-12-06T10:00:00Z", "3000000601")

	e.MustRun("config", "set", "updates.auto", "off")
	ran, _ := e.App.RunAutomatic(context.Background(), "self", nil)
	if ran || e.App.KnownBadFetchInfo().State != "" {
		t.Fatal("the list was fetched with automatic checks off")
	}
	e.MustRun("config", "set", "updates.auto", "on")
	if ran, _ := e.App.RunAutomatic(context.Background(), "self", nil); !ran {
		t.Fatal("the self check did not run")
	}
	if f := e.App.KnownBadFetchInfo(); f.State != "updated" {
		t.Fatalf("the update check did not bring the list: %+v", f)
	}

	e.App.KnownBadKey = nil // this test binary's embedded key is empty
	if knownbad.PublicKey == "" {
		hits := s.hits.Load()
		if _, err := e.App.FetchKnownBad(context.Background(), true); !errors.Is(err, knownbad.ErrNoKey) || s.hits.Load() != hits {
			t.Fatalf("no key: %v, went online %v", err, s.hits.Load() != hits)
		}
	}
}

type failingLanzou struct{}

func (failingLanzou) List(context.Context) (lanzou.Listing, error) {
	return lanzou.Listing{}, errors.New("offline")
}
func (failingLanzou) Download(context.Context, string, string, []byte) (*lanzou.Package, error) {
	return nil, errors.New("offline")
}

// archo security names the lists in use and --update-list downloads now.
func TestSecurityUpdateList(t *testing.T) {
	t.Parallel()
	e := knownBadEnv(t)
	s := newSignedList(t)
	s.use(e.App)
	e.App.KnownBadLanzou = &fakeMirror{err: errors.New("unused")}
	s.publish("2026-12-06T10:00:00Z", "3000000601")
	out := e.MustRun("security", "--update-list")
	if !strings.Contains(out, "known-bad download: updated (from GitHub)") || !strings.Contains(out, "known-bad list: signed list of 2026-12-06, 1 entries") {
		t.Fatalf("archo security --update-list:\n%s", out)
	}
}

// mirrorTransport stands for netcfg's transport taking a GitHub mirror: the request goes to
// another host, and the response's Request says so.
type mirrorTransport struct{ to string }

func (m mirrorTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	req := r.Clone(r.Context())
	req.URL.Host, req.Host = m.to, ""
	return http.DefaultTransport.RoundTrip(req)
}

// A list a GitHub mirror served says so, not "from GitHub" (VM 2026-12-06 V1 bug 10).
func TestKnownBadFromMirror(t *testing.T) {
	t.Parallel()
	s := newSignedList(t)
	s.publish("2026-12-07T09:00:00Z", "3849797523")
	e := testkit.New(t)
	s.use(e.App)
	host := strings.TrimPrefix(s.srv.URL, "http://")
	e.App.KnownBadBase = "http://github.invalid/known-bad/"
	e.App.HTTP = &http.Client{Transport: mirrorTransport{to: host}}
	f, err := e.App.FetchKnownBad(context.Background(), true)
	if err != nil || f.State != "updated" || f.Source != "a GitHub mirror ("+host+")" {
		t.Fatalf("fetch: %+v %v", f, err)
	}
}
