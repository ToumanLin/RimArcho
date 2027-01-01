//go:build windows || cgo

package gui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/buildinfo"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/view"
)

func settingQueued(t app.Task) string {
	if t.Kind == view.TaskSelfCheck || t.Kind == view.TaskSourceCheck {
		return view.Tf("%s: %s", view.T("Queued"), view.TaskTitle(t.Kind))
	}
	return view.Tf("%s, %s: in the %s queue", view.TaskTitle(t.Kind), t.Obj, "RimArcho")
}

// queueSettingTaskLocked captures the target at submission. Slow work uses its own
// connection and never holds the GUI lock (16 §3.1 rule 9, 16 §2.16).
func (s *API) queueSettingTaskLocked(kind string, argv []string, env string, resume ...app.Task) app.Task {
	snapshot := &app.App{Store: s.a.Store}
	snapshot.ReadOptions(s.a)
	if e, err := s.a.Env(); err == nil {
		snapshot.EnvName = e.Name
	}
	if env != "" {
		snapshot.EnvName = env
	}
	if kind == view.TaskSourceDecompile && snapshot.OpenPlan == 0 && snapshot.PlanName == "" {
		if e, err := snapshot.Env(); err == nil {
			snapshot.OpenPlan = snapshot.Store.CurrentPlanID(e.ID)
		}
	}
	obj := "RimArcho"
	if len(argv) == 3 && argv[0] == "deps" {
		obj = argv[2]
	} else if kind == view.TaskCache && len(argv) > 2 {
		obj = argv[2]
	} else if kind == view.TaskGC {
		obj = snapshot.EnvName
	} else if (kind == view.TaskSubscribe || kind == view.TaskSubscriptionFrom) && len(argv) > 2 {
		obj = argv[2]
	}
	request := app.Task{Kind: kind, Obj: obj, Args: argv, Env: snapshot.EnvName}
	if len(resume) > 0 {
		request = resume[0]
	}
	return s.tasks.EnqueueSelf(request, func(id string) (string, error) {
		r, err := snapshot.ReadSession()
		if err != nil {
			return "", err
		}
		defer r.Close()
		s.tasks.Update(id, func(t *app.Task) { t.Phase = view.TaskPending(kind) })
		text, err := s.runSettingTask(r, id, kind, argv)
		s.mu.Lock()
		s.board, s.needs, s.lib = nil, nil, nil
		if kind == view.TaskData {
			s.a.DropCommunityData()
		}
		if kind == view.TaskCache {
			s.a.DropLogCaches()
		}
		s.mu.Unlock()
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return "", err
			}
			short := errors.New(view.Humanize(nil, err.Error()))
			if d := app.ErrorDetail(err); d != "" {
				return "", &app.DetailError{Short: short.Error(), Raw: errors.New(d)} // the raw error stays in the details
			}
			return "", short
		}
		return text, nil
	})
}

// downloadTool downloads one of the optional tools; argv `deps install <name>` names it for
// the tools page.
func (s *API) downloadTool(a *app.App, kind string, argv []string, progress func(done, total int64)) (string, error) {
	var path string
	var err error
	switch {
	case kind == view.TaskImageText:
		// the description that asked shows the download too
		path, err = a.InstallImageText(func(done, total int64) {
			progress(done, total)
			s.send("image-text", map[string]any{"got": int(100 * done / max(1, total))})
		})
	case len(argv) == 3 && argv[0] == "deps" && argv[1] == "install":
		path, err = a.InstallDep(argv[2], progress)
	case kind == view.TaskSteamCMD:
		path, err = a.InstallSteamCMDProgress(progress)
	default:
		path, err = a.InstallToddsProgress(progress)
	}
	return view.Tf("Downloaded to %s", path), err
}

