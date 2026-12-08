package secret

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// On macOS the store is the user's keychain through the Security framework, called through
// purego (no cgo, 17 §1): a generic password item per name (service = the name, account
// "RimArcho"), in the default keychain (the login keychain). An item's access list lets any of
// the user's programs read it without a prompt, as Windows' Credential Manager and the Linux
// keyring do: archo and rimarcho, and each new build after an update, are different programs
// to the keychain, and a per-program list would ask "allow access?" after every update. A
// locked keychain is unlocked through macOS's own prompt; where none can be shown (an SSH
// session) Set refuses with ErrNoKeyring. Nothing is ever passed on a command line.
//
// RIMARCHO_KEYCHAIN names a keychain file to use instead of the default one (an isolated test
// home); tests set it to a throwaway keychain. A test that sets none never reaches the
// user's keychain: Get finds nothing and Set refuses.

// ErrNoKeyring is returned where the keychain cannot be used: locked with no way to ask for its
// password, or no default keychain. It wraps ErrUnsupported.
var ErrNoKeyring = fmt.Errorf("%w: the keychain is locked or unavailable; unlock the login keychain in Keychain Access", ErrUnsupported)

// KeychainEnv names a keychain file used instead of the default one.
const KeychainEnv = "RIMARCHO_KEYCHAIN"

// OSStatus results the store tells apart (SecBase.h).
const (
	errSecSuccess               = 0
	errSecUserCanceled          = -128
	errSecAuthFailed            = -25293
	errSecNoSuchKeychain        = -25294
	errSecDuplicateItem         = -25299
	errSecItemNotFound          = -25300
	errSecNoDefaultKeychain     = -25307
	errSecInteractionNotAllowed = -25308
	kCFStringEncodingUTF8       = 0x08000100
)

var sec struct {
	once sync.Once
	err  error

	stringCreate   func(alloc uintptr, b *byte, n int, enc uint32, external bool) uintptr
	dataCreate     func(alloc uintptr, b *byte, n int) uintptr
	dataLength     func(d uintptr) int
	dataBytes      func(d uintptr) uintptr
	dictCreate     func(alloc uintptr, keys, values *uintptr, n int, kcb, vcb uintptr) uintptr
	arrayCreate    func(alloc uintptr, values *uintptr, n int, cb uintptr) uintptr
	arrayCount     func(a uintptr) int
	arrayAt        func(a uintptr, i int) uintptr
	release        func(o uintptr)
	itemAdd        func(attrs uintptr, result *uintptr) int32
	itemCopy       func(query uintptr, result *uintptr) int32
	itemUpdate     func(query, attrs uintptr) int32
	itemDelete     func(query uintptr) int32
	keychainOpen   func(path string, kc *uintptr) int32
	accessCreate   func(descriptor, trusted uintptr, access *uintptr) int32
	accessACLs     func(access, tag uintptr) uintptr
	aclSetContents func(acl, apps, description uintptr, prompt uint16) int32

	// CFTypeRef constants and callback tables
	class, genericPassword, service, account, label, valueData, returnData       uintptr
	matchLimit, matchLimitOne, useKeychain, matchSearchList, attrAccess, decrypt uintptr
	cfTrue, dictKeyCB, dictValueCB, arrayCB                                      uintptr
}

