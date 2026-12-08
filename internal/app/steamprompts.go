package app

import (
	"context"
	"errors"
	"strings"
	"time"
)

// watchSteamPrompts watches a signed-in SteamCMD's console while it runs (11 §3 "Password
// prompt"): when its cursor line asks for the password or a Steam Guard code, the App's
// SteamCMDPrompter is asked and its answer typed into the console; a line asking to approve
// the sign-in in the Steam Mobile app is passed on once. shared: SteamCMD uses this
// process's console (the CLI), else its own (pid, read again each look: SteamCMD may hand
// its console to an updater child and exit). stop ends the watch and reports what it saw.
func (a *App) watchSteamPrompts(proc SteamCMDProc, shared bool) (stop func() steamWatch) {
	p := a.SteamCMDPrompter
	read, typeIn := steamConsoleRead, steamConsoleType
	if c := a.steamConsole; c != nil {
		read, typeIn = c.read, c.typeIn
	}
	pp, _ := proc.(interface{ Pid() uint32 })
	pid := func() uint32 {
		if pp == nil {
			return 0
		}
		return pp.Pid()
	}
	if p == nil || (!shared && pid() == 0) {
		return func() steamWatch { return steamWatch{} }
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var w steamWatch
	go func() {
		defer close(done)
		poll := a.SteamCMDPoll
		if poll <= 0 || poll > 200*time.Millisecond {
			poll = 150 * time.Millisecond
		}
		tick := time.NewTicker(poll) // not scheduled: a process poll while SteamCMD's window is open
		defer tick.Stop()
		answered := map[string]bool{}
		// held: an answer given for a prompt that was gone by then; an updated SteamCMD that
		// took the console over asks again, and gets it without the player being asked twice.
		held := map[string]*SteamSecret{}
		defer func() {
			for _, s := range held {
				s.Wipe()
			}
		}()
		deliver := func(id uint32, kind string, s *SteamSecret) {
			if typeIn(id, shared, s) == nil && kind == "password" {
				w.typed = true
			}
			s.Wipe()
		}
		phone := false
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			id := pid()
			if !shared && id == 0 {
				continue
			}
			lines, y, err := read(id, shared)
			if errors.Is(err, errOwnConsole) {
				return // the player types in the window, as with no prompter
			}
			if err != nil || len(lines) == 0 {
				continue
			}
			w.looked = true
			if !shared { // a console of its own holds only this run
				login := steamLogin{}
				for _, l := range lines {
					login.read(l)
					w.prompted = w.prompted || steamPromptKind(l) == "password"
				}
				if login.err != nil && (login.err.Kind == "password" || login.err.Kind == "guard") {
					w.refused = login.err
				}
			}
			for _, l := range lines {
				if !phone && steamPhoneLine(l) {
					phone = true
					p.Phone()
				}
			}
			last := lines[len(lines)-1]
			kind := steamPromptKind(last)
			if kind == "" {
				continue
			}
			w.prompted = w.prompted || kind == "password"
			// One answer per prompt: the same prompt stays on screen until SteamCMD reads it.
			key := kind + "\x00" + strings.Join(lines[max(0, len(lines)-3):], "\n") + "\x00" + string(rune(y))
			if s := held[kind]; s != nil {
				delete(held, kind)
				answered[key] = true
				deliver(id, kind, s)
				continue
			}
			if answered[key] {
				continue
			}
			answered[key] = true
			s := p.Secret(ctx, kind)
			if s.Empty() {
				if w.declined = ctx.Err() == nil && endUnanswerable(proc); w.declined {
					return
				}
				continue
			}
			if ctx.Err() != nil {
				s.Wipe()
				return
			}
			// The answer can come long after the prompt: type it only where the prompt still
			// waits, in the console of the process SteamCMD runs as now (pid names one of the
			// run's own); else hold it for the next time that prompt shows.
			if !shared {
				id = pid()
			}
			if (!shared && id == 0) || !steamPromptWaits(read, id, shared, kind) {
				held[kind] = s
				continue
			}
			deliver(id, kind, s)
		}
	}()
	return func() steamWatch {
		cancel()
		<-done
		return w
	}
}

// endUnanswerable ends a run whose terminal nobody but RimArcho can type into (Linux, the
// window's run) once the player declined to answer its prompt; it reports whether it did.
func endUnanswerable(proc SteamCMDProc) bool {
	u, ok := proc.(interface{ unanswerable() bool })
	if !ok || !u.unanswerable() {
		return false
	}
	steamKill(proc)
	return true
}

// steamWatch is what watchSteamPrompts saw of SteamCMD's console: refused, a password or
// Guard refusal on its screen; looked, the screen was read at least once; prompted, it showed
// the password prompt; typed, RimArcho typed a password into it; declined, the player gave no
// answer for a terminal only RimArcho can type into, and the run was ended.
type steamWatch struct {
	refused                           *DownloadError
	looked, prompted, typed, declined bool
}

// steamPromptWaits: SteamCMD's console (id) still shows the prompt kind on its cursor line.
func steamPromptWaits(read func(uint32, bool) ([]string, int, error), id uint32, shared bool, kind string) bool {
	lines, _, err := read(id, shared)
	return err == nil && len(lines) > 0 && steamPromptKind(lines[len(lines)-1]) == kind
}

// steamConsoleIO reads and types into SteamCMD's console (App.steamConsole).
type steamConsoleIO struct {
	read   func(pid uint32, shared bool) ([]string, int, error)
	typeIn func(pid uint32, shared bool, s *SteamSecret) error
}
