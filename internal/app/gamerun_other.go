//go:build !windows && !linux && !darwin

package app

// gameProcesses is not implemented outside Windows, Linux and macOS: the game counts as not running.
func gameProcesses() []*GameRun { return nil }

// gameSeen: not known, there is no detection here.
func gameSeen() (running, known bool) { return false, false }

// steamClientRunning is not checked outside Windows and Linux: Steam counts as running,
// so a Steam launch stays one.
func steamClientRunning() bool { return true }
