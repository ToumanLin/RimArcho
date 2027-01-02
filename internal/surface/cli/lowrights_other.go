//go:build !windows

package cli

// lowRights: only Windows has integrity levels.
var lowRights = func() bool { return false }

// repairRights has nothing to repair here.
var repairRights = func(exe string) error { return nil }
