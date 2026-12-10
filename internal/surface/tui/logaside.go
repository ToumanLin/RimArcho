package tui

import (
	"io"
	"log"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// logAside sends the standard log (the known-bad list's download line, a task's warning) to
// <data>/logs/tui.log while the TUI draws: on stderr it was written across the screen (1.1.11
// VM round V3, Bug 8). Without the file the lines are dropped. The returned function puts the
// log back where it was.
func logAside(home string) (restore func()) {
	before := log.Writer()
	f, err := app.OpenLogFile(home, "tui.log")
	if home == "" || err != nil {
		log.SetOutput(io.Discard)
		return func() { log.SetOutput(before) }
	}
	log.SetOutput(f)
	return func() {
		log.SetOutput(before)
		f.Close()
	}
}
