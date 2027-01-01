package view_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/loadout"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Several RimArchos on one home at the same time. TestRandomListOps has them take turns; here
// the window, the command line and an AI client's server change the same list while the others
// do. What happened when is not known beforehand, so the home keeps its own record: a trigger
// notes each change of the stored list in the order of the commits, and the record is then
// compared with what each process was told.

// procDeed is one call of a process's and what it was told.
type procDeed struct {
	Who, Did string
	Err      string
	// Before and After are the list as an edit that worked reported it.
	Before, After string
	Group         string // the group it made
	Took          time.Duration
}

// procKinds are the processes: how each opens the home and holds its lock.
var procKinds = []string{"window", "archo", "mcp"}

// proc is one process at work.
type proc struct {
	kind  string
	e     *testkit.Env
	a     *app.App
	r     *rand.Rand
	deeds []procDeed
}

// call runs f as the process does: the window takes the home's lock before its own session
// (gui lockEdit) for an edit and none for a scan or a check, which are children's; the command
// line is a new process for each command.
func (p *proc) call(edit bool, f func(a *app.App) error) error {
	switch {
	case p.kind == "window" && edit:
		l, err := app.LockWorkspace(p.a.Home, nil)
		if err != nil {
			return view.BusyError(err)
		}
		defer l.Bind(p.a)()
	case p.kind == "archo":
		a, err := p.e.ChildApp()
		if err != nil {
			return err
		}
		defer a.Close()
		p.a = a
	}
	return f(p.a)
}

// step makes one random call.
func (p *proc) step(n int) {
	d := procDeed{Who: p.kind}
	began := time.Now()
	edited := func(r *app.EditResult, err error) error {
		if err == nil {
			d.Before, d.After = r.Before.Encode(), r.State.List.Encode()
		}
		return err
	}
	pick := func(a *app.App, on bool) (string, int, error) {
		st, err := a.Loadout()
		if err != nil {
			return "", 0, err
		}
		var ids []string
		for _, m := range st.Ix.Mods {
			if (st.List.Index(m.ID) >= 0) == on && !strings.HasPrefix(m.PackageID, "ludeon") {
				ids = append(ids, m.ID)
			}
		}
		if len(ids) == 0 {
			return "", 0, errNothingToDo
		}
		slices.Sort(ids)
		return ids[p.r.IntN(len(ids))], len(st.List), nil
	}
	x := p.r.IntN(100)
	err := p.call(x < 88, func(a *app.App) error {
		switch {
		case x < 22:
			d.Did = "enable"
			id, _, err := pick(a, false)
			if err != nil {
				return err
			}
			return edited(a.Enable([]string{id}, app.Placement{}))
		case x < 38:
			d.Did = "disable"
			id, _, err := pick(a, true)
			if err != nil {
				return err
			}
			return edited(a.Disable([]string{id}))
		case x < 52:
			d.Did = "move"
			id, n, err := pick(a, true)
			if err != nil {
				return err
			}
			return edited(a.Move(id, app.Placement{At: 1 + p.r.IntN(n)}))
		case x < 60:
			d.Did = "group"
			id, _, err := pick(a, true)
			if err != nil {
				return err
			}
			name := fmt.Sprintf("%s %d", p.kind, n)
			r, _, err := a.NewGroup(name, []string{id}, 0)
			if err == nil {
				d.Group = name
			}
			return edited(r, err)
		case x < 72:
			d.Did = "undo"
			r, _, err := a.UndoRedo(false)
			return edited(r, err)
		case x < 78:
			d.Did = "redo"
			r, _, err := a.UndoRedo(true)
			return edited(r, err)
		case x < 88:
			d.Did = "save"
			_, err := a.Save(false)
			return err
		case x < 94:
			d.Did = "scan"
			_, err := a.Scan(x%2 == 0)
			return err
		default:
			d.Did = "check"
			_, err := a.EnsureAnalysis(nil)
			return err
		}
	})
	if err != nil {
		d.Err = err.Error()
	}
	d.Took = time.Since(began)
	p.deeds = append(p.deeds, d)
}

var errNothingToDo = errors.New("nothing to pick")

// work makes steps calls. A window and a server keep their session.
func (p *proc) work(seed uint64, steps int) error {
	p.r = rand.New(rand.NewPCG(seed, 11))
	if p.kind != "archo" {
		a, err := p.e.ChildApp()
		if err != nil {
			return err
		}
		defer a.Close()
		p.a = a
	}
	for i := range steps {
		p.step(i)
	}
	return nil
}

