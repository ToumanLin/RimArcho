package app_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestRule16CheckPaceHelper is a check's process for TestRule16CheckPace: it prints its
// priority and threads whenever they change.
func TestRule16CheckPaceHelper(t *testing.T) {
	mode := os.Getenv("RIMARCHO_TEST_PACE") // automatic|hand, look yes|no, game yes|no
	if mode == "" {
		t.Skip("helper only")
	}
	e := testkit.New(t)
	e.AddEnv(false)
	f := strings.Split(mode, " ")
	e.App.GameProbe = func(string) *app.GameRun {
		if f[2] == "yes" {
			return &app.GameRun{PID: 42}
		}
		return nil
	}
	e.App.FollowPace(f[0] == "automatic", f[1] == "yes", os.Stdin)
	if f[0] == "automatic" != e.App.AnalyzeBackground {
		t.Error("the check's row would say who started it wrongly")
	}
	for last := ""; ; time.Sleep(5 * time.Millisecond) {
		if s := fmt.Sprintf("%s, %d threads, %d workers", processPriority(), runtime.GOMAXPROCS(0), e.App.AnalyzeWorkers); s != last {
			fmt.Println("PACE " + s)
			last = s
		}
	}
}

// 16 §8.9, 16 §10: a check the player started or looks at has normal priority and all its
// threads; an automatic one nobody looks at is background work. Looking at it raises the one
// that runs, looking away lowers it again. Once the game runs every check is background work
// and stays it, whoever looks. (Linux and macOS do not give a lowered process its priority
// back: there a raised check gets its threads.)
func TestRule16CheckPace(t *testing.T) {
	all, few, game := runtime.NumCPU(), app.BackgroundWorkers(runtime.NumCPU(), false), app.BackgroundWorkers(runtime.NumCPU(), true)
	// as the tests were started: GitHub runs them below normal on Windows and above it on macOS
	inherited := processPriority()
	again := normalPriority
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		again = loweredPriority
	}
	state := func(priority string, threads, workers int) string {
		return fmt.Sprintf("%s, %d threads, %d workers", priority, threads, workers)
	}
	look := func(on bool) func(*app.CheckPace) { return func(p *app.CheckPace) { p.Look(on) } }
	started := func(p *app.CheckPace) { p.GameStarted() }
	type step struct {
		do   func(*app.CheckPace)
		want string
	}
	for _, c := range []struct {
		name, mode string
		steps      []step
	}{
		{"automatic, not looked at", "automatic no no", []step{
			{nil, state(loweredPriority, few, 0)},
			{look(true), state(again, all, 0)},
			{look(false), state(loweredPriority, few, 0)},
			{look(true), state(again, all, 0)},
			{started, state(loweredPriority, few, 0)},
			{look(false), state(loweredPriority, few, 0)},
			{look(true), state(loweredPriority, few, 0)},
		}},
		{"automatic, looked at", "automatic yes no", []step{
			{nil, state(inherited, all, 0)},
			{look(false), state(loweredPriority, few, 0)},
		}},
		{"by hand", "hand no no", []step{
			{nil, state(inherited, all, 0)},
			{look(true), state(normalPriority, all, 0)},
			{look(false), state(normalPriority, all, 0)},
			{started, state(loweredPriority, few, 0)},
		}},
		{"by hand beside a game", "hand yes yes", []step{
			{nil, state(loweredPriority, game, game)},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cmd := testhide.Cmd(exec.Command(os.Args[0], "-test.run=^TestRule16CheckPaceHelper$", "-test.count=1", "-test.v"))
			cmd.Env = append(os.Environ(), "RIMARCHO_TEST_PACE="+c.mode)
			in, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer cmd.Wait()
			defer cmd.Process.Kill()
			states := make(chan string, 100)
			go func() {
				defer close(states)
				for sc := bufio.NewScanner(out); sc.Scan(); {
					if _, s, ok := strings.Cut(sc.Text(), "PACE "); ok {
						states <- s
					}
				}
			}()
			p, looked := &app.CheckPace{}, strings.Fields(c.mode)[1]
			p.Look(looked == "yes")
			defer p.FollowCheck(cmd.Process, in, looked)()
			now := ""
			for i, s := range c.steps {
				if s.do != nil {
					s.do(p)
				}
				// it settles on the state wanted, and stays there
				for quiet, end := 250*time.Millisecond, time.Now().Add(30*time.Second); ; {
					wait := quiet
					if now != s.want {
						wait = time.Until(end)
					}
					select {
					case got, ok := <-states:
						if !ok {
							t.Fatalf("step %d: the helper ended; last %q", i, now)
						}
						now = got
						continue
					case <-time.After(wait):
					}
					break
				}
				if now != s.want {
					t.Fatalf("step %d: %q, want %q", i, now, s.want)
				}
			}
		})
	}
}

// 16 §8.9: a launch tells the running check at once; a launch that fails does not.
func TestRule16LaunchLowersTheCheck(t *testing.T) {
	e := testkit.New(t)
	e.WriteModsConfig("1.6", "ludeon.rimworld")
	e.AddEnv(false)
	e.MustRun("scan")
	e.MustRun("env", "set", "main", "--launch", "direct")
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	var in strings.Builder
	e.App.Pace = &app.CheckPace{}
	defer e.App.Pace.FollowCheck(self, &in, "no")()
	start := e.App.Launcher
	e.App.Launcher = func(string, []string, string) error { return os.ErrPermission }
	if _, err := e.App.Launch(false); err == nil || in.Len() != 0 {
		t.Fatalf("a failed launch: %v, told %q", err, in.String())
	}
	e.App.Launcher = start
	if _, err := e.App.Launch(false); err != nil || in.String() != "game\n" {
		t.Fatalf("a launch: %v, told %q", err, in.String())
	}
}

// 16 §2.14 "Slow checks": the share of the time its threads had work in which the system let
// a check run, 0 to 100; nothing for a moment too short to tell.
func TestRule16CheckRanShare(t *testing.T) {
	for _, c := range []struct {
		cpu, held time.Duration
		want      int
	}{{3 * time.Second, 4 * time.Second, 75}, {0, time.Second, 0}, {2 * time.Second, time.Second, 100}, {time.Second, 50 * time.Millisecond, -1}} {
		got := -1
		if p := app.RanPct(c.cpu, c.held); p != nil {
			got = *p
		}
		if got != c.want {
			t.Errorf("ranPct(%v, %v) = %d, want %d", c.cpu, c.held, got, c.want)
		}
	}
}
