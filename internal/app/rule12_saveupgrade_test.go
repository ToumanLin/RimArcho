package app_test

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/env"
	"github.com/ToumanLin/RimArcho/internal/savefile"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// readByOlderParser makes a save's stored read one of the parser before this one, which
// knew no Def references.
func readByOlderParser(t testing.TB, e *testkit.Env, path string) {
	t.Helper()
	c, err := e.App.Store.SaveFacts(env.PathKey(path))
	if err != nil || c == nil {
		t.Fatalf("no stored read of %s: %v", path, err)
	}
	var f savefile.Facts
	if err := json.Unmarshal(c.Facts, &f); err != nil {
		t.Fatal(err)
	}
	f.Parser, f.DefRefs = savefile.ParserVersion-1, nil
	if c.Facts, err = json.Marshal(&f); err != nil {
		t.Fatal(err)
	}
	c.Parser = savefile.ParserVersion - 1
	if err := e.App.Store.PutSaveCache(c); err != nil {
		t.Fatal(err)
	}
}

func readAllSaves(t testing.TB, e *testkit.Env) *app.SaveList {
	t.Helper()
	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.IndexSaves(l.IndexOrder(nil), nil); err != nil {
		t.Fatal(err)
	}
	return l
}

func outdatedNames(t *testing.T, e *testkit.Env) string {
	t.Helper()
	ss, err := e.App.OutdatedSaves()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range ss {
		out = append(out, strings.ToLower(s.Name))
	}
	return strings.Join(out, " ")
}

// 12 §1.7: `saves index --upgrade` reads again exactly the saves an older parser read that
// are unchanged since, newest first, each stored at once so a stopped run goes on where it
// was; a current read, a changed save and a save never read are not touched. Play review
// then counts them without reading a save, and no save file changes.
func TestRule12UpgradeReadsOnlyOutdatedSaves(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	paths := map[string]string{}
	spec := func(hours int) testkit.SaveSpec {
		return testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, ModTime: e.Now().Add(-time.Duration(hours) * time.Hour),
			Body: `<things><li><def>Steel</def></li></things>`}
	}
	for i, n := range []string{"Current", "Newer", "Older", "Changed", "Gone"} {
		paths[n] = e.WriteSave(n+".rws", spec(i+2))
	}
	readAllSaves(t, e)
	for _, n := range []string{"Newer", "Older", "Changed", "Gone"} {
		readByOlderParser(t, e, paths[n])
	}
	changed := spec(1)
	changed.Ticks = 90000
	e.WriteSave("Changed.rws", changed)
	if err := os.Remove(paths["Gone"]); err != nil {
		t.Fatal(err)
	}
	e.WriteSave("Unread.rws", spec(1))
	if got := outdatedNames(t, e); got != "newer older" {
		t.Fatalf("outdated %q, want newer older", got)
	}

	// a run stopped after its first save: the next one reads only the rest
	ss, err := e.App.OutdatedSaves()
	if err != nil {
		t.Fatal(err)
	}
	if r, err := e.App.IndexSaves(ss[:1], nil); err != nil || r.Read != 1 {
		t.Fatalf("first run %+v %v", r, err)
	}
	if got := outdatedNames(t, e); got != "older" {
		t.Fatalf("after a stopped run %q, want older", got)
	}
	before, err := os.ReadFile(paths["Older"])
	if err != nil {
		t.Fatal(err)
	}
	if out := e.MustRun("saves", "index", "--upgrade"); !strings.HasPrefix(out, "saves index: read 1 save ") {
		t.Fatalf("upgrade: %s", out)
	}
	if after, err := os.ReadFile(paths["Older"]); err != nil || string(after) != string(before) {
		t.Fatalf("the upgrade changed the save: %v", err)
	}
	if out := e.MustRun("saves", "index", "--upgrade"); !strings.HasPrefix(out, "saves index: read 0 saves") {
		t.Fatalf("second upgrade: %s", out)
	}

	l, err := e.App.ListSaves()
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.App.SaveReview(l.Colonies, app.ReviewOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Saves != 3 || r.Unread != 2 { // Changed and Unread wait for the Saves page's read
		t.Fatalf("review without reading: %d counted, %d unread, want 3 and 2", r.Saves, r.Unread)
	}
}

