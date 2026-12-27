//go:build !windows

package cli

// lowRights: only Windows has integrity levels.
var lowRights = func() bool { return false }
