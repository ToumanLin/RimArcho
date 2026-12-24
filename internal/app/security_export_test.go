package app

import (
	"errors"
	"time"

	"github.com/ToumanLin/RimArcho/internal/analyze"
)

// Test hooks for security_large_test.go: report files read and DLL pairs compared so far.
func SecurityCounts() (reads, compares int64) { return secReads.Load(), secCompares.Load() }

// SlowSecurityScan makes each Mod's read take d and the check wait at most wait; it returns
// the undo.
func SlowSecurityScan(d, wait time.Duration) func() {
	w, slow := SecurityCheckWait, func() { time.Sleep(d) }
	securityScanHook.Store(&slow)
	SecurityCheckWait = wait
	return func() { securityScanHook.Store(nil); SecurityCheckWait = w }
}

// SetSecurityCacheHook sets the hook of the report cache (nil: none).
func SetSecurityCacheHook(f func(what string)) {
	if f == nil {
		securityCacheHook.Store(nil)
		return
	}
	securityCacheHook.Store(&f)
}

// FailAnalysis makes the next analyses fail after d; it returns the undo.
func FailAnalysis(d time.Duration) func() {
	old := runAnalysis
	runAnalysis = func(analyze.Input) (*analyze.Output, error) {
		time.Sleep(d)
		return nil, errors.New("analysis failed (test)")
	}
	return func() { runAnalysis = old }
}

// SlowAnalysis makes the next analyses take d longer; it returns the undo.
func SlowAnalysis(d time.Duration) func() {
	return HoldAnalysis(func() { time.Sleep(d) })
}

// HoldAnalysis makes the next analyses begin their work only after f; it returns the undo.
func HoldAnalysis(f func()) func() {
	old := runAnalysis
	runAnalysis = func(in analyze.Input) (*analyze.Output, error) {
		f()
		return old(in)
	}
	return func() { runAnalysis = old }
}

// SetSecurityScanHook sets the hook run before each Mod's security read (nil: none).
func SetSecurityScanHook(f func()) {
	if f == nil {
		securityScanHook.Store(nil)
		return
	}
	securityScanHook.Store(&f)
}

// HoldDLLPhase makes the next analyses stay d in their DLL phase, calling at with the time it
// began; it returns the undo.
func HoldDLLPhase(d time.Duration, at func(time.Time)) func() {
	old := runAnalysis
	runAnalysis = func(in analyze.Input) (*analyze.Output, error) {
		before := in.BeforeDLLs
		in.BeforeDLLs = func() {
			if before != nil {
				before()
			}
			at(time.Now())
			time.Sleep(d)
		}
		return old(in)
	}
	return func() { runAnalysis = old }
}
