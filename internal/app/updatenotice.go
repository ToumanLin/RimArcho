package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// InstallKindFile is installed beside the resolved executable by Linux packages.
// Its UTF-8 content is one of deb, rpm, aur, appimage (the AppImage puts it beside rimarcho
// in its read-only mount) or nix (flake.nix), followed by an optional newline.
// Missing, unreadable or unknown markers identify a tarball install (17 §5.1).
const InstallKindFile = "archo-install-kind"

// SelfUpdateSupported reports whether RimArcho on this platform can replace its own
// program files: Windows, Linux and macOS (RimArcho.app). An installation may still
// refuse (SelfUpdateInstructions).
func SelfUpdateSupported() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "darwin"
}

// SelfUpdateInstallable reports whether this installation installs updates itself.
func (a *App) SelfUpdateInstallable() bool { return a.SelfUpdateInstructions() == "" }

// SelfUpdateInstructions says how to update an installation that cannot replace its own
// files, or "" when it can (17 §5.1): a Linux package belongs to its package manager,
// and a tarball extracted where this user cannot write (such as /opt by root) cannot be
// replaced either. On macOS only RimArcho.app updates itself, and not while macOS runs
// it from a translocated copy or from a folder this user cannot write.
func (a *App) SelfUpdateInstructions() string {
	if runtime.GOOS == "darwin" {
		return a.macUpdateInstructions()
	}
	if runtime.GOOS != "linux" {
		return ""
	}
	dir, err := a.SelfProgramDir()
	if err != nil {
		return "download the new Linux tarball from the release page and extract it"
	}
	b, _ := os.ReadFile(filepath.Join(dir, InstallKindFile))
	switch strings.TrimSpace(string(b)) {
	case "deb":
		return "update RimArcho through your Debian/Ubuntu package manager"
	case "rpm":
		return "update RimArcho through your RPM package manager"
	case "aur":
		return "update RimArcho through your AUR package manager"
	case "appimage":
		return appImageUpdate
	case "nix":
		return "update RimArcho through Nix (nix profile upgrade, or update the flake input)"
	}
	if !programWritable(dir) {
		return "this user cannot write to RimArcho's folder; download the new Linux tarball from the release page and extract it"
	}
	return ""
}

// appImageUpdate is how an AppImage updates (17 §5.1): its files are a read-only mount of the
// .AppImage file, so the player replaces that file.
const appImageUpdate = "download the new RimArcho AppImage from the release page and replace this AppImage file with it"

// The macOS instructions (17 §5.1). The release is ad-hoc signed, not notarized: macOS
// asks once before opening a downloaded copy (right-click › Open).
const (
	macDownloadNew   = "download the new RimArcho.app from the release page, move it to Applications and replace the old one; macOS asks before its first start: right-click RimArcho.app and choose Open"
	macTranslocation = "macOS runs RimArcho from a read-only copy because it was opened where it was downloaded; move RimArcho.app to Applications with Finder and open it again, then it updates itself"
	macNotWritable   = "this user cannot replace RimArcho.app where it is; move it to a folder you own, such as Applications in your home folder, or download the new RimArcho.app from the release page"
)

func (a *App) macUpdateInstructions() string {
	inst, err := a.selfInstallDir()
	switch {
	case err != nil:
		return macDownloadNew
	case macTranslocated(inst.Root):
		return macTranslocation
	case !programWritable(inst.Root) || !programWritable(filepath.Join(inst.Root, inst.Bundle)):
		return macNotWritable
	}
	return ""
}
