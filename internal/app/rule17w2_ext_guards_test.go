package app_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/textures"
)

// 17 §2.1: installing a tool does not change settings: a todds the player chose stays
// selected after RimArcho installs its own copy.
func TestRule17InstallKeepsChosenTool(t *testing.T) {
	if textures.ToddsZipURL == "" {
		t.Skip("automatic installation is Windows-only")
	}
	e := testkit.New(t)
	e.App.TextureEncoder = &texEnc{}
	chosen := filepath.Join(e.Root, "external", "todds", textures.ToddsExecutable)
	e.WriteFile(chosen, "tool")
	e.MustRun("config", "set", "textures.todds", chosen)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("release/" + textures.ToddsExecutable)
	w.Write([]byte("own"))
	zw.Close()
	z := buf.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(z) }))
	defer srv.Close()
	e.App.ToddsZip = srv.URL
	if _, err := e.App.InstallDep(deps.Todds, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.App.Store.Meta("cfg:textures.todds"); got != chosen {
		t.Errorf("textures.todds after install: %q, want %q", got, chosen)
	}
	if i := e.App.Deps().Status(deps.Todds); filepath.Clean(i.Path) != filepath.Clean(chosen) || i.Own {
		t.Errorf("selected todds after install: %+v, want the chosen %s", i, chosen)
	}
}

// 17 §2.1: a manual update of RimArcho's own SteamCMD runs SteamCMD's own updater
// (`+quit`); it never downloads the bootstrap ZIP over the installed copy.
func TestRule17SteamCMDUpdateRunsItsOwnUpdater(t *testing.T) {
	e := testkit.New(t)
	e.App.SteamCMDNoPath = true
	own := filepath.Join(e.App.LocalDir(), deps.SteamCMD, deps.SteamCMDExecutable())
	e.WriteFile(own, "installed SteamCMD")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("downloaded the bootstrap ZIP over an installed SteamCMD")
		http.Error(w, "no", http.StatusGone)
	}))
	defer srv.Close()
	e.App.SteamCMDZip = srv.URL
	var ran []string
	e.App.SteamCMDStart = func(exe string, args []string, console bool) (app.SteamCMDProc, error) {
		ran = append([]string{exe}, args...)
		return accountProc{func() error { return nil }}, nil
	}
	if _, err := e.App.InstallDep(deps.SteamCMD, nil); err != nil {
		t.Fatal(err)
	}
	if len(ran) != 2 || filepath.Clean(ran[0]) != filepath.Clean(own) || ran[1] != "+quit" {
		t.Errorf("update ran %v, want %s +quit", ran, own)
	}
	if b, _ := os.ReadFile(own); string(b) != "installed SteamCMD" {
		t.Error("the installed SteamCMD was overwritten")
	}
}

// 17 §2.1: RimArcho installs only the todds release it supports: a download from the
// release URL with other bytes is refused and nothing is installed.
func TestRule17ToddsInstallOnlyPinnedRelease(t *testing.T) {
	if textures.ToddsZipURL == "" {
		t.Skip("automatic installation is Windows-only")
	}
	e := testkit.New(t)
	e.App.TextureEncoder = &texEnc{}
	body := bytes.Repeat([]byte("x"), int(textures.ToddsZipSize)) // the right size, other bytes
	var asked string
	e.App.HTTP.Transport = automaticTestTransport(func(r *http.Request) (*http.Response, error) {
		asked = r.URL.String()
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Body: io.NopCloser(bytes.NewReader(body)),
			ContentLength: int64(len(body)), Header: http.Header{}, Request: r}, nil
	})
	if _, err := e.App.InstallDep(deps.Todds, nil); err == nil || !strings.Contains(err.Error(), "not the file RimArcho expects") {
		t.Fatalf("installed an unexpected todds download: %v", err)
	}
	if asked != textures.ToddsZipURL {
		t.Errorf("downloaded %s, want the pinned release %s", asked, textures.ToddsZipURL)
	}
	if _, err := os.Stat(filepath.Join(e.App.ToddsDir(), textures.ToddsExecutable)); err == nil {
		t.Error("the refused download was installed")
	}
}

// 17 §5.1: update checks are automatic, installing is not: the automatic check records the
// new release and downloads nothing until the player confirms an install.
func TestRule17AutomaticCheckNeverInstalls(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(true)
	f := newSelfRelease(t)
	f.use(e.App)
	if ran, err := e.App.RunAutomatic(context.Background(), "self", nil); !ran || err != nil {
		t.Fatal(ran, err)
	}
	if st := e.App.AutomaticStatus("self"); st.Pending != 1 {
		t.Fatalf("the check found no update: %+v", st)
	}
	if n := f.zipHits.Load(); n != 0 {
		t.Errorf("the automatic check downloaded the release %d times", n)
	}
	if _, err := os.Stat(filepath.Join(f.program, app.UpdateDirName)); err == nil {
		t.Error("the automatic check started an install in the program folder")
	}
}

