package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 17 §5: the AppDir carries the desktop entry (class rimarcho, as the window sets it), the
// icon, the install-kind marker "appimage" beside rimarcho (an AppImage updates by replacing
// the file), and an executable AppRun that starts the window from $APPDIR/usr and a command
// where the player is.
func TestAppDirFiles(t *testing.T) {
	dir := t.TempDir()
	appdir, apprun := filepath.Join(dir, "AppDir"), filepath.Join(dir, "AppRun")
	if err := run("1.2.0", appdir, apprun); err != nil {
		t.Fatal(err)
	}
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	desktop := read(filepath.Join(appdir, "usr", "share", "applications", "rimarcho.desktop"))
	for _, want := range []string{"Exec=rimarcho\n", "Icon=rimarcho\n", "StartupWMClass=rimarcho\n", "X-AppImage-Version=1.2.0\n"} {
		if !strings.Contains(desktop, want) {
			t.Errorf("desktop entry lacks %q:\n%s", want, desktop)
		}
	}
	if png := read(filepath.Join(appdir, "usr", "share", "icons", "hicolor", "256x256", "apps", "rimarcho.png")); !strings.HasPrefix(png, "\x89PNG") {
		t.Error("icon is not a PNG")
	}
	if kind := read(filepath.Join(appdir, "usr", "bin", app.InstallKindFile)); kind != "appimage\n" {
		t.Errorf("install kind %q", kind)
	}
	script := read(apprun)
	for _, want := range []string{"#!/bin/sh\n", `cd "$APPDIR/usr"`, `exec "$APPDIR/usr/bin/rimarcho" "$@"`} {
		if !strings.Contains(script, want) {
			t.Errorf("AppRun lacks %q", want)
		}
	}
	if fi, err := os.Stat(apprun); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o755 {
		t.Errorf("AppRun mode: %v %v", fi, err)
	}
	if err := run("1.2", appdir, apprun); err == nil {
		t.Error("a bad version was accepted")
	}
}

// The patched helper folder replaces the compiled-in one byte for byte (same length), and is
// the same folder seen from $APPDIR/usr, where AppRun starts the window.
func TestPatchedWebKitDir(t *testing.T) {
	if len(PatchedDir) != len(WebKitDir) {
		t.Fatalf("%q and %q differ in length", PatchedDir, WebKitDir)
	}
	if filepath.ToSlash(filepath.Join("/AppDir/usr", PatchedDir)) != "/AppDir"+WebKitDir {
		t.Fatalf("%s from $APPDIR/usr is not $APPDIR%s", PatchedDir, WebKitDir)
	}
}
