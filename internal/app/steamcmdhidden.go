package app

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// A hidden SteamCMD run that signs in as an account (the account check after the sign-in
// window or from "verify", a game download with no console to ask in) has nobody to answer
// a password or Steam Guard prompt. SteamCMD that reads an empty line, or the end of its
// input, sends it to Steam as the password: a failed sign-in for the account (VM round V3
// bug 19). Such a run therefore reads from a console nobody types into, so that it waits
// rather than reading nothing, and RimArcho ends it, with its children, the moment it asks:
// it is not signed in (11 §3 "Hidden signed-in runs").

// steamHiddenStall: a hidden signed-in run whose log shows nothing new for this long before
// it signed in is ended too, so that it cannot hold the instance lock for ever; a first run
// that updates SteamCMD prints its progress, so this is far longer than any quiet step. It
// is not taken for a prompt (App.SteamCMDStall replaces it in tests).
var steamHiddenStall = 5 * time.Minute

// startHiddenSignIn starts a hidden SteamCMD run that signs in (tests fake it with
// App.SteamCMDStart, console false). It is tracked with its children, like a Workshop run.
func (a *App) startHiddenSignIn(exe string, args []string) (SteamCMDProc, error) {
	if a.SteamCMDStart != nil {
		return a.SteamCMDStart(exe, args, false)
	}
	return startHiddenSteamCMD(exe, args)
}

// steamAsks: a SteamCMD log line asking for what only a person can give: the password (or
// saying it has no cached sign-in, the line before that prompt), a Steam Guard code, or an
// approval in the Steam Mobile app.
func steamAsks(line string) bool {
	l := strings.TrimSpace(stampRe.ReplaceAllString(line, ""))
	return steamPromptKind(l) != "" || steamPhoneLine(l) || strings.Contains(strings.ToLower(l), "cached credentials not found")
}

// steamGuardEnd is why guardHiddenSignIn ended a hidden run: not at all, because SteamCMD
// asked (for the password, a Steam Guard code or an approval), or because it stayed silent.
type steamGuardEnd int

const (
	steamRanOn steamGuardEnd = iota
	steamAsked
	steamStalled // says nothing about the login, like a network failure (11 §3)
)

// guardHiddenSignIn watches a hidden signed-in run and ends it, with its children, when it
// asks: its log shows steamAsks (SteamCMD logged "Cached credentials not found." and
// "password:" in the V3 round), or its console's cursor line shows a prompt (read as the
// window's watch does, when this process has no console of its own). It also ends a run
// whose log stays silent before it signed in (steamHiddenStall). stop ends the watch and
// says why it ended the run. A SteamCMD with no cached login that reads an empty line or the
// end of its input sends that to Steam as the password: a failed sign-in for the account
// (Steam Guard mails, rate limits; release VM round V3, bug 19).
func (a *App) guardHiddenSignIn(p SteamCMDProc, log string, off int64) (stop func() steamGuardEnd) {
	done, quit := make(chan struct{}), make(chan struct{})
	var once sync.Once
	end := steamRanOn
	stall := a.SteamCMDStall
	if stall <= 0 {
		stall = steamHiddenStall
	}
	read := steamConsoleRead
	if c := a.steamConsole; c != nil {
		read = c.read
	}
	pp, _ := p.(interface{ Pid() uint32 })
	go func() {
		defer close(done)
		tail := &logTail{path: log, off: off}
		login := steamLogin{}
		screen := pp != nil
		last := time.Now()                    // real time: SteamCMD's own pace, not the App's clock
		tick := time.NewTicker(a.steamPoll()) // not scheduled: a process poll while the hidden run lasts
		defer tick.Stop()
		for end == steamRanOn {
			select {
			case <-quit:
				return
			case <-tick.C:
			}
			prev := tail.off
			asked := false
			for _, l := range tail.lines() {
				login.read(l)
				asked = asked || !login.ready && steamAsks(l)
			}
			// a prompt has no newline while SteamCMD waits at it
			asked = asked || !login.ready && tail.partial != "" && steamAsks(tail.partial)
			if tail.off != prev {
				last = time.Now()
			}
			if screen && !asked && !login.ready {
				if id := pp.Pid(); id != 0 {
					lines, _, err := read(id, false)
					screen = !errors.Is(err, errOwnConsole)
					asked = err == nil && len(lines) > 0 && (steamPromptKind(lines[len(lines)-1]) != "" || steamPhoneLine(lines[len(lines)-1]))
				}
			}
			switch {
			case asked:
				end = steamAsked
			case !login.ready && time.Since(last) > stall:
				end = steamStalled
			}
		}
		steamKill(p)
	}()
	return func() steamGuardEnd {
		once.Do(func() { close(quit) })
		<-done
		return end
	}
}

// steamKill ends a SteamCMD run with its children when it can.
func steamKill(p SteamCMDProc) {
	if k, ok := p.(interface{ KillTree() error }); ok {
		k.KillTree()
	} else if k, ok := p.(interface{ Kill() error }); ok {
		k.Kill()
	}
}

// callerConsole: the player can type into this process's console (App.SteamCMDCallerConsole).
func (a *App) callerConsole() bool {
	if a.SteamCMDCallerConsole != nil {
		return a.SteamCMDCallerConsole()
	}
	return callerConsole()
}
