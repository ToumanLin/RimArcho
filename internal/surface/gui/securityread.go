//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"os"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// readSecurity reads the installed Mods without a security report for what they can do
// (05 §5.7) in a child process below normal priority, after a scan ends (after the check
// that runs then, if one does): the scan's task
// and the files lock do not wait for it. A task row with how many are read appears once
// there is one to read; with none, nothing shows. One at a time: a scan that ends while
// one runs asks for one more after it. When it read any, the page reads the lists again
// (their security levels), quietly.
func (s *API) readSecurity() {
	if s.a == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy["security"] {
		s.securityAgain = true
		return
	}
	if s.busy["analyze"] {
		// the check reads the list's new Mods itself (05 §5.7): read beside it, the same
		// Mods were read twice at once, each read slower (#34)
		s.securityAfterCheck = true
		return
	}
	child := s.SecurityChild
	if child == nil {
		if s.ScanChild != nil || s.ScanRunner != nil {
			return // a test's scans: never a child of the test binary
		}
		child = app.ChildSecurityRead
	}
	s.busy["security"] = true
	home, env := s.a.Home, s.a.EnvName
	exe := s.Exe
	go func() {
		if exe == "" {
			exe, _ = os.Executable()
		}
		task := ""
		done, total := 0, 0
		out, err := child(exe, home, env, func(p app.ScanProgress) {
			if !p.Security || p.Total == 0 {
				return
			}
			done, total = p.Done, p.Total
			if task == "" {
				task = s.beginSelf(view.TaskSecurityRead, "", nil)
			}
			s.tasks.Update(task, func(t *app.Task) {
				t.Phase, t.Frac = view.Tf("%d of %d Mods", p.Done, p.Total), float64(p.Done)/float64(p.Total)
			})
		})
		failed := err != nil && !errors.Is(err, app.ErrHelperStopped) && !errors.Is(err, context.Canceled)
		if failed && task == "" {
			task = s.beginSelf(view.TaskSecurityRead, "", nil)
		}
		if task != "" {
			switch {
			case failed:
				s.endSelf(task, errors.New(view.Humanize(nil, firstLine(out)+" "+err.Error())), "")
			case done < total:
				s.endSelf(task, nil, view.Tf("%d of %d mods read · the rest after the next scan", done, total))
			default:
				s.endSelf(task, nil, view.Tf("%d mods read", done))
			}
		}
		s.mu.Lock()
		s.busy["security"] = false
		again := s.securityAgain
		s.securityAgain = false
		if done > 0 {
			s.board, s.needs = nil, nil
			// what they can do belongs to the open list's findings: read those again now,
			// not at the next check (the check no longer waits for these Mods, #34)
			if c, _ := s.cachedNeedsLocked(); c != nil {
				s.refreshNeedsLocked(c)
			}
		}
		s.mu.Unlock()
		if done > 0 {
			s.send("scan", map[string]any{"ok": true, "quiet": true})
		}
		s.free.soon()
		if again {
			s.readSecurity()
		}
	}()
}

// envNameLocked is the open Game Config's name for a task row ("" when there is none):
// s.a.EnvName is empty for the current one. s.mu is held.
func (s *API) envNameLocked() string {
	if s.a.EnvName != "" {
		return s.a.EnvName
	}
	if e, err := s.a.Env(); err == nil && e != nil {
		return e.Name
	}
	return ""
}