// loadSecurity binds CoreFoundation and Security.
func loadSecurity() error {
	sec.once.Do(func() {
		open := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil && sec.err == nil {
				sec.err = fmt.Errorf("%w: %v", ErrUnsupported, err)
			}
			return h
		}
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		sf := open("/System/Library/Frameworks/Security.framework/Security")
		if sec.err != nil {
			return
		}
		fn := func(h uintptr, f any, name string) {
			if sec.err == nil {
				p, err := purego.Dlsym(h, name)
				if err != nil {
					sec.err = fmt.Errorf("%w: %s missing", ErrUnsupported, name)
					return
				}
				purego.RegisterFunc(f, p)
			}
		}
		// addr is a symbol's address; val reads the CFTypeRef stored there.
		addr := func(h uintptr, name string) uintptr {
			if sec.err != nil {
				return 0
			}
			p, err := purego.Dlsym(h, name)
			if err != nil || p == 0 {
				sec.err = fmt.Errorf("%w: %s missing", ErrUnsupported, name)
				return 0
			}
			return p
		}
		val := func(h uintptr, name string) uintptr {
			p := addr(h, name)
			if p == 0 {
				return 0
			}
			return **(**uintptr)(unsafe.Pointer(&p))
		}
		fn(cf, &sec.stringCreate, "CFStringCreateWithBytes")
		fn(cf, &sec.dataCreate, "CFDataCreate")
		fn(cf, &sec.dataLength, "CFDataGetLength")
		fn(cf, &sec.dataBytes, "CFDataGetBytePtr")
		fn(cf, &sec.dictCreate, "CFDictionaryCreate")
		fn(cf, &sec.arrayCreate, "CFArrayCreate")
		fn(cf, &sec.arrayCount, "CFArrayGetCount")
		fn(cf, &sec.arrayAt, "CFArrayGetValueAtIndex")
		fn(cf, &sec.release, "CFRelease")
		fn(sf, &sec.itemAdd, "SecItemAdd")
		fn(sf, &sec.itemCopy, "SecItemCopyMatching")
		fn(sf, &sec.itemUpdate, "SecItemUpdate")
		fn(sf, &sec.itemDelete, "SecItemDelete")
		fn(sf, &sec.keychainOpen, "SecKeychainOpen")
		fn(sf, &sec.accessCreate, "SecAccessCreate")
		fn(sf, &sec.accessACLs, "SecAccessCopyMatchingACLList")
		fn(sf, &sec.aclSetContents, "SecACLSetContents")
		sec.class = val(sf, "kSecClass")
		sec.genericPassword = val(sf, "kSecClassGenericPassword")
		sec.service = val(sf, "kSecAttrService")
		sec.account = val(sf, "kSecAttrAccount")
		sec.label = val(sf, "kSecAttrLabel")
		sec.valueData = val(sf, "kSecValueData")
		sec.returnData = val(sf, "kSecReturnData")
		sec.matchLimit = val(sf, "kSecMatchLimit")
		sec.matchLimitOne = val(sf, "kSecMatchLimitOne")
		sec.useKeychain = val(sf, "kSecUseKeychain")
		sec.matchSearchList = val(sf, "kSecMatchSearchList")
		sec.attrAccess = val(sf, "kSecAttrAccess")
		sec.decrypt = val(sf, "kSecACLAuthorizationDecrypt")
		sec.cfTrue = val(cf, "kCFBooleanTrue")
		sec.dictKeyCB = addr(cf, "kCFTypeDictionaryKeyCallBacks")
		sec.dictValueCB = addr(cf, "kCFTypeDictionaryValueCallBacks")
		sec.arrayCB = addr(cf, "kCFTypeArrayCallBacks")
	})
	return sec.err
}

// cfObjects releases the CoreFoundation objects one operation made.
type cfObjects []uintptr

func (c *cfObjects) keep(o uintptr) uintptr {
	if o != 0 {
		*c = append(*c, o)
	}
	return o
}

func (c cfObjects) release() {
	for i := len(c) - 1; i >= 0; i-- {
		sec.release(c[i])
	}
}

func (c *cfObjects) str(s string) uintptr {
	b := []byte(s)
	if len(b) == 0 {
		b = []byte{0}
		return c.keep(sec.stringCreate(0, &b[0], 0, kCFStringEncodingUTF8, false))
	}
	return c.keep(sec.stringCreate(0, &b[0], len(b), kCFStringEncodingUTF8, false))
}

func (c *cfObjects) data(b []byte) uintptr {
	if len(b) == 0 {
		return c.keep(sec.dataCreate(0, nil, 0))
	}
	return c.keep(sec.dataCreate(0, &b[0], len(b)))
}

func (c *cfObjects) dict(kv ...uintptr) uintptr {
	n := len(kv) / 2
	keys, vals := make([]uintptr, n), make([]uintptr, n)
	for i := 0; i < n; i++ {
		keys[i], vals[i] = kv[2*i], kv[2*i+1]
	}
	return c.keep(sec.dictCreate(0, &keys[0], &vals[0], n, sec.dictKeyCB, sec.dictValueCB))
}

func (c *cfObjects) array(vals ...uintptr) uintptr {
	return c.keep(sec.arrayCreate(0, &vals[0], len(vals), sec.arrayCB))
}

