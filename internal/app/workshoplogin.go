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

// ForgetWorkshopLogin works offline even after the helper has been removed.
func (a *App) ForgetWorkshopLogin() error {
	if err := os.Remove(a.workshopLoginPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("could not forget the Steam Connector login")
	}
	return nil
}
