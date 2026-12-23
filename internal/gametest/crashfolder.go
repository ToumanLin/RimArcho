package gametest

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// crashFolderVar overrides System.Runtime.DbgMiniDumpName of RimWorld.runtimeconfig.json,
// where 1.7 keeps the context of its crash handler: LocalLow/…/Crashes/.pending/<process ID>/
// whatever -savedatafolder says. The game makes that folder at its start, deletes it when it
// quits, and turns it into a report when it crashes, so a killed game leaves it behind.
const crashFolderVar = "DOTNET_DbgMiniDumpName"

// keepCrashFolder has a 1.7 game keep that folder, and its crash reports, in the run
// directory, for this process and the ones it starts only (20 §2). The game takes the
// setting only while the folder's parent is called ".pending"; %p is its process ID.
func keepCrashFolder(cmd *exec.Cmd, runDir string) error {
	dir, err := filepath.Abs(runDir)
	if err != nil {
		return err
	}
	// A game on its own desktop gets this list as it stands, so an entry of the user's goes.
	env := slices.DeleteFunc(cmd.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return strings.EqualFold(k, crashFolderVar)
	})
	cmd.Env = append(env, crashFolderVar+"="+filepath.Join(dir, "Crashes", ".pending", "%p", "crash.dmp"))
	return nil
}
