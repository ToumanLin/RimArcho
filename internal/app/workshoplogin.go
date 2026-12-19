package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

type playerLoginKey struct{}

func (a *App) workshopLoginPath() string {
	return filepath.Join(a.AccountsDir(), "rsc-login-v1.dpapi")
}

func (a *App) playerContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, playerLoginKey{}, a.workshopLoginPath())
}

// WorkshopLoginSaved reports file presence, not validity. Only the helper decrypts it.
func (a *App) WorkshopLoginSaved() bool {
	info, err := os.Lstat(a.workshopLoginPath())
	return err == nil && info.Mode().IsRegular()
}

// SaveWorkshopLogin requests a separate, explicitly approved QR sign-in.
func (a *App) SaveWorkshopLogin() error {
	ctx := a.playerContext(context.Background())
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
	if err := os.Remove(a.workshopLoginPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not forget the Steam Connector login")
	}
	return nil
}
