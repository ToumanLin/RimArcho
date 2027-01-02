package app

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type pidProc struct{ pid atomic.Uint32 }

func (p *pidProc) Wait() error { return nil }
func (p *pidProc) Pid() uint32 { return p.pid.Load() }

// answerAfter answers every prompt; before runs while the player is still typing in the card.
type answerAfter struct {
	before func()
	asked  *atomic.Int32
}

func (p answerAfter) Secret(context.Context, string) *SteamSecret {
	if p.asked.Add(1) == 1 {
		p.before()
	}
	return NewSteamSecret("fixture-answer")
}
func (answerAfter) Phone() {}

// screens is each process's console screen, the cursor line last.
type screens struct {
	mu sync.Mutex
	by map[uint32]string
}

func (s *screens) set(pid uint32, line string) {
	s.mu.Lock()
	s.by[pid] = line
	s.mu.Unlock()
}

func (s *screens) read(pid uint32, _ bool) ([]string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return []string{"Cached credentials not found.", s.by[pid]}, 1, nil
}

// state-steamcmd-account: the answer to a prompt can come long after the prompt. It is typed
// only where that prompt still waits, into the console of the process SteamCMD runs as now:
// an updated SteamCMD that took over (a new pid) gets it when it asks, without asking the
// player again; a prompt that is gone gets nothing (11 §3 "Password prompt").
func TestSteamPromptAnswerGoesWhereThePromptWaits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		after func(p *pidProc, s *screens)
		typed []uint32
	}{
		{"still waiting", func(*pidProc, *screens) {}, []uint32{7}},
		{"handed off", func(p *pidProc, s *screens) { s.set(8, "password:"); p.pid.Store(8) }, []uint32{8}},
		{"handed off, asks later", func(p *pidProc, s *screens) {
			s.set(8, "Restarting steamcmd by request...")
			p.pid.Store(8)
			time.AfterFunc(40*time.Millisecond, func() { s.set(8, "password:") })
		}, []uint32{8}},
		{"prompt gone", func(_ *pidProc, s *screens) { s.set(7, "Steam>") }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proc := &pidProc{}
			proc.pid.Store(7)
			scr := &screens{by: map[uint32]string{7: "password:", 8: "PS C:/Users/player>"}}
			var mu sync.Mutex
			var typed []uint32
			var asked atomic.Int32
			a := &App{SteamCMDPoll: 5 * time.Millisecond}
			a.SteamCMDPrompter = answerAfter{func() { tc.after(proc, scr) }, &asked}
			a.steamConsole = &steamConsoleIO{read: scr.read, typeIn: func(pid uint32, _ bool, _ *SteamSecret) error {
				mu.Lock()
				typed = append(typed, pid)
				mu.Unlock()
				scr.set(pid, "") // SteamCMD read the answer
				return nil
			}}
			stop := a.watchSteamPrompts(proc, false)
			// A busy runner takes its time to ask and type; then a while for an answer too many.
			for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
				mu.Lock()
				n := len(typed)
				mu.Unlock()
				if asked.Load() > 0 && n >= len(tc.typed) {
					break
				}
			}
			time.Sleep(100 * time.Millisecond)
			stop()
			mu.Lock()
			defer mu.Unlock()
			if len(typed) != len(tc.typed) || len(typed) > 0 && typed[0] != tc.typed[0] {
				t.Fatalf("typed into %v, want %v", typed, tc.typed)
			}
			if n := asked.Load(); n != 1 {
				t.Fatalf("asked the player %d times", n)
			}
		})
	}
}
