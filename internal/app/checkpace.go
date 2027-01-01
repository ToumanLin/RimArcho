package app

import (
	"bufio"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

// A check the player looks at, or started by hand, runs at normal priority with all its
// threads; one nobody looks at is background work (SetBackground), and so is every check
// while the game runs. On a busy computer that decides how long it takes: below normal
// priority it only gets the processor time other programs leave (18 §2 "A check beside
// other programs").
//
// The window or the terminal keeps a CheckPace and its check's process a checkPace; a line
// on the process's standard input tells it of each change.

// The lines a CheckPace writes.
const (
	paceLook = "look"   // the player looks at the check
	paceAway = "away"   // and no longer does
	paceGame = "game"   // RimArcho has just started the game
	paceYes  = "yes"    // --look: the player looks at it when it starts
	paceNo   = "no"     // --look: not
	PaceFlag = "--look" // with a value, makes `archo analyze` follow its standard input
)

// CheckPace tells a surface's running check whether the player looks at it. The zero value
// is ready to use; a nil one does nothing.
type CheckPace struct {
	mu   sync.Mutex
	look bool
	in   io.Writer // the running check's standard input (nil: none runs)
	proc *os.Process
}

// Look says whether the player looks at the check: Can it run is open in a window that has
// the focus. It holds for the check that runs and for those after it.
func (p *CheckPace) Look(on bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.look == on {
		return
	}
	p.look = on
	if p.in == nil {
		return
	}
	if !on {
		io.WriteString(p.in, paceAway+"\n")
		return
	}
	// A lowered process on a busy computer can take seconds to read its input, so its
	// priority is raised from here first. It reads the line then, and lowers itself again if
	// the game runs.
	raiseOther(p.proc.Pid)
	io.WriteString(p.in, paceLook+"\n")
}

// GameStarted tells the running check that the game has just been started, before the
// check's own look for it (GameSeenEvery).
func (p *CheckPace) GameStarted() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.in != nil {
		io.WriteString(p.in, paceGame+"\n")
	}
}

// Looking is what Look last said.
func (p *CheckPace) Looking() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.look
}

// flag is --look's value for a check that starts now.
func (p *CheckPace) flag() string {
	if p.Looking() {
		return paceYes
	}
	return paceNo
}

// follow makes proc, started with --look started and the standard input in, the running
// check. The caller calls the returned function when the process's output has
// ended and before it waits for it: another process can have its id afterwards.
func (p *CheckPace) follow(proc *os.Process, in io.Writer, started string) (ended func()) {
	p.mu.Lock()
	p.in, p.proc = in, proc
	look := p.look
	p.mu.Unlock()
	if look != (started == paceYes) { // it changed while the process started
		p.mu.Lock()
		p.look = !look
		p.mu.Unlock()
		p.Look(look)
	}
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.proc == proc {
			p.in, p.proc = nil, nil
		}
	}
}

// checkPace is a check's own side: this process's priority and threads.
type checkPace struct {
	mu                    sync.Mutex
	byHand, look, game    bool
	front                 bool // at normal priority and threads
	frontProcs, backProcs int  // GOMAXPROCS for each
	raised                bool // the system gave normal priority (Linux does not give it back)
	normal                time.Duration
	since                 time.Time
}

// FollowPace makes this process a check that a window or a terminal watches (`analyze
// --look yes|no`): automatic is a check the player did not start. Lines on in change it
// until in ends (CheckPace). Beside a running game it is background work with few readers,
// whoever started it.
func (a *App) FollowPace(automatic, look bool, in io.Reader) {
	p := &checkPace{byHand: !automatic, look: look, game: a.anyGameRunning(), front: true, raised: true,
		frontProcs: runtime.GOMAXPROCS(0), since: time.Now()}
	p.backProcs = BackgroundWorkers(runtime.NumCPU(), p.game)
	if p.game {
		// its parsing workers stay as few as its threads: a game rarely ends during a check
		a.AnalyzeWorkers, a.AnalyzeReaders = p.backProcs, 2*p.backProcs
	}
	a.AnalyzeBackground = automatic // its check row says so
	a.pace = p
	p.set(func() {})
	go func() {
		for sc := bufio.NewScanner(in); sc.Scan(); {
			line := strings.TrimSpace(sc.Text())
			p.set(func() {
				switch line {
				case paceLook, paceAway:
					p.look = line == paceLook
				case paceGame:
					p.game = true
				}
			})
			if line == paceLook {
				p.again() // CheckPace.Look raised this process, whatever it is to be
			}
		}
	}()
}

// set changes what p goes by, and the process with it. A game once seen counts until the
// check ends.
func (p *checkPace) set(change func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	change()
	if front := (p.byHand || p.look) && !p.game; front != p.front {
		p.count()
		p.front = front
		p.apply()
	}
}

// again applies what p is once more.
func (p *checkPace) again() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count()
	p.apply()
}

func (p *checkPace) apply() {
	if p.front {
		p.raised = raisePriority()
		runtime.GOMAXPROCS(p.frontProcs)
		return
	}
	lowerPriority()
	p.raised = false
	runtime.GOMAXPROCS(p.backProcs)
}

// count adds the time since the last change to normal, if it was spent at normal priority.
func (p *checkPace) count() {
	now := time.Now()
	if p.raised {
		p.normal += now.Sub(p.since)
	}
	p.since = now
}

// normalSoFar is how long this process has had normal priority; known is false for one no
// window or terminal watches (nil).
func (p *checkPace) normalSoFar() (d time.Duration, known bool) {
	if p == nil {
		return 0, false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.count()
	return p.normal, true
}

// sawGame is called when a look for the game finds it.
func (p *checkPace) sawGame() {
	if p != nil {
		p.set(func() { p.game = true })
	}
}
