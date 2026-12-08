package app

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
)

// selfInstall is where an update goes (17 §5.1). Root holds the release's top-level
// entries and the update folder; Programs is the folder the programs run from: Root on
// Windows and Linux, Root/<Bundle>/Contents/MacOS on macOS, where the release is one
// application bundle and Bundle is its name in Root (a player may have renamed it).
type selfInstall struct {
	Root, Programs, Bundle string
}

// errNotInBundle: a Mac program that does not run from an application bundle (a plain
// go build) has no release to replace it with.
var errNotInBundle = errors.New("this program is not inside RimArcho.app")

// selfInstallDir works out the install from the folder this program runs from.
func (a *App) selfInstallDir() (selfInstall, error) {
	programs, err := a.SelfProgramDir()
	if err != nil {
		return selfInstall{}, err
	}
	if runtime.GOOS != "darwin" {
		return selfInstall{Root: programs, Programs: programs}, nil
	}
	bundle, ok := macBundleOf(programs)
	if !ok {
		return selfInstall{}, errNotInBundle
	}
	return selfInstall{Root: filepath.Dir(bundle), Programs: programs, Bundle: filepath.Base(bundle)}, nil
}

// macBundleOf is the application bundle a program folder is in (<name>.app/Contents/MacOS).
func macBundleOf(programs string) (string, bool) {
	contents := filepath.Dir(programs)
	bundle := filepath.Dir(contents)
	if filepath.Base(programs) != "MacOS" || filepath.Base(contents) != "Contents" ||
		!strings.HasSuffix(strings.ToLower(bundle), ".app") || filepath.Dir(bundle) == bundle {
		return "", false
	}
	return bundle, true
}

// macTranslocated: macOS runs a quarantined app opened where it was downloaded from a
// randomised read-only copy (App Translocation) until Finder moves it; such a copy is
// gone at the next start, so it is never updated.
func macTranslocated(path string) bool {
	return strings.Contains(filepath.ToSlash(path), "/AppTranslocation/")
}

// archo is the new archo the install runs to check the version.
func (s selfInstall) archo() string {
	if s.Bundle != "" {
		return filepath.Join(s.Root, s.Bundle, filepath.FromSlash(selfupdate.MacPrograms), "archo")
	}
	return filepath.Join(s.Root, selfupdate.Files[0])
}

// extract unpacks the release archive into stage: the Mac bundle alone, else the
// release files with the programs selfRequired names.
func (s selfInstall) extract(archive, stage string) error {
	if s.Bundle != "" {
		return selfupdate.ExtractMac(archive, stage)
	}
	return selfupdate.Extract(archive, stage, selfRequired(s.Root)...)
}

// prepareStage readies the unpacked release in stage for the swap. On macOS the bundle
// takes the installed bundle's name, and when the installed one carries no quarantine
// attribute the new one carries none either (it was checked against GitHub's SHA-256),
// so Gatekeeper does not stop the restart.
func (s selfInstall) prepareStage(stage string) error {
	if s.Bundle == "" {
		return nil
	}
	if s.Bundle != selfupdate.MacBundle {
		if err := os.Rename(filepath.Join(stage, selfupdate.MacBundle), filepath.Join(stage, s.Bundle)); err != nil {
			return err
		}
	}
	if selfupdate.Quarantined(filepath.Join(s.Root, s.Bundle)) {
		return nil
	}
	return selfupdate.ClearQuarantine(filepath.Join(stage, s.Bundle))
}

// apply swaps the staged release in. A Mac install replaces its bundle only: the folder
// it is in (Applications, say) holds other apps, so no record of other entries is kept.
func (s selfInstall) apply(stage, old, journal, version string) (*selfupdate.Swap, error) {
	if s.Bundle != "" {
		return selfupdate.ApplyRecorded(s.Root, stage, old, journal, version)
	}
	return selfupdate.ApplyRelease(s.Root, stage, old, journal, version)
}

// SelfUpdateReplaces says what installing an update replaces, and where the programs run
// from: the release files in the program folder, or the bundle on macOS.
func (a *App) SelfUpdateReplaces() (replaces, programs string, err error) {
	inst, err := a.selfInstallDir()
	if err != nil {
		return "", "", err
	}
	if inst.Bundle != "" {
		return filepath.Join(inst.Root, inst.Bundle), inst.Programs, nil
	}
	return strings.Join(selfupdate.Files, ", ") + " in " + inst.Root, inst.Programs, nil
}
