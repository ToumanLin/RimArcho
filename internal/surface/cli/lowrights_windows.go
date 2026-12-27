package cli

import (
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// lowRights: Windows runs this process below the usual (medium) integrity level, so it may
// not write to the user's own folders whatever their permissions say. An exe with a low
// mandatory label, as every file in a folder marked so has, starts like this (04 §4).
var lowRights = func() bool {
	var buf [128]byte
	// GetTokenInformation embeds an absolute pointer into buf; a moving Go
	// stack must not invalidate it before conversion to text.
	var pin runtime.Pinner
	pin.Pin(&buf[0])
	defer pin.Unpin()
	var n uint32
	if windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenIntegrityLevel, &buf[0], uint32(len(buf)), &n) != nil {
		return false
	}
	sid := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buf[0])).Label.Sid
	if sid == nil {
		return false
	}
	// Mandatory labels are S-1-16-RID. Avoid x/sys SubAuthorityCount's
	// conversion of a syscall return address into a Go heap pointer under -race.
	value, ok := strings.CutPrefix(sid.String(), "S-1-16-")
	rid, err := strconv.ParseUint(value, 10, 32)
	return ok && err == nil && rid < 0x2000 // SECURITY_MANDATORY_MEDIUM_RID
}
