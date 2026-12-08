package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestRule11PDownloadOutcome: 11 §3: a final "fully installed" overrides earlier errors and a
// stalled guard end; a failure is told with DownloadError's own reasons, an unrecognised end
// as a download not confirmed finished, never SteamCMD's raw line.
func TestRule11PDownloadOutcome(t *testing.T) {
	t.Parallel()
	a := &App{}
	read := func(lines ...string) *steamResult {
		r := &steamResult{}
		for _, l := range lines {
			r.read(l)
		}
		return r
	}
	ok := read("ERROR! Failed to install app '294100' (No Connection)", "Retrying...", "Success! App '294100' fully installed.")
	if err := a.downloadOutcome("", "", false, false, ok, nil, steamWatch{}, 0, steamStalled); err != nil {
		t.Fatalf("a final fully installed is an error: %v", err)
	}
	raw := "Weird SteamCMD line 0xDEAD"
	err := a.downloadOutcome("", "", false, false, read(raw), nil, steamWatch{}, 0, steamRanOn)
	var de *DownloadError
	if !errors.As(err, &de) || strings.Contains(err.Error(), raw) || err.Error() == "" {
		t.Fatalf("unrecognised end: %v", err)
	}
	if de.Why() != (&DownloadError{Kind: de.Kind}).Why() {
		t.Fatalf("reason not one of DownloadError's: %q", de.Why())
	}
}

// rule11pPrompter answers every prompt with one secret it keeps, and counts phone notices.
type rule11pPrompter struct {
	mu     sync.Mutex
	given  []*SteamSecret
	asked  []string
	phones atomic.Int32
}

func (p *rule11pPrompter) Secret(_ context.Context, kind string) *SteamSecret {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := NewSteamSecret("fixture-answer")
	p.given = append(p.given, s)
	p.asked = append(p.asked, kind)
	return s
}
func (p *rule11pPrompter) Phone() { p.phones.Add(1) }

// TestRule11PTypedSecretIsWiped: 11 §3: at a password: prompt the prompter is asked once, the
// answer is typed into SteamCMD's console and then wiped from memory; a line asking to approve
// the sign-in on the phone is passed on once.
func TestRule11PTypedSecretIsWiped(t *testing.T) {
	t.Parallel()
	proc := &pidProc{}
	proc.pid.Store(7)
	var mu sync.Mutex
	screen := []string{"Please confirm the login in the Steam Mobile app on your phone.", "password:"}
	typed := 0
	a := &App{SteamCMDPoll: 5 * time.Millisecond}
	p := &rule11pPrompter{}
	a.SteamCMDPrompter = p
	a.steamConsole = &steamConsoleIO{
		read: func(uint32, bool) ([]string, int, error) {
			mu.Lock()
			defer mu.Unlock()
			return append([]string(nil), screen...), 1, nil
		},
		typeIn: func(_ uint32, _ bool, s *SteamSecret) error {
			mu.Lock()
			defer mu.Unlock()
			if s.Empty() {
				t.Error("typed an empty answer")
			}
			typed++
			return nil
		},
	}
	stop := a.watchSteamPrompts(proc, false)
	time.Sleep(80 * time.Millisecond)
	stop()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.asked) != 1 || p.asked[0] != "password" || typed != 1 {
		t.Fatalf("asked %v, typed %d times", p.asked, typed)
	}
	if !p.given[0].Empty() {
		t.Fatal("the typed password stays in memory")
	}
	if n := p.phones.Load(); n != 1 {
		t.Fatalf("phone approval passed on %d times", n)
	}
}
