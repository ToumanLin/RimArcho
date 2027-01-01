package view_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Random edits of a list (17 §4 "Random list edits"). A run is a small synthetic home and a
// sequence of steps; after each step the rules in listops_rules_test.go are checked. A
// sequence that breaks one is shortened and printed as steps, with the line that runs it
// again. The steps are in listops_steps_test.go.

// opsRun is a home and the steps on it, as plain numbers, so that dropping a step or a Mod
// leaves a run that still works: a step picks among what is there when it is its turn.
type opsRun struct {
	Mods  []opsMod
	Steps []opsStep
}

// opsMod is a package of the home, t.a, t.b, …
type opsMod struct {
	Copies int // bits: 1 Mods/, 2 Workshop, 4 a second Workshop item, 8 SteamCMD's folder, 16 none of them there at first; 0 not installed
	After  int // loads after the package that many before it; 0 none
	On     int // 0 not enabled, 1 enabled, 2 enabled as <id>_steam, 3 enabled before the others, 4 both as <id>_steam and <id>
}

// opsStep is a kind of step (opKinds) and what it picks.
type opsStep struct{ Op, A, B, C int }

func (r opsRun) String() string {
	var b strings.Builder
	for i, m := range r.Mods {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, "%d.%d.%d", m.Copies, m.After, m.On)
	}
	for i, s := range r.Steps {
		b.WriteString(map[bool]string{true: ";", false: ","}[i == 0])
		fmt.Fprintf(&b, "%s.%d.%d.%d", opKinds[s.Op].name, s.A, s.B, s.C)
	}
	return b.String()
}

// parseOpsRun reads what String writes.
func parseOpsRun(s string) (opsRun, error) {
	var r opsRun
	mods, steps, _ := strings.Cut(s, ";")
	nums := func(parts []string) ([3]int, error) {
		var out [3]int
		if len(parts) != 3 {
			return out, fmt.Errorf("want three numbers: %v", parts)
		}
		for i, p := range parts {
			n, err := strconv.Atoi(p)
			if err != nil {
				return out, err
			}
			out[i] = n
		}
		return out, nil
	}
	for _, x := range strings.Split(mods, ",") {
		n, err := nums(strings.Split(x, "."))
		if err != nil {
			return r, err
		}
		r.Mods = append(r.Mods, opsMod{n[0], n[1], n[2]})
	}
	for _, x := range strings.Split(steps, ",") {
		if x == "" {
			continue
		}
		p := strings.Split(x, ".")
		op := -1
		for i, k := range opKinds {
			if k.name == p[0] {
				op = i
			}
		}
		if op < 0 {
			return r, fmt.Errorf("no step %q", p[0])
		}
		n, err := nums(p[1:])
		if err != nil {
			return r, err
		}
		r.Steps = append(r.Steps, opsStep{op, n[0], n[1], n[2]})
	}
	return r, nil
}

// randomOps is the run of a seed.
func randomOps(seed uint64) opsRun {
	r := rand.New(rand.NewPCG(seed, 7))
	var run opsRun
	copies := []int{1, 2, 2, 2, 3, 3, 6, 7, 8, 9, 10, 0}
	for i := range 3 + r.IntN(8) {
		m := opsMod{Copies: copies[r.IntN(len(copies))], On: []int{0, 1, 1, 1, 4}[r.IntN(5)]}
		if r.IntN(12) == 0 {
			m.Copies |= 16
		}
		if i > 0 && r.IntN(5) < 2 {
			m.After = 1 + r.IntN(i)
		}
		if n := r.IntN(8); m.On == 1 && n < 3 {
			m.On = []int{2, 3, 3}[n]
		}
		run.Mods = append(run.Mods, m)
	}
	total := 0
	for _, k := range opKinds {
		total += k.weight
	}
	for range 4 + r.IntN(22) {
		n, op := r.IntN(total), 0
		for n >= opKinds[op].weight {
			n -= opKinds[op].weight
			op++
		}
		run.Steps = append(run.Steps, opsStep{op, r.IntN(12), r.IntN(12), r.IntN(12)})
	}
	return run
}

// opsFailure is a broken rule: its name with the kind of step, what was seen, and the steps.
type opsFailure struct {
	rule, what string
	trace      []string
}

// opsTB is the testing.TB of one run: a fatal error ends the run, not the test, and clean-up
// happens when the run ends, so a test can make thousands of homes.
type opsTB struct {
	testing.TB
	dir  string
	done []func()
}

