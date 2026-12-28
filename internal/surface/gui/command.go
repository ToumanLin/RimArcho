//go:build windows || cgo

package gui

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmdline"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/view"
)

const guiHistoryKey = "ui.gui.command.history"

type CommandResult struct {
	Sequence uint64 `json:"sequence"`
	Line     string `json:"line"`
	Running  bool   `json:"running"`
	Output   string `json:"output"`
	Code     int    `json:"code"`
	// Uninstall: `uninstall --yes` started the protected run (16 §2.14); the page takes over.
	Uninstall bool `json:"uninstall,omitempty"`
}
type commandWorker struct {
	mu     sync.Mutex
	wg     sync.WaitGroup
	closed bool
	cancel context.CancelFunc
	result CommandResult
}

func (s *API) closeCommand() {
	w := &s.command
	w.mu.Lock()
	w.closed = true
	if w.cancel != nil {
		w.cancel()
	}
	w.mu.Unlock()
	w.wg.Wait()
}
func (s *API) CommandStatus() CommandResult {
	w := &s.command
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.result
}

// RunCLI acknowledges immediately. The worker owns its connection for the entire
// invocation; page reads never wait on its execution or output formatting.
func (s *API) RunCLI(line string) (CommandResult, error) {
	argv := cmdline.Argv(line)
	env, argv, bad := cmdline.Env(argv)
	if bad != "" {
		return CommandResult{}, errors.New(bad)
	}
	if len(argv) == 0 {
		return CommandResult{}, errors.New(view.T("Not a command here"))
	}
	if err := cmds.Check(argv); err != nil {
		return CommandResult{}, err
	}
	s.uninstall.mu.Lock()
	uninstalling := s.uninstall.status.Running
	s.uninstall.mu.Unlock()
	if uninstalling {
		return CommandResult{}, errors.New(view.T("Uninstalling. RimArcho can close once it finishes."))
	}
	// `uninstall --yes` goes through the same guarded run as the page; without it, a preview.
	if argv[0] == "uninstall" {
		options, run, err := cmds.ParseUninstallRequest(argv)
		if err != nil {
			return CommandResult{}, err
		}
		if run {
			if err := s.startUninstall(options); err != nil {
				return CommandResult{}, err
			}
			return CommandResult{Line: line, Uninstall: true}, nil
		}
	}
	if argv[0] == "log" && (slices.Contains(argv, "--follow") || slices.ContainsFunc(argv, func(x string) bool { return strings.HasPrefix(x, "--follow=") })) {
		return CommandResult{}, errors.New(view.T("Run log --follow in a terminal."))
	}
	w := &s.command
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return CommandResult{}, errors.New(view.T("Window is closing"))
	}
	if w.result.Running {
		return CommandResult{}, errors.New(view.T("The last command is still running."))
	}
	a, err := s.detachedReader()
	if err != nil {
		return CommandResult{}, err
	}
	if env != "" {
		if env != a.EnvName {
			a.OpenPlan, a.PlanName = 0, ""
		}
		a.EnvName = env
	}
	child := (argv[0] == "scan" || argv[0] == "analyze") && !slices.Contains(argv, "--help") && !slices.Contains(argv, "-h")
	if child {
		s.mu.Lock()
		if s.busy[argv[0]] || s.needsClosed {
			s.mu.Unlock()
			a.Close()
			return CommandResult{}, errors.New(view.T("The last command is still running."))
		}
		s.busy[argv[0]] = true
		s.mu.Unlock()
	}
	ctx, cancel := context.WithCancel(context.Background())
	w.cancel = cancel
	w.result = CommandResult{Sequence: w.result.Sequence + 1, Line: line, Running: true}
	initial := w.result
	// Verification launched outside the panel needs its own completion event even for fast failures.
	verify := len(argv) >= 3 && argv[0] == "workshop" && argv[1] == "verify"
	stop := func() error { cancel(); return nil }
	var taskMu sync.Mutex
	task, finished := "", false
	startTask := func() {
		taskMu.Lock()
		defer taskMu.Unlock()
		if !finished {
			task = s.beginSelf("command", line, stop)
		}
	}
	var slow *time.Timer
	if verify && !slices.Contains(argv, "--help") && !slices.Contains(argv, "-h") {
		var refs []string
		for _, arg := range argv[2:] {
			if !strings.HasPrefix(arg, "-") {
				refs = append(refs, arg)
			}
		}
		task = s.beginSelf(view.TaskVerify, view.Tf("%d mods", len(refs)), stop)
		ctx = s.trackVerification(ctx, a, task, refs, slices.Contains(argv, "--repair"))
	} else {
		// not scheduled: only long panel commands need a task row.
		slow = time.AfterFunc(time.Second, startTask)
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		defer a.Close()
		defer cancel()
		out, code := s.execCLI(ctx, a, argv, child)
		s.afterCLI(a, argv, line, child, code)
		s.subRevision.Add(1)
		if slow != nil {
			slow.Stop()
		}
		taskMu.Lock()
		finished = true
		if task != "" {
			if verify && ctx.Err() != nil && code != 0 {
				s.tasks.Finish(task, app.TaskStopped, "")
			} else if verify && code != 0 {
				s.failVerification(task, out)
			} else if code == 0 {
				s.endSelf(task, nil, "")
			} else {
				s.endSelf(task, errors.New(out), "")
			}
		}
		taskMu.Unlock()
		w.mu.Lock()
		w.result.Output, w.result.Code, w.result.Running = view.CLIErrors(out), code, false
		w.cancel = nil
		w.mu.Unlock()
	}()
	return initial, nil
}

