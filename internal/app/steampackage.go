package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

const (
	clientPackage    = "3864250492"
	connectorPackage = "3864250545"
)

// A private launcher and install root keep even SteamCMD's own Workshop
// metadata outside the player's Steam and SteamCMD libraries (17 §5).
type packageSource struct {
	launcher string
	run      func(context.Context, string, string) error
}

func (a *App) steamPackages() packageSource {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || a.Store == nil || a.Store.Meta("cfg:updates.source") == "github" || a.connectorProxyIssue() != nil {
		return packageSource{}
	}
	return packageSource{a.SteamCMDPath(), runPackage}
}

func runPackage(ctx context.Context, dir, id string) error {
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "steamcmd.exe"), "+force_install_dir", filepath.Join(dir, "out"), "+login", "anonymous", "+workshop_download_item", "294100", id, "+quit")
	cmd.Dir = dir
	hideWindow(cmd)
	return cmd.Run()
}

func (s packageSource) fetch(ctx context.Context, parent, id, name string, accept func(string) error) error {
	if s.launcher == "" || (id != clientPackage && id != connectorPackage) || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return errors.New("Steam package unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp(parent, ".delivery-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	info, err := os.Lstat(s.launcher)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("SteamCMD unavailable")
	}
	if err = copyFile(s.launcher, filepath.Join(dir, "steamcmd.exe"), info); err != nil {
		return err
	}
	if err = s.run(ctx, dir, id); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	path := filepath.Join(dir, "out", "steamapps", "workshop", "content", "294100", id, name)
	f, err := os.Lstat(path)
	if err != nil || !f.Mode().IsRegular() {
		return errors.New("missing Steam package")
	}
	return accept(path)
}

func (j *connectorJob) steamComponent() error {
	return j.steam.fetch(j.ctx, filepath.Dir(j.name), connectorPackage, workshopAsset, func(path string) error {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return j.stageReader(f)
	})
}

func (s packageSource) archive(ctx context.Context, dir, version string, sum []byte, size int64) (string, error) {
	name := selfupdate.ZipName(version, "windows", "amd64")
	if _, err := selfupdate.ParseSum(sum, name); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)
	err := s.fetch(ctx, dir, clientPackage, name, func(path string) error {
		if err := selfupdate.VerifyLocal(ctx, path, name, sum, size); err != nil {
			return err
		}
		return os.Rename(path, dst)
	})
	if err != nil {
		return "", err
	}
	return dst, nil
}
