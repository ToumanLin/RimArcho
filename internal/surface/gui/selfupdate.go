//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// SelfUpdateLine is the release waiting to be installed, for the navigation's update
// button (16 §2.1), or nil. It reads only the last check's record (17 §5.1).
func (s *API) SelfUpdateLine() *view.SelfUpdateLine {
	s.mu.Lock()
	defer s.mu.Unlock()
	return view.SelfUpdateHome(s.a)
}

// runSelfCheck is settings' "Check for updates" (17 §5.1): recorded like the automatic check.
func (s *API) runSelfCheck(a *app.App) (string, error) {
	ran, err := a.RunAutomaticNow(s.branchCtx, "self")
	if !ran && err == nil {
		_, _, err = a.CheckSelfUpdate(s.branchCtx)
	}
	if err != nil {
		return "", err
	}
	return view.SelfCheckResult(a), nil
}

// runSelfUpdate installs the pending release as a background task the player can stop
// while it downloads or waits for the other RimArcho to close; then the window restarts.
func (s *API) runSelfUpdate(a *app.App, id string, argv []string) (string, error) {
	ctx, cancel := context.WithCancel(s.branchCtx)
	defer cancel()
	s.tasks.SetStop(id, func() error { cancel(); return nil })
	step := func(st app.SelfUpdateStep) {
		s.tasks.Update(id, func(t *app.Task) {
			t.Phase = view.SelfUpdatePhase(st)
			if st.Phase == "download" && st.Total > 0 {
				t.Frac = min(0.9, 0.9*float64(st.Done)/float64(st.Total))
			}
		})
	}
	var res *app.SelfUpdateResult
	var err error
	from, to, ok := selfUpdateArgs(argv)
	switch {
	case !ok:
		err = errors.New("not a settings command: " + strings.Join(argv, " "))
	case to != "":
		res, err = a.InstallSelfUpdateTo(ctx, from, to, step)
	case from != "":
		res, err = a.InstallSelfUpdateFrom(ctx, from, step)
	default:
		res, err = a.InstallSelfUpdate(ctx, step)
	}
	if err != nil {
		return "", err
	}
	if !s.restartUpdated(res) {
		return view.Tf("Updated to RimArcho %s. Open RimArcho again.", res.To), nil
	}
	return view.Tf("Updated to RimArcho %s · restarting", res.To), nil
}

// selfUpdateArgs reads `update [--from <zip>] [--to <folder>]`.
func selfUpdateArgs(argv []string) (from, to string, ok bool) {
	for i := 1; i < len(argv); i += 2 {
		if i+1 >= len(argv) {
			return "", "", false
		}
		switch argv[i] {
		case "--from":
			from = argv[i+1]
		case "--to":
			to = argv[i+1]
		default:
			return "", "", false
		}
	}
	return from, to, true
}

// restartUpdated starts the new program and closes this window a moment later, once the
// task's result is written. The new one waits for this process to exit before it removes
// the old files. The development harness has no window: the player reopens it.
func (s *API) restartUpdated(res *app.SelfUpdateResult) bool {
	if s.quit == nil {
		return false
	}
	if s.leave != nil {
		s.leave() // the new program is the window now; a double click must not find this one
	}
	c := exec.Command(app.SelfRestartProgram(res.Program), os.Args[1:]...)
	c.Env = append(os.Environ(), app.UpdatedFromEnv+"="+strconv.Itoa(os.Getpid()))
	if err := c.Start(); err != nil {
		return false
	}
	c.Process.Release()
	// not scheduled: the window quits shortly after starting the updated program (17 §5.1).
	time.AfterFunc(1500*time.Millisecond, s.quit)
	return true
}
