//go:build !windows

package gametest

// tieToOwner: on Linux the game gets SIGKILL when RimArcho ends (Pdeathsig, set by detach);
// elsewhere nothing ties it.
func tieToOwner(int) error { return nil }
