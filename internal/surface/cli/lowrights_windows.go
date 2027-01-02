package cli

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// lowRights: Windows runs this process below the usual (medium) integrity level, so it may
// not write to the user's own folders whatever their permissions say. An exe with a low
// mandatory label starts like this (04 §4). The label can be on the exe alone, where icacls
// on its folder shows nothing (GitHub #114): moving a file on its drive keeps it, copying the
// file drops it.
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
	return labelRID(sid) < mediumRID
}

const mediumRID = 0x2000 // SECURITY_MANDATORY_MEDIUM_RID

// labelRID is the level of a mandatory label, S-1-16-RID; any other SID counts as medium.
// It avoids x/sys SubAuthorityCount's conversion of a syscall return address into a Go heap
// pointer under -race.
func labelRID(sid *windows.SID) uint64 {
	value, ok := strings.CutPrefix(sid.String(), "S-1-16-")
	rid, err := strconv.ParseUint(value, 10, 32)
	if !ok || err != nil {
		return mediumRID
	}
	return rid
}

// repairRights gives the programs beside exe the usual (medium) label, through Windows' own
// icacls and its permission prompt: a process with low rights may not change a label itself.
var repairRights = func(exe string) error {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	if err := runElevated(filepath.Join(sys, "icacls.exe"), repairArgs(exe)); err != nil {
		return err
	}
	if lowLabel(exe) {
		return fmt.Errorf("%s is still marked", exe)
	}
	return nil
}

// repairArgs: a label the programs inherit is changed on the folder, so the files of later
// updates do not get it again; else on archo.exe and RimArcho.exe, and nothing else in there.
func repairArgs(exe string) string {
	dir := filepath.Dir(exe)
	if _, inherited := label(exe); inherited {
		// "\." at the end: a drive's root ends in a separator, which would escape the quote
		return `"` + strings.TrimRight(dir, `\`) + `\." /setintegritylevel (OI)(CI)M`
	}
	return `"` + filepath.Join(dir, "*archo.exe") + `" /setintegritylevel M`
}

func lowLabel(path string) bool {
	rid, _ := label(path)
	return rid < mediumRID
}

// label is path's mandatory label and whether its folder gave it; a file without one counts
// as medium.
func label(path string) (rid uint64, inherited bool) {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.LABEL_SECURITY_INFORMATION)
	if err != nil {
		return mediumRID, false
	}
	acl, _, err := sd.SACL()
	if err != nil || acl == nil || acl.AceCount == 0 {
		return mediumRID, false
	}
	var ace *windows.ACCESS_ALLOWED_ACE // a label ACE has the same layout
	if err := windows.GetAce(acl, 0, &ace); err != nil {
		return mediumRID, false
	}
	return labelRID((*windows.SID)(unsafe.Pointer(&ace.SidStart))), ace.Header.AceFlags&windows.INHERITED_ACE != 0
}

// shellExecuteInfo is SHELLEXECUTEINFOW.
type shellExecuteInfo struct {
	size, mask                    uint32
	hwnd                          uintptr
	verb, file, params, directory *uint16
	show                          int32
	instApp, idList               uintptr
	class                         *uint16
	keyClass                      uintptr
	hotKey                        uint32
	icon                          uintptr
	process                       windows.Handle
}

var procShellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// runElevated runs exe after Windows' permission prompt and waits for it. A player who
// answers No gives ERROR_CANCELLED.
func runElevated(exe, args string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	params, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	const noCloseProcess, noAsync, noUI = 0x40, 0x100, 0x400 // SEE_MASK_*
	in := shellExecuteInfo{mask: noCloseProcess | noAsync | noUI, verb: verb, file: file, params: params, show: windows.SW_HIDE}
	in.size = uint32(unsafe.Sizeof(in))
	if r, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&in))); r == 0 {
		return err
	}
	if in.process == 0 {
		return nil
	}
	defer windows.CloseHandle(in.process)
	if _, err := windows.WaitForSingleObject(in.process, 60_000); err != nil {
		return err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(in.process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s ended with code %d", filepath.Base(exe), code)
	}
	return nil
}
