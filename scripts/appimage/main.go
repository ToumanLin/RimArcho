// Command appimage writes what makes a folder RimArcho's AppDir besides the programs and
// libraries (17 §5): the desktop entry and icon linuxdeploy takes, the install-kind marker
// beside rimarcho, and the AppRun that starts it. scripts/release-appimage.sh runs it.
//
//	go run ./scripts/appimage -version 1.2.0 -appdir AppDir -apprun work/AppRun
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/icon"
)

var versionRe = regexp.MustCompile(`^(dev|\d+\.\d+\.\d+([-+][0-9A-Za-z.-]+)?)$`)

// WebKitDir is WebKitGTK 4.1's helper folder on Ubuntu x86_64, compiled into libwebkit2gtk
// as an absolute path; release-appimage.sh copies the helpers to the same path inside the
// AppDir and rewrites the path in the library to PatchedDir, the same length, relative.
const (
	WebKitDir  = "/usr/lib/x86_64-linux-gnu/webkit2gtk-4.1"
	PatchedDir = "././/lib/x86_64-linux-gnu/webkit2gtk-4.1"
)

// desktopEntry is rimarcho.desktop; StartupWMClass matches the window's class
// (gui.platformApp's ProgramName).
func desktopEntry(version string) string {
	return `[Desktop Entry]
Type=Application
Name=RimArcho
GenericName=RimWorld Mod manager
Comment=RimWorld launcher and Mod manager
Exec=rimarcho
Icon=rimarcho
Terminal=false
Categories=Game;
Keywords=RimWorld;Mod;Mods;
StartupWMClass=rimarcho
X-AppImage-Version=` + version + "\n"
}

// appRun is the AppImage's entry, run by linuxdeploy's AppRun after the GTK plugin's hook
// has pointed GTK at the bundled modules, schemas and loaders.
//
//   - Input methods: the bundle's GTK modules for ibus, fcitx 5 and fcitx 4 (installed where
//     the AppImage is built) talk to the system's daemon over D-Bus; the system's own modules
//     need its newer GLib and do not load.
//   - GIO loads the bundle's modules (TLS), not the system's, built for its newer GLib.
//   - The hook sets GDK_BACKEND=x11 (XWayland on a Wayland desktop; GTK once crashed there);
//     RIMARCHO_GDK_BACKEND overrides it.
//   - The window starts from $APPDIR/usr: WebKitGTK starts WebKitWebProcess and
//     WebKitNetworkProcess from PatchedDir, which is relative to the working folder. A command
//     (any argument but gui) keeps the player's folder, so relative paths mean what they say.
func appRun() string {
	return `#!/bin/sh
# RimArcho's AppImage entry (scripts/appimage, 17 §5).
here=$(dirname "$(readlink -f "$0")")
APPDIR=${APPDIR:-$here}
export APPDIR
GIO_MODULE_DIR=$APPDIR/usr/lib/gio/modules
export GIO_MODULE_DIR
if [ -n "${RIMARCHO_GDK_BACKEND+x}" ]; then
	GDK_BACKEND=$RIMARCHO_GDK_BACKEND
	export GDK_BACKEND
fi
if [ $# -eq 0 ] || { [ $# -eq 1 ] && [ "$1" = gui ]; }; then
	cd "$APPDIR/usr" || exit 1
fi
exec "$APPDIR/usr/bin/rimarcho" "$@"
`
}

func write(path, text string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(text), mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

func run(version, appdir, apprun string) error {
	if !versionRe.MatchString(version) {
		return fmt.Errorf("version %q must look like 1.2.3, 1.2.3-rc1 or dev", version)
	}
	files := []struct {
		path, text string
		mode       os.FileMode
	}{
		{filepath.Join(appdir, "usr", "share", "applications", "rimarcho.desktop"), desktopEntry(version), 0o644},
		{filepath.Join(appdir, "usr", "share", "icons", "hicolor", "256x256", "apps", "rimarcho.png"), string(icon.PNG(256)), 0o644},
		// SelfUpdateInstructions reads it beside the program: replace the .AppImage file.
		{filepath.Join(appdir, "usr", "bin", app.InstallKindFile), "appimage\n", 0o644},
		{apprun, appRun(), 0o755},
	}
	for _, f := range files {
		if err := write(f.path, f.text, f.mode); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	version := flag.String("version", "", "release version, or dev")
	appdir := flag.String("appdir", "", "the AppDir")
	apprun := flag.String("apprun", "", "where to write AppRun (linuxdeploy --custom-apprun)")
	flag.Parse()
	if *appdir == "" || *apprun == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*version, *appdir, *apprun); err != nil {
		fmt.Fprintln(os.Stderr, "appimage:", err)
		os.Exit(1)
	}
}
