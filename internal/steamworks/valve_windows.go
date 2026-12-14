package steamworks

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only Valve's own steam_api64.dll is loaded (11 §2). Loading a library runs its code, and a
// pirated game's steam_api64.dll is a Steam emulator that, with its files missing, put up its
// own modal "Emu cannot start" for every Mod the player clicked. Valve signs steam_api64.dll
// with Authenticode (embedded, signer "Valve Corp.", as Steam's own steam.exe and
// steamclient64.dll), so the check is Windows' own: WinVerifyTrust proves the file is unchanged
// since it was signed by a certificate the system trusts, and the leaf certificate must name
// Valve. A subject read from the file without WinVerifyTrust would not do: an emulator can carry
// a copied signature that no longer matches its bytes. Revocation is not checked and no URL is
// fetched, so the check works offline and takes milliseconds.

var (
	modWintrust                     = windows.NewLazySystemDLL("wintrust.dll")
	procWTHelperProvDataFromState   = modWintrust.NewProc("WTHelperProvDataFromStateData")
	procWTHelperGetProvSignerFromCh = modWintrust.NewProc("WTHelperGetProvSignerFromChain")
)

// valveCheck remembers answers per file, by size and time, so a Mod's details asking Steam
// again does not read the signature again.
var valveCheck = struct {
	sync.Mutex
	m map[string]valveAnswer
}{m: map[string]valveAnswer{}}

type valveAnswer struct {
	size int64
	mod  time.Time
	err  error
}

// CheckLib refuses a steam_api64.dll that is not Valve's (NotValve in the error).
func CheckLib(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	valveCheck.Lock()
	a, ok := valveCheck.m[path]
	valveCheck.Unlock()
	if ok && a.size == fi.Size() && a.mod.Equal(fi.ModTime()) {
		return a.err
	}
	err = nil
	if signer, why := authenticodeSigner(path); why != nil {
		err = fmt.Errorf("the game's %s %s (%v): a Steam emulator or a changed file; Workshop actions need Valve's", LibName, NotValve, why)
	} else if !IsValveSigner(signer) {
		err = fmt.Errorf("the game's %s %s (signed by %s): a Steam emulator or a changed file; Workshop actions need Valve's", LibName, NotValve, signer)
	}
	valveCheck.Lock()
	valveCheck.m[path] = valveAnswer{fi.Size(), fi.ModTime(), err}
	valveCheck.Unlock()
	return err
}

// authenticodeSigner verifies the file's embedded Authenticode signature and returns its
// signer's name (the leaf certificate's organisation, else its common name).
func authenticodeSigner(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	file := windows.WinTrustFileInfo{Size: uint32(unsafe.Sizeof(windows.WinTrustFileInfo{})), FilePath: p}
	data := windows.WinTrustData{
		Size:                            uint32(unsafe.Sizeof(windows.WinTrustData{})),
		UIChoice:                        windows.WTD_UI_NONE,
		RevocationChecks:                windows.WTD_REVOKE_NONE,
		UnionChoice:                     windows.WTD_CHOICE_FILE,
		FileOrCatalogOrBlobOrSgnrOrCert: unsafe.Pointer(&file),
		StateAction:                     windows.WTD_STATEACTION_VERIFY,
		ProvFlags:                       windows.WTD_CACHE_ONLY_URL_RETRIEVAL | windows.WTD_REVOCATION_CHECK_NONE,
	}
	verr := windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	defer func() {
		data.StateAction = windows.WTD_STATEACTION_CLOSE
		windows.WinVerifyTrustEx(windows.InvalidHWND, &windows.WINTRUST_ACTION_GENERIC_VERIFY_V2, &data)
	}()
	if verr != nil {
		return "", trustText(verr)
	}
	prov, _, _ := procWTHelperProvDataFromState.Call(uintptr(data.StateData))
	if prov == 0 {
		return "", errors.New("no signer")
	}
	sgnr, _, _ := procWTHelperGetProvSignerFromCh.Call(prov, 0, 0, 0)
	if sgnr == 0 {
		return "", errors.New("no signer")
	}
	// CRYPT_PROVIDER_SGNR: cbStruct, sftVerifyAsOf (FILETIME), csCertChain, pasCertChain at 16;
	// CRYPT_PROVIDER_CERT: cbStruct, pCert at 8.
	s := (*struct {
		size  uint32
		asOf  windows.Filetime
		count uint32
		chain uintptr
	})(cPtr(sgnr))
	if s.count == 0 || s.chain == 0 {
		return "", errors.New("no signer certificate")
	}
	c := (*struct {
		size uint32
		cert *windows.CertContext
	})(cPtr(s.chain))
	if c.cert == nil {
		return "", errors.New("no signer certificate")
	}
	if o := certName(c.cert, windows.CERT_NAME_ATTR_TYPE, "2.5.4.10"); o != "" {
		return o, nil
	}
	return certName(c.cert, windows.CERT_NAME_SIMPLE_DISPLAY_TYPE, ""), nil
}

// cPtr is an address Windows returned, in memory Go does not manage.
func cPtr(addr uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&addr)) }

func certName(cert *windows.CertContext, kind uint32, oid string) string {
	var para unsafe.Pointer
	if oid != "" {
		b, _ := windows.BytePtrFromString(oid)
		para = unsafe.Pointer(b)
	}
	buf := make([]uint16, 256)
	n := windows.CertGetNameString(cert, kind, 0, para, &buf[0], uint32(len(buf)))
	if n <= 1 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// trustText says WinVerifyTrust's answer in words.
func trustText(err error) error {
	var e windows.Errno
	if !errors.As(err, &e) {
		return err
	}
	switch uint32(e) {
	case 0x800B0100: // TRUST_E_NOSIGNATURE
		return errors.New("not signed")
	case 0x80096010: // TRUST_E_BAD_DIGEST
		return errors.New("its signature does not match its contents")
	case 0x800B0101: // CERT_E_EXPIRED
		return errors.New("its certificate has expired")
	case 0x800B0109, 0x800B010A: // CERT_E_UNTRUSTEDROOT, CERT_E_CHAINING
		return errors.New("signed by a certificate Windows does not trust")
	case 0x800B0111: // TRUST_E_EXPLICIT_DISTRUST
		return errors.New("its signer is distrusted")
	}
	return fmt.Errorf("signature not valid (0x%08X)", uint32(e))
}