// execCLI runs one command line of the window's command panel: scan and analyze as a
// child process holding the files lock, the rest in this process under its read lock.
func (s *API) execCLI(ctx context.Context, a *app.App, argv []string, child bool) (out string, code int) {
	if !child {
		s.filesMu.RLock()
		out, code = cmds.ExecuteContext(ctx, a, argv)
		s.filesMu.RUnlock()
		return out, code
	}
	s.filesMu.Lock()
	if argv[0] == "scan" && s.ScanRunner != nil {
		var err error
		out, err = s.ScanRunner(a.EnvName)
		if err != nil {
			out += "error: " + err.Error() + "\n"
			code = cmds.ExitError
		}
	} else {
		childArgs := slices.Clone(argv)
		if plan := a.OpenPlanName(); argv[0] == "analyze" && plan != "" {
			childArgs = append(childArgs, "--open-plan", plan)
		}
		out, code = app.ChildCommandContext(ctx, s.Exe, a.Home, a.EnvName, childArgs)
	}
	s.filesMu.Unlock()
	return out, code
}

// afterCLI records a finished command line: its history, the busy flag of a child
// command, the dropped page caches, and what env/plan use, ui.lang and uninstall change.
func (s *API) afterCLI(a *app.App, argv []string, line string, child bool, code int) {
	if code != cmds.ExitUsage {
		hist := cmdline.Remember(cmdline.DecodeHistory(a.Store.Meta(guiHistoryKey)), strings.TrimSpace(line))
		if b, e := json.Marshal(hist); e == nil {
			_ = a.Store.SetMeta(guiHistoryKey, string(b))
		}
	}
	s.mu.Lock()
	if child {
		s.busy[argv[0]] = false
	}
	s.board, s.needs, s.lib = nil, nil, nil
	if code == cmds.ExitOK && len(argv) >= 2 && (argv[0] == "env" || argv[0] == "plan") && argv[1] == "use" {
		s.a.EnvName, s.a.PlanName, s.a.OpenPlan = "", "", 0
	}
	if code == cmds.ExitOK && len(argv) >= 3 && argv[0] == "config" && argv[1] == "set" && argv[2] == "ui.lang" {
		view.SetLang(cmds.Setting(a, "ui.lang"))
	}
	if a.Uninstalled {
		s.uninstalledLocked()
	}
	s.mu.Unlock()
}

type CommandCompletion struct {
	Candidates []cmdline.Candidate `json:"candidates"`
	From       int                 `json:"from"`
	To         int                 `json:"to"`
}

func (s *API) CommandComplete(line string, cursor int, current string, selected []string) (CommandCompletion, error) {
	a, err := s.detachedReader()
	if err != nil {
		return CommandCompletion{}, err
	}
	defer a.Close()
	c := cmdline.Context{App: a}
	if st, e := a.Loadout(); e == nil {
		for _, m := range st.Ix.Mods { // stable index order, same references as the CLI
			x := cmdline.Mod{ID: m.ID, Ref: st.Ix.Ref(m.ID), Name: m.DisplayName(), Package: m.PackageID}
			c.Mods = append(c.Mods, x)
			if x.ID == current {
				v := x
				c.Current = &v
			}
			if slices.Contains(selected, x.ID) {
				c.Selected = append(c.Selected, x)
			}
		}
	}
	cs, from, to := cmdline.Complete(c, line, cursor)
	return CommandCompletion{cs, from, to}, nil
}

