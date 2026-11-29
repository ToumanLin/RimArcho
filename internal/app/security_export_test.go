package app

import "time"

// Test hooks for security_large_test.go: report files read and DLL pairs compared so far.
func SecurityCounts() (reads, compares int64) { return secReads.Load(), secCompares.Load() }

// SlowSecurityScan makes each Mod's read take d and the check wait at most wait; it returns
// the undo.
func SlowSecurityScan(d, wait time.Duration) func() {
	hook, w := securityScanHook, SecurityCheckWait
	securityScanHook = func() { time.Sleep(d) }
	SecurityCheckWait = wait
	return func() { securityScanHook, SecurityCheckWait = hook, w }
}
