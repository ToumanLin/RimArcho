package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
)

// watchLooks runs a watch whose looks give answers in turn (two letters: running, known),
// one at the start and one for each tick, and returns its report. It fails when the watch
// looks more often than want.
func watchLooks(t *testing.T, want int, answers ...string) CheckReport {
	t.Helper()
	tick := make(chan time.Time)
	looked := make(chan bool, len(answers)+1)
	n := 0
	w := startWatch(func() (bool, bool) {
		a := answers[n]
		n++
		looked <- true
		return a[0] == 'y', a[1] == 'y'
	}, tick)
	<-looked
	for range want - 1 {
		tick <- time.Time{}
		<-looked
	}
	w.stop()
	select {
	case <-w.done:
	default:
		t.Error("the watch still runs after stop")
	}
	if n != want {
		t.Errorf("%d looks, want %d", n, want)
	}
	var r CheckReport
	w.fill(&r)
	return r
}

func TestWatchGame(t *testing.T) {
	for _, c := range []struct {
		name          string
		looks         int
		answers       []string
		atStart, seen string
	}{
		{"never", 3, []string{"ny", "ny", "ny"}, seenNo, seenNo},
		{"from the start, then no more looks", 1, []string{"yy"}, seenYes, seenYes},
		{"starts during the check", 3, []string{"ny", "ny", "yy"}, seenNo, seenYes},
		{"not known", 2, []string{"nn", "nn"}, seenUnknown, seenUnknown},
		{"one look fails: no is not known", 3, []string{"ny", "nn", "ny"}, seenNo, seenUnknown},
		{"not known at the start, no later", 2, []string{"nn", "ny"}, seenUnknown, seenUnknown},
		{"seen after a look failed", 3, []string{"ny", "nn", "yy"}, seenNo, seenYes},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := watchLooks(t, c.looks, c.answers...)
			if r.GameAtStart != c.atStart || r.GameSeen != c.seen {
				t.Errorf("at start %q, seen %q; want %q, %q", r.GameAtStart, r.GameSeen, c.atStart, c.seen)
			}
		})
	}
}

// Sleep and CPU time are differences over the check. A clock missing at either end leaves
// its field out; no sleep is 0.
func TestWatchClocks(t *testing.T) {
	oldCPU, oldSlept := processCPU, slept
	t.Cleanup(func() { processCPU, slept = oldCPU, oldSlept })
	type reading struct {
		d  time.Duration
		ok bool
	}
	turn := func(rs ...reading) func() (time.Duration, bool) {
		return func() (time.Duration, bool) {
			r := rs[0]
			rs = rs[1:]
			return r.d, r.ok
		}
	}
	has := func(ms int64) *int64 { return &ms }
	for _, c := range []struct {
		name     string
		from, to reading
		want     *int64
	}{
		{"3 h before, 800 s during", reading{3 * time.Hour, true}, reading{3*time.Hour + 800*time.Second, true}, has(800_000)},
		{"none", reading{time.Hour, true}, reading{time.Hour, true}, has(0)},
		{"never negative", reading{time.Hour, true}, reading{time.Hour - time.Microsecond, true}, has(0)},
		{"no clock at the start", reading{}, reading{time.Hour, true}, nil},
		{"no clock at the end", reading{time.Hour, true}, reading{}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			processCPU, slept = turn(c.from, c.to), turn(c.from, c.to)
			r := watchLooks(t, 1, "ny")
			if !reflect.DeepEqual(r.SleptMs, c.want) || !reflect.DeepEqual(r.CPUMs, c.want) {
				t.Errorf("slept %v, CPU %v, want %v", r.SleptMs, r.CPUMs, c.want)
			}
			b, _ := json.Marshal(r)
			if has := strings.Contains(string(b), `"slept_ms"`); has != (c.want != nil) {
				t.Errorf("stored as %s", b)
			}
		})
	}
}

