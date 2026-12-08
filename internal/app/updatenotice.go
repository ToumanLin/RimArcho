package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// InstallKindFile is installed beside the resolved executable by Linux packages.
// Its UTF-8 content is one of deb, rpm or aur, followed by an optional newline.
// Missing, unreadable or unknown markers identify a tarball install (17 §5.1).
const InstallKindFile = "archo-install-kind"

// SelfUpdateSupported reports whether RimArcho on this platform can replace its own
// program files: Windows and Linux. A Linux installation may still refuse
// (SelfUpdateInstructions).
func SelfUpdateSupported() bool { return runtime.GOOS == "windows" || runtime.GOOS == "linux" }

// SelfUpdateInstallable reports whether this installation installs updates itself.
func (a *App) SelfUpdateInstallable() bool { return a.SelfUpdateInstructions() == "" }

// SelfUpdateInstructions says how to update an installation that cannot replace its own
// files, or "" when it can (17 §5.1): a Linux package belongs to its package manager,
// and a tarball extracted where this user cannot write (such as /opt by root) cannot be
// replaced either. macOS is not updated in place.
func (a *App) SelfUpdateInstructions() string {
	if runtime.GOOS == "darwin" {
		return "download it from the release page"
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
	}
	if !programWritable(dir) {
		return "this user cannot write to RimArcho's folder; download the new Linux tarball from the release page and extract it"
	}
	return ""
}