// rule17Tree lists every file under dir with its size and modification time, skipping the
// names skip accepts.
func rule17Tree(t *testing.T, dir string, skip func(rel string) bool) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if skip != nil && skip(rel) {
			return nil
		}
		if info, err := d.Info(); err == nil {
			out[rel] = fmt.Sprint(info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return out
}

// 17 §5.1: installing an update touches only the program folder: the data directory's
// files besides the database, the game, its Mods and saves, the Workshop and RimArcho's
// local folder stay as they were.
func TestRule17UpdaterTouchesOnlyTheProgram(t *testing.T) {
	if !app.SelfUpdateSupported() {
		t.Skip("self-update is Windows-only")
	}
	e := testkit.New(t)
	e.AddEnv(true)
	e.AddWorkshop("1001", testkit.Mod{Name: "One", PackageID: "t.one"})
	e.WriteFile(filepath.Join(e.App.LocalDir(), "locked", "keep.txt"), "local")
	f := newSelfRelease(t)
	f.use(e.App)
	for _, name := range selfupdate.Files {
		p := filepath.Join(f.program, name)
		if name == "monitor" {
			p = filepath.Join(p, "ArchoMonitor", "About", "About.xml")
		}
		e.WriteFile(p, "old "+name)
	}
	if _, _, err := e.App.CheckSelfUpdate(context.Background()); err != nil {
		t.Fatal(err)
	}
	notDB := func(rel string) bool { return strings.HasPrefix(filepath.Base(rel), "archo.db") }
	dirs := []string{e.Game, e.Workshop, e.UserData, e.App.LocalDir(), e.App.Home}
	before := map[string]map[string]string{}
	for _, d := range dirs {
		before[d] = rule17Tree(t, d, notDB)
	}
	if _, err := e.App.InstallSelfUpdate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got := f.files(t); got != allWith("new") {
		t.Fatalf("the update was not installed: %s", got)
	}
	for _, d := range dirs {
		if after := rule17Tree(t, d, notDB); fmt.Sprint(after) != fmt.Sprint(before[d]) {
			t.Errorf("the update changed %s:\nbefore %v\nafter  %v", d, before[d], after)
		}
	}
}

// TestRule17BackgroundReadersHelper is the child of TestRule17ReadersBesideARunningGame: it
// becomes an automatic check's process (lowered priority) with a game running.
func TestRule17BackgroundReadersHelper(t *testing.T) {
	if os.Getenv("RULE17_BACKGROUND_READERS") == "" {
		t.Skip("helper only")
	}
	e := testkit.New(t)
	e.AddEnv(false)
	e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 42} }
	e.App.SetAnalyzeBackground()
	fmt.Printf("READERS %d %d\n", e.App.AnalyzeWorkers, e.App.AnalyzeReaders)
}

// 17 §7.4 "Parsing pipeline": an automatic check beside a running game opens two files per
// parsing thread at once.
func TestRule17ReadersBesideARunningGame(t *testing.T) {
	cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestRule17BackgroundReadersHelper$", "-test.count=1", "-test.v"))
	cmd.Env = append(os.Environ(), "RULE17_BACKGROUND_READERS=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("helper: %v\n%s", err, out)
	}
	var workers, readers int
	_, line, ok := strings.Cut(string(out), "READERS ")
	if !ok {
		t.Fatalf("no report:\n%s", out)
	}
	fmt.Sscan(line, &workers, &readers)
	if workers < 1 || readers != 2*workers {
		t.Errorf("beside a running game: %d workers, %d readers; want two readers per worker", workers, readers)
	}
}

// 17 §2.1: tool update checks look only at RimArcho's own (managed) copies, and a todds
// prerelease or draft is no new version.
func TestRule17ToolChecksOnlyManagedStable(t *testing.T) {
	e := testkit.New(t)
	e.App.SteamCMDNoPath, e.App.ToddsNoPath = true, true
	e.App.TextureEncoder = &texEnc{}
	external := filepath.Join(e.Root, "external", "steamcmd", deps.SteamCMDExecutable())
	e.WriteFile(external, "player's own SteamCMD")
	e.MustRun("config", "set", "steamcmd.path", external)
	e.WriteFile(filepath.Join(e.App.LocalDir(), "todds", textures.ToddsExecutable), "fixture encoder")
	var asked []string
	base := e.App.HTTP.Transport
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		io.WriteString(w, `{"tag_name":"9.9.9","prerelease":true}`)
	}))
	defer srv.Close()
	e.App.HTTP.Transport = automaticTestTransport(func(r *http.Request) (*http.Response, error) {
		req, err := http.NewRequestWithContext(r.Context(), r.Method, srv.URL+r.URL.Path, nil)
		if err != nil {
			return nil, err
		}
		return base.RoundTrip(req)
	})
	if _, _, err := e.App.CheckToolUpdates(context.Background()); err == nil {
		t.Error("a prerelease counted as a stable todds release")
	}
	for _, p := range asked {
		if strings.Contains(p, "steam_cmd") {
			t.Errorf("checked the player's own SteamCMD: %s", p)
		}
	}
	if len(asked) != 1 {
		t.Errorf("requests %v, want only todds' latest release", asked)
	}
	if s := e.App.ToolUpdate(deps.Todds); s.Pending || s.Latest == "9.9.9" {
		t.Errorf("prerelease recorded as an update: %+v", s)
	}
}