// The clock's sleep between the process's start and its exit, less the row's, is what the
// computer slept while the process started or ended; not known when either is not.
func TestSleptOutside(t *testing.T) {
	old := slept
	t.Cleanup(func() { slept = old })
	at := time.Hour
	slept = func() (time.Duration, bool) { return at, true }
	c := &CheckClock{}
	if c.SleptOutside(new(int64)) != nil {
		t.Error("known without a reading")
	}
	c.watchSleep()
	at += 20*time.Minute + 5*time.Second
	c.sleepEnded()
	row := int64(5000)
	if got := c.SleptOutside(&row); got == nil || *got != 1_200_000 {
		t.Errorf("slept outside %v, want 20 min", got)
	}
	if c.SleptOutside(nil) != nil {
		t.Error("known without the row's")
	}
	row = 9_000_000
	if got := c.SleptOutside(&row); got == nil || *got != 0 {
		t.Errorf("never negative: %v", got)
	}
}

// The garbage collector's time is an estimate: never more than the CPU time used, never
// negative.
func TestGCMs(t *testing.T) {
	cpu := int64(50)
	for _, c := range []struct {
		gc   time.Duration
		cpu  *int64
		want int64
	}{{33 * time.Second, &cpu, 50}, {20 * time.Millisecond, &cpu, 20}, {33 * time.Second, nil, 33000}, {-time.Second, &cpu, 0}} {
		if got := gcMs(c.gc, c.cpu); got != c.want {
			t.Errorf("gcMs(%v) = %d, want %d", c.gc, got, c.want)
		}
	}
}

// The Def phase's own steps, the wait for the disabled Mods' and Other add up to Ms
// whatever their rounding; the disabled Mods' steps, beside the later phases, are not in
// it; and a missing part stays missing.
func TestCheckDefs(t *testing.T) {
	us := func(n int) time.Duration { return time.Duration(n) * time.Microsecond }
	d := analyze.DefTimes{Total: us(838_123_900), Folders: us(1_900), DLLs: us(2_900), List: us(3_900), Files: us(838_090_900),
		Waited: us(10_900), Cached: us(4_900), DisabledList: us(1_900), DisabledFiles: us(905_900), Lookups: 206,
		Enabled: analyze.FileTimes{Dirs: 1, Files: 2, Packed: 1, Failed: 3, Bytes: 4, Wait: us(5_000), Build: us(6_000), Open: us(7_000),
			Read: us(8_000), Parse: us(9_000), Longest: us(10_000), LongestBytes: 11, Slow: 12, Stalled: 13}}
	r := checkDefs(&d)
	s := r.Steps
	if sum := s.Folders + s.DLLs + s.List + s.Files + s.Waited + s.Other; sum != r.Ms || r.Ms != 838_123 || s.Other < 0 || s.Waited != 10 || s.DisabledFiles != 905 {
		t.Errorf("the steps add up to %d of %d: %+v", sum, r.Ms, s)
	}
	if r.CPUMs != nil || r.Disabled != nil || r.Lookups != 206 {
		t.Errorf("%+v", r)
	}
	b, _ := json.Marshal(r.Enabled)
	if string(b) != `{"dirs":1,"files":2,"packed":1,"failed":3,"bytes":4,"wait_ms":5,"build_ms":6,"sum_open_ms":7,"sum_read_ms":8,"sum_parse_ms":9,"longest_ms":10,"longest_bytes":11,"over_100ms":12,"over_1s":13}` {
		t.Errorf("files %s", b)
	}
	cpu := time.Duration(0)
	d.CPU, d.Disabled = &cpu, &analyze.FileTimes{}
	if r := checkDefs(&d); r.CPUMs == nil || *r.CPUMs != 0 || r.Disabled == nil {
		t.Errorf("measured zeros became missing: %+v", r)
	}
}

// The real look answers (it does not say whether a game runs on the computer that tests).
func TestGameSeenAnswers(t *testing.T) {
	running, known := gameSeen()
	if running && !known {
		t.Error("running but not known")
	}
}