func (o *opsTB) Helper()          {}
func (o *opsTB) Cleanup(f func()) { o.done = append(o.done, f) }
func (o *opsTB) TempDir() string  { return o.dir }
func (o *opsTB) Fatal(a ...any)   { panic(opsFailure{rule: "fixture", what: fmt.Sprint(a...)}) }
func (o *opsTB) Fatalf(f string, a ...any) {
	panic(opsFailure{rule: "fixture", what: fmt.Sprintf(f, a...)})
}

func (o *opsTB) end() {
	for i := len(o.done) - 1; i >= 0; i-- {
		o.done[i]()
	}
	for range 50 { // Windows lets a just closed file go a moment later
		if os.RemoveAll(o.dir) == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// play runs r in a new home; nil: every rule held.
func (r opsRun) play(t testing.TB) (fail *opsFailure) {
	dir, err := os.MkdirTemp("", "listops-")
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	}
	tb := &opsTB{TB: t, dir: dir}
	defer tb.end()
	var w *opsWorld
	defer func() {
		p := recover()
		if p == nil {
			return
		}
		f, ok := p.(opsFailure)
		if !ok {
			f = opsFailure{rule: "panic", what: fmt.Sprintf("%v\n%s", p, debug.Stack())}
		}
		if w != nil {
			f.trace = w.trace
			f.rule += " (" + w.kind + ")"
		}
		fail = &f
	}()
	w = newOpsWorld(tb, r.Mods)
	for _, s := range r.Steps {
		w.kind = opKinds[s.Op].name
		w.step(s)
	}
	w.kind = "undo everything"
	w.finish()
	return nil
}

// shrink is a shorter run that breaks the same rule: steps go in halves, quarters and one by
// one, then Mods and what is special about them, then the numbers become small.
func (r opsRun) shrink(t testing.TB, fail *opsFailure, until time.Time) (opsRun, *opsFailure) {
	try := func(x opsRun) bool {
		if time.Now().After(until) {
			return false
		}
		f := x.play(t)
		if f == nil || f.rule != fail.rule {
			return false
		}
		r, fail = x, f
		return true
	}
	with := func(mods []opsMod, steps []opsStep) opsRun {
		return opsRun{append([]opsMod(nil), mods...), append([]opsStep(nil), steps...)}
	}
	for again := true; again; {
		again = false
		for n := max(1, len(r.Steps)/2); n > 0; n /= 2 {
			for i := len(r.Steps) - n; i >= 0; i -= n {
				if i+n > len(r.Steps) {
					continue
				}
				again = try(with(r.Mods, append(append([]opsStep(nil), r.Steps[:i]...), r.Steps[i+n:]...))) || again
			}
		}
		for i := len(r.Mods) - 1; i >= 0 && len(r.Mods) > 1; i-- {
			again = try(with(append(append([]opsMod(nil), r.Mods[:i]...), r.Mods[i+1:]...), r.Steps)) || again
		}
		for i := range r.Mods {
			for _, m := range []opsMod{{2, 0, 1}, {r.Mods[i].Copies, 0, r.Mods[i].On}, {2, r.Mods[i].After, r.Mods[i].On}, {r.Mods[i].Copies, r.Mods[i].After, 1}} {
				if x := with(r.Mods, r.Steps); x.Mods[i] != m && m.weight() < x.Mods[i].weight() {
					x.Mods[i] = m
					again = try(x) || again
				}
			}
		}
		for i := range r.Steps {
			for f := range 3 {
				for _, v := range []int{0, 1, 2} {
					x := with(r.Mods, r.Steps)
					if p := []*int{&x.Steps[i].A, &x.Steps[i].B, &x.Steps[i].C}[f]; *p > v {
						*p = v
						if try(x) {
							again = true
							break
						}
					}
				}
			}
		}
	}
	return r, fail
}

// weight orders Mods by how special they are, for shrink.
func (m opsMod) weight() int {
	n := 0
	if m.Copies != 2 {
		n += 1 + m.Copies
	}
	if m.After != 0 {
		n += 20
	}
	if m.On != 1 {
		n += 40
	}
	return n
}

func (f *opsFailure) report(r opsRun, seed uint64) string {
	return fmt.Sprintf("broken rule: %s (seed %d)\n%s\n\nsteps:\n  %s\n\nagain: RIMARCHO_LISTOPS_RUN='%s' go test -count=1 -run TestRandomListOps$ ./internal/view",
		f.rule, seed, f.what, strings.Join(f.trace, "\n  "), r)
}

// Random sequences of list edits, undo, saves, scans and outside changes break none of the
// rules in listops_rules_test.go (07 §2, §3, §4.3; 08 §1.8). The suite plays fixed seeds. A
// long run before a release (17 §4): RIMARCHO_LISTOPS=30m, from a new seed each time, or from
// RIMARCHO_LISTOPS_SEED; RIMARCHO_LISTOPS_RUN plays one printed run.
func TestRandomListOps(t *testing.T) {
	if s := os.Getenv("RIMARCHO_LISTOPS_RUN"); s != "" {
		r, err := parseOpsRun(s)
		if err != nil {
			t.Fatal(err)
		}
		if f := r.play(t); f != nil {
			t.Fatal(f.report(r, 0))
		}
		return
	}
	if s := os.Getenv("RIMARCHO_LISTOPS"); s != "" {
		longListOps(t, s)
		return
	}
	t.Parallel()
	const lanes, each = 4, 12
	for lane := range lanes {
		t.Run(strconv.Itoa(lane), func(t *testing.T) {
			t.Parallel()
			for i := range each {
				seed := uint64(lane*each + i + 1)
				r := randomOps(seed)
				if f := r.play(t); f != nil {
					r, f = r.shrink(t, f, time.Now().Add(time.Minute))
					t.Fatal(f.report(r, seed))
				}
			}
		})
	}
}

// TestListOpsFound plays what longer runs found, in its shortest form.
func TestListOpsFound(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]string{
		// 07 §3.1: an outside change that adds no undo step does not make the newest one, another
		// process's, this one's.
		"no step of its own": "2.0.1;disable.1.0.0,other-process.0.0.0,gone.0.0.0,outside.0.0.0,outside.0.0.0",
		// 07 §3.3: a version's Mod does not join the group of the Mod in its place.
		"version with another Mod there": "2.0.1,2.0.1;group.1.0.0,disable.1.0.0,other-list.0.0.0,enable.0.0.0,stage.2.0.1,load-version.0.0.0",
	} {
		r, err := parseOpsRun(run)
		if err != nil {
			t.Fatal(err)
		}
		if f := r.play(t); f != nil {
			t.Errorf("%s: %s", name, f.report(r, 0))
		}
	}
}

