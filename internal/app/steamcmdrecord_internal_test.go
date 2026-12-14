package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Synthetic content_log.txt lines naming content servers, in the shapes SteamCMD writes them
// (17 §2.2 "SteamCMD downloads"); the addresses are documentation addresses (RFC 5737).
const (
	fixtureSources = "[2026-12-01 10:00:05] Got 8 download sources and 0 caching proxies via ContentServerDirectoryService::BYieldingGetServersForSteamPipe (CellID 64 / Launcher 0)\n" +
		"[2026-12-01 10:00:05] Created download interface of type 'SteamCache' (7) to host cache5-hkg1.steamcontent.com (cache5-hkg1.steamcontent.com)\n"
	fixtureCDNFail = "[2026-12-01 10:00:40] HTTP (SteamCache,1101) - cache5-hkg1.steamcontent.com (203.0.113.7:80 / 203.0.113.7:80, host: cache5-hkg1.steamcontent.com): Connection timed out\n" +
		"[2026-12-01 10:00:41] Created download interface to host player-router.example.org (198.51.100.9)\n"
	fixtureTimeout = "[2026-12-01 10:05:10] ERROR! Timeout downloading item 8100\n"
)

func researchApp(t *testing.T, now *time.Time) *App {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "archo.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &App{Store: db, SelfVersion: "1.2.3", Now: func() time.Time { return *now }}
}

// TestRule17SteamCMDRecordBands: a SteamCMD run's record holds only bands: the time in each
// step, the time to the first byte written after the download step began, the longest time
// without a byte, the average rate, the announced size, how it ended (SteamCMD's own timeout
// apart from other network failures), the class of the content server the logs named most and,
// for one of Valve's caches, its site code, and how many content-server failures the logs
// showed. No item ID, account name, address, host outside Steam's content servers or log text
// goes into it; RimArcho's log line names the content servers and Steam's cell ID, never an
// address (17 §2.2 "SteamCMD downloads", GitHub #75).
func TestRule17SteamCMDRecordBands(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	at := func(s float64) time.Time { return t0.Add(time.Duration(s * float64(time.Second))) }
	r := newSteamCMDRecorder("someplayer", 1, 1)
	r.begin(at(0))
	for _, l := range strings.Split(fixtureBootstrap+fixtureLogin+fixtureItem+fixturePrepare+fixtureStarted+fixtureSources, "\n") {
		r.line(l)
	}
	r.observe(at(0.5), SteamCMDUpdate, 1000, true)
	r.observe(at(2), SteamCMDLogin, 2000, true)
	r.observe(at(4), SteamCMDPrepare, 2000, true)
	r.observe(at(5), SteamCMDDownload, 2000, true)
	r.observe(at(8), SteamCMDDownload, 2000+100_000, true) // first bytes 3 s in
	r.observe(at(9), SteamCMDDownload, 2000+150_000, true)
	for s := 10.0; s < 310; s += 10 { // then nothing for five minutes
		r.observe(at(s), SteamCMDDownload, 2000+150_000, true)
	}
	for _, l := range strings.Split(fixtureCDNFail+fixtureTimeout, "\n") {
		r.line(l)
	}
	ids := []string{"8100"}
	parsed := parseWorkshopOutput(ids, fixtureTimeout, nil)
	rec := r.record(at(310), steamCMDEndOf(context.Background(), r, ids, parsed))
	want := feedback.SteamCMDRecord{Version: 1, Login: "account", Attempt: 1, Items: "1", Size: "lt16m", End: "timeout",
		Start: "lt5s", Update: "lt5s", SignIn: "lt5s", Prepare: "lt5s", Download: "lt6m", Verify: "none", Commit: "none",
		FirstByte: "lt5s", Gap: "lt6m", Rate: "lt16k", CDN: "valve", Pop: "hkg1", CDNErrors: "1-2"}
	if rec != want {
		t.Fatalf("record\n%+v\nwant\n%+v", rec, want)
	}
	if !rec.Valid() {
		t.Fatal("record is not valid on the wire")
	}
	b, _ := json.Marshal(rec)
	line := r.logLine(rec)
	for _, secret := range []string{"8100", "someplayer", "203.0.113", "198.51.100", "player-router", "Timeout downloading"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("record carries %q: %s", secret, b)
		}
		if secret != "8100" && secret != "Timeout downloading" && strings.Contains(line, secret) {
			t.Fatalf("log line carries %q: %s", secret, line)
		}
	}
	for _, need := range []string{"end=timeout", "cache5-hkg1.steamcontent.com×", "cell=64", "first_byte=3000ms", "counted=true"} {
		if !strings.Contains(line, need) {
			t.Fatalf("log line lacks %q: %s", need, line)
		}
	}

	// without a byte count (macOS), byte bands say none; a run that never got a byte says never
	r = newSteamCMDRecorder("anonymous", 2, 3)
	r.begin(at(0))
	r.observe(at(1), SteamCMDDownload, 0, false)
	if rec := r.record(at(40), "network"); rec.FirstByte != "none" || rec.Gap != "none" || rec.Rate != "none" ||
		rec.CDN != "none" || rec.Login != "anonymous" || rec.Items != "2-5" || rec.Attempt != 2 || !rec.Valid() {
		t.Fatalf("no counter: %+v", rec)
	}
	r = newSteamCMDRecorder("anonymous", 1, 1)
	r.begin(at(0))
	r.observe(at(1), SteamCMDDownload, 500, true)
	r.observe(at(200), SteamCMDDownload, 500, true)
	if rec := r.record(at(301), "network"); rec.FirstByte != "never" || rec.Rate != "zero" || rec.Gap != "lt6m" {
		t.Fatalf("no bytes: %+v", rec)
	}

	for host, want := range map[string]string{
		"cache5-hkg1.steamcontent.com": "valve hkg1", "steampipe.akamaized.net": "akamai ",
		"st.dl.eccdnx.com": "china ", "lancache.steamcontent.com": "lancache ", "steam.cdn.on.net": "isp ",
		"cdn.cloudflare.steamstatic.com": "-", "x.steam.cdn.on.net": "-",
		"example.com": "-", "steamcontent.com.example.org": "-", "notsteamcontent.com": "-",
	} {
		class, pop, ok := feedback.SteamCMDHost(host)
		got := class + " " + pop
		if !ok {
			got = "-"
		}
		if got != want {
			t.Errorf("%s: %q, want %q", host, got, want)
		}
	}
}

