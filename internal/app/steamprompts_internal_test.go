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

// answerAfter answers the password prompt once its own wait ends; it runs before while the
// player is still typing in the card.
type answerAfter struct{ before func() }

func (p answerAfter) Secret(context.Context, string) *SteamSecret {
	p.before()
	return NewSteamSecret("fixture-answer")
}
func (answerAfter) Phone() {}

// state-steamcmd-account: the answer to a prompt can come long after the prompt. It is typed
// only where that prompt still waits, in the console SteamCMD has now: never into the console
// of a process that took over the old pid, nor at a prompt that is gone (11 §3 "Password
// prompt").
func TestSteamPromptAnswerGoesWhereThePromptWaits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		after func(p *pidProc, screen *atomic.Value)
		typed []uint32
	}{
		{"still waiting", func(*pidProc, *atomic.Value) {}, []uint32{7}},
		{"another process", func(p *pidProc, _ *atomic.Value) { p.pid.Store(8) }, nil},
		{"prompt gone", func(_ *pidProc, screen *atomic.Value) { screen.Store("Steam>") }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			proc := &pidProc{}
			proc.pid.Store(7)
			var screen atomic.Value
			screen.Store("password:")
			var mu sync.Mutex
			var typed []uint32
			asked := make(chan struct{})
			a := &App{SteamCMDPoll: 5 * time.Millisecond}
			a.SteamCMDPrompter = answerAfter{func() { tc.after(proc, &screen); close(asked) }}
			a.steamConsole = &steamConsoleIO{}
			a.steamConsole.read = func(pid uint32, _ bool) ([]string, int, error) {
				if pid != 7 {
					return []string{"PS C:/Users/player>"}, 0, nil // another program's console
				}
				return []string{"Cached credentials not found.", screen.Load().(string)}, 1, nil
			}
			a.steamConsole.typeIn = func(pid uint32, _ bool, _ *SteamSecret) error {
				mu.Lock()
				typed = append(typed, pid)
				mu.Unlock()
				return nil
			}
			stop := a.watchSteamPrompts(proc, false)
			<-asked
			time.Sleep(50 * time.Millisecond)
			stop()
			mu.Lock()
			defer mu.Unlock()
			if len(typed) != len(tc.typed) || len(typed) > 0 && typed[0] != tc.typed[0] {
				t.Fatalf("typed into %v, want %v", typed, tc.typed)
			}
		})
	}
}
