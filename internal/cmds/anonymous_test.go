package cmds_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/deps"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

type anonymousProc struct{}

func (anonymousProc) Wait() error { return nil }

func TestAnonymousConfigAndCLI(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	for _, value := range []string{"player", "anonymous", ""} {
		e.MustRun("config", "set", "steamcmd.account", value)
		if got := cmds.Setting(e.App, "steamcmd.account"); got != value {
			t.Fatal(got)
		}
	}
	if _, code := e.Run("config", "set", "steamcmd.account", "player password"); code == cmds.ExitOK {
		t.Fatal("accepted credentials")
	}
	e.WriteFile(filepath.Join(e.App.SteamCMDDir(), deps.SteamCMDExecutable()), "fake")
	e.App.SteamCMDNoPath = true
	var account string
	e.App.SteamCMDStart = func(_ string, args []string, _ bool) (app.SteamCMDProc, error) {
		account = args[3]
		return anonymousProc{}, nil
	}
	out, _ := e.Run("env", "download", "public", "--to", filepath.Join(e.Root, "Games", "New"))
	if account != "" || !strings.Contains(out, "cannot download RimWorld") {
		t.Fatalf("account %q, %s", account, out)
	}
}

// 11 §3: `env download` with the Steam client's own account says first that SteamCMD signs
// the client out; another account gets no such note.
func TestEnvDownloadSignOutNote(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.WriteFile(filepath.Join(e.App.SteamCMDDir(), deps.SteamCMDExecutable()), "fake")
	e.App.SteamCMDNoPath = true
	e.App.SteamCMDCallerConsole = func() bool { return true }
	e.App.SteamSignedIn = func() (string, bool) { return "Client-Player", true }
	var lines []string
	e.App.SteamCMDStart = func(string, []string, bool) (app.SteamCMDProc, error) {
		lines = append(lines, "start")
		return anonymousProc{}, nil
	}
	ctx := cmds.WithProgress(context.Background(), func(line string) { lines = append(lines, line) })
	for i, account := range []string{"client-player", "other-player"} {
		lines = nil
		cmds.ExecuteContext(ctx, e.App, []string{"env", "download", "public", "--account", account, "--to", filepath.Join(e.Root, "Games", fmt.Sprint("New", i))})
		note := "note: " + fmt.Sprintf(app.SteamSignOutNote, account)
		if want := account == "client-player"; want != (len(lines) > 0 && lines[0] == note) || !slices.Contains(lines, "start") {
			t.Fatalf("%s: %q", account, lines)
		}
	}
}
