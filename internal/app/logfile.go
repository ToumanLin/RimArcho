package app

import (
	"os"
	"path/filepath"
)

// OpenLogFile opens <home>/logs/<name> for appending, making the folder: where a surface
// without a console of its own sends the standard log (the TUI's tui.log, 16 §9).
func OpenLogFile(home, name string) (*os.File, error) {
	dir := filepath.Join(home, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
}
