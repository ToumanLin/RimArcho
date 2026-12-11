package app

import (
	"slices"
	"testing"
)

// TestRule10ConsoleLogDirectOnly: only a direct 1.7 start sends its console to the log
// -logfile named (-NoFileLog in its place, 10 §3); a start through Steam, or a 1.6 game,
// keeps -logfile.
func TestRule10ConsoleLogDirectOnly(t *testing.T) {
	args := []string{"-savedatafolder=/p/userdata", "-logfile", "/p/userdata/Player.log", "-dev"}
	for _, c := range []struct {
		method  string
		waylith bool
		console string
		args    []string
	}{
		{"direct", true, "/p/userdata/Player.log", []string{"-savedatafolder=/p/userdata", "-NoFileLog", "-dev"}},
		{"steam", true, "", args},
		{"direct", false, "", args},
	} {
		p := &LaunchPlan{Method: c.method, Args: slices.Clone(args)}
		p.useConsoleLog("/game", c.waylith)
		if p.Console != c.console || !slices.Equal(p.Args, c.args) {
			t.Errorf("%s waylith=%v: console %q args %q", c.method, c.waylith, p.Console, p.Args)
		}
	}
}
