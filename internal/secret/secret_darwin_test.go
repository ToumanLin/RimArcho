package secret

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
)

// throwawayKeychain creates a keychain file with a random password in a temporary folder,
// points the store at it (RIMARCHO_KEYCHAIN) and deletes it when the test ends. The user's own
// keychains are never touched. Through the Security framework: the password is never on a
// command line.
func throwawayKeychain(t *testing.T) string {
	t.Helper()
	if err := loadSecurity(); err != nil {
		t.Skip(err)
	}
	var create func(path string, n uint32, pw []byte, prompt bool, access uintptr, kc *uintptr) int32
	var remove func(kc uintptr) int32
	var interaction func(allowed bool) int32
	purego.RegisterLibFunc(&create, mustOpen(t), "SecKeychainCreate")
	purego.RegisterLibFunc(&remove, mustOpen(t), "SecKeychainDelete")
	purego.RegisterLibFunc(&interaction, mustOpen(t), "SecKeychainSetUserInteractionAllowed")
	// No keychain dialog may appear on the machine's screen during a test: a call that would
	// ask fails instead.
	if st := interaction(false); st != errSecSuccess {
		t.Fatalf("SecKeychainSetUserInteractionAllowed: %d", st)
	}
	pw := make([]byte, 24)
	rand.Read(pw)
	pass := []byte(base64.RawURLEncoding.EncodeToString(pw))
	path := filepath.Join(t.TempDir(), "rimarcho-test.keychain-db")
	var kc uintptr
	if st := create(path, uint32(len(pass)), pass, false, 0, &kc); st != errSecSuccess {
		t.Fatalf("SecKeychainCreate: %d", st)
	}
	clear(pass)
	t.Cleanup(func() {
		if st := remove(kc); st != errSecSuccess {
			t.Errorf("SecKeychainDelete: %d", st)
		}
		sec.release(kc)
	})
	t.Setenv(KeychainEnv, path)
	return path
}

func mustOpen(t *testing.T) uintptr {
	h, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// 15 §3.1 on macOS: a secret goes into the keychain as a generic password item and comes back;
// setting it again replaces it; deleting it twice is fine; a missing one is ErrNotFound.
func TestKeychainRoundTrip(t *testing.T) {
	path := throwawayKeychain(t)
	const name = "test/round-trip"
	if _, err := Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get before Set = %v", err)
	}
	if err := Set(name, "synthetic-key-1 ü"); err != nil {
		t.Fatal(err)
	}
	if v, err := Get(name); err != nil || v != "synthetic-key-1 ü" {
		t.Fatalf("Get = %q, %v", v, err)
	}
	if err := Set(name, "synthetic-key-2"); err != nil {
		t.Fatal(err)
	}
	if v, err := Get(name); err != nil || v != "synthetic-key-2" {
		t.Fatalf("Get after replace = %q, %v", v, err)
	}
	if err := Set("test/other", "x"); err != nil {
		t.Fatal(err)
	}
	if err := Delete(name); err != nil {
		t.Fatal(err)
	}
	if err := Delete(name); err != nil {
		t.Fatalf("second Delete = %v", err)
	}
	if _, err := Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after Delete = %v", err)
	}
	if v, err := Get("test/other"); err != nil || v != "x" {
		t.Fatalf("the other item: %q, %v", v, err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
		t.Fatalf("the items are not in the throwaway keychain: %v", err)
	}
}

// The item's access list lets any of the user's programs read it without a prompt (archo,
// rimarcho and the next update's build are different programs to the keychain): every list
// that allows decrypting names no programs.
func TestKeychainAnyProgramReads(t *testing.T) {
	throwawayKeychain(t)
	if err := Set("test/acl", "x"); err != nil {
		t.Fatal(err)
	}
	var copyAccess func(item uintptr, access *uintptr) int32
	var copyContents func(acl uintptr, apps, desc *uintptr, prompt *uint16) int32
	purego.RegisterLibFunc(&copyAccess, mustOpen(t), "SecKeychainItemCopyAccess")
	purego.RegisterLibFunc(&copyContents, mustOpen(t), "SecACLCopyContents")
	retRef := mustSymbol(t, "kSecReturnRef")
	var c cfObjects
	defer c.release()
	kc, _, err := store(&c)
	if err != nil {
		t.Fatal(err)
	}
	var item uintptr
	if st := sec.itemCopy(query(&c, kc, Prefix+"test/acl", retRef, sec.cfTrue), &item); st != errSecSuccess {
		t.Fatalf("SecItemCopyMatching: %d", st)
	}
	c.keep(item)
	var access uintptr
	if st := copyAccess(item, &access); st != errSecSuccess {
		t.Fatalf("SecKeychainItemCopyAccess: %d", st)
	}
	c.keep(access)
	acls := c.keep(sec.accessACLs(access, sec.decrypt))
	if acls == 0 || sec.arrayCount(acls) == 0 {
		t.Fatal("no access list allows decrypting")
	}
	for i := 0; i < sec.arrayCount(acls); i++ {
		var apps, desc uintptr
		var prompt uint16
		if st := copyContents(sec.arrayAt(acls, i), &apps, &desc, &prompt); st != errSecSuccess {
			t.Fatalf("SecACLCopyContents: %d", st)
		}
		c.keep(desc)
		if apps != 0 {
			c.keep(apps)
			t.Fatalf("access list %d names %d programs; want any program", i, sec.arrayCount(apps))
		}
	}
}

func mustSymbol(t *testing.T, name string) uintptr {
	p, err := purego.Dlsym(mustOpen(t), name)
	if err != nil {
		t.Fatal(err)
	}
	return **(**uintptr)(unsafe.Pointer(&p))
}

// Under tests with no throwaway keychain the store never reaches the user's keychains.
func TestKeychainUntouchedByTests(t *testing.T) {
	t.Setenv(KeychainEnv, "")
	if err := Set("test/never", "x"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Set = %v", err)
	}
	if _, err := Get("test/never"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v", err)
	}
	if err := Delete("test/never"); err != nil {
		t.Fatalf("Delete = %v", err)
	}
}

// A keychain file that does not exist is no keychain: Set says so.
func TestKeychainMissing(t *testing.T) {
	throwawayKeychain(t) // for the no-dialog setting
	t.Setenv(KeychainEnv, filepath.Join(t.TempDir(), "none.keychain-db"))
	if err := Set("test/x", "x"); !errors.Is(err, ErrNoKeyring) && !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Set = %v", err)
	}
}
