package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"github.com/ToumanLin/RimArcho/internal/source"
)

// A RimArcho run from the root of the player's Desktop, Downloads or Documents folder does
// not update in place, since its files would land among the player's own (GitHub #89): the
// update installs into a folder of its own, the new copy starts there, and the old release
// entries are removed from the shell folder (17 §5.1). A folder inside one updates in place.

// selfMovedFromKey records the shell folder an update moved RimArcho out of, until the
// new copy has removed the old release entries there.
const selfMovedFromKey = "self-update:moved-from"

// shellFolderAt names the Windows shell folder dir is the root of, or "".
func (a *App) shellFolderAt(dir string) string {
	known := selfupdate.KnownShellFolders
	if a.ShellFolders != nil {
		known = a.ShellFolders
	}
	list := known()
	if name := selfupdate.ShellFolderAt(dir, list); name != "" {
		return name
	}
	// Resolved on both sides: a link or a short (8.3) name reaches the same folder.
	for i := range list {
		list[i].Path = directoryReal(list[i].Path)
	}
	return selfupdate.ShellFolderAt(directoryReal(dir), list)
}

// SelfShellFolder names the shell folder the program runs from the root of (Desktop,
// Downloads or Documents), with the folder; "" when it runs from anywhere else.
func (a *App) SelfShellFolder() (name, dir string) {
	dir, err := a.SelfProgramDir()
	if err != nil {
		return "", ""
	}
	return a.shellFolderAt(dir), dir
}

// DefaultInstallDir is where RimArcho suggests installing itself when it may not stay
// where it is (a Workshop folder, a shell folder): %LOCALAPPDATA%\Programs\RimArcho.
func DefaultInstallDir() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "RimArcho")
}

// errShellFolder is the in-place install's refusal from a shell folder root.
func errShellFolder(name, dir string) error {
	return fmt.Errorf("RimArcho runs from your %s folder (%s), and updating it there would put its files among yours. Install the update into a folder of its own: archo update --to %s", name, dir, DefaultInstallDir())
}

// selfMoveTarget checks where an install goes. Without to it is the program folder, which
// a shell folder root may not be; to, the folder an update from a shell folder installs
// into, comes back checked, with from, the shell folder it leaves.
func (a *App) selfMoveTarget(to string) (target, from string, err error) {
	name, dir := a.SelfShellFolder()
	switch {
	case to == "" && name != "":
		return "", "", errShellFolder(name, dir)
	case to == "":
		return "", "", nil
	case name == "":
		return "", "", errors.New("--to is only for a RimArcho that runs from the Desktop, Downloads or Documents folder; it updates where it is")
	}
	target, err = a.CheckRelocationTarget(to)
	return target, dir, err
}

// selfInstallInto is the install an update makes: in the program folder, or in to.
func (a *App) selfInstallInto(to string) (selfInstall, error) {
	if to != "" {
		return selfInstall{Root: to, Programs: to}, nil
	}
	return a.selfInstallDir()
}

// finishSelfMove removes the old release entries from the shell folder an update moved
// RimArcho out of, from the new copy only, once no RimArcho runs from there (it waits up
// to ten seconds, else the next start tries again). A folder that is no longer a shell
// folder root is forgotten untouched.
func (a *App) finishSelfMove() {
	old := a.storeMeta(selfMovedFromKey)
	if old == "" {
		return
	}
	current, err := a.SelfProgramDir()
	if err != nil || source.Within(directoryReal(old), directoryReal(current)) {
		return // the old copy itself (a copy inside the shell folder may clean it)
	}
	if a.shellFolderAt(old) == "" {
		_ = a.Store.SetMeta(selfMovedFromKey, "")
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(a.OtherArchoIn(old)) > 0 {
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	if selfupdate.CleanShellRelease(old) == nil {
		_ = a.Store.SetMeta(selfMovedFromKey, "")
	}
}
