package selfupdate

import "golang.org/x/sys/windows"

// KnownShellFolders asks Windows where the Desktop, Downloads and Documents folders are
// (SHGetKnownFolderPath): where they are now (moved to OneDrive, say) and where they are
// by default, since a player may still run RimArcho from the folder they left.
func KnownShellFolders() []ShellFolder {
	var out []ShellFolder
	for _, f := range []struct {
		name string
		id   *windows.KNOWNFOLDERID
	}{{"Desktop", windows.FOLDERID_Desktop}, {"Downloads", windows.FOLDERID_Downloads}, {"Documents", windows.FOLDERID_Documents}} {
		for _, flags := range []uint32{windows.KF_FLAG_DEFAULT, windows.KF_FLAG_DEFAULT_PATH | windows.KF_FLAG_DONT_VERIFY} {
			if path, err := windows.KnownFolderPath(f.id, flags); err == nil && path != "" {
				out = append(out, ShellFolder{Name: f.name, Path: path})
			}
		}
	}
	return out
}
