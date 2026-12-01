package machine

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func processCPU() (time.Duration, bool) {
	var c, x, k, u windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &c, &x, &k, &u) != nil {
		return 0, false
	}
	// a FILETIME duration is 100 ns units, not a date (Filetime.Nanoseconds is one)
	d := func(f windows.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}
	return d(k) + d(u), true
}

// QueryInterruptTime (Windows 10) is exported by KernelBase, not by kernel32 as its page
// says; QueryUnbiasedInterruptTime (Windows 7) by both.
var (
	kernelBase                     = windows.NewLazySystemDLL("kernelbase.dll")
	procQueryInterruptTime         = kernelBase.NewProc("QueryInterruptTime")
	procQueryUnbiasedInterruptTime = kernelBase.NewProc("QueryUnbiasedInterruptTime")
)

func sleepClocks() (running, awake func() time.Duration, ok bool) {
	if procQueryInterruptTime.Find() != nil || procQueryUnbiasedInterruptTime.Find() != nil {
		return nil, nil, false
	}
	read := func(p *windows.LazyProc) func() time.Duration {
		return func() time.Duration {
			var t uint64 // 100 ns units
			p.Call(uintptr(unsafe.Pointer(&t)))
			return time.Duration(t) * 100
		}
	}
	return read(procQueryInterruptTime), read(procQueryUnbiasedInterruptTime), true
}