// TestProcsHelper is the command line as a process of its own, started by procsRun.
func TestProcsHelper(t *testing.T) {
	root := os.Getenv("RIMARCHO_TEST_PROC")
	if root == "" {
		t.Skip("started by TestRule07SeveralProcesses")
	}
	seed, _ := strconv.ParseUint(os.Getenv("RIMARCHO_TEST_PROC_SEED"), 10, 64)
	steps, _ := strconv.Atoi(os.Getenv("RIMARCHO_TEST_PROC_STEPS"))
	kind := os.Getenv("RIMARCHO_TEST_PROC_KIND")
	p := &proc{kind: kind, e: testkit.Join(t, root)}
	p.e.OwnIDs(kind)
	if err := p.work(seed, steps); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p.deeds)
	if err := os.WriteFile(filepath.Join(root, "deeds-"+kind+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// procsRun has the three processes work on one home at the same time and compares what they
// were told with what the home recorded. real: the command line and the server are processes of
// their own, else sessions in this one.
func procsRun(t testing.TB, seed uint64, steps int, real bool) []string {
	e := testkit.New(t)
	on := []string{"ludeon.rimworld"}
	for i := range 9 {
		n := string(rune('a' + i))
		m := testkit.Mod{PackageID: "t." + n, Name: n, Author: "Tester"}
		if i%3 == 2 {
			m.LoadAfter = []string{"t." + string(rune('a'+i-1))}
		}
		if i%2 == 0 {
			e.AddWorkshop(fmt.Sprint(3000000000+i), m)
		} else {
			e.WriteMod(filepath.Join(e.Game, "Mods", n), m)
		}
		if i%3 > 0 {
			on = append(on, m.PackageID)
		}
	}
	e.WriteModsConfig("1.6.4633 rev1261", on...)
	e.AddEnv(false)
	if _, err := e.App.Scan(false); err != nil {
		t.Fatal(err)
	}
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	first := st.List.Encode()
	for _, q := range []string{
		`CREATE TABLE test_record(n INTEGER PRIMARY KEY, was TEXT, now TEXT, groups TEXT)`,
		`CREATE TRIGGER test_record_list AFTER UPDATE ON workspace WHEN OLD.entries<>NEW.entries OR OLD.mod_groups<>NEW.mod_groups
			BEGIN INSERT INTO test_record(was, now, groups) VALUES(OLD.entries, NEW.entries, NEW.mod_groups); END`,
	} {
		if _, err := e.App.Store.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}

	ends := make(chan []procDeed, len(procKinds))
	broken := make(chan string, len(procKinds))
	for i, kind := range procKinds {
		go func() {
			if real && kind != "window" {
				c := hide.Cmd(exec.Command(os.Args[0], "-test.run=^TestProcsHelper$", "-test.count=1"))
				c.Env = append(os.Environ(), "RIMARCHO_TEST_PROC="+e.Root, "RIMARCHO_TEST_PROC_KIND="+kind,
					"RIMARCHO_TEST_PROC_SEED="+fmt.Sprint(seed*10+uint64(i)), "RIMARCHO_TEST_PROC_STEPS="+fmt.Sprint(steps))
				var deeds []procDeed
				out, err := c.CombinedOutput()
				b, rerr := os.ReadFile(filepath.Join(e.Root, "deeds-"+kind+".json"))
				if err = errors.Join(err, rerr); err == nil {
					err = json.Unmarshal(b, &deeds)
				}
				if err != nil {
					broken <- fmt.Sprintf("%s: %v\n%s", kind, err, out)
				}
				ends <- deeds
				return
			}
			p := &proc{kind: kind, e: e}
			if err := p.work(seed*10+uint64(i), steps); err != nil {
				broken <- fmt.Sprintf("%s: %v", kind, err)
			}
			ends <- p.deeds
		}()
	}
	var deeds []procDeed
	late := time.After(3 * time.Minute)
	for range procKinds {
		select {
		case d := <-ends:
			deeds = append(deeds, d...)
		case <-late:
			buf := make([]byte, 1<<20)
			t.Fatalf("no-deadlock: the processes did not end within three minutes\n%s", buf[:runtime.Stack(buf, true)])
		}
	}
	close(broken)
	var out []string
	for b := range broken {
		out = append(out, b)
	}
	return append(out, procsProblems(e, first, deeds)...)
}

// procsProblems are the rules the run broke.
func procsProblems(e *testkit.Env, first string, deeds []procDeed) (out []string) {
	say := func(rule, format string, args ...any) {
		out = append(out, rule+": "+fmt.Sprintf(format, args...))
	}
	type change struct{ was, now string }
	stored := map[change]int{}
	groups := ""
	rows, err := e.App.Store.DB.Query(`SELECT was, now, groups FROM test_record ORDER BY n`)
	if err != nil {
		say("record", "%v", err)
		return out
	}
	at, n := first, 0
	for rows.Next() {
		var c change
		var g string
		if err := rows.Scan(&c.was, &c.now, &g); err != nil {
			say("record", "%v", err)
		}
		n++
		if c.was != at {
			say("record", "change %d starts from another list than the one before it left", n)
		}
		at = c.now
		groups += g + "\n"
		if c.was != c.now {
			stored[c]++
		}
		seen := map[string]bool{}
		for _, x := range loadout.Decode(c.now) {
			if k := x.Instance + x.Missing; seen[k] {
				say("no-duplicates", "change %d has %s twice: %s", n, k, c.now)
			} else {
				seen[k] = true
			}
			if x.Missing != "" {
				say("no-Mod-lost", "change %d has an entry without its Mod: %s", n, c.now)
			}
		}
	}
	rows.Close()
	edits := 0
	for _, d := range deeds {
		what := d.Who + "'s " + d.Did
		switch low := strings.ToLower(d.Err); {
		case strings.Contains(low, "database is locked"), strings.Contains(low, "sqlite"), strings.Contains(low, "database table is locked"):
			say("no-database-text", "%s: %s", what, d.Err)
		case d.Err != "" && !procRefusals[d.Did+": "+d.Err] && !disabledMeanwhile.MatchString(d.Did+": "+d.Err) && !strings.HasPrefix(d.Err, "busy: another") && d.Err != errNothingToDo.Error() &&
			d.Err != view.T("Another RimArcho process is changing the list or starting the game. Try again in a moment."):
			say("refusal-says-why", "%s: %s", what, d.Err)
		}
		if d.Err != "" || d.Before == "" {
			continue
		}
		if d.Before != d.After {
			edits++
			if c := (change{d.Before, d.After}); stored[c] > 0 {
				stored[c]--
			} else {
				say("no-edit-lost", "%s said it worked, and the home never stored it:\n%s\n%s", what, d.Before, d.After)
			}
		}
		if d.Group != "" && !strings.Contains(groups, strconv.Quote(d.Group)) {
			say("no-edit-lost", "%s said it worked, and the home never stored group %s", what, d.Group)
		}
	}
	for c, k := range stored {
		if k > 0 {
			say("nothing-silent", "the list changed %d times and no process was told:\n%s\n%s", k, c.was, c.now)
		}
	}
	// What is left: the list is the last one stored, undoing everything gives the first, and a
	// save writes it.
	st, err := e.App.Loadout()
	if err != nil {
		say("after", "%v", err)
		return out
	}
	if st.List.Encode() != at || len(st.Notices) > 0 || st.WS.Conflict != 0 {
		say("after", "the list is\n%s\nand the last one stored was\n%s\n%v, conflict %d", st.List.Encode(), at, st.Notices, st.WS.Conflict)
	}
	vs, err := e.App.Store.Versions(st.Plan.ID)
	if err != nil {
		say("after", "%v", err)
	}
	for _, v := range vs {
		if v.Source == "external" {
			say("no-outside-change", "v%d: a process took another's save for a change made outside RimArcho", v.N)
		}
	}
	if _, err := e.App.Save(false); err != nil {
		say("after", "the last save: %v", err)
	}
	for e.App.Store.StepCount(st.Plan.ID, "undo") > 0 {
		if _, _, err := e.App.UndoRedo(false); err != nil {
			say("after", "undoing everything: %v", err)
			break
		}
	}
	if st, err = e.App.Loadout(); err != nil || edits < 90 && st.List.Encode() != first {
		say("undo", "undoing everything gives\n%s\nand the list was\n%s (%v)", st.List.Encode(), first, err)
	}
	return out
}

// procRefusals are the answers a call may get because of what the others did meanwhile.
var procRefusals = map[string]bool{"undo: nothing to undo": true, "redo: nothing to redo": true}

// disabledMeanwhile: another process disabled the Mod after this one had picked it.
var disabledMeanwhile = regexp.MustCompile(`^(move|group): #\w+ is not enabled \(archo enable #\w+\)$`)

// TestRule07SeveralProcesses: the window, `archo` and an AI client's server edit, undo, save,
// scan and check one home at the same time (07 §1.1, 14 §1 "Busy", 04 §4). Every edit that
// said it worked is stored, nothing is stored that no process was told of, no list has a Mod
// twice or loses one, a save of one is no outside change to another, undoing everything gives
// the first list back. A call that does not come through says which other RimArcho to wait for,
// never what the database said. No call waits for ever.
func TestRule07SeveralProcesses(t *testing.T) {
	t.Parallel()
	if s := os.Getenv("RIMARCHO_LISTPROCS"); s != "" {
		longProcs(t, s)
		return
	}
	for seed := range uint64(3) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			for _, p := range procsRun(t, seed+1, 25, seed == 0) {
				t.Error(p)
			}
		})
	}
}

// longProcs plays new seeds for a time, three homes at once, every other one with processes of
// their own. It waits while the file RIMARCHO_LISTOPS_PAUSE names exists.
func longProcs(t *testing.T, length string) {
	d, err := time.ParseDuration(length)
	if err != nil {
		t.Fatal(err)
	}
	pause := os.Getenv("RIMARCHO_LISTOPS_PAUSE")
	from := uint64(time.Now().UnixNano()) / 1000
	var next, runs atomic.Uint64
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			for played := time.Duration(0); played < d; {
				if _, err := os.Stat(pause); pause != "" && err == nil {
					time.Sleep(time.Second)
					continue
				}
				began, seed := time.Now(), from+next.Add(1)
				func() {
					tb := &opsTB{TB: t, dir: t.TempDir()}
					defer tb.end()
					for _, p := range procsRun(tb, seed, 40, seed%2 == 0) {
						t.Errorf("seed %d: %s", seed, p)
					}
				}()
				runs.Add(1)
				played += time.Since(began)
			}
		})
	}
	wg.Wait()
	t.Logf("%d homes in %s from seed %d", runs.Load(), d, from)
}
