package cli

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// lowRights: Windows runs this process below the usual (medium) integrity level, so it may
// not write to the user's own folders whatever their permissions say. An exe with a low
// mandatory label, as every file in a folder marked so has, starts like this (04 §4).
var lowRights = func() bool {
	var buf [128]byte
	var n uint32
	if windows.GetTokenInformation(windows.GetCurrentProcessToken(), windows.TokenIntegrityLevel, &buf[0], uint32(len(buf)), &n) != nil {
		return false
	}
	sid := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buf[0])).Label.Sid
	if sid == nil || sid.SubAuthorityCount() == 0 {
		return false
	}
	return sid.SubAuthority(uint32(sid.SubAuthorityCount())-1) < 0x2000 // SECURITY_MANDATORY_MEDIUM_RID
}