type CommandHistoryResult struct {
	At    int    `json:"at"`
	Text  string `json:"text"`
	Draft string `json:"draft"`
}

func (s *API) CommandHistory(at, delta int, text, draft string) (CommandHistoryResult, error) {
	a, e := s.detachedReader()
	if e != nil {
		return CommandHistoryResult{}, e
	}
	defer a.Close()
	h := cmdline.DecodeHistory(a.Store.Meta(guiHistoryKey))
	if at < 0 {
		at = len(h)
	}
	at = min(at, len(h))
	at, text, draft = cmdline.Step(h, at, delta, text, draft)
	return CommandHistoryResult{at, text, draft}, nil
}

// trackVerification keeps names and per-copy results even after a library rescan.
func (s *API) trackVerification(ctx context.Context, a *app.App, task string, refs []string, repair bool) context.Context {
	var items []app.TaskItem
	positions := map[string]int{}
	for _, ref := range refs {
		if _, ok := positions[ref]; ok {
			continue
		}
		positions[ref] = len(items)
		items = append(items, app.TaskItem{Ref: ref, Name: ref, State: app.ItemWait})
	}
	s.tasks.Update(task, func(t *app.Task) {
		t.Items = items
		t.Total = len(items)
		t.Phase = view.T("Checking installed version")
	})
	return app.WithCopyProgress(ctx, func(e app.VerifyProgress) {
		i, ok := positions[e.Ref]
		if !ok {
			return
		}
		var name, id string
		if e.Stage == "prepare" {
			if ix, err := a.Index(); err == nil {
				ref := e.Ref
				if !strings.HasPrefix(ref, "#") {
					ref = "ws:" + ref
				}
				if m, err := ix.ResolveOne(ref); err == nil {
					name, id = m.DisplayName(), m.ID
				}
			}
		}
		s.tasks.Update(task, func(t *app.Task) {
			item := &t.Items[i]
			if name != "" {
				item.Name, item.ID = name, id
				if len(items) == 1 {
					t.Obj, t.ObjText = name, nil
				}
			}
			item.State = app.ItemRun
			switch e.Stage {
			case "prepare":
				item.Note = view.T("Checking installed version")
			case "check":
				item.Note = view.T("Checking files")
			case "fetch":
				item.Note = view.T("Downloading replacement files")
			case "restore":
				item.Note = view.T("Restoring and checking files")
			case "done":
				t.Done++
				item.State = app.ItemOK
				item.Note = view.T("No repair needed")
				if e.Err != nil {
					item.Note = ""
					// Retrying a repair requires the confirmation dialog, not the lane retry command.
					item.State, item.Why, item.Permanent = app.ItemFail, view.ErrorText(e.Err.Error()), true
					if ctx.Err() != nil {
						item.State = app.ItemSkip
					}
				} else if c := e.Check; c != nil {
					if c.Damaged > 0 {
						item.Note = view.Tf("Missing or changed files: %d", c.Damaged)
						if repair {
							item.Note = view.Tf("Files restored: %d", c.Damaged)
						}
					}
					if c.Files > 0 {
						item.Note = view.Tf("Files checked: %d", c.Files) + "  " + item.Note
					}
				}
			}
			t.Phase = item.Note
			if len(items) > 1 {
				t.Phase = item.Name + "  " + item.Note
			}
		})
	})
}

func (s *API) failVerification(task, out string) {
	detail := strings.TrimSpace(out)
	reason, _, _ := strings.Cut(strings.TrimPrefix(detail, "error: "), "\n")
	s.tasks.Update(task, func(t *app.Task) {
		t.Detail = detail
		for _, it := range t.Items {
			if it.State == app.ItemFail && it.Name != it.Ref {
				reason = it.Why
				if len(t.Items) > 1 {
					reason = it.Name + ": " + reason
				}
				break
			}
		}
	})
	s.endSelf(task, errors.New(reason), "")
}
