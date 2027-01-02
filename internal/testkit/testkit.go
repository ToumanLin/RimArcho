// Package testkit builds synthetic RimWorld environments in a temporary directory for the
// identity acceptance tests (04 §5) and the CLI golden tests. Everything it writes lives
// under t.TempDir(); it never touches a real game or workshop folder.
package testkit

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/machine"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
)

// Start is the fake clock's initial time.
var Start = time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

// Env is a synthetic Steam install with RimWorld, a workshop folder, an optional SteamCMD
// folder and a user data directory, plus an opened RimArcho data directory.
type Env struct {
	T          testing.TB
	Root       string
	Steam      string // Steam client root (= first library)
	Game       string // <Steam>/steamapps/common/RimWorld
	Workshop   string // <Steam>/steamapps/workshop/content/294100
	SteamCMD   string // <Root>/steamcmd/steamapps/workshop/content/294100
	UserData   string
	ModsConfig string
	Home       string
	RecycleBin string // <Root>/RecycleBin: the fake recycle bin every App here uses (Recycle)
	App        *app.App
	Launched   []string // command lines the stub launcher received
	// Around, when set, runs each Run inside it: a surface whose background work uses App
	// under its own lock (the window's API.mu) takes that lock, so a test's command never
	// runs beside that work on the same App (CI race of 2026-12-15, TestSeparateCopyFromDetail).
	Around func(run func())

	children atomic.Uint64 // ChildApp calls, for each child's ID stream
	analyses running       // in-process analyses (AnalyzeRunner), waited for before the temp dir goes

	now        atomic.Pointer[time.Time]
	subscribed map[string]bool
	manifests  map[string]int
	updated    map[string]int64
}

// TempDir is t.TempDir() with its links resolved. macOS temp folders sit behind a link
// (/var is /private/var); real homes do not, and RimArcho resolves the paths it follows, so
// a resolved root keeps them equal to the ones tests expect. Windows keeps the folder as is.
func TempDir(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	if runtime.GOOS != "windows" {
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
	}
	return root
}

