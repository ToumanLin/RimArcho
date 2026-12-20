package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// SteamPrompt is transient. Cancel stops just this helper, including while
// Steam Guard is waiting for a scan. Never log or cache the account or image.
type SteamPrompt struct {
	Stage, Purpose, Account, Image string
	Setup, CanRemember             bool
	Cancel                         context.CancelFunc `json:"-"`
}

type playerLoginKey struct{}

type playerLogin struct {
	path   string
	prompt func(context.Context, SteamPrompt) string
}

// Keep stdout draining while the player decides. On account-error or EOF
// the reader cancels just the prompt and joins it before closing stdin.
func (l playerLogin) approve(ctx context.Context, cancel context.CancelFunc, input io.Writer, line []byte) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if !l.handle(ctx, cancel, input, line) && ctx.Err() == nil {
			cancel()
		}
	}()
	return done
}

// Only approval has a wire reply. QR updates are synchronous notifications;
// the GUI can cancel later without holding up the helper's output stream.
func (l playerLogin) handle(ctx context.Context, cancel context.CancelFunc, input io.Writer, line []byte) bool {
	p := SteamPrompt{Cancel: cancel}
	if json.Unmarshal(line, &p) != nil || ctx.Err() != nil {
		return false
	}
	reply := l.prompt(ctx, p)
	if p.Stage != "approval" {
		return reply == "ok" && ctx.Err() == nil
	}
	switch reply {
	case "once", "remember", "saved", "forget", "cancel":
	default:
		reply = "cancel"
	}
	if ctx.Err() != nil {
		return false
	}
	_, err := io.WriteString(input, reply+"\n")
	return err == nil
}

func (a *App) workshopLoginPath() string {
	return filepath.Join(a.AccountsDir(), "rsc-login-v1.dpapi")
}

func (a *App) playerContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, playerLoginKey{}, playerLogin{path: a.workshopLoginPath(), prompt: a.SteamPrompt})
}

// WorkshopLoginSaved reports file presence, not validity. Only the helper decrypts it.
func (a *App) WorkshopLoginSaved() bool {
	info, err := os.Lstat(a.workshopLoginPath())
	return err == nil && info.Mode().IsRegular()
}

// SaveWorkshopLogin requests a separate, explicitly approved QR sign-in.
func (a *App) SaveWorkshopLogin() error {
	ctx := a.playerContext(context.Background())
	if err := a.ConnectorIssue(); err != nil {
		return err
	}
	exe, err := a.connectorExe(ctx)
	if err != nil {
		return errors.New("Steam Connector is unavailable")
	}
	logged := false
	err = connectorRequest(ctx, exe, filepath.Dir(exe), nil, "account-login", 0, func(e connectorEvent) {
		if e.Stage == "login" {
			logged = true
		}
	})
	var failure *accountFailure
	if errors.As(err, &failure) {
		return failure
	}
	if err != nil || !logged || !a.WorkshopLoginSaved() {
		return errors.New("Steam Connector login was not saved")
	}
	return nil
}

// ForgetWorkshopLogin works offline even after the helper has been removed.
func (a *App) ForgetWorkshopLogin() error {
	path := a.workshopLoginPath()
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	// Match PlayerStore's exclusive handle. Keep it outside the directory
	// cleared by website sign-out; never unlink a shared lock file.
	unlock, ok := lockUpdate(filepath.Dir(path) + ".rsc-login.lock")
	if !ok {
		return errors.New("could not forget the Steam Connector login")
	}
	defer unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not forget the Steam Connector login")
	}
	return nil
}
