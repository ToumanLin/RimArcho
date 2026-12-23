//go:build windows || cgo

package gui

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// Account operations own their session while doing I/O. Contending requests get
// an explicit busy error instead of waiting behind a download or login window.
func (s *API) beginAccount() (func(), error) {
	s.accountMu.Lock()
	defer s.accountMu.Unlock()
	if s.accountClosed {
		return nil, errors.New("account operations are closed")
	}
	if s.accountActive {
		return nil, errors.New(view.T("An account operation is running. Try again when it finishes."))
	}
	s.accountActive = true
	return func() {
		s.accountMu.Lock()
		s.accountActive = false
		var files map[string]loverDownload
		if s.accountClosed {
			files, s.llFiles, s.ll = s.llFiles, nil, nil
		}
		s.accountMu.Unlock()
		for _, file := range files {
			_ = os.Remove(file.path)
		}
	}, nil
}

// AccountAction is deliberately absent from cmds, MCP and agent tool registries.
func (s *API) AccountAction(service, action string) ([]string, error) {
	allowed := map[string]map[string]bool{"connector": {"login": true, "forget": true}, "steamcmd": {"login": true, "verify": true, "logout": true, "local-forget": true, "anonymous": true}, "loverslab": {"enable": true, "login": true, "verify": true, "forget": true}}
	if !allowed[service][action] {
		return nil, errors.New(view.T("Unknown account action"))
	}
	release, err := s.beginAccount()
	if err != nil {
		return nil, err
	}
	defer release()
	err = s.playerJob(view.TaskAccount, service, func() error { return s.accountAction(service, action) })
	if err != nil {
		return nil, errors.New(view.Text(err.Error()))
	}
	return []string{view.T("Account action completed")}, nil
}

// Player jobs retain only a service and a coarse outcome. They cannot be replayed
// from the task page; credentials and ephemeral selections never enter tasks.json.
func (s *API) playerJob(kind, service string, run func() error) error {
	return s.accountJob(kind, service, nil, func(string) error { return run() })
}
func (s *API) accountJob(kind, service string, staged *string, run func(string) error) error {
	done := make(chan error, 1)
	s.tasks.EnqueueSelf(app.Task{Kind: kind, Obj: service}, func(task string) (result string, err error) {
		defer func() {
			if recover() != nil {
				err = errors.New("Account action interrupted. Try again.")
			}
			done <- err
		}()
		err = run(task)
		if err != nil {
			return "", err
		}
		if staged != nil && *staged != "" {
			return view.T("Subscription installed"), nil
		}
		return "player action completed", nil
	})
	return <-done
}

func (s *API) accountAction(service, action string) error {
	a, err := s.detachedReader()
	if err != nil {
		return err
	}
	defer a.Close()
	defer func() {
		if err == nil && service == "loverslab" && (action == "login" || action == "verify" || action == "forget") {
			status := a.AutomaticStatus("session")
			status.Pending = 0
			status.State = "available"
			if action == "forget" {
				status.State = "not connected"
			}
			b, _ := json.Marshal(status)
			_ = a.Store.SetMeta("automatic:session", string(b))
		}
	}()
	if service == "connector" && action == "forget" {
		err = a.ForgetWorkshopLogin()
	} else if service == "connector" && action == "login" {
		err = a.SaveWorkshopLogin()
	} else if service == "steamcmd" {
		err = a.SteamAccountAction(action)
	} else if service == "loverslab" {
		unlock := accounts.Lock(a.AccountsDir())
		defer unlock()
		if action == "enable" {
			err = a.Store.SetMeta("account:loverslab:enabled", "true")
		} else if action == "forget" {
			s.ll = nil
			for _, p := range s.llFiles {
				_ = os.Remove(p.path)
			}
			s.llFiles = nil
			err = accounts.Forget(a.AccountsDir())
			if err == nil {
				err = a.Store.SetMeta("account:loverslab:enabled", "")
			}
		} else if action == "login" {
			if err = a.Store.SetMeta("account:loverslab:enabled", "true"); err == nil {
				err = a.Store.SetMeta("account:loverslab:consent", "true")
			}
			if err == nil {
				s.ll = nil
				err = accounts.Login(a.AccountsDir(), view.T("LoversLab: close this window after login to save the session"))
				if err == nil {
					ll, e := s.loversLab(a)
					if e != nil {
						err = e
					} else {
						err = verifyAfterLogin(ll.Verify, 30*time.Second)
					}
				}
			}
		} else if a.Store.Meta("account:loverslab:enabled") != "true" {
			err = accounts.ErrSession
		} else if action == "verify" {
			var ll *subscribe.LoversLab
			ll, err = s.loversLab(a)
			if err == nil {
				err = ll.Verify(context.Background())
			}
		} else {
			err = errors.New("Unknown account action")

		}
	} else {
		err = errors.New("Unknown account service")
	}
	return err
}

