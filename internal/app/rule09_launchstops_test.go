package app_test

import (
	"bytes"
	"context"
	"database/sql/driver"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/fileop"
	"github.com/ToumanLin/RimArcho/internal/gametest"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// A launch runs once with a watcher that keeps what the whole synthetic home looks like after
// every change of a file, a link or the database (the files of a process that ends there).
// Then each of these is put back on the disk in turn and RimArcho starts on it.

// stopEntry is a folder, a file or a link.
type stopEntry struct {
	dir  bool
	link string // where it points
	data []byte
	mod  time.Time
}

func (x stopEntry) same(y stopEntry) bool {
	return x.dir == y.dir && x.link == y.link && bytes.Equal(x.data, y.data)
}

// stopTree is everything below a folder, by slash path.
type stopTree map[string]stopEntry

// databaseFile: RimArcho's database and its log; their changes are commits.
func databaseFile(p string) bool {
	return strings.HasSuffix(p, ".db") || strings.HasSuffix(p, ".db-wal") || strings.HasSuffix(p, ".db-journal")
}

// stopTreeNow is root without the databases' contents, which only the record needs.
func stopTreeNow(root string, was stopTree) (stopTree, error) { return walkStopTree(root, was, false) }

// readStopTree reads root. A file that was has with the same size and time is not read again,
// unless it is one of fresh: Windows gives a file still open for writing its old size.
func readStopTree(root string, was stopTree, fresh ...string) (stopTree, error) {
	return walkStopTree(root, was, true, fresh...)
}

func walkStopTree(root string, was stopTree, databases bool, fresh ...string) (stopTree, error) {
	out := stopTree{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		fi, err := d.Info()
		if err != nil {
			return err
		}
		x := stopEntry{mod: fi.ModTime()}
		switch {
		case source.IsLink(p):
			l, err := source.ReadLink(p)
			if err != nil {
				return err
			}
			x.link = l.RawTarget
			if d.IsDir() {
				out[rel] = x
				return fs.SkipDir
			}
		case d.IsDir():
			x.dir = true
		case strings.HasSuffix(rel, "-shm"): // SQLite's shared memory: made again from the log
			return nil
		case databaseFile(rel) && !databases:
		default:
			old, ok := was[rel]
			if ok && !databaseFile(rel) && !slices.Contains(fresh, rel) && old.mod.Equal(x.mod) && int64(len(old.data)) == fi.Size() && !old.dir && old.link == "" {
				x.data = old.data
				break
			}
			if x.data, err = os.ReadFile(p); err != nil {
				return err
			}
			if ok && bytes.Equal(old.data, x.data) {
				x.data = old.data
			}
		}
		out[rel] = x
		return nil
	})
	return out, err
}

// putBack makes root hold exactly t.
func (t stopTree) putBack(tb testing.TB, root string) {
	tb.Helper()
	now, err := stopTreeNow(root, t)
	must := func(err error) {
		if err != nil {
			tb.Helper()
			tb.Fatal(err)
		}
	}
	must(err)
	var gone []string
	for p, x := range now {
		if y, ok := t[p]; !ok || !x.same(y) && (x.dir || x.link != "" || y.dir || y.link != "") {
			gone = append(gone, p)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(gone)))
	for _, p := range gone {
		must(os.Remove(filepath.Join(root, p)))
	}
	shm, _ := filepath.Glob(filepath.Join(root, "ArchoHome", "*-shm"))
	for _, p := range shm {
		must(os.Remove(p))
	}
	paths := slices.Sorted(func(yield func(string) bool) {
		for p := range t {
			if !yield(p) {
				return
			}
		}
	})
	for _, p := range paths {
		x, abs := t[p], filepath.Join(root, p)
		y, ok := now[p]
		kept := ok && !slices.Contains(gone, p)
		switch {
		case x.dir:
			if !kept {
				must(os.Mkdir(abs, 0o755))
			}
		case x.link != "":
			if !kept {
				must(source.CreateLink(abs, x.link))
			}
		case !kept || !x.same(y):
			must(os.WriteFile(abs, x.data, 0o644))
			must(os.Chtimes(abs, x.mod, x.mod))
		case !x.mod.Equal(y.mod):
			must(os.Chtimes(abs, x.mod, x.mod))
		}
	}
	for _, p := range slices.Backward(paths) { // a folder's own time, after what went into it
		if x := t[p]; x.dir {
			must(os.Chtimes(filepath.Join(root, p), x.mod, x.mod))
		}
	}
}