// longListOps plays new seeds for a time on up to eight threads and reports each broken rule
// once, in its shortest form. It waits while the file RIMARCHO_LISTOPS_PAUSE names exists; that
// time does not count.
func longListOps(t *testing.T, length string) {
	d, err := time.ParseDuration(length)
	if err != nil {
		t.Fatal(err)
	}
	num := func(name string, def uint64) uint64 {
		if n, err := strconv.ParseUint(os.Getenv(name), 10, 64); err == nil {
			return n
		}
		return def
	}
	first := num("RIMARCHO_LISTOPS_SEED", uint64(time.Now().UnixNano())/1000)
	threads := min(8, num("RIMARCHO_LISTOPS_THREADS", 8))
	pause := os.Getenv("RIMARCHO_LISTOPS_PAUSE")
	start := time.Now()
	var next, runs, steps atomic.Uint64
	var mu sync.Mutex
	found := map[string]int{}
	var wg sync.WaitGroup
	for range threads {
		wg.Go(func() {
			for played := time.Duration(0); played < d; {
				if _, err := os.Stat(pause); pause != "" && err == nil {
					time.Sleep(time.Second)
					continue
				}
				began := time.Now()
				seed := first + next.Add(1) - 1
				r := randomOps(seed)
				f := r.play(t)
				runs.Add(1)
				steps.Add(uint64(len(r.Steps)))
				played += time.Since(began)
				if f == nil {
					continue
				}
				mu.Lock()
				found[f.rule]++
				known := found[f.rule] > 1
				mu.Unlock()
				if !known {
					r, f = r.shrink(t, f, time.Now().Add(3*time.Minute))
					t.Error(f.report(r, seed))
				}
			}
		})
	}
	wg.Wait()
	t.Logf("%d sequences, %d steps in %s on %d threads (%s with pauses) from seed %d; broken: %v", runs.Load(), steps.Load(), d, threads, time.Since(start).Round(time.Second), first, found)
}
