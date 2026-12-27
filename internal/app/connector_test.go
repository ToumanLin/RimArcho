package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// TestRule11ConnectorFallback: keep completed items and retry only incomplete
// public items with SteamCMD, without a second write on an install error (11 §1).
func TestRule11ConnectorFallback(t *testing.T) {
	base := t.TempDir()
	exe := filepath.Join(base, deps.SteamCMDExecutable())
	a := &App{}
	var called []string
	a.SteamCMDRun = func(_ string, args []string) (string, error) {
		called = append(called, scriptIDs(t, exe, args)...)
		return "Success. Downloaded item 8101", nil
	}
	d := workshopDownload{base: base, ids: []string{"8100", "8101", "8102"}, a: a, op: &SubscribeOp{}}
	results, err := d.remainingProviders(exe, "anonymous", workshopObserver(nil), map[string]workshopOutcome{"8100": {confirmed: true}, "8102": {err: errors.New("disk")}})
	if err != nil || !slices.Equal(called, []string{"8101"}) || !results["8100"].confirmed || !results["8101"].confirmed || results["8102"].err == nil {
		t.Fatal(results, called, err)
	}
}

// TestRule11ConnectorStaging: a partial transfer, an unrequested item or a
// canceled batch cannot replace existing files. Temporary files are removed (11 §1).
func TestRule11ConnectorStaging(t *testing.T) {
	for _, scenario := range []string{"canceled", "no manifest", "failed", "duplicate details"} {
		base := t.TempDir()
		old := filepath.Join(base, "steamapps", "workshop", "content", "294100", "42", "About", "About.xml")
		if err := os.MkdirAll(filepath.Dir(old), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(old, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
		d := workshopDownload{base: base, a: &App{}}
		ctx, cancel := context.WithCancel(context.Background())
		done := map[string]workshopOutcome{}
		var stage string
		fake := func(_ context.Context, _, dir string, _ []string, op string, f func(connectorEvent)) error {
			stage = dir
			if op != "download" {
				t.Fatal(op)
			}
			f(connectorEvent{Stage: "details", ID: 42, Manifest: 11})
			f(connectorEvent{Stage: "complete", ID: 999})
			about := filepath.Join(dir, "42", "About", "About.xml")
			if err := os.MkdirAll(filepath.Dir(about), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(about, []byte("new"), 0600); err != nil {
				t.Fatal(err)
			}
			if scenario != "no manifest" {
				f(connectorEvent{Stage: "manifest", ID: 42})
			}
			switch scenario {
			case "canceled":
				cancel()
			case "failed":
				f(connectorEvent{Stage: "failed", ID: 42, Phase: "integrity"})
			case "duplicate details":
				f(connectorEvent{Stage: "details", ID: 42, Manifest: 12})
			}
			f(connectorEvent{Stage: "complete", ID: 42})
			return io.ErrUnexpectedEOF
		}
		err := d.connectorBatch(fake, "fixture", []string{"42"}, &workshopTransfer{ctx: ctx}, done)
		cancel()
		if !errors.Is(err, io.ErrUnexpectedEOF) || len(done) > 0 {
			t.Fatal(done, err)
		}
		if b, e := os.ReadFile(old); e != nil || string(b) != "old" {
			t.Fatal(string(b), e)
		}
		if _, e := os.Stat(stage); !os.IsNotExist(e) {
			t.Fatal("staging kept", e)
		}
	}
}

// TestRule17ConnectorPin: verify every launch and reject changed components.
// Nothing fetched by the tests leaves the synthetic transport (17 §5).
func TestRule17ConnectorPin(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	const body = "fixture, not executable"
	saved := workshopDigest
	defer func() { workshopDigest = saved }()
	workshopDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(body)))
	calls := 0
	a := &App{SelfVersion: "1.2.3", Home: t.TempDir(), HTTP: &http.Client{Transport: operationFixture(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Path != "/ToumanLin/RimArcho/releases/download/v1.2.3/"+workshopAsset {
			t.Fatal(r.URL)
		}
		data := body
		if calls > 1 {
			data = "corrupt"
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})}}
	db, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a.Store = db
	anon := workshopAccount{account: "anonymous"}
	if !a.ConnectorPreferred() {
		t.Fatal("missing default preference")
	}
	for _, consent := range []string{"", "on:1", "off"} {
		if err := db.SetMeta("cfg:network.research", consent); err != nil {
			t.Fatal(err)
		}
		if a.standaloneConnector(anon) {
			t.Fatal("used RSC without current consent")
		}
		if _, err := a.connectorExe(context.Background()); !errors.Is(err, ErrConnectorResearch) {
			t.Fatal(err)
		}
	}
	if err := db.SetMeta("cfg:workshop.engine", "steamcmd"); err != nil {
		t.Fatal(err)
	}
	if a.ConnectorPreferred() {
		t.Fatal("explicit SteamCMD ignored")
	}
	if err := db.SetMeta("cfg:workshop.engine", "connector"); err != nil {
		t.Fatal(err)
	}
	pin := workshopDigest
	workshopDigest = ""
	if issue := a.ConnectorIssue(); issue == nil || !strings.Contains(issue.Error(), "build") {
		t.Fatal(issue)
	}
	workshopDigest = pin
	if err = db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	if !a.standaloneConnector(anon) || a.standaloneConnector(workshopAccount{account: "explicit"}) {
		t.Fatal("wrong account eligibility")
	}
	if err = db.SetMeta("cfg:network.proxy", "direct"); err != nil {
		t.Fatal(err)
	}
	if a.standaloneConnector(anon) {
		t.Fatal("non-system route ignored")
	}
	if err = db.SetMeta("cfg:network.proxy", "system"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	path, err := a.connectorExe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.connectorExe(ctx); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	if err = os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = a.connectorExe(ctx); err == nil || calls != 2 {
		t.Fatal(err, calls)
	}
}

// TestRule17ConnectorSampling: the operation observer gets coarse bands
// only, and is absent when network research is off (17 §2.2).
func TestRule17ConnectorSampling(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a := &App{Store: db, Now: time.Now, SelfVersion: "1.2.3"}
	if a.operationObserver() != nil {
		t.Fatal("research enabled")
	}
	var rows []netcfg.Performance
	stats := newConnectorStats(func(p netcfg.Performance) { rows = append(rows, p) })
	stats.event(connectorEvent{Stage: "login", MS: 550})
	stats.event(connectorEvent{Stage: "manifest", MS: 300})
	stats.event(connectorEvent{Stage: "progress", MS: 100, Bytes: 10})
	ready := int64(320)
	stats.event(connectorEvent{Stage: "complete", ConnectMS: &ready, ID: 999, MS: 2000, Bytes: 10, Chunks: 12, Retries: 3, Switches: 2, Repeated: 4})
	if len(rows) != 1 || rows[0].Connect != "lt1s" || rows[0].First != "lt1s" || rows[0].Result != "ok" || rows[0].Chunks != "10-99" || rows[0].Repeated != "lt64k" || rows[0].Switches != "2+" || rows[0].Source != "steam" {
		t.Fatal(rows)
	}
	stats.event(connectorEvent{Stage: "manifest", MS: 400})
	stats.event(connectorEvent{Stage: "complete", ID: 998, Bytes: 4096, Reused: 1024, MS: 500})
	if len(rows) != 1 {
		t.Fatal("local reuse counted as network throughput")
	}
	stats.event(connectorEvent{Stage: "complete", ID: 1000, MS: 100})
	if len(rows) != 2 || rows[1].Connect != "na" {
		t.Fatal("pooled CDN connection reused an earlier timing", rows)
	}
}

// TestRule11ConnectorInstall: only a requested, verified item enters the
// existing importer, and carries its Steam manifest for version checks (11 §1).
func TestRule11ConnectorInstall(t *testing.T) {
	base := t.TempDir()
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	d := workshopDownload{base: base, a: a}
	done := map[string]workshopOutcome{}
	fake := func(_ context.Context, _, dir string, _ []string, op string, f func(connectorEvent)) error {
		file := filepath.Join(dir, "42", "About", "About.xml")
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(file, []byte("<ModMetaData><name>Fixture</name><packageId>fixture.connector</packageId></ModMetaData>"), 0600); err != nil {
			return err
		}
		f(connectorEvent{Stage: "details", ID: 42, Manifest: 123})
		f(connectorEvent{Stage: "manifest", ID: 42})
		f(connectorEvent{Stage: "complete", ID: 42})
		return nil
	}
	err = d.connectorBatch(fake, "fixture", []string{"42"}, workshopObserver(nil), done)
	if err != nil || !done["42"].confirmed || d.connectorManifests["42"] != "123" {
		t.Fatal(err, done["42"].err)
	}
	file := filepath.Join(base, "steamapps", "workshop", "content", "294100", "42", "About", "About.xml")
	if b, err := os.ReadFile(file); err != nil || !strings.Contains(string(b), "fixture.connector") {
		t.Fatal(err)
	}
}

// TestRule11ConnectorPreview: report actual matching bytes, repair only
// mismatches and refuse partial plans when any manifest is absent (11 §1).
func TestRule11ConnectorPreview(t *testing.T) {
	base := t.TempDir()
	run := func(_ context.Context, _, dir string, _ []string, op string, emit func(connectorEvent)) error {
		if op != "verify" || filepath.Dir(dir) != base {
			t.Fatal(op, dir)
		}
		emit(connectorEvent{Stage: "verified", ID: 42, Manifest: 87, Files: 4, Bytes: 100, Reused: 80, Damaged: 1})
		emit(connectorEvent{Stage: "verified", ID: 43, Bytes: 100, Reused: 100})
		emit(connectorEvent{Stage: "verified", ID: 44, Bytes: 100, Reused: 100, Damaged: 1})
		return nil
	}
	op, left, err := inspectWorkshop(context.Background(), run, "", base, []string{"42", "43", "44"})
	if err != nil || !slices.Equal(left, []string{"42", "44"}) || len(op.Items) != 3 || !strings.Contains(op.Items[0].Result, "20 bytes") {
		t.Fatal(op, left, err)
	}
	if got := op.Items[0].WorkshopCheck; got == nil || got.Manifest != "87" || got.MissingBytes != 20 || got.Damaged != 1 || got.Files != 4 {
		t.Fatal(got)
	}
	_, left, err = inspectWorkshop(context.Background(), run, "", base, []string{"42", "45"})
	if err == nil || len(left) > 0 {
		t.Fatal("incomplete check allowed repair")
	}
}

// TestRule11ConnectorParallel: starting the second transfer leaves the first
// active; interleaved byte counts belong to their own items (11 §1).
func TestRule11ConnectorParallel(t *testing.T) {
	d := workshopDownload{base: t.TempDir(), a: &App{}}
	w := workshopObserver(nil)
	w.items = []TaskItem{{Ref: "ws:42"}, {Ref: "ws:43"}}
	fake := func(_ context.Context, _, _ string, _ []string, _ string, f func(connectorEvent)) error {
		for _, id := range []uint64{42, 43} {
			f(connectorEvent{ID: id, Stage: "details", Manifest: id, Bytes: 500})
			f(connectorEvent{ID: id, Stage: "manifest"})
			f(connectorEvent{ID: id, Stage: "progress", Bytes: int64(id)})
		}
		if w.items[0].State != ItemRun || w.items[1].State != ItemRun || w.items[0].Got != 42 || w.items[1].Got != 43 {
			t.Fatal(w.items)
		}
		return io.ErrUnexpectedEOF
	}
	if err := d.connectorBatch(fake, "", []string{"42", "43"}, w, map[string]workshopOutcome{}); err != io.ErrUnexpectedEOF {
		t.Fatal(err)
	}
}

// TestRule11StandaloneConnector: without SteamCMD, only unfinished items
// need a retry; a successful batch needs no fallback (11 §1).
func TestRule11StandaloneConnector(t *testing.T) {
	a := &App{SteamCMDRun: func(string, []string) (string, error) { t.Fatal("missing SteamCMD invoked"); return "", nil }}
	d := workshopDownload{a: a, ids: []string{"1", "2"}}
	out, err := d.remainingProviders("", "anonymous", nil, map[string]workshopOutcome{"1": {confirmed: true}})
	if err != nil || !out["1"].confirmed || !strings.Contains(out["2"].why(), "install SteamCMD") {
		t.Fatal(out, err)
	}
	out["2"] = workshopOutcome{confirmed: true}
	if _, err = d.remainingProviders("", "anonymous", nil, out); err != nil {
		t.Fatal(err)
	}
}

// TestRule11ConnectorCompletion: both managed providers count as successful
// downloads eligible for credit, but Steam subscriptions never do (11 §1).
func TestRule11ConnectorCompletion(t *testing.T) {
	for _, result := range []string{connectorDownloaded, steamCMDDownloaded} {
		ok, failed := subscribeOutcome(result)
		if !ok || failed || !managedWorkshopDownload(result) {
			t.Fatal(result)
		}
	}
	for _, result := range []string{"ok", "failed: download", cancelledResult, "would download with Steam Connector"} {
		if managedWorkshopDownload(result) {
			t.Fatal(result)
		}
	}
	if got := subscribeRoute(SubscribeItem{Result: connectorDownloaded}); got != "RimArcho Connector" {
		t.Fatal(got)
	}
}

// TestRule11SteamCopyVerification: 11 §1 verification selects the Steam library,
// not a managed duplicate, and fails closed on stale or ambiguous identities.
func TestRule11SteamCopyVerification(t *testing.T) {
	library := t.TempDir()
	root := filepath.Join(library, "steamapps", "workshop", "content", "294100")
	if err := os.MkdirAll(filepath.Join(root, "42"), 0755); err != nil {
		t.Fatal(err)
	}
	m := &store.Mod{Kind: source.Workshop, SourceID: "steam", Rel: "42", Status: "live"}
	ix := &Index{Sources: []*source.Source{{Kind: source.Workshop, Root: root, ID: "steam"}}, Mods: []*store.Mod{{Kind: source.SteamCMD, Rel: "42", Status: "live"}, m}}
	if got, err := ix.steamVerifyLibrary("42"); err != nil || got != library {
		t.Fatal(got, err)
	}
	reject := func() {
		t.Helper()
		if _, err := ix.steamVerifyLibrary("42"); err == nil {
			t.Fatal("unexpected Steam source")
		}
	}
	m.Residue = true
	reject()
	m.Residue = false
	m.RealPath = t.TempDir()
	reject()
	m.RealPath = ""
	ix.Mods = append(ix.Mods, m)
	reject()
	ix.Mods = ix.Mods[:1]
	reject()
}

// TestRule17ConnectorUpgrade: browsing never provisions the helper. First use
// selects the current release pin; a failed upgrade falls back to SteamCMD,
// not a previous executable, and a retry preserves rollback (17 §5).
func TestRule17ConnectorUpgrade(t *testing.T) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	saved := workshopDigest
	defer func() { workshopDigest = saved }()
	home := t.TempDir()
	db, err := store.Open(filepath.Join(home, "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.SetMeta("cfg:network.research", ResearchOn); err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta("cfg:updates.auto", "off"); err != nil {
		t.Fatal(err)
	}
	const old = "old fixture"
	const next = "new fixture"
	digest := func(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }
	version, body := "1.2.3", old
	calls := 0
	client := &http.Client{Transport: operationFixture(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.String() != "https://github.com/ToumanLin/RimArcho/releases/download/v"+version+"/"+workshopAsset {
			t.Fatal(r.Method, r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	a := &App{Home: home, Store: db, SelfVersion: version, HTTP: client}
	ctx := context.Background()
	workshopDigest = digest(old)
	dir := a.cacheDir("workshop-connector")
	ids := []string{"8101"}
	if got := a.connectorDetails(ctx, ids); len(got) != 0 || calls != 0 {
		t.Fatal("browsing provisioned helper", got, calls)
	}
	first, err := a.connectorExe(ctx)
	if err != nil || calls != 1 || first != filepath.Join(dir, digest(old)+".exe") || !checkedConnector(first, digest(old)) {
		t.Fatal(first, calls, err)
	}

	// A stale asset served under the new tag must fail verification.
	version = "1.2.4"
	a.SelfVersion = version
	workshopDigest = digest(next)
	exe := filepath.Join(home, deps.SteamCMDExecutable())
	var fallback []string
	a.SteamCMDRun = func(_ string, args []string) (string, error) {
		fallback = append(fallback, scriptIDs(t, exe, args)...)
		return "Success. Downloaded item 8101", nil
	}
	d := workshopDownload{a: a, base: home, ids: ids, op: &SubscribeOp{}}
	results, err := d.runProviders(exe, "anonymous", workshopObserver(nil))
	if err != nil || calls != 2 || !slices.Equal(fallback, ids) || !results["8101"].confirmed {
		t.Fatal(results, fallback, calls, err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != filepath.Base(first) {
		t.Fatal("failed upgrade left files", files, err)
	}
	results, err = d.runProviders("", "anonymous", workshopObserver(nil))
	if err != nil || calls != 3 || results["8101"].err == nil || !slices.Equal(fallback, ids) {
		t.Fatal("missing SteamCMD", results, calls, fallback, err)
	}

	body = next
	second, err := a.connectorExe(ctx)
	if err != nil || calls != 4 || second != filepath.Join(dir, digest(next)+".exe") || !checkedConnector(second, digest(next)) {
		t.Fatal(second, calls, err)
	}
	a.SelfVersion, workshopDigest = "1.2.3", digest(old)
	if path, err := a.connectorExe(ctx); err != nil || path != first || calls != 4 {
		t.Fatal("rollback fetched helper", path, calls, err)
	}
}

// connectorServer serves body as the component, in answers the test scripts one by one:
// cut n sends n bytes and breaks off, 0 the rest, -1 HTTP 503.
type connectorServer struct {
	t      *testing.T
	body   string
	cuts   []int
	ranges []string
	path   string
}

func (c *connectorServer) RoundTrip(r *http.Request) (*http.Response, error) {
	c.path = r.URL.Path
	if len(c.cuts) == 0 {
		c.t.Fatal("one request too many")
	}
	cut := c.cuts[0]
	c.cuts, c.ranges = c.cuts[1:], append(c.ranges, r.Header.Get("Range"))
	if cut < 0 {
		return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
	}
	rest, code, h := c.body, 200, http.Header{}
	if from := rangeStart(strings.Replace(r.Header.Get("Range"), "=", " ", 1)); from > 0 {
		rest, code = c.body[from:], 206
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(c.body)-1, len(c.body)))
	}
	size := int64(len(rest))
	var body io.Reader = strings.NewReader(rest)
	if cut > 0 {
		body = io.MultiReader(strings.NewReader(rest[:cut]), iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	return &http.Response{StatusCode: code, Header: h, ContentLength: size, Body: io.NopCloser(body)}, nil
}

func connectorDownloadApp(t *testing.T, srv *connectorServer) (*App, string) {
	t.Helper()
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		t.Skip("Windows x64")
	}
	digest, release, pause, least := workshopDigest, workshopRelease, connectorPause, connectorLeast
	t.Cleanup(func() {
		workshopDigest, workshopRelease, connectorPause, connectorLeast = digest, release, pause, least
	})
	workshopDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(srv.body)))
	connectorPause, connectorLeast = 0, 4
	db, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for k, v := range map[string]string{"cfg:network.research": ResearchOn, "cfg:updates.source": "github"} {
		if err := db.SetMeta(k, v); err != nil {
			t.Fatal(err)
		}
	}
	a := &App{SelfVersion: "1.2.3", Home: t.TempDir(), Store: db, HTTP: &http.Client{Transport: srv}}
	return a, filepath.Join(a.cacheDir("workshop-connector"), workshopDigest+".exe")
}

// TestRule17ConnectorResume: a slow or broken connection still gets RSC's program. The
// download asks for the missing rest only, goes on while each try brings something, and
// keeps what arrived when it gives up, for the next time (17 §5).
func TestRule17ConnectorResume(t *testing.T) {
	srv := &connectorServer{t: t, body: "0123456789abcdefghij", cuts: []int{5, -1, 5, -1, -1, 0}}
	a, name := connectorDownloadApp(t, srv)
	var last [2]int64
	ended := 0
	a.ConnectorDownload = func(func()) (func(int64, int64), func(error)) {
		return func(done, total int64) { last = [2]int64{done, total} }, func(err error) {
			ended++
			if err != nil {
				t.Error(err)
			}
		}
	}
	if got, err := a.connectorExe(context.Background()); err != nil || got != name {
		t.Fatal(got, err)
	}
	if want := []string{"", "bytes=5-", "bytes=5-", "bytes=10-", "bytes=10-", "bytes=10-"}; !slices.Equal(srv.ranges, want) {
		t.Fatal(srv.ranges)
	}
	if last[1] != 20 || ended != 1 {
		t.Fatal("progress", last, ended)
	}
	if files, _ := os.ReadDir(filepath.Dir(name)); len(files) != 1 {
		t.Fatal("left behind", files)
	}

	srv = &connectorServer{t: t, body: "0123456789abcdefghij", cuts: []int{6, -1, -1, -1}}
	a, name = connectorDownloadApp(t, srv)
	_, err := a.connectorExe(context.Background())
	var d *ConnectorDownloadError
	if !errors.As(err, &d) || d.Done != 6 || d.Total != 20 {
		t.Fatal(err)
	}
	srv.cuts, srv.ranges = []int{0}, nil
	if _, err := a.connectorExe(context.Background()); err != nil || !slices.Equal(srv.ranges, []string{"bytes=6-"}) {
		t.Fatal(srv.ranges, err)
	}
	if !checkedConnector(name, workshopDigest) {
		t.Fatal("not installed")
	}
}

// TestRule17ConnectorCarrier: a release whose connector/ did not change takes the program
// from the release that carries it (17 §5).
func TestRule17ConnectorCarrier(t *testing.T) {
	srv := &connectorServer{t: t, body: "fixture", cuts: []int{0}}
	a, _ := connectorDownloadApp(t, srv)
	workshopRelease = "v1.1.0"
	if _, err := a.connectorExe(context.Background()); err != nil {
		t.Fatal(err)
	}
	if srv.path != "/ToumanLin/RimArcho/releases/download/v1.1.0/"+workshopAsset {
		t.Fatal(srv.path)
	}
}

// TestRule17ConnectorArchive: from the Lanzou folder comes a ZIP with the program alone,
// and only bytes with the pinned digest are installed (17 §5).
func TestRule17ConnectorArchive(t *testing.T) {
	a, name := connectorDownloadApp(t, &connectorServer{t: t, body: "fixture"})
	j := a.connectorJob(name)
	defer j.cancel()
	if j.lanzou != nil {
		t.Fatal("Lanzou used although updates come from GitHub only")
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	pack := func(entry, body string) string {
		path := filepath.Join(t.TempDir(), "x.zip")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		z := zip.NewWriter(f)
		w, _ := z.Create(entry)
		io.WriteString(w, body)
		if err := errors.Join(z.Close(), f.Close()); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, bad := range []string{pack("other.exe", "fixture"), pack(workshopAsset, "changed")} {
		if err := j.unpack(bad); err == nil || checkedConnector(name, workshopDigest) {
			t.Fatal("accepted", bad)
		}
	}
	if err := j.unpack(pack(workshopAsset, "fixture")); err != nil || !checkedConnector(name, workshopDigest) {
		t.Fatal(err)
	}
}

// A page that stops waiting leaves the download running; the next one joins it.
func TestConnectorDownloadOutlivesItsPage(t *testing.T) {
	gate := make(chan struct{})
	srv := &connectorServer{t: t, body: "fixture", cuts: []int{0}}
	a, _ := connectorDownloadApp(t, srv)
	a.HTTP = &http.Client{Transport: operationFixture(func(r *http.Request) (*http.Response, error) { <-gate; return srv.RoundTrip(r) })}
	page, leave := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer leave()
	if _, err := a.connectorExe(page); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	close(gate)
	if _, err := a.connectorExe(context.Background()); err != nil || len(srv.ranges) != 1 {
		t.Fatal(srv.ranges, err)
	}
}

// TestRule17BesideConnector: an adjacent program or single-file ZIP is copied
// only if it matches the build pin. Neither the source nor another version is run (17 §5).
func TestRule17BesideConnector(t *testing.T) {
	const data = "offline synthetic component"
	j := connectorJob{name: filepath.Join(t.TempDir(), "cache"), beside: t.TempDir(), digest: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
	path := filepath.Join(j.beside, workshopAsset)
	if err := os.WriteFile(path, []byte("wrong"), 0600); err != nil {
		t.Fatal(err)
	}
	if j.useLocal() || j.refused != workshopAsset {
		t.Fatal("invalid program", j.refused)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if !j.useLocal() || !checkedConnector(path, j.digest) || !checkedConnector(j.name, j.digest) {
		t.Fatal("copy")
	}
	if err := os.Remove(j.name); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(j.beside, ConnectorLanzouName(j.digest)))
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	w, err := z.Create(workshopAsset)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(w, data); err != nil {
		t.Fatal(err)
	}
	if err = errors.Join(z.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	if !j.useLocal() || !checkedConnector(j.name, j.digest) {
		t.Fatal("ZIP")
	}
}

// TestRule17ConnectorIsNotAMod: provisioning the component from a local
// package writes only to the application cache, without contacting Steam or
// creating an item in the player's library (17 §5).
func TestRule17ConnectorIsNotAMod(t *testing.T) {
	srv := &connectorServer{t: t, body: "synthetic offline component"}
	a, name := connectorDownloadApp(t, srv)
	a.SelfProgram = t.TempDir()
	src := filepath.Join(a.SelfProgram, workshopAsset)
	if err := os.WriteFile(src, []byte(srv.body), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := a.connectorExe(context.Background())
	if err != nil || got != name || !checkedConnector(name, workshopDigest) || len(srv.ranges) != 0 {
		t.Fatal(got, err, srv.ranges)
	}
	entries, err := os.ReadDir(a.Home)
	if err != nil || len(entries) != 1 || entries[0].Name() != "cache" {
		t.Fatal("unexpected entries outside cache", entries, err)
	}
}
