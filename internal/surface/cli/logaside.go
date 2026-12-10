package cli

import (
	"io"
	"log"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// logAside sends the standard log (the known-bad list's download line, a network route that
// fell back to a mirror) to <data>/logs/cli.log while one command runs: on stderr those Go log
// lines were printed above the command's own output (1.1.11 VM round V1, Bug 3). Without the
// file the lines are dropped. The returned function puts the log back where it was.
func logAside(home string) (restore func()) {
	before := log.Writer()
	f, err := app.OpenLogFile(home, "cli.log")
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
