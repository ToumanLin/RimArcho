package steamworks

import "strings"

// NotValve is in the error CheckLib gives for a Windows steam_api64.dll that Valve did not sign
// (a Steam emulator of a pirated game, or a changed file): the worker never loads it, and the
// Workshop actions take the path of a game without the library (valve_windows.go).
const NotValve = "is not Valve's"

// IsValveSigner: the Authenticode signer of Valve's libraries, "Valve Corp." (also seen as
// "Valve Corporation").
func IsValveSigner(name string) bool {
	n := strings.TrimSpace(name)
	return n == "Valve Corp." || n == "Valve Corp" || n == "Valve Corporation"
}