func (s *API) runSettingTask(a *app.App, id, kind string, argv []string) (string, error) {
	progress := func(done, total int64) {
		s.tasks.Update(id, func(t *app.Task) {
			t.Phase = view.SizeText(done)
			if total > 0 {
				t.Phase = view.Tf("%s of %s", view.SizeText(done), view.SizeText(total))
				t.Frac = min(0.99, float64(done)/float64(total))
			}
		})
	}
	switch kind {
	case view.TaskDriveMove:
		return s.runDriveMove(a, id, argv)
	case view.TaskSourceDecompile, view.TaskSourceClean:
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s.tasks.SetStop(id, func() error { cancel(); return nil })
		if kind == view.TaskSourceClean {
			p, err := a.CleanSourceLibrary(ctx, true)
			if err != nil {
				return "", err
			}
			return view.Tf("Removed %d folders (%s)", p.Folders, view.SizeText(p.Bytes)), nil
		}
		err := a.DecompileActive(ctx, func(done, total int, file string) {
			s.tasks.Update(id, func(t *app.Task) {
				t.Done, t.Total, t.Phase = done, total, file
				if total > 0 {
					t.Frac = float64(done) / float64(total)
				}
			})
		})
		return view.T("The current list's mods are in the source library"), err
	case view.TaskVacuum:
		defer s.free.soon()
		if len(argv) != 2 {
			return executeSettingTask(a, argv)
		}
		before, after, err := a.DBVacuum()
		if err != nil {
			return "", err
		}
		return view.Tf("Database compacted · %s freed · now %s", view.SizeText(max(0, before-after)), view.SizeText(after)), nil
	case view.TaskSourceCheck:
		if argv[1] == app.LibPage && a.Store.Meta("account:loverslab:enabled") == "true" {
			release, err := s.beginAccount()
			if err != nil {
				return "", err
			}
			defer release()
			unlock := accounts.Lock(a.AccountsDir())
			defer unlock()
			ll, err := s.loversLab(a)
			if err != nil {
				return "", err
			}
			return view.SourceCheckResult(a, argv[1], func(page string) (*subscribe.PageInfo, error) {
				if subscribe.LoversLabPage(page) {
					return ll.PageInfo(context.Background(), page)
				}
				return subscribe.ReadPage(context.Background(), a.OperationClient("page"), page)
			})
		}
		out, err := view.SourceCheckResult(a, argv[1])
		if err == nil {
			s.afterSourceCheck(a, argv[1])
		}
		return out, err
	case view.TaskWorkshopUpdate:
		return view.T("Steam will download this Workshop update"), a.UpdateWorkshopClients(argv[1:], false)
	case view.TaskSubscribe, view.TaskSubscriptionFrom:
		return s.runSubscriptionTask(a, id, kind, argv)
	case view.TaskSelfCheck:
		return s.runSelfCheck(a)
	case view.TaskSelfUpdate:
		return s.runSelfUpdate(a, id, argv)
	case view.TaskAgentInstall:
		if !buildinfo.AgentOn() { // a build without Archo Agent (15 §7) installs none
			return "", errors.New("not a settings command: agent install")
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s.tasks.SetStop(id, func() error { cancel(); return nil })
		before := a.AgentStatus()
		m, err := a.InstallAgent(ctx, "", func(phase string, frac float64) {
			s.tasks.Update(id, func(t *app.Task) {
				t.Phase = map[string]string{"check": view.T("Checking…"), "download": view.T("Downloading…"), "verify": view.T("Checking…"), "extract": view.T("Installing…"), "done": view.T("Done")}[phase]
				t.Frac = min(0.99, frac*0.8)
				if phase == "extract" {
					t.Frac = 0.85
				}
			})
		})
		if err != nil {
			return "", err
		}
		if before.Installed && before.Manifest.Version == m.Version {
			return view.Tf("Archo Agent %s is up to date", m.Version), nil
		}
		return view.Tf("Archo Agent %s installed", m.Version), nil
	case view.TaskImageText, view.TaskSteamCMD, view.TaskTodds:
		return s.downloadTool(a, kind, argv, progress)
	case view.TaskData:
		// Keep optional datasets and flags under the command parser's validation.
		if len(argv) != 2 {
			return executeSettingTask(a, argv)
		}
		res, err := a.UpdateDataProgress(nil, false, func(key string, done int) {
			s.tasks.Update(id, func(t *app.Task) { t.Total, t.Done, t.Phase = len(app.Datasets), done, datasetName(key) })
		})
		var parts, failed []string
		for _, u := range res {
			if u.Err != nil {
				failed = append(failed, datasetName(u.Dataset.Key)+": "+u.Err.Error())
			} else {
				parts = append(parts, view.Tf("%s: %d entries", view.T(u.Dataset.Name), u.Info.Entries))
			}
		}
		if err != nil {
			// Nothing was replaced (08 §2.3 D2): never show the downloaded counts as if stored.
			// The line says that in the player's language; the details keep the raw errors.
			raw := strings.Join(failed, "  ")
			if raw == "" {
				raw = app.ErrorDetail(err)
			}
			if raw == "" {
				return "", err
			}
			return "", &app.DetailError{Short: view.T(err.Error()), Raw: errors.New(raw)}
		}
		if app.DataUnchanged(res) {
			return view.T("Community data is up to date"), nil
		}
		return view.T("Community data updated") + "  " + strings.Join(parts, "  "), nil
	default:
		return executeSettingTask(a, argv)
	}
}

func executeSettingTask(a *app.App, argv []string) (string, error) {
	text, code := cmds.Execute(a, argv)
	text = strings.TrimSpace(text)
	if code != cmds.ExitOK {
		return "", errors.New(text)
	}
	line, _, _ := strings.Cut(text, "\n")
	return line, nil
}

// afterSourceCheck reads, in the background after an update check of kind, what the check
// made worth reading: a Git check's waiting updates' notes (16 §2.9), a Workshop or SteamCMD
// check's counts of copies behind (GitHub #80).
func (s *API) afterSourceCheck(a *app.App, kind string) {
	switch kind {
	case app.LibGit:
		if n, _ := a.PendingSubscriptionUpdates(); n > 0 {
			go s.prefetchNotes()
		}
	case app.LibWorkshop, app.LibSteamCMD:
		go s.prefetchBehind()
	}
}

// runDriveMove moves RimArcho's linked folders to the game's drive (view.TaskDriveMove): the
// size first, then each folder with how many bytes of all are copied; a stop takes effect
// between folders, and Resume moves the rest.
func (s *API) runDriveMove(a *app.App, id string, argv []string) (string, error) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.tasks.SetStop(id, func() error { cancel(); return nil })
	to := "" // --to <folder>: where the player chose
	if len(argv) > 3 && argv[2] == "--to" {
		to = argv[3]
	}
	moved, err := a.MoveToGameDrive(ctx, to, func(p app.DriveMoveProgress) {
		s.tasks.Update(id, func(t *app.Task) {
			t.Done, t.Total = p.I, p.N
			if p.Total == 0 {
				t.Phase = view.T("Measuring…")
				return
			}
			t.Phase = view.Tf("%s: %s of %s", view.DriveFolderName(p.Folder), view.SizeText(p.Done), view.SizeText(p.Total))
			t.Frac = min(0.99, float64(p.Done)/float64(max(1, p.Total)))
		})
	})
	if err != nil {
		if moved != nil && len(moved.Folders) > 0 {
			return "", fmt.Errorf("%s; %w", view.DriveMovedText(moved), err)
		}
		return "", err
	}
	return view.DriveMovedText(moved), nil
}

// datasetName is a community dataset in the player's words.
func datasetName(key string) string {
	for _, d := range app.Datasets {
		if d.Key == key {
			return view.T(d.Name)
		}
	}
	return key
}