// New creates the fixture layout: Core in Data/, empty Mods/, an empty workshop library with
// an ACF, and user data with a ModsConfig.xml. The app is opened with a fake clock and a
// seeded ID source so output is reproducible.
func New(t testing.TB) *Env {
	t.Helper()
	root := TempDir(t)
	e := &Env{T: t, Root: root, subscribed: map[string]bool{}, manifests: map[string]int{}, updated: map[string]int64{}}
	e.setNow(Start)
	// A page read the surface started on a session of its own (App.ReadSession) can still be
	// running when the test ends: a TUI command goes on after the program quits. Wait for
	// every connection to the fixture's database to close, after every later cleanup and
	// before the temp dir is removed (Windows cannot delete an open archo.db).
	t.Cleanup(func() { waitClosed(t, filepath.Join(root, "ArchoHome", "archo.db")) })
	// A background analysis (EnsureAnalysis with AnalyzeWait) outlives the call that started
	// it, as the `archo analyze` child does; nothing the surface closes waits for it. Wait
	// here, after every later cleanup and before the temp dir is removed: on a slow runner
	// it still had archo.db open ("being used by another process").
	t.Cleanup(e.analyses.wait)
	e.layout()
	e.WriteFile(filepath.Join(e.Game, "RimWorldWin64.exe"), "")
	// The executable Steam's default launch entry starts (09 §2 "Steam's launch entry"),
	// so a Steam launch of the fixture goes through Steam; a real 1.6 game lacks it.
	e.WriteFile(filepath.Join(e.Game, "RimWorld.exe"), "")
	e.WriteFile(filepath.Join(e.Game, "Version.txt"), "1.6.4633 rev1261\n")
	e.MkdirAll(filepath.Join(e.Game, "Mods"))
	e.CopyTemplate("core", filepath.Join(e.Game, "Data", "Core"))
	e.MkdirAll(e.Workshop)
	e.writeACF()
	e.WriteFile(filepath.Join(e.Steam, "steamapps", "libraryfolders.vdf"), fmt.Sprintf(
		"\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t%q\n\t\t\"apps\"\n\t\t{\n\t\t\t\"294100\"\t\t\"1\"\n\t\t}\n\t}\n}\n",
		strings.ReplaceAll(e.Steam, `\`, `\\`)))
	e.WriteFile(filepath.Join(e.UserData, "Config", "ModsConfig.xml"),
		"<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<ModsConfigData>\n  <version>1.6.4633 rev1261</version>\n  <activeMods>\n    <li>ludeon.rimworld</li>\n  </activeMods>\n</ModsConfigData>\n")
	e.WriteFile(filepath.Join(e.Home, "archo.db"), string(emptySchema(t)))
	e.Open()
	return e
}

// Join is the fixture at root for another process: a test binary that a test started again,
// beside the one that made the fixture or after it. Nothing is written until the caller does.
func Join(t testing.TB, root string) *Env {
	t.Helper()
	e := &Env{T: t, Root: root, subscribed: map[string]bool{}, manifests: map[string]int{}, updated: map[string]int64{}}
	e.setNow(Start)
	t.Cleanup(e.analyses.wait)
	e.layout()
	return e
}

func (e *Env) layout() {
	root := e.Root
	e.Steam = filepath.Join(root, "Steam")
	e.Game = filepath.Join(e.Steam, "steamapps", "common", "RimWorld")
	e.Workshop = filepath.Join(e.Steam, "steamapps", "workshop", "content", env.WorkshopAppID)
	e.SteamCMD = filepath.Join(root, "steamcmd", "steamapps", "workshop", "content", env.WorkshopAppID)
	e.UserData = filepath.Join(root, "AppData", "LocalLow", "Ludeon Studios", "RimWorld by Ludeon Studios")
	e.ModsConfig = filepath.Join(e.UserData, "Config", "ModsConfig.xml")
	e.Home = filepath.Join(root, "ArchoHome")
	e.RecycleBin = filepath.Join(root, "RecycleBin")
}

var schemaOnce struct {
	sync.Once
	db  []byte
	err error
}

// emptySchema is a new database file at the current schema version, built once per test
// process. Creating the schema runs every migration step's SQL (about 30 ms); copying the
// file is much cheaper, and app.Open then opens it like any existing database.
func emptySchema(t testing.TB) []byte {
	t.Helper()
	schemaOnce.Do(func() {
		dir, err := os.MkdirTemp("", "testkit-schema-")
		if err != nil {
			schemaOnce.err = err
			return
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "archo.db")
		s, err := store.Open(path)
		if err != nil {
			schemaOnce.err = err
			return
		}
		if err := s.Close(); err != nil {
			schemaOnce.err = err
			return
		}
		schemaOnce.db, schemaOnce.err = os.ReadFile(path)
	})
	if schemaOnce.err != nil {
		t.Fatal(schemaOnce.err)
	}
	return schemaOnce.db
}

// Open (re)opens the RimArcho data directory with deterministic clock and IDs.
func (e *Env) Open() {
	e.T.Helper()
	if e.App != nil {
		e.App.Close()
	}
	a, err := e.openApp([32]byte{'r', 'i', 'm', 'a', 'r', 'c', 'h', 'o'})
	if err != nil {
		e.T.Fatal(err)
	}
	e.App = a
	e.T.Cleanup(func() { a.Close() })
}

// ChildApp opens another App on the fixture's data directory, configured as Open configures
// e.App: what a child process (`archo scan`, `archo analyze`) has. A stand-in for such a
// child uses it instead of e.App, which the surface under test uses at the same time. The
// caller closes it. Each child draws IDs from its own stream (a real child's are random):
// the same seed as e.App would hand out IDs e.App already gave to rows.
func (e *Env) ChildApp() (*app.App, error) {
	seed := [32]byte{'c', 'h', 'i', 'l', 'd'}
	binary.LittleEndian.PutUint64(seed[8:], e.children.Add(1))
	return e.openApp(seed)
}

// OwnIDs gives the Apps of a Join a stream of IDs no other process on the fixture draws from.
func (e *Env) OwnIDs(name string) {
	var b [8]byte
	copy(b[:], name)
	e.children.Store(binary.LittleEndian.Uint64(b[:]))
}

func (e *Env) openApp(seed [32]byte) (*app.App, error) {
	a, err := app.Open(e.Home)
	if err != nil {
		return nil, err
	}
	a.MemoryProbe = func() machine.Memory { return machine.Memory{} }
	a.Now = e.Now
	a.Rand = rand.NewChaCha8(seed)
	a.Loc = time.UTC
	a.Detect = env.DetectOptions{SteamRoots: []string{e.Steam}, ManualRoots: []string{}, Home: e.Root, GOOS: "windows", SkipRegistry: true}
	// The lock library (07 §5) stays inside the fixture.
	a.LockBase = filepath.Join(e.Root, "LocalAppData")
	// So do RimArcho's folders on the game's drive (11 §1 item 3, 02 §1) when a test puts
	// the game on another volume: never the root of a real drive.
	a.VolumeRoot = func(string) string { return filepath.Join(e.Root, "GameVolume") }
	// Recycling stays inside the fixture: a test never reaches the player's own recycle
	// bin (source.ErrTestRecycle, 17 §4). A test that watches recycles replaces it.
	a.TrashFunc = e.Recycle
	// The fixtures' steam_api64.dll is a few words of text, never loaded (the worker is faked):
	// it passes the check for Valve's signature, which TestRule11NotValveLibrary tests.
	a.SteamLibCheck = func(string) error { return nil }
	// Uninstall stays inside the fixture: kept saves and packs go to <root>/Documents, no
	// other RimArcho is found, and the clean-up script is never started.
	a.UninstallKeepBase = filepath.Join(e.Root, "Documents")
	a.UninstallLog = filepath.Join(e.Root, "uninstall.log")
	a.ArchoProbe = func() []int { return nil }
	a.AfterExitFunc = func(app.AfterExit) error { return nil }
	// No bundled Archo Monitor unless a test brings one (19 §6).
	a.MonitorBundle = app.MonitorNone
	// The DDS encoder is only what a test brings (Texture optimisation), never one on PATH.
	a.ToddsNoPath = true
	a.ToddsSystem = func() bool { return true } // the pinned todds runs; not this machine's libstdc++
	// The host's own Steam client is never asked who is signed in.
	a.SteamSignedIn = func() (string, bool) { return "", false }
	// The host's Steam client is never looked for: it counts as running, so a Steam
	// launch stays one unless a test says otherwise.
	a.SteamRunning = func() bool { return true }
	// Never start a process from a test: launches are only recorded.
	a.Launcher = func(exe string, args []string, dir string) error {
		e.Launched = append(e.Launched, strings.Join(append([]string{exe}, args...), " "))
		return nil
	}
	a.TestGameStart = func(*exec.Cmd) error { return fmt.Errorf("test game starter not configured") }
	// Workshop retries do not sleep through the real 5 s / 15 s backoff.
	a.SteamCMDWait = func(time.Duration) {}
	// The Def/Patch analysis runs in-process instead of an `archo analyze` child.
	a.AnalyzeRunner = func(from *app.App, progress func(string)) error {
		e.analyses.add(1)
		defer e.analyses.add(-1)
		return app.InProcessAnalyze(from, progress)
	}
	a.SavesIndexRunner = app.InProcessSavesIndex(a)
	// Never go online: a test that needs a remote serves it on loopback (httptest) and points
	// the matching URL or client there. Anything else, such as a Workshop description fetched
	// when a detail pane opens, fails at once instead of waiting on the network and writing
	// into the fixture after the test has ended.
	a.HTTP = &http.Client{Timeout: 15 * time.Second, Transport: offline}
	// Never read the host's Steam logs.
	a.SteamClientRoots = func() []string { return nil }
	return a, nil
}

// Recycle is the fixture's recycle bin: it moves path into RecycleBin under a free name,
// as the real bin keeps what it is given. A missing path fails, as the real bin does.
func (e *Env) Recycle(path string) error {
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	if err := os.MkdirAll(e.RecycleBin, 0o755); err != nil {
		return err
	}
	name := filepath.Base(path)
	dst := filepath.Join(e.RecycleBin, name)
	for i := 2; ; i++ {
		if _, err := os.Lstat(dst); os.IsNotExist(err) {
			break
		}
		dst = filepath.Join(e.RecycleBin, fmt.Sprintf("%s.%d", name, i))
	}
	return os.Rename(path, dst)
}

// offline dials loopback only and uses no proxy (a local proxy would forward to the internet).
var offline = &http.Transport{
	Proxy: nil,
	DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return nil, fmt.Errorf("test fixture is offline: %s", addr)
		}
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	},
}

// Advance moves the fake clock. A launch's work in the background may read it meanwhile.
func (e *Env) Advance(d time.Duration) { e.setNow(e.Now().Add(d)) }

func (e *Env) setNow(t time.Time) { e.now.Store(&t) }

// Now is the fake clock's current time.
func (e *Env) Now() time.Time { return *e.now.Load() }

// Run executes an archo command line.
func (e *Env) Run(args ...string) (out string, code int) {
	if e.Around == nil {
		return cmds.Execute(e.App, args)
	}
	e.Around(func() { out, code = cmds.Execute(e.App, args) })
	return out, code
}

// MustRun executes a command and fails the test on a non-zero exit code.
func (e *Env) MustRun(args ...string) string {
	e.T.Helper()
	out, code := e.Run(args...)
	if code != 0 {
		e.T.Fatalf("archo %s: exit %d\n%s", strings.Join(args, " "), code, out)
	}
	return out
}

// AddEnv registers the fixture as environment "main" (game, user data, workshop and,
// with steamcmd, the SteamCMD folder) and makes it current.
func (e *Env) AddEnv(steamcmd bool) string {
	e.T.Helper()
	args := []string{"env", "add", "main", "--game", e.Game, "--user-data", e.UserData, "--workshop", e.Workshop}
	if steamcmd {
		e.MkdirAll(e.SteamCMD)
		args = append(args, "--steamcmd", e.SteamCMD)
	}
	return e.MustRun(args...)
}

// Scrub makes output path-independent: the temp root becomes $ROOT and separators "/".
func (e *Env) Scrub(s string) string {
	// The temp dir may be spelled with 8.3 short names (TOUMAN~1) or expanded ones.
	if real, err := source.RealPath(e.Root); err == nil {
		s = strings.ReplaceAll(s, real, "$ROOT")
	}
	s = strings.ReplaceAll(s, e.Root, "$ROOT")
	return strings.ReplaceAll(s, `\`, "/")
}

// ---- files ----

// MkdirAll creates a directory.
func (e *Env) MkdirAll(p string) {
	e.T.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		e.T.Fatal(err)
	}
}

// WriteFile writes a file, creating parent directories.
func (e *Env) WriteFile(p, content string) {
	e.T.Helper()
	e.MkdirAll(filepath.Dir(p))
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		e.T.Fatal(err)
	}
}

// RepoRoot is the repository root: found from this file's path, or, when the build trimmed
// paths (-trimpath), by walking up from the working directory to go.mod.
func RepoRoot() string {
	if _, file, _, ok := runtime.Caller(0); ok && filepath.IsAbs(file) {
		return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	}
	wd, _ := os.Getwd()
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return wd
		}
	}
}

// TemplateDir is testdata/mods.
func TemplateDir() string {
	return filepath.Join(RepoRoot(), "testdata", "mods")
}

// CopyTemplate copies testdata/mods/<name> to dst.
func (e *Env) CopyTemplate(name, dst string) {
	e.T.Helper()
	e.CopyTree(filepath.Join(TemplateDir(), name), dst)
}

// CopyTree copies a directory recursively (regular files only), like a player copying a
// folder in Explorer: mtimes are reset.
func (e *Env) CopyTree(src, dst string) {
	e.T.Helper()
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
	if err != nil {
		e.T.Fatal(err)
	}
	e.stamp(dst)
}

// stamp gives a mod folder the fake clock's time, so what reads folder times (Mod library's
// update date, 16 §2.9) is reproducible.
func (e *Env) stamp(dir string) {
	os.Chtimes(dir, e.Now(), e.Now())
}

// Move renames a file or directory.
func (e *Env) Move(src, dst string) {
	e.T.Helper()
	e.MkdirAll(filepath.Dir(dst))
	if err := os.Rename(src, dst); err != nil {
		e.T.Fatal(err)
	}
}

// Remove deletes a directory tree.
func (e *Env) Remove(p string) {
	e.T.Helper()
	if err := os.RemoveAll(p); err != nil {
		e.T.Fatal(err)
	}
}

// ---- mods ----

// Mod describes a synthetic mod.
type Mod struct {
	PackageID string
	Name      string
	Author    string
	Supported []string
	Deps      []string
	LoadAfter []string
	Workshop  string            // About/PublishedFileId.txt
	Files     map[string]string // extra files by relative path (Defs, Patches, textures …)
}

// AboutXML renders an About.xml for m.
func (m Mod) AboutXML() string {
	var sb strings.Builder
	sb.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<ModMetaData>\n")
	if m.PackageID != "" {
		fmt.Fprintf(&sb, "  <packageId>%s</packageId>\n", m.PackageID)
	}
	fmt.Fprintf(&sb, "  <name>%s</name>\n", m.Name)
	if m.Author != "" {
		fmt.Fprintf(&sb, "  <author>%s</author>\n", m.Author)
	}
	sup := m.Supported
	if sup == nil {
		sup = []string{"1.6"}
	}
	sb.WriteString("  <supportedVersions>\n")
	for _, v := range sup {
		fmt.Fprintf(&sb, "    <li>%s</li>\n", v)
	}
	sb.WriteString("  </supportedVersions>\n")
	if len(m.Deps) > 0 {
		sb.WriteString("  <modDependencies>\n")
		for _, d := range m.Deps {
			fmt.Fprintf(&sb, "    <li>\n      <packageId>%s</packageId>\n      <displayName>%s</displayName>\n    </li>\n", d, d)
		}
		sb.WriteString("  </modDependencies>\n")
	}
	if len(m.LoadAfter) > 0 {
		sb.WriteString("  <loadAfter>\n")
		for _, p := range m.LoadAfter {
			fmt.Fprintf(&sb, "    <li>%s</li>\n", p)
		}
		sb.WriteString("  </loadAfter>\n")
	}
	sb.WriteString("</ModMetaData>\n")
	return sb.String()
}

// WriteMod writes m into dir (About/About.xml, PublishedFileId.txt and files).
func (e *Env) WriteMod(dir string, m Mod) {
	e.T.Helper()
	e.WriteFile(filepath.Join(dir, "About", "About.xml"), m.AboutXML())
	if m.Workshop != "" {
		e.WriteFile(filepath.Join(dir, "About", "PublishedFileId.txt"), m.Workshop)
	}
	keys := make([]string, 0, len(m.Files))
	for k := range m.Files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		e.WriteFile(filepath.Join(dir, filepath.FromSlash(k)), m.Files[k])
	}
	e.stamp(dir)
}

// Sample returns a mod with a few defs and patches unique to name.
func Sample(pkg, name string) Mod {
	slug := strings.ReplaceAll(strings.ToLower(name), " ", "")
	return Mod{
		PackageID: pkg, Name: name, Author: "Tester",
		Files: map[string]string{
			"Defs/ThingDefs/" + slug + ".xml":          fmt.Sprintf("<Defs><ThingDef><defName>%s_Thing</defName></ThingDef></Defs>\n", slug),
			"Defs/RecipeDefs/" + slug + ".xml":         fmt.Sprintf("<Defs><RecipeDef><defName>%s_Recipe</defName></RecipeDef></Defs>\n", slug),
			"Patches/" + slug + ".xml":                 fmt.Sprintf("<Patch><Operation Class=\"PatchOperationAdd\"><xpath>Defs/ThingDef[defName=\"%s\"]</xpath></Operation></Patch>\n", slug),
			"Textures/Things/" + slug + "/a.png":       strings.Repeat("x", 64),
			"Languages/English/Keyed/" + slug + ".xml": "<LanguageData/>\n",
		},
	}
}

// ---- workshop ----

// AddWorkshop writes a workshop item into the Steam library and subscribes it.
func (e *Env) AddWorkshop(id string, m Mod) string {
	e.T.Helper()
	dir := filepath.Join(e.Workshop, id)
	e.WriteMod(dir, m)
	e.Subscribe(id)
	return dir
}

// Subscribe lists id in the ACF.
func (e *Env) Subscribe(id string) { e.subscribed[id] = true; e.writeACF() }

// Unsubscribe removes id from the ACF (the folder may stay behind as residue).
func (e *Env) Unsubscribe(id string) { delete(e.subscribed, id); e.writeACF() }

// DropFromDetails keeps id under WorkshopItemsInstalled but takes it out of
// WorkshopItemDetails, Steam's subscription list: what Steam writes right after an
// unsubscribe while the folder stays (VM 2026-11-22), and what GitHub #59's player had for
// an item the game still loaded.
func (e *Env) DropFromDetails(id string) { e.subscribed[id] = false; e.writeACF() }

func (e *Env) writeACF() {
	ids := make([]string, 0, len(e.subscribed))
	for id := range e.subscribed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var inst, det strings.Builder
	for i, id := range ids {
		fmt.Fprintf(&inst, "\t\t%q\n\t\t{\n\t\t\t\"size\"\t\t\"100\"\n\t\t\t\"timeupdated\"\t\t\"%d\"\n\t\t\t\"manifest\"\t\t\"%d\"\n\t\t}\n", id, e.timeUpdated(id, i), e.manifest(id, i))
		if !e.subscribed[id] { // DropFromDetails: installed only
			continue
		}
		fmt.Fprintf(&det, "\t\t%q\n\t\t{\n\t\t\t\"manifest\"\t\t\"%d\"\n\t\t\t\"subscribedby\"\t\t\"1\"\n\t\t}\n", id, e.manifest(id, i))
	}
	e.WriteFile(filepath.Join(e.Steam, "steamapps", "workshop", "appworkshop_294100.acf"), fmt.Sprintf(
		"\"AppWorkshop\"\n{\n\t\"appid\"\t\t\"294100\"\n\t\"WorkshopItemsInstalled\"\n\t{\n%s\t}\n\t\"WorkshopItemDetails\"\n\t{\n%s\t}\n}\n", inst.String(), det.String()))
}

// SetTimeUpdated overrides the ACF timeupdated of an item (unix seconds).
func (e *Env) SetTimeUpdated(id string, t int64) { e.updated[id] = t; e.writeACF() }

func (e *Env) timeUpdated(id string, i int) int64 {
	if t, ok := e.updated[id]; ok {
		return t
	}
	return int64(1790000000 + i)
}

// SetManifest overrides the ACF manifest ID of an item (Steam re-downloaded it).
func (e *Env) SetManifest(id string, manifest int) { e.manifests[id] = manifest; e.writeACF() }

func (e *Env) manifest(id string, i int) int {
	if m, ok := e.manifests[id]; ok {
		return m
	}
	return 9000 + i
}

// WriteModsConfig replaces the fixture's ModsConfig.xml (as the game or another tool would).
func (e *Env) WriteModsConfig(version string, active ...string) {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>" + nl + "<ModsConfigData>" + nl + "  <version>" + version + "</version>" + nl + "  <activeMods>" + nl)
	for _, a := range active {
		b.WriteString("    <li>" + a + "</li>" + nl)
	}
	b.WriteString("  </activeMods>" + nl + "  <knownExpansions>" + nl + "    <li>ludeon.rimworld.royalty</li>" + nl + "  </knownExpansions>" + nl + "</ModsConfigData>" + nl)
	e.WriteFile(e.ModsConfig, b.String())
}

// ReadModsConfig returns the fixture's ModsConfig.xml text.
func (e *Env) ReadModsConfig() string {
	b, err := os.ReadFile(e.ModsConfig)
	if err != nil {
		e.T.Fatal(err)
	}
	return string(b)
}

const nl = string(rune(10))

// OtherGame makes a second RimWorld install named name under the fixture root, outside any
// Steam library (one environment is one game folder, 03 §2), and returns its folder.
func (e *Env) OtherGame(name, version string) string {
	e.T.Helper()
	g := filepath.Join(e.Root, name)
	e.WriteFile(filepath.Join(g, "RimWorldWin64.exe"), "")
	e.WriteFile(filepath.Join(g, "Version.txt"), version+"\n")
	e.MkdirAll(filepath.Join(g, "Mods"))
	e.CopyTemplate("core", filepath.Join(g, "Data", "Core"))
	return g
}

// ProtonLibrary adds a second Steam library <Root>/<name> holding a Windows game with a
// Proton prefix (03 §3.2), listed in the fixture Steam's libraryfolders.vdf, and makes the
// fixture's own game native Linux (RimWorldLinux). It returns the Proton game folder and
// its user data inside the prefix. Launch and saves rules treat it as Proton only with
// App.Detect.GOOS "linux"; the layout itself is the same on every OS.
func (e *Env) ProtonLibrary(name string) (game, userData string) {
	e.T.Helper()
	e.WriteFile(filepath.Join(e.Game, "RimWorldLinux"), "")
	lib := filepath.Join(e.Root, name)
	game = filepath.Join(lib, "steamapps", "common", "RimWorld")
	e.WriteFile(filepath.Join(game, "RimWorldWin64.exe"), "")
	e.WriteFile(filepath.Join(game, "Version.txt"), "1.6.4633 rev1261\n")
	e.MkdirAll(filepath.Join(game, "Mods"))
	e.CopyTemplate("core", filepath.Join(game, "Data", "Core"))
	userData = filepath.Join(lib, "steamapps", "compatdata", env.WorkshopAppID, "pfx", "drive_c", "users", "steamuser",
		"AppData", "LocalLow", "Ludeon Studios", "RimWorld by Ludeon Studios")
	e.MkdirAll(filepath.Join(userData, "Config"))
	e.WriteFile(filepath.Join(e.Steam, "steamapps", "libraryfolders.vdf"), fmt.Sprintf(
		"\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t%q\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t%q\n\t}\n}\n",
		e.Steam, lib))
	return game, userData
}

// running counts goroutines that may start while another waits for them, which a
// sync.WaitGroup does not allow once its count is zero.
type running struct {
	mu   sync.Mutex
	n    int
	idle *sync.Cond
}

func (r *running) add(d int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.idle == nil {
		r.idle = sync.NewCond(&r.mu)
	}
	r.n += d
	if r.n == 0 {
		r.idle.Broadcast()
	}
}

func (r *running) wait() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for r.n > 0 {
		r.idle.Wait()
	}
}

// waitClosed waits until no Store is open on the database at path; one still open after
// 30 s is a leak, not a slow read, and fails the test.
func waitClosed(t testing.TB, path string) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); store.OpenCount(path) > 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Errorf("%d connections to %s still open when the test ended", store.OpenCount(path), path)
			return
		}
	}
}
