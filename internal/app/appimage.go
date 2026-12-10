package app

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// The Linux AppImage (17 §5): RimArcho-<version>-x86_64.AppImage holds rimarcho with GTK
// and WebKitGTK. Its runtime mounts the file read-only, names the mount $APPDIR and the
// file $APPIMAGE, and runs the program from $APPDIR/usr/bin. The mount changes on every
// start, so whatever must outlive this run names the .AppImage file, never the mount.

// AppImageFile is the .AppImage file this program runs from, or "" when it does not run
// from one.
func AppImageFile() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return appImageOf(runtime.GOOS, exe, os.Getenv)
}

// appImageOf is AppImageFile for a platform, program path and environment: $APPIMAGE when
// the program lies inside $APPDIR (a program started from an AppImage's child inherits
// both, so the path decides).
func appImageOf(goos, exe string, getenv func(string) string) string {
	file, dir := getenv("APPIMAGE"), getenv("APPDIR")
	if goos != "linux" || !path.IsAbs(file) || !path.IsAbs(dir) || !strings.HasPrefix(path.Clean(exe), path.Clean(dir)+"/") {
		return ""
	}
	return file
}

// archoCommand is the program agents and MCP clients start for `archo mcp` (14 §4, 15 §7.2):
// archo beside this program, or the .AppImage file, whose program serves the same commands.
func (a *App) archoCommand() (string, error) {
	if f := a.appImage(); f != "" {
		return f, nil
	}
	dir, err := a.SelfProgramDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, archoExe()), nil
}

// appImage is AppImageFile, or the test's App.AppImage.
func (a *App) appImage() string {
	if a.AppImage != "" {
		return a.AppImage
	}
	return AppImageFile()
}
