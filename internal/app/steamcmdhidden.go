package app

import (
	"strings"
	"sync"
	"time"
)

// A hidden SteamCMD run that signs in as an account (the account check after the sign-in
// window or from "verify", a game download with no console to ask in) has nobody to answer
// a password or Steam Guard prompt. SteamCMD that reads an empty line, or the end of its
// input, sends it to Steam as the password: a failed sign-in for the account (VM round V3
// bug 19). Such a run therefore reads from a console nobody types into, so that it waits
// rather than reading nothing, and RimArcho ends it, with its children, the moment its log
// shows it asking: it is not signed in (11 §3 "Account management").

// steamHiddenStall: a hidden signed-in run whose log shows nothing new for this long before
// it signed in is ended too: it may wait at a prompt its log does not show. A first run that
// updates SteamCMD prints its progress, so this is far longer than any quiet step.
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

// guardHiddenSignIn watches a hidden signed-in run's log (log, from off) and ends the run when
// it asks (steamAsks) or stalls before signing in (steamHiddenStall). stop ends the watch
// and says whether it ended the run.
func (a *App) guardHiddenSignIn(p SteamCMDProc, log string, off int64) (stop func() (asked bool)) {
	done, quit := make(chan struct{}), make(chan struct{})
	var once sync.Once
	asked := false
	go func() {
		defer close(done)
		tail := &logTail{path: log, off: off}
		login := steamLogin{}
		last := time.Now()                    // real time: SteamCMD's own pace, not the App's clock
		tick := time.NewTicker(a.steamPoll()) // not scheduled: a process poll while the hidden run lasts
		defer tick.Stop()
		for {
			select {
			case <-quit:
				return
			case <-tick.C:
			}
			prev := tail.off
			for _, l := range tail.lines() {
				login.read(l)
				asked = asked || !login.ready && steamAsks(l)
			}
			// a prompt has no newline while SteamCMD waits at it
			asked = asked || !login.ready && tail.partial != "" && steamAsks(tail.partial)
			if tail.off != prev {
				last = time.Now()
			}
			if !asked && !login.ready && time.Since(last) > steamHiddenStall {
				asked = true
			}
			if asked {
				steamKill(p)
				return
			}
		}
	}()
	return func() bool {
		once.Do(func() { close(quit) })
		<-done
		return asked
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