// TestRule17SteamCMDRecordConsent: a run's record goes to the collector only with network
// research on for the current terms (on:2, the transport studies' yes: SteamCMD records came
// under it without a new prompt; an on for older terms sends nothing), automatic checks on and a release build, at most six a UTC day, with
// the system-language group; RimArcho's own retries of an item are each a run of their own
// with their attempt (17 §2.2 "SteamCMD downloads").
func TestRule17SteamCMDRecordConsent(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	a := researchApp(t, &now)
	var sent []feedback.SteamCMDRecord
	a.sendSteamCMDRecord = func(_ context.Context, r feedback.SteamCMDRecord) error {
		sent = append(sent, r)
		return nil
	}
	exe := filepath.Join(t.TempDir(), deps.SteamCMDExecutable())
	a.SteamCMDRun = func(string, []string) (string, error) {
		return fixtureLogin + fixtureItem + fixtureTimeout, nil
	}
	a.SteamCMDWait = func(time.Duration) {}
	run := func() {
		t.Helper()
		if _, err := a.runWorkshopBatches(exe, t.TempDir(), "anonymous", []string{"8100"}); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if len(sent) != 0 {
		t.Fatalf("sent without consent: %+v", sent)
	}
	for _, old := range []string{"on", "on:1"} {
		a.Store.SetMeta("cfg:network.research", old)
		run()
		if len(sent) != 0 {
			t.Fatalf("sent with older consent %q", old)
		}
	}
	a.Store.SetMeta("cfg:network.research", ResearchOn)
	a.Store.SetMeta("cfg:updates.auto", "off")
	run()
	if len(sent) != 0 {
		t.Fatal("sent with automatic checks off")
	}
	a.Store.SetMeta("cfg:updates.auto", "on")
	run() // one item timing out: three runs, RimArcho's two retries included
	if len(sent) != 3 {
		t.Fatalf("sent %d records for three runs", len(sent))
	}
	for i, r := range sent {
		if r.Attempt != i+1 || r.End != "timeout" || r.Login != "anonymous" || r.LanguageGroup == "" || !r.Valid() {
			t.Fatalf("record %d: %+v", i, r)
		}
	}
	run()
	run()
	if len(sent) != steamCMDRecordsADay {
		t.Fatalf("sent %d in a day, want at most %d", len(sent), steamCMDRecordsADay)
	}
	now = now.Add(24 * time.Hour)
	run()
	if len(sent) != steamCMDRecordsADay+3 {
		t.Fatalf("the next UTC day sent %d more", len(sent)-steamCMDRecordsADay)
	}
}
