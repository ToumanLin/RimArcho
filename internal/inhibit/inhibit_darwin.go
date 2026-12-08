package inhibit

import (
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// On macOS Session takes an IOKit power assertion that keeps the Mac from idle sleep, named
// with the reason, as `pmset -g assertions` lists it. Logging out, restarting and shutting
// down ask the app to quit instead; the window refuses while it is busy (ShouldQuit), so no
// block is taken for them here. IOKit is reached through purego, without cgo.

const (
	cfStringUTF8     = 0x08000100 // kCFStringEncodingUTF8
	assertionLevelOn = 255        // kIOPMAssertionLevelOn
	// preventIdleSleep is kIOPMAssertionTypePreventUserIdleSystemSleep: the system stays
	// awake, the display may still sleep.
	preventIdleSleep = "PreventUserIdleSystemSleep"
)

var iokit struct {
	once sync.Once
	err  error

	cfString  func(alloc uintptr, s string, encoding uint32) uintptr
	cfRelease func(uintptr)
	create    func(kind uintptr, level uint32, name uintptr, id *uint32) int32
	release   func(id uint32) int32
}

func loadIOKit() error {
	iokit.once.Do(func() {
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			iokit.err = err
			return
		}
		io, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			iokit.err = err
			return
		}
		purego.RegisterLibFunc(&iokit.cfString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&iokit.cfRelease, cf, "CFRelease")
		purego.RegisterLibFunc(&iokit.create, io, "IOPMAssertionCreateWithName")
		purego.RegisterLibFunc(&iokit.release, io, "IOPMAssertionRelease")
	})
	return iokit.err
}

// Session holds off idle sleep until Release; app names the program in the assertion.
func Session(app, reason string) (*Blocker, error) {
	if err := loadIOKit(); err != nil {
		return nil, err
	}
	kind := iokit.cfString(0, preventIdleSleep, cfStringUTF8)
	name := iokit.cfString(0, app+": "+reason, cfStringUTF8)
	if kind == 0 || name == 0 {
		return nil, fmt.Errorf("power assertion: no CFString")
	}
	defer iokit.cfRelease(kind)
	defer iokit.cfRelease(name)
	var id uint32
	if r := iokit.create(kind, assertionLevelOn, name, &id); r != 0 {
		return nil, fmt.Errorf("power assertion refused: IOReturn 0x%x", uint32(r))
	}
	return &Blocker{releases: []func(){func() { iokit.release(id) }}}, nil
}
