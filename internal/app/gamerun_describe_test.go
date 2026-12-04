package app

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/env"
)

// A refusal names the running game's folder in double quotes, so the window, which gets the
// refusal as plain text, marks and copies the folder alone (16 §2.1; VM round V2 2026-12-03
// bug 3). testdata/paths.mjs reads the same sentences.
func TestRunningGameDescribeQuotesFolders(t *testing.T) {
	unknown := &RunningGame{Env: &env.Environment{GameRoot: `C:\Games\RimSim Moved`}, Run: &GameRun{PID: 4}, UnknownEnv: true}
	if got, want := unknown.Describe(nil), `installation "C:\Games\RimSim Moved" running, Game Config unknown (pid 4)`; got != want {
		t.Fatalf("unknown installation:\n got %s\nwant %s", got, want)
	}
	started := time.Date(2026, 12, 3, 14, 5, 0, 0, time.UTC)
	other := &RunningGame{Env: &env.Environment{Name: "1.6", UserDataRoot: `C:\Users\p\AppData\LocalLow\Ludeon`},
		Run: &GameRun{PID: 4, Started: started}, What: RunWhat{UserData: `D:\ra2extern`}}
	if got, want := other.Describe(time.UTC), `Game Config 1.6 is running data folder "D:\ra2extern" (pid 4, since 14:05)`; got != want {
		t.Fatalf("another data folder:\n got %s\nwant %s", got, want)
	}
}