// store is the keychain to use: 0 the default; with RIMARCHO_KEYCHAIN its file, opened for the
// operation; under tests without one, none at all (ok false).
func store(c *cfObjects) (kc uintptr, ok bool, err error) {
	path := os.Getenv(KeychainEnv)
	if path == "" {
		return 0, !testing.Testing(), nil
	}
	if _, err := os.Stat(path); err != nil {
		return 0, false, ErrNoKeyring // never asks to make one
	}
	if st := sec.keychainOpen(path, &kc); st != errSecSuccess {
		return 0, false, statusError(st)
	}
	return c.keep(kc), true, nil
}

// query is the search for one item: class, service and account, in the chosen keychain.
func query(c *cfObjects, kc uintptr, target string, extra ...uintptr) uintptr {
	kv := []uintptr{sec.class, sec.genericPassword, sec.service, c.str(target), sec.account, c.str("RimArcho")}
	if kc != 0 {
		kv = append(kv, sec.matchSearchList, c.array(kc))
	}
	return c.dict(append(kv, extra...)...)
}

func statusError(st int32) error {
	switch st {
	case errSecItemNotFound:
		return ErrNotFound
	case errSecInteractionNotAllowed, errSecNoDefaultKeychain, errSecNoSuchKeychain, errSecAuthFailed, errSecUserCanceled:
		return ErrNoKeyring
	}
	return fmt.Errorf("keychain error %d", st)
}

// anyProgram is an access list that lets the user's programs read the item without a prompt.
func anyProgram(c *cfObjects, target string) (uintptr, error) {
	var access uintptr
	if st := sec.accessCreate(c.str(target), 0, &access); st != errSecSuccess {
		return 0, statusError(st)
	}
	c.keep(access)
	acls := c.keep(sec.accessACLs(access, sec.decrypt))
	for i := 0; acls != 0 && i < sec.arrayCount(acls); i++ {
		if st := sec.aclSetContents(sec.arrayAt(acls, i), 0, c.str(target), 0); st != errSecSuccess {
			return 0, statusError(st)
		}
	}
	return access, nil
}

func set(target, value string) error {
	if err := loadSecurity(); err != nil {
		return err
	}
	var c cfObjects
	defer c.release()
	kc, ok, err := store(&c)
	if err != nil {
		return err
	}
	if !ok {
		return ErrUnsupported
	}
	b := []byte(value)
	defer clear(b)
	data := c.data(b)
	st := sec.itemUpdate(query(&c, kc, target), c.dict(sec.valueData, data))
	if st == errSecItemNotFound {
		access, err := anyProgram(&c, target)
		if err != nil {
			return err
		}
		kv := []uintptr{sec.class, sec.genericPassword, sec.service, c.str(target), sec.account, c.str("RimArcho"),
			sec.label, c.str(target), sec.valueData, data, sec.attrAccess, access}
		if kc != 0 {
			kv = append(kv, sec.useKeychain, kc)
		}
		st = sec.itemAdd(c.dict(kv...), nil)
	}
	if st != errSecSuccess {
		return statusError(st)
	}
	return nil
}

func get(target string) (string, error) {
	if err := loadSecurity(); err != nil {
		return "", ErrNotFound
	}
	var c cfObjects
	defer c.release()
	kc, ok, err := store(&c)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrNotFound
	}
	var out uintptr
	if st := sec.itemCopy(query(&c, kc, target, sec.returnData, sec.cfTrue, sec.matchLimit, sec.matchLimitOne), &out); st != errSecSuccess {
		return "", statusError(st)
	}
	c.keep(out)
	n := sec.dataLength(out)
	if n == 0 {
		return "", nil
	}
	p := sec.dataBytes(out)
	return string(unsafe.Slice(*(**byte)(unsafe.Pointer(&p)), n)), nil
}

func del(target string) error {
	if err := loadSecurity(); err != nil {
		return nil
	}
	var c cfObjects
	defer c.release()
	kc, ok, err := store(&c)
	if err != nil || !ok {
		return err
	}
	if st := sec.itemDelete(query(&c, kc, target)); st != errSecSuccess && st != errSecItemNotFound {
		return statusError(st)
	}
	return nil
}