// changed lists the paths that differ between two trees.
func (t stopTree) changed(u stopTree) (out []string) {
	for p, x := range t {
		if y, ok := u[p]; !ok || !x.same(y) {
			out = append(out, p)
		}
	}
	for p := range u {
		if _, ok := t[p]; !ok {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// stopPoint is a place where the launch can end.
type stopPoint struct {
	after string
	tree  stopTree
}

// recordStops runs act on a's home and keeps every place where it can end. A file that
// changed without a word fails the test: the code that changed it is to use internal/fileop.
// reached is told the number of each place, once the disk is as it is there.
func recordStops(t *testing.T, e *testkit.Env, act func(a *app.App) error, reached func(n int)) []stopPoint {
	t.Helper()
	root, err := source.RealPath(e.Root)
	if err != nil {
		t.Fatal(err)
	}
	first, err := readStopTree(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	points := []stopPoint{{"nothing", first}}
	stop := func(what string, paths ...string) {
		last := &points[len(points)-1]
		now, err := readStopTree(root, last.tree, paths...)
		if err != nil {
			t.Errorf("after %s: %v", what, err)
			return
		}
		var silent, files []string
		for _, p := range last.tree.changed(now) {
			if databaseFile(p) {
				continue
			}
			files = append(files, p)
			if !slices.ContainsFunc(paths, func(x string) bool { return p == x || strings.HasPrefix(p, x+"/") || strings.HasPrefix(x, p+"/") }) {
				silent = append(silent, p)
			}
		}
		// A file moved on is the one that was there: a write to it that nothing said would
		// hide behind the move.
		if strings.HasPrefix(what, "rename ") && !now[paths[1]].same(last.tree[paths[0]]) && !databaseFile(paths[1]) {
			silent = append(silent, paths[0])
		}
		if len(silent) > 0 {
			t.Errorf("before %q these changed without internal/fileop saying so, so a launch cannot be stopped after them:\n%s", what, strings.Join(silent, "\n"))
		}
		if len(files) == 0 && len(last.tree.changed(now)) == 0 {
			return // the same place: a step that changed nothing
		}
		points = append(points, stopPoint{what, now})
		if reached != nil {
			reached(len(points) - 1)
		}
	}
	watch := func(op string, paths ...string) {
		rels := make([]string, len(paths))
		for i, p := range paths {
			if r, err := source.RealPath(filepath.Dir(p)); err == nil {
				p = filepath.Join(r, filepath.Base(p))
			}
			rel, _ := filepath.Rel(root, p)
			rels[i] = filepath.ToSlash(rel)
		}
		stop(op+" "+strings.Join(rels, " → "), rels...)
	}
	defer fileop.Watch(e.Root, watch)()
	if !strings.EqualFold(root, filepath.Clean(e.Root)) {
		defer fileop.Watch(root, watch)()
	}
	onCommit(t, e.App, func() { stop("the change before a commit") })
	if err := act(e.App); err != nil {
		t.Fatal(err)
	}
	stop("everything")
	onCommit(t, e.App, nil)
	return points
}

// onCommit has f called before each commit to a's database (nil: no more).
func onCommit(t *testing.T, a *app.App, f func()) {
	t.Helper()
	c, err := a.Store.DB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Raw(func(raw any) error {
		h, ok := raw.(sqlite.HookRegisterer)
		if !ok {
			return fmt.Errorf("%T has no commit hook (%T)", raw, raw.(driver.Conn))
		}
		if f == nil {
			h.RegisterCommitHook(nil)
			return nil
		}
		h.RegisterCommitHook(func() int32 { f(); return 0 })
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// stopScene is one way to start the game and a home for it.
type stopScene struct {
	name string
	more bool // not in the suite: the others have its steps (stopMode)
	home func(t *testing.T) *testkit.Env
	act  func(a *app.App) error
	// set prepares each App opened on the home.
	set func(e *testkit.Env, a *app.App)
	// started checks the home once RimArcho has started on it.
	started func(r *stopRun, when string, now stopTree)
}

type stopRun struct {
	broken int       // the places with something wrong
	places int       // the last place
	now    time.Time // the time of the launch
	t      *testing.T
	e      *testkit.Env
	s      *stopScene
	// steps and entries are the list's history and its Mods before the launch.
	steps   int
	entries string
	list    stopTree // the home as the list's last launch or save left it
	first   stopTree // before the launch
	last    stopTree // after the launch that was not stopped
}

const (
	stopMods   = "Steam/steamapps/common/RimWorld/Mods/"
	lastLog    = "the log of the last game\n"
	olderLog   = "the log of the game before\n"
	ownMod     = stopMods + "Own"
	ownLink    = stopMods + "MyLink"
	brokenLink = stopMods + "MyBroken"
)

// TestRule09LaunchStops: a launch that ends at any step, as RimArcho does when it crashes, is
// killed or the computer restarts, costs the player nothing (09 §2, §3; 02 §1). Whatever the
// step:
//   - at once, as a game started from Steam would find it: ModsConfig.xml is whole and is the
//     list before the launch or the one launched; no link in Mods/ is broken that was not;
//     every file of the player's is there, and a Mod's folder on its way to the lock library is
//     whole in one of the two places.
//   - the next start of RimArcho reads the list as the player left it, with no step more in its
//     history and no outside change to answer; what is left of a link operation is a finding
//     (mods.link-recovery) that the confirmed repair settles.
//   - the next launch then ends as the one that was not stopped: the same files and links, no
//     temporary file left, the last game's log kept.
func TestRule09LaunchStops(t *testing.T) {
	t.Parallel()
	for _, s := range stopScenes {
		if s.more && stopMode() == "" {
			continue
		}
		for lane := range stopLanes {
			t.Run(fmt.Sprintf("%s/%d", s.name, lane), func(t *testing.T) {
				t.Parallel()
				s.run(t, lane)
			})
		}
	}
}

// stopLanes homes share a scene's places, each taking every stopLanes-th, to be done sooner.
const stopLanes = 2

// stopMode: RIMARCHO_LAUNCHSTOPS is "all" for every scene, or "kill" for every scene with a
// RimArcho of its own that really ends at each place (17 §4); the suite plays the scenes that
// together have every kind of step, on what the disk held there.
func stopMode() string { return os.Getenv("RIMARCHO_LAUNCHSTOPS") }

// kill has a process of its own play the scene and end at place n, without a word to anyone,
// and returns what it left.
func (r *stopRun) kill(n int) stopTree {
	r.t.Helper()
	c := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestLaunchStopsHelper$", "-test.count=1"))
	c.Env = append(os.Environ(), "RIMARCHO_TEST_STOP="+r.s.name, "RIMARCHO_TEST_STOP_AT="+strconv.Itoa(n),
		"RIMARCHO_TEST_STOP_ROOT="+r.e.Root, "RIMARCHO_TEST_STOP_NOW="+r.now.Format(time.RFC3339))
	out, err := c.CombinedOutput()
	if c.ProcessState.ExitCode() != 77 && n < r.places-1 {
		r.t.Fatalf("the process did not end at %d: %v\n%s", n, err, out)
	}
	tree, err := readStopTree(r.e.Root, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	return tree
}

// TestLaunchStopsHelper is the process kill ends.
func TestLaunchStopsHelper(t *testing.T) {
	name := os.Getenv("RIMARCHO_TEST_STOP")
	if name == "" {
		t.Skip("started by TestRule09LaunchStops with RIMARCHO_LAUNCHSTOPS=kill")
	}
	at, _ := strconv.Atoi(os.Getenv("RIMARCHO_TEST_STOP_AT"))
	now, err := time.Parse(time.RFC3339, os.Getenv("RIMARCHO_TEST_STOP_NOW"))
	if err != nil {
		t.Fatal(err)
	}
	e := testkit.Join(t, os.Getenv("RIMARCHO_TEST_STOP_ROOT"))
	e.Advance(now.Sub(e.Now()))
	s := stopScenes[slices.IndexFunc(stopScenes, func(s *stopScene) bool { return s.name == name })]
	s.open(e)
	if at == 0 {
		os.Exit(77)
	}
	recordStops(t, e, s.act, func(n int) {
		if n == at {
			os.Exit(77)
		}
	})
}

func (s *stopScene) open(e *testkit.Env) {
	e.Open()
	launcher := e.App.Launcher
	a := e.App
	if _, err := a.Store.DB.Exec(`PRAGMA synchronous=OFF`); err != nil { // what the disk holds after a power cut is not asked here
		e.T.Fatal(err)
	}
	e.App.Launcher = func(exe string, args []string, dir string) error {
		a.WaitLaunchCopies() // the copy runs beside the start: one after the other here
		return launcher(exe, args, dir)
	}
	e.App.TrashFunc = func(path string) error {
		err := e.Recycle(path)
		if err == nil {
			fileop.Done("recycle", path, e.RecycleBin)
		}
		return err
	}
	if s.set != nil {
		s.set(e, e.App)
	}
}

func (s *stopScene) run(t *testing.T, lane int) {
	e := s.home(t)
	s.open(e)
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	r := &stopRun{t: t, e: e, s: s, steps: e.App.Store.StepCount(st.Plan.ID, "undo"), entries: st.List.Encode()}
	r.now = e.Now()
	points := recordStops(t, e, s.act, nil)
	if t.Failed() {
		return
	}
	r.first, r.last = points[0].tree, points[len(points)-1].tree
	r.list, r.places = r.first, len(points)-1
	if s.name == "after a pack" {
		r.list = r.last
	}
	if testing.Verbose() {
		for i, p := range points {
			t.Logf("%3d after %s", i, p.after)
		}
	}
	for i, p := range points {
		if i%stopLanes != lane {
			continue
		}
		r.stopAt(fmt.Sprintf("stopped at %d of %d, after %s", i, len(points)-1, p.after), i, p.tree)
		if r.broken >= 8 {
			return // enough to see what it is
		}
	}
}

func (r *stopRun) stopAt(when string, n int, tree stopTree) {
	t, e := r.t, r.e
	t.Helper()
	e.App.Close()
	if stopMode() == "kill" {
		r.first.putBack(t, e.Root)
		tree = r.kill(n)
	} else {
		tree.putBack(t, e.Root)
	}
	bad := 0
	fail := func(format string, args ...any) {
		t.Helper()
		bad = 1
		t.Errorf("%s: %s", when, fmt.Sprintf(format, args...))
	}
	defer func() { r.broken += bad }()
	r.keeps(when+", at once", tree)

	e.Advance(time.Hour)
	r.s.open(e)
	a := e.App
	if _, err := a.RestorePackRuns(); err != nil {
		fail("the start: %v", err)
	}
	if _, err := a.Scan(false); err != nil {
		fail("the start's scan: %v", err)
	}
	st, err := a.Loadout()
	if err != nil {
		fail("the list: %v", err)
		return
	}
	if n := a.Store.StepCount(st.Plan.ID, "undo"); n != r.steps {
		fail("the history has %d steps, had %d", n, r.steps)
	}
	if len(st.Notices) > 0 || st.WS.Conflict != 0 || st.List.Encode() != r.entries {
		fail("the start reports an outside change or has another list: %v, conflict %d\n%s\nwant\n%s", st.Notices, st.WS.Conflict, st.List.Encode(), r.entries)
	}
	links, err := a.InspectGameLinks()
	if err != nil {
		fail("the links: %v", err)
	}
	if slices.ContainsFunc(links, func(l *app.GameLink) bool { return l.Code == app.CodeLinkRecovery }) {
		if out, code := e.Run("links", "repair", "--yes"); code != 0 {
			fail("the repair of the unfinished link operation: %s", out)
		}
	}
	if r.s.started != nil {
		now, err := stopTreeNow(e.Root, tree)
		if err != nil {
			t.Fatal(err)
		}
		r.s.started(r, when, now)
	}
	if err := r.s.act(a); err != nil {
		fail("the next launch: %v", err)
		return
	}
	a.WaitLaunchCopies()
	now, err := stopTreeNow(e.Root, tree)
	if err != nil {
		t.Fatal(err)
	}
	r.keeps(when+", after the next launch", now)
	var differ []string
	for _, p := range now.changed(r.last) {
		if !stopMayDiffer(p) && !sameMods(now[p], r.last[p]) {
			differ = append(differ, p)
		}
	}
	if len(differ) > 0 {
		fail("the next launch ends with other files than the one that was not stopped:\n%s", strings.Join(differ, "\n"))
	}
}

// stopMayDiffer: a second whole copy of a folder on its way to a library on another drive may
// stay there (the player's own is still in Mods/ then); and the database and the files that carry a time.
func stopMayDiffer(p string) bool {
	return databaseFile(p) || strings.Contains(p, "/locked/PlainD2") || p == "ArchoHome/packruns.json" || strings.HasSuffix(p, ".rimarcho.bak") || strings.HasPrefix(p, "ArchoHome/backups") || strings.HasSuffix(p, "/state.json") || strings.HasSuffix(p, "/.rimarcho/origin.json") || strings.HasSuffix(p, "/Player.log")
}

// sameMods: two ModsConfig.xml that say the same, whatever the spaces.
func sameMods(a, b stopEntry) bool {
	text := func(x stopEntry) string { return strings.Join(strings.Fields(string(x.data)), "") }
	return strings.Contains(text(a), "</ModsConfigData>") && text(a) == text(b)
}

// keeps checks what holds at every moment.
func (r *stopRun) keeps(when string, now stopTree) {
	t := r.t
	t.Helper()
	fail := func(format string, args ...any) {
		t.Helper()
		t.Errorf("%s: %s", when, fmt.Sprintf(format, args...))
	}
	folders := map[string][]string{} // the player's Mod folders in Mods/ → their files
	for p, x := range r.first {
		switch name := filepath.Base(p); {
		case strings.HasPrefix(p, "ArchoHome/") || x.dir || strings.HasPrefix(name, "_Archo_") || strings.HasPrefix(name, "!ArchoPack_"):
			continue
		case name == "ModsConfig.xml":
			y, ok := now[p]
			if z := r.last[p]; !ok || !y.same(x) && !y.same(z) {
				fail("%s is neither the list before the launch nor the one launched:\n%s", p, y.data)
			}
		case strings.HasPrefix(name, "ModsConfig.xml.") || strings.HasPrefix(name, "Player") || name == gametest.ConsoleHookName:
			continue
		case p == brokenLink: // moved beside Mods/, never deleted
			if y, ok := now[p]; (!ok || y.link != x.link) && now[strings.Replace(p, "/Mods/", "/"+app.MovedLinksDir+"/", 1)].link != x.link {
				fail("the player's broken link is gone")
			}
		case strings.HasPrefix(p, stopMods) && x.link == "":
			dir := stopMods + strings.Split(strings.TrimPrefix(p, stopMods), "/")[0]
			folders[dir] = append(folders[dir], p)
		default:
			if y, ok := now[p]; !ok || !y.same(x) {
				fail("the player's %s is gone or changed", p)
			}
		}
	}
	for dir, files := range folders {
		if !r.whole(now, dir, files) {
			fail("the player's folder %s is whole in no place", dir)
		}
	}
	for p, x := range now {
		if x.link == "" || !strings.HasPrefix(p, stopMods) {
			continue
		}
		if _, err := os.Stat(x.link); err != nil {
			if _, was := r.first[p]; !was {
				fail("%s is a broken link to %s", p, x.link)
			}
		}
	}
	for _, text := range []string{lastLog, olderLog} {
		var had, last, has bool
		for p, x := range r.first {
			had = had || strings.HasPrefix(filepath.Base(p), "Player") && string(x.data) == text
		}
		for p, x := range r.last {
			last = last || strings.HasPrefix(filepath.Base(p), "Player") && string(x.data) == text
		}
		for p, x := range now {
			has = has || strings.HasPrefix(filepath.Base(p), "Player") && string(x.data) == text
		}
		if had && !has && (last || strings.HasSuffix(when, "at once") && !r.gameStarted(now)) {
			fail("%q is gone", strings.TrimSpace(text))
		}
	}
}

// gameStarted: the game ran, so the log of the game before the last one may go.
func (r *stopRun) gameStarted(stopTree) bool { return len(r.e.Launched) > 0 }

// whole: dir, or a folder that took its place, has all of files.
func (r *stopRun) whole(now stopTree, dir string, files []string) bool {
	at := func(place string) bool {
		for _, f := range files {
			if y, ok := now[place+strings.TrimPrefix(f, dir)]; !ok || !y.same(r.first[f]) {
				return false
			}
		}
		return true
	}
	if at(dir) {
		return true
	}
	for p, x := range now {
		if x.dir && !strings.HasSuffix(p, ".archo-tmp") && filepath.Base(p) == filepath.Base(dir) && at(p) {
			return true
		}
	}
	return false
}

// stopMod is a Mod of one file, so that the home is quick to read and put back.
func stopMod(pkg, name string) testkit.Mod {
	return testkit.Mod{PackageID: pkg, Name: name, Author: "Tester"}
}

func stopLink(t *testing.T, link, target string) {
	t.Helper()
	if err := source.CreateLink(link, target); err != nil {
		t.Fatal(err)
	}
}

// stopHome is a home whose next launch changes as much as it can: a link to put in and one to
// take out, a broken link of the player's, settings that follow a Mod to its link, a save to
// copy and logs to move. Its data folder is not the default one, so the game is told its log.
func stopHome(t *testing.T, version string) *testkit.Env {
	e := testkit.New(t)
	def := e.UserData
	e.UserData = filepath.Join(e.Root, "GameData")
	e.ModsConfig = filepath.Join(e.UserData, "Config", "ModsConfig.xml")
	if version != "" {
		e.WriteFile(filepath.Join(e.Game, "Version.txt"), version+"\n")
		e.WriteFile(filepath.Join(e.Game, "Waylith.dll"), "MZ")
		logs := filepath.Join(def, "Logs")
		e.WriteFile(filepath.Join(logs, "Player.log"), "=== Waylith log ===\nthe player's own run\n")
		e.WriteFile(filepath.Join(logs, "Player-prev.log"), "=== Waylith log ===\nthe player's own run before\n")
	} else {
		version = "1.6.4633 rev1261"
	}
	for i, n := range []string{"a", "b", "c"} {
		e.AddWorkshop(fmt.Sprint(2000000001+i), stopMod("t."+n, strings.ToUpper(n)))
	}
	e.WriteMod(filepath.Join(e.Game, "Mods", "Own"), stopMod("t.own", "Own"))
	outside := filepath.Join(e.Root, "Elsewhere", "Linked")
	e.WriteMod(outside, stopMod("t.linked", "Linked"))
	stopLink(t, filepath.Join(e.Game, "Mods", "MyLink"), outside)
	e.WriteModsConfig(version, "ludeon.rimworld", "t.a", "t.b", "t.own", "t.linked")
	e.AddEnv(false)
	e.MustRun("env", "set", "main", "--launch", "direct")
	e.App.SteamRunning = func() bool { return false }
	scanNow(t, e)
	if _, err := e.App.Launch(false); err != nil { // the links of a and b
		t.Fatal(err)
	}
	e.Advance(time.Hour)
	e.Remove(filepath.Join(e.Game, app.AppIDFile)) // the launch writes it again
	stopLink(t, filepath.Join(e.Game, "Mods", "MyBroken"), filepath.Join(e.Root, "Elsewhere", "Gone"))
	cfg := filepath.Join(e.UserData, "Config")
	e.WriteFile(filepath.Join(cfg, "Mod_2000000003_CMod.xml"), "<SettingsBlock>c</SettingsBlock>")
	e.WriteFile(filepath.Join(cfg, "Prefs.xml"), "<PrefsData />")
	e.WriteFile(filepath.Join(e.UserData, "Saves", "Colony.rws"), "<savegame />")
	e.WriteFile(filepath.Join(e.UserData, "Player.log"), lastLog)
	e.WriteFile(filepath.Join(e.UserData, "Player-prev.log"), olderLog)
	return e
}

// swapAForC is the list edit the stopped launch writes: one undo step.
func swapAForC(t *testing.T, e *testkit.Env) {
	t.Helper()
	e.MustRun("disable", "pkg:t.a")
	e.MustRun("enable", "pkg:t.c")
	e.Launched = nil
}

func noSteam(_ *testkit.Env, a *app.App) { a.SteamRunning = func() bool { return false } }

// inTheWay is stopHome with a folder of the player's in the way of a Mod from SteamCMD, which the launch moves to
// the lock library.
func inTheWay(version string) func(t *testing.T) *testkit.Env {
	return func(t *testing.T) *testkit.Env { return inTheWayOn(t, version) }
}

func inTheWayOn(t *testing.T, version string) *testkit.Env {
	e := stopHome(t, version)
	e.MustRun("env", "set", "main", "--steamcmd", e.SteamCMD)
	e.WriteMod(filepath.Join(e.SteamCMD, "2000000009"), stopMod("t.d", "D"))
	scanNow(t, e)
	e.MustRun("disable", "pkg:t.a")
	e.MustRun("enable", "pkg:t.d")
	d := stopMod("t.d", "D of mine")
	d.Files = map[string]string{"Defs/mine.xml": "<Defs />"}
	e.WriteMod(filepath.Join(e.Game, "Mods", "PlainD"), d)
	scanNow(t, e)
	e.Launched = nil
	return e
}

// packToPlay is stopHome with a pack of other copies of b and own.
func packToPlay(version string) func(t *testing.T) *testkit.Env {
	return func(t *testing.T) *testkit.Env {
		e := stopHome(t, version)
		e.MustRun("disable", "pkg:t.linked")
		e.MustRun("disable", "pkg:t.own")
		if _, err := e.App.Launch(false); err != nil {
			t.Fatal(err)
		}
		e.Advance(time.Hour)
		e.MustRun("pack", "build", "p")
		e.Launched = nil
		return e
	}
}

func playPack(a *app.App) error { _, err := a.LaunchPack("p", false); return err }
func playList(a *app.App) error { _, err := a.Launch(false); return err }

var stopScenes = []*stopScene{
	{name: "list", more: true, home: func(t *testing.T) *testkit.Env { e := stopHome(t, ""); swapAForC(t, e); return e }, act: playList, set: noSteam},
	{name: "list with Steam", more: true, home: func(t *testing.T) *testkit.Env { e := stopHome(t, ""); swapAForC(t, e); return e }, act: playList},
	{name: "list on 1.7", more: true, home: func(t *testing.T) *testkit.Env { e := stopHome(t, "1.7.5028 rev893"); swapAForC(t, e); return e }, act: playList, set: noSteam},
	{name: "folder in the way", more: true, home: inTheWay(""), set: noSteam,
		act: func(a *app.App) error { _, err := a.LaunchWith(false, true); return err }},
	{name: "folder in the way on another drive", home: inTheWay("1.7.5028 rev893"), set: func(e *testkit.Env, a *app.App) {
		noSteam(e, a)
		a.SameVolume = func(string, string) bool { return false }
	}, act: func(a *app.App) error { _, err := a.LaunchWith(false, true); return err }},
	{name: "pack", more: true, home: packToPlay(""), act: playPack, set: noSteam, started: listsLinks},
	{name: "pack on 1.7", home: packToPlay("1.7.5028 rev893"), act: playPack, set: noSteam, started: listsLinks},
	{name: "after a pack", home: func(t *testing.T) *testkit.Env {
		e := packToPlay("")(t)
		if err := playPack(e.App); err != nil {
			t.Fatal(err)
		}
		e.Advance(time.Hour)
		return e
	}, set: noSteam, act: func(a *app.App) error { _, err := a.RestorePackRuns(); return err }, started: listsLinks},
}

// listsLinks: once RimArcho started, a pack whose game never ran or is gone has left nothing:
// Mods/ has the list's links again (09 §3), so a game started from Steam loads the list.
func listsLinks(r *stopRun, when string, now stopTree) {
	r.t.Helper()
	links := func(t stopTree, prefix string) (out []string) {
		for p, x := range t {
			if x.link != "" && strings.HasPrefix(p, stopMods+prefix) {
				out = append(out, filepath.Base(p))
			}
		}
		sort.Strings(out)
		return out
	}
	if left := links(now, "!ArchoPack_"); len(left) > 0 {
		r.t.Errorf("%s: the start left the pack's links %v", when, left)
	}
	if has, want := links(now, "_Archo_"), links(r.list, "_Archo_"); len(want) != 2 || !slices.Equal(has, want) {
		r.t.Errorf("%s: after the start the list's links are %v, want %v", when, has, want)
	}
}