// 12 §1.7: a save the upgrade cannot read is tried once: its failure is stored for the file
// as it is, and only a change of the file or of the parser makes it be read again.
func TestRule12UpgradeTriesUnreadableSaveOnce(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	p := e.WriteSave("Broken.rws", testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, ModTime: e.Now().Add(-time.Hour)})
	readAllSaves(t, e)
	e.WriteFile(p, "\x28\xb5\x2f\xfdnot a zstd frame")
	at := e.Now().Add(-time.Hour)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	// what an older parser left: a failed read of the file as it is
	if err := e.App.Store.PutSaveFailure(env.PathKey(p), fi.Size(), fi.ModTime().UnixNano(), savefile.ParserVersion-1, "x"); err != nil {
		t.Fatal(err)
	}
	ss, err := e.App.OutdatedSaves()
	if err != nil || len(ss) != 1 {
		t.Fatalf("outdated %d %v, want the save the older parser failed on", len(ss), err)
	}
	if r, err := e.App.IndexSaves(ss, nil); err != nil || len(r.Errs) != 1 {
		t.Fatalf("upgrade %+v %v, want one unreadable save", r, err)
	}
	if got := outdatedNames(t, e); got != "" {
		t.Fatalf("the unreadable save is due again: %q", got)
	}
}

// saves index --upgrade picks its saves: naming one, or --only, is refused.
func TestSavesUpgradeTakesNoNames(t *testing.T) {
	t.Parallel()
	e := savesFixture(t)
	for _, args := range [][]string{{"Autosave-1"}, {"Autosave-1", "--only"}} {
		if out, code := e.Run(append([]string{"saves", "index", "--upgrade"}, args...)...); code == 0 || !strings.Contains(out, "--upgrade picks the saves itself") {
			t.Fatalf("%v: %d %s", args, code, out)
		}
	}
}

// BenchmarkReviewAfterParserChange times the first Play review after a parser change: with
// the saves still as the older parser read them, and after the upgrade; and the upgrade.
// RIMARCHO_BENCH_SAVES=<count>x<MB> (default 40x5). Run with -run '^$' -benchtime=1x.
func BenchmarkReviewAfterParserChange(b *testing.B) {
	count, mb := 40, 5
	if v := os.Getenv("RIMARCHO_BENCH_SAVES"); v != "" {
		if _, err := fmt.Sscanf(v, "%dx%d", &count, &mb); err != nil {
			b.Fatal(err)
		}
	}
	e := testkit.New(b)
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("analyze")
	var body strings.Builder
	body.WriteString("<things>")
	for i := 0; body.Len() < mb<<20; i++ {
		fmt.Fprintf(&body, "<thing Class=\"ThingWithComps\"><def>Steel</def><id>Steel%d</id><map>0</map><pos>(%d, 0, 7)</pos><stackCount>75</stackCount></thing>\n", i, i%250)
	}
	body.WriteString("</things>")
	var paths []string
	for i := range count {
		paths = append(paths, e.WriteSave(fmt.Sprintf("Fort %03d.rws", i), testkit.SaveSpec{Mods: []string{"ludeon.rimworld"}, Faction: "Fort", Seed: "s", PRV: 1,
			ModTime: e.Now().Add(-time.Duration(i+1) * time.Hour), Body: body.String()}))
	}
	outdate := func() {
		for _, p := range paths {
			readByOlderParser(b, e, p)
		}
		if _, err := e.App.Store.DB.Exec(`DELETE FROM save_review_cache`); err != nil {
			b.Fatal(err)
		}
	}
	review := func() time.Duration {
		l, err := e.App.ListSaves()
		if err != nil {
			b.Fatal(err)
		}
		start := time.Now()
		r, err := e.App.SaveReview(l.Colonies, app.ReviewOpts{Read: true})
		if err != nil || r.Saves != count {
			b.Fatalf("review %+v %v", r, err)
		}
		return time.Since(start)
	}
	readAllSaves(b, e)
	for range b.N {
		outdate()
		b.ReportMetric(float64(review().Milliseconds()), "ms/review-before")
		outdate()
		// the background child's limits, without lowering this process's priority
		e.App.Background = app.BackgroundWorkers(runtime.NumCPU(), false)
		procs := runtime.GOMAXPROCS(e.App.Background)
		start := time.Now()
		ss, err := e.App.OutdatedSaves()
		found := time.Since(start)
		if err != nil || len(ss) != count {
			b.Fatalf("outdated %d %v", len(ss), err)
		}
		if _, err := e.App.IndexSaves(ss, nil); err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(time.Since(start).Milliseconds()), "ms/upgrade")
		b.ReportMetric(float64(found.Microseconds())/1000, "ms/find-outdated")
		runtime.GOMAXPROCS(procs)
		e.App.Background = 0
		b.ReportMetric(float64(review().Milliseconds()), "ms/review-after")
		start = time.Now()
		if ss, err = e.App.OutdatedSaves(); err != nil || len(ss) != 0 {
			b.Fatalf("still outdated %d %v", len(ss), err)
		}
		b.ReportMetric(float64(time.Since(start).Microseconds())/1000, "ms/nothing-to-do")
	}
}
