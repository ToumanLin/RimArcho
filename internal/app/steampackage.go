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
	"github.com/ToumanLin/RimArcho/internal/steamboot"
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
	native   func(context.Context, uint64, string, string) error
}

func (a *App) steamPackages() packageSource {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" || a.Store == nil || a.Store.Meta("cfg:updates.source") == "github" || a.connectorProxyIssue() != nil {
		return packageSource{}
	}
	return packageSource{launcher: a.SteamCMDPath(), run: runPackage, native: steamboot.Fetch}
}

func runPackage(ctx context.Context, dir, id string) error {
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "steamcmd.exe"), "+force_install_dir", filepath.Join(dir, "out"), "+login", "anonymous", "+workshop_download_item", "294100", id, "+quit")
	cmd.Dir = dir
	hideWindow(cmd)
	return cmd.Run()
}

func (s packageSource) fetch(ctx context.Context, parent, id, name, digest string, accept func(string) error) error {
	if (s.native == nil && s.launcher == "") || (id != clientPackage && id != connectorPackage) || !filepath.IsLocal(name) || filepath.Base(name) != name {
		return errors.New("Steam package unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	dir, err := os.MkdirTemp(parent, ".delivery-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if s.native != nil {
		item := uint64(steamboot.RSC)
		if id == clientPackage {
			item = steamboot.Client
		}
		target := filepath.Join(dir, name)
		err = s.native(ctx, item, target, digest)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			return accept(target)
		}
		if s.launcher == "" {
			return err
		}
	}
	info, err := os.Lstat(s.launcher)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("SteamCMD unavailable")
	}
	if err = copyFile(s.launcher, filepath.Join(dir, "steamcmd.exe"), info); err != nil {
		return err
	}
	end := deliveryStep(ctx, "steamcmd")
	err = s.run(ctx, dir, id)
	end(err)
	if err != nil {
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
	return j.steam.fetch(j.ctx, filepath.Dir(j.name), connectorPackage, workshopAsset, j.digest, func(path string) error {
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
	digest, err := selfupdate.ParseSum(sum, name)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)
	err = s.fetch(ctx, dir, clientPackage, name, digest, func(path string) error {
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