func (s *API) loversLab(a *app.App) (*subscribe.LoversLab, error) {
	if a.Store.Meta("account:loverslab:enabled") != "true" {
		return nil, accounts.ErrSession
	}
	if s.ll == nil {
		session, err := accounts.Open(a.AccountsDir())
		if err != nil {
			return nil, err
		}
		// The session outlives the detached reader used for this action.
		s.mu.Lock()
		client := s.a.OperationClient("page")
		s.mu.Unlock()
		s.ll = subscribe.NewLoversLab(session, client.Transport)
	}
	return s.ll, nil
}

// LoverFiles and LoverFollow accept only canonical file pages and opaque selections.
// No method accepts credentials, arbitrary headers, cookies or an HTTP method/body.
//
// Reading the files has a time limit (loverFilesTimeout): a site that never answers left
// "Reading the files…" on screen with nothing to do (player report 2026-12-16). A step that
// took a while (the data reader, the account lock, the site) is written to the log, so a
// slow read says where it waited.
func (s *API) LoverFiles(page string) (*LoverPage, error) {
	p, err := s.loverFiles(page)
	if p == nil {
		return nil, err
	}
	return &LoverPage{FilePage: p, Browser: runtime.GOOS == "windows" && subscribe.LoversLabPage(page), Preview: pagePreview(p.Text, p.Image)}, err
}

// LoverPage is a file page's files with the preview of its About This File, read from the
// same signed-in body (the card shows it when the public page could not be read).
type LoverPage struct {
	*subscribe.FilePage
	Browser bool         `json:"browser,omitempty"`
	Preview *PagePreview `json:"preview,omitempty"`
}

func (s *API) loverFiles(page string) (*subscribe.FilePage, error) {
	release, err := s.beginAccount()
	if err != nil {
		return nil, err
	}
	defer release()
	slow := slowSteps("LoversLab files")
	a, err := s.detachedReader()
	slow("the data reader")
	if err != nil {
		return nil, err
	}
	defer a.Close()
	unlock := accounts.Lock(a.AccountsDir())
	slow("the account lock")
	defer unlock()
	ll, err := s.loversLab(a)
	if err != nil {
		return &subscribe.FilePage{Reason: view.Text(err.Error())}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), loverFilesTimeout)
	defer cancel()
	p, err := ll.Files(ctx, page)
	slow("the site")
	if ctx.Err() != nil {
		return &subscribe.FilePage{Reason: view.Tf("LoversLab did not answer in %d seconds. Try again, or open the page.", int(loverFilesTimeout/time.Second))}, nil
	}
	if err != nil {
		return &subscribe.FilePage{Reason: view.Text(err.Error())}, nil
	}
	return p, nil
}

// loverFilesTimeout bounds reading a LoversLab page's files; the site can take 20 s and
// more right after a sign-in (subscribe.Unanswered).
var loverFilesTimeout = 60 * time.Second

// slowSteps returns a step timer for what: each call logs the step just finished when it
// took more than two seconds.
func slowSteps(what string) func(step string) {
	at := time.Now()
	return func(step string) {
		if d := time.Since(at); d > 2*time.Second {
			log.Printf("%s: %s took %s", what, step, d.Round(100*time.Millisecond))
		}
		at = time.Now()
	}
}

type LoverResult struct {
	Task      string              `json:"task,omitempty"`
	Page      *subscribe.FilePage `json:"page,omitempty"`
	Installed bool                `json:"installed,omitempty"`
}

type loverDownload struct{ page, path string }

func (s *API) LoverFollow(page, id string, agreed bool, ref string) (*LoverResult, error) {
	release, err := s.beginAccount()
	if err != nil {
		return nil, err
	}
	defer release()
	a, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	unlock := accounts.Lock(a.AccountsDir())
	defer unlock()
	ll, err := s.loversLab(a)
	if err != nil {
		return &LoverResult{Page: &subscribe.FilePage{Reason: view.Text(err.Error())}}, nil
	}
	var p *subscribe.FilePage
	var path, taskID string
	err = s.accountJob(view.TaskSiteDownload, "LoversLab", &path, func(task string) error {
		taskID = task
		browser := id == "webview2"
		source := "LoversLab"
		if browser {
			source = "WebView2"
		} else if ll.IsGitGudSelection(page, id) {
			source = "GitGud"
		}
		progress := s.fileProgress(task, source)
		if browser {
			if !subscribe.LoversLabPage(page) || agreed {
				return accounts.ErrSession
			}
			var e error
			path, e = s.browserFile(a, page, progress)
			var hosted *accounts.HostedFile
			if errors.As(e, &hosted) {
				p = ll.OfferGitGud(page, hosted.URL)
				if p != nil {
					return nil
				}
			}
			if e != nil {
				return e
			}
		} else {
			ctx := netcfg.WithProgress(context.Background(), progress)
			var e error
			p, path, e = ll.Follow(ctx, page, id, agreed, filepath.Join(a.AccountsDir(), "downloads"))
			if e != nil {
				return e
			}
		}
		if path == "" {
			return nil
		}
		defer os.Remove(path)
		return s.installSiteZIP(a, task, page, path, ref)
	})
	if err != nil {
		return &LoverResult{Page: &subscribe.FilePage{Reason: view.Text(err.Error())}}, nil
	}
	if path != "" {
		s.mu.Lock()
		s.board, s.needs, s.lib = nil, nil, nil
		s.mu.Unlock()
		return &LoverResult{Installed: true, Task: taskID}, nil
	}
	return &LoverResult{Page: p}, nil
}

