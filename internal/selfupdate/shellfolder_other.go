//go:build !windows

package selfupdate

// KnownShellFolders: only Windows installs updates beside a player's own files this way
// (17 §5.1); Linux and macOS have none.
func KnownShellFolders() []ShellFolder { return nil }
