package gametest

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// displaysOff asks Windows whether the console's displays are off (asleep), through the
// power setting GUID_CONSOLE_DISPLAY_STATE: a subscription gets the current value at once
// (0 off, 1 on, 2 dimmed). Unknown (the call fails, no answer) counts as on.
func displaysOff() bool {
	displayMu.Lock()
	defer displayMu.Unlock()
	if procPowerRegister.Find() != nil || procPowerUnregister.Find() != nil {
		return false
	}
	displayOnce.Do(func() { displayCallback = windows.NewCallback(displayStateChanged) })
	displayState = make(chan uint32, 4)
	params := struct {
		callback uintptr
		context  uintptr
	}{displayCallback, 0}
	var handle uintptr
	const deviceNotifyCallback = 2
	r, _, _ := procPowerRegister.Call(uintptr(unsafe.Pointer(&guidConsoleDisplayState)), deviceNotifyCallback, uintptr(unsafe.Pointer(&params)), uintptr(unsafe.Pointer(&handle)))
	if r != 0 {
		return false
	}
	defer procPowerUnregister.Call(handle)
	select {
	case v := <-displayState:
		return v == 0
	case <-time.After(time.Second):
		return false
	}
}

var (
	powrprof            = windows.NewLazySystemDLL("powrprof.dll")
	procPowerRegister   = powrprof.NewProc("PowerSettingRegisterNotification")
	procPowerUnregister = powrprof.NewProc("PowerSettingUnregisterNotification")
	// GUID_CONSOLE_DISPLAY_STATE {6FE69556-704A-47A0-8F24-C28D936FDA47}
	guidConsoleDisplayState = windows.GUID{Data1: 0x6fe69556, Data2: 0x704a, Data3: 0x47a0, Data4: [8]byte{0x8f, 0x24, 0xc2, 0x8d, 0x93, 0x6f, 0xda, 0x47}}
	displayMu               sync.Mutex
	displayOnce             sync.Once
	displayCallback         uintptr
	displayState            chan uint32
)

// displayStateChanged is the subscription's callback: setting is a POWERBROADCAST_SETTING
// (the setting's GUID, the data's length, the data).
func displayStateChanged(_, typ uintptr, s *powerBroadcastSetting) uintptr {
	const pbtPowerSettingChange = 0x8013
	if typ != pbtPowerSettingChange || s == nil {
		return 0
	}
	if s.guid == guidConsoleDisplayState && s.length >= 4 {
		select {
		case displayState <- s.data:
		default:
		}
	}
	return 0
}

type powerBroadcastSetting struct {
	guid   windows.GUID
	length uint32
	data   uint32
}