func (s *API) LoverInstall(page, id, ref string) (string, error) {
	release, err := s.beginAccount()
	if err != nil {
		return "", err
	}
	defer release()
	a, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	defer a.Close()
	unlock := accounts.Lock(a.AccountsDir())
	defer unlock()
	file := s.llFiles[id]
	path := file.path
	if path == "" || file.page != page {
		return "", errors.New(view.T("Download selection expired. Read the page again."))
	}
	delete(s.llFiles, id)
	defer os.Remove(path)
	if err = s.playerJob(view.TaskSiteDownload, "LoversLab", func() error { _, e := a.InstallLoversLabFile(page, path, ref, false); return e }); err != nil {
		return "", err
	}
	s.mu.Lock()
	s.board, s.needs, s.lib = nil, nil, nil
	s.mu.Unlock()
	return view.T("Subscription installed"), nil
}

func (s *API) LoverInstallPreview(page, id, ref string) (*view.Preview, error) {
	release, err := s.beginAccount()
	if err != nil {
		return nil, err
	}
	defer release()
	a, err := s.detachedReader()
	if err != nil {
		return nil, err
	}
	defer a.Close()
	file := s.llFiles[id]
	path := file.path
	if path == "" || file.page != page {
		return nil, errors.New(view.T("Download selection expired. Read the page again."))
	}
	op, err := a.InstallLoversLabFile(page, path, ref, true)
	if err != nil {
		return nil, err
	}
	p := &view.Preview{Title: view.T("Install subscription"), Apply: true, Lines: []string{view.T("Installs the download in the subscriptions folder, replacing this subscription on update.")}}
	for _, it := range op.Items {
		p.Lines = append(p.Lines, it.Folder)
	}
	return p, nil
}

func (s *API) SubscriptionFilePage(ref string) (string, error) {
	a, err := s.detachedReader()
	if err != nil {
		return "", err
	}
	defer a.Close()
	ss, err := a.Subscriptions()
	if err != nil {
		return "", err
	}
	for _, sub := range ss {
		if sub.Ref == ref && sub.Record.Kind == "page" && subscribe.LoversLabPage(sub.Record.URL) {
			return sub.Record.URL, nil
		}
	}
	return "", nil
}

// AccountStatus is the only state intended for automation. It reads no secret files.
func (s *API) AccountStatus() map[string]string {
	return map[string]string{"steamcmd": "player login required", "loverslab": "player login required"}
}

// SteamLogin keeps the account input ephemeral: task records contain only SteamCMD.
func (s *API) SteamLogin(name string) ([]string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.EqualFold(name, "anonymous") {
		return nil, errors.New(view.T("Enter a Steam account name first"))
	}
	release, err := s.beginAccount()
	if err != nil {
		return nil, err
	}
	defer release()
	err = s.playerJob(view.TaskAccount, "steamcmd", func() error {
		a, e := s.detachedReader()
		if e != nil {
			return e
		}
		defer a.Close()
		if _, e = a.SteamCMDAccount(name); e != nil {
			return e
		}
		saved := a.Store.Meta("cfg:steamcmd.account")
		if e = a.Store.SetMeta("cfg:steamcmd.account", name); e != nil {
			return e
		}
		// SteamAccountAction signs in the saved account; one whose window did not sign in is
		// not saved in place of the one before it (11 §3)
		if e = a.SteamAccountAction("login"); e != nil && !app.SteamWindowSignedIn(e) && !a.SteamAccountStatus().LoggedIn {
			_ = a.Store.SetMeta("cfg:steamcmd.account", saved)
		}
		return e
	})
	if err != nil {
		return nil, errors.New(view.Humanize(nil, err.Error()))
	}
	return []string{view.T("Account action completed")}, nil
}

// SteamSignOutNote is the warning before SteamCMD signs in as name, empty when it does not
// sign the Steam client out: the client is signed in with that same account, and Steam keeps
// one session per account (app.SteamCMDSignsOutSteam, 11 §3).
func (s *API) SteamSignOutNote(name string) string {
	name = strings.TrimSpace(name)
	s.mu.Lock()
	a := s.a
	s.mu.Unlock()
	if !a.SteamCMDSignsOutSteam(name) {
		return ""
	}
	return view.Tf(app.SteamSignOutNote, name)
}

// verifyAfterLogin checks the session the login window saved. LoversLab can take 20 s and
// more to answer right after a sign-in (player report 2026-12-15: the 10 s check failed a
// sign-in that had worked, and the next login window opened already signed in), so a check
// the site did not answer is asked again, three times in all, each with wait to answer.
// Only an answer decides; a refusal (login required, verification) is final at once.
func verifyAfterLogin(verify func(context.Context) error, wait time.Duration) error {
	var err error
	for range 3 {
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		err = verify(ctx)
		cancel()
		if !subscribe.Unanswered(err) {
			return err
		}
	}
	return err
}
