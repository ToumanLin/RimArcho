package app

import (
	"runtime"
	"runtime/metrics"
	"time"

	"github.com/ToumanLin/RimArcho/internal/machine"
)

// GameSeenEvery is how often a running check looks for the game until it has seen it. A
// look lists the processes (18 §2 "Slow-check timings"); a game that ran only between two
// looks is missed.
const GameSeenEvery = 10 * time.Second

// A CheckReport's answers to whether the game ran: not known is never no.
const (
	seenYes     = "yes"
	seenNo      = "no"
	seenUnknown = "unknown"
)

// processCPU and slept read the machine's clocks (tests replace them).
var (
	processCPU = machine.ProcessCPU
	pageFaults = machine.PageFaults
	slept      = machine.Slept
)

// checkWatch notes what else happened while a check's row was open, for the slow-check
// report (16 §2.14 "Slow checks"): whether the game ran, how long the computer slept, and
// this process's CPU time, page faults and priority.
type checkWatch struct {
	cpu0, slept0      time.Duration
	cpuKnown, sleptOK bool
	held0             time.Duration
	faults0           machine.Faults
	faultsOK          bool
	pace              *checkPace
	normal0           time.Duration
	threads           int
	tick              *time.Ticker
	quit, done        chan struct{}
	atStart, seen     string // the goroutine's until done closes
}

// watchCheck starts watching. The caller must call stop, however the check ends.
func (a *App) watchCheck() *checkWatch {
	tick := time.NewTicker(GameSeenEvery) // not scheduled: only while a check runs
	look, pace := a.gameLook(), a.pace
	w := startWatch(func() (running, known bool) {
		if running, known = look(); running {
			pace.sawGame()
		}
		return running, known
	}, tick.C)
	w.tick, w.pace, w.threads = tick, pace, runtime.GOMAXPROCS(0)
	w.normal0, _ = pace.normalSoFar()
	return w
}

// gameLook is how a check looks for the game, of any installation (anyGameRunning). It may
// run on another goroutine: it does not use a.
func (a *App) gameLook() func() (running, known bool) {
	if a.GameProbe == nil {
		return gameSeen
	}
	probe := a.GameProbe
	e, err := a.Env()
	if err != nil {
		return func() (bool, bool) { return false, false }
	}
	root := e.GameRoot
	return func() (bool, bool) { return probe(root) != nil, true }
}

// startWatch looks for the game at once and at every tick, until it sees it or the check
// ends.
func startWatch(look func() (running, known bool), tick <-chan time.Time) *checkWatch {
	w := &checkWatch{quit: make(chan struct{}), done: make(chan struct{})}
	w.cpu0, w.cpuKnown = processCPU()
	w.slept0, w.sleptOK = slept()
	w.held0 = heldCPU()
	w.faults0, w.faultsOK = pageFaults()
	go func() {
		defer close(w.done)
		w.atStart = seenAnswer(look())
		w.seen = w.atStart
		for w.seen != seenYes {
			select {
			case <-w.quit:
				return
			case <-tick:
			}
			if s := seenAnswer(look()); s != seenNo {
				w.seen = s // a look that failed leaves "no" unsaid for the whole check
			}
		}
	}()
	return w
}

func seenAnswer(running, known bool) string {
	switch {
	case running:
		return seenYes
	case known:
		return seenNo
	}
	return seenUnknown
}

// stop ends the looks and waits for one under way.
func (w *checkWatch) stop() {
	close(w.quit)
	<-w.done
	if w.tick != nil {
		w.tick.Stop()
	}
}

// fill writes what w saw into r; stop comes first. What the system does not say is left out.
func (w *checkWatch) fill(r *CheckReport) {
	r.GameAtStart, r.GameSeen = w.atStart, w.seen
	if cpu, ok := processCPU(); ok && w.cpuKnown {
		r.CPUMs = msSince(cpu, w.cpu0)
		r.RanPct = ranPct(cpu-w.cpu0, heldCPU()-w.held0)
	}
	if s, ok := slept(); ok && w.sleptOK {
		r.SleptMs = msSince(s, w.slept0)
	}
	if f, ok := pageFaults(); ok && w.faultsOK {
		all, hard := max(0, f.All-w.faults0.All), max(0, f.Hard-w.faults0.Hard)
		r.Faults, r.HardFaults = &all, &hard
	}
	if d, ok := w.pace.normalSoFar(); ok {
		r.NormalMs = msSince(d, w.normal0)
	}
	r.Threads = w.threads
}

// heldCPU is how long Go's threads have had work so far, summed over them: the runtime's
// own estimate of CPU time, which goes by the clock. It goes on counting while the system
// runs something else on the processor.
func heldCPU() time.Duration {
	s := []metrics.Sample{{Name: "/cpu/classes/total:cpu-seconds"}, {Name: "/cpu/classes/idle:cpu-seconds"}, {Name: "/cpu/classes/gc/mark/idle:cpu-seconds"}}
	metrics.Read(s)
	var v [3]float64
	for i := range s {
		if s[i].Value.Kind() != metrics.KindFloat64 {
			return 0
		}
		v[i] = s[i].Value.Float64()
	}
	return time.Duration((v[0] - v[1] - v[2]) * float64(time.Second))
}

// ranPct is the share of the time threads had work (held) in which they ran on a
// processor: near 100 on a free computer, low where other programs had the processor or
// where the threads waited for memory to be read from the disk. nil: too short to say.
func ranPct(cpu, held time.Duration) *int {
	if held < 100*time.Millisecond {
		return nil
	}
	p := int(min(100, max(0, 100*cpu/held)))
	return &p
}

// msSince is how many milliseconds d has grown since from; never negative.
func msSince(d, from time.Duration) *int64 {
	ms := max(0, (d - from).Milliseconds())
	return &ms
}
