package selfupdate

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// ShellFolder is one of the player's own Windows folders an update must not install into
// in place (17 §5.1, GitHub #89): its name and where it is.
type ShellFolder struct {
	Name, Path string
}

// ShellFolderAt names the shell folder dir is the root of (Desktop, Downloads or
// Documents, wherever Windows keeps it, OneDrive included), or "" for any other folder; a
// folder inside one, such as Downloads\archo-1.2.1, is not one. known lists the folders
// (KnownShellFolders on the running system). It does not access the disk.
func ShellFolderAt(dir string, known []ShellFolder) string {
	dir = filepath.Clean(dir)
	for _, k := range known {
		if k.Path != "" && strings.EqualFold(dir, filepath.Clean(k.Path)) {
			return k.Name
		}
	}
	return ""
}

// CleanShellRelease removes from a shell folder the release a RimArcho run from there
// left, once the update installed it elsewhere: the programs always, the other entries
// only when the folder's own update record lists them (an earlier update put them there),
// and that update folder. Nothing else in the folder is touched; a link is removed, never
// followed.
func CleanShellRelease(dir string) error {
	names := Programs(runtime.GOOS)
	if b, err := os.ReadFile(ManifestPath(dir)); err == nil {
		var recorded []string
		if json.Unmarshal(b, &recorded) == nil {
			for _, name := range recorded {
				if EntryNameOK(name) && !slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(n, name) }) {
					names = append(names, name)
				}
			}
		}
	}
	var errs []error
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		errs = append(errs, os.RemoveAll(path))
	}
	errs = append(errs, os.RemoveAll(filepath.Join(dir, UpdateDir)))
	return errors.Join(errs...)
}
