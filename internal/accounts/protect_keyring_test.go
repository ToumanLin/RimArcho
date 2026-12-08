//go:build linux || darwin

package accounts

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/secret"
)

// memKeys is a keyring in memory (keyStore); nil keys: no keyring at all.
func memKeys(t *testing.T, keys map[string]string) {
	t.Helper()
	old := keyStore
	t.Cleanup(func() { keyStore = old })
	keyStore.get = func(n string) (string, error) {
		if keys == nil {
			return "", secret.ErrNotFound
		}
		if v, ok := keys[n]; ok {
			return v, nil
		}
		return "", secret.ErrNotFound
	}
	keyStore.set = func(n, v string) error {
		if keys == nil {
			return secret.ErrNoKeyring
		}
		keys[n] = v
		return nil
	}
	keyStore.del = func(n string) error { delete(keys, n); return nil }
}

// 11 §4 on Linux and macOS: the session file is sealed under a key kept in the keyring, one key per
// accounts folder; it opens only with that key, and forgetting the session deletes the key.
func TestRule11LinuxSessionSealedWithKeyringKey(t *testing.T) {
	keys := map[string]string{}
	memKeys(t, keys)
	dir := filepath.Join(t.TempDir(), "accounts")
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.capture([]*http.Cookie{{Name: "ips4_member_id", Value: "synthetic-42", Domain: ".loverslab.com", Path: "/", Expires: time.Now().Add(time.Hour)}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "loverslab.session"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("synthetic-42")) || !bytes.HasPrefix(b, sealMagic) {
		t.Fatalf("session file is not sealed: %q", b)
	}
	if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
		t.Fatalf("accounts folder mode %v", fi.Mode().Perm())
	}
	if len(keys) != 1 {
		t.Fatalf("keyring holds %d keys", len(keys))
	}
	again, err := Open(dir)
	if err != nil || !again.HasCookies() {
		t.Fatalf("reopened session: %v, cookies %v", err, again != nil && again.HasCookies())
	}
	other := filepath.Join(t.TempDir(), "accounts")
	if sessionKeyName(other) == sessionKeyName(dir) {
		t.Fatal("two homes share a key")
	}
	if err := Forget(dir); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 0 {
		t.Fatal("forgetting the session left its key in the keyring")
	}
}

// A session sealed under another key (or a lost one) does not open.
func TestLinuxSessionWrongKey(t *testing.T) {
	keys := map[string]string{}
	memKeys(t, keys)
	dir := t.TempDir()
	sealed, err := protect(dir, []byte("x"))
	if err != nil {
		t.Fatal(err)
	}
	for k := range keys {
		delete(keys, k)
	}
	if _, err := unprotect(dir, sealed); !errors.Is(err, ErrSession) {
		t.Fatalf("without its key: %v", err)
	}
	if _, err := protect(dir, []byte("y")); err != nil {
		t.Fatal(err)
	}
	if _, err := unprotect(dir, sealed); !errors.Is(err, ErrSession) {
		t.Fatalf("under a new key: %v", err)
	}
}

// Without a keyring there is no session: saving refuses and says why, and the login window
// does not open (keyringReady), so the player never signs in for nothing.
func TestLinuxSessionNeedsKeyring(t *testing.T) {
	memKeys(t, nil)
	dir := filepath.Join(t.TempDir(), "accounts")
	if err := keyringReady(dir); err == nil || err.Error() != errNoKeyring.Error() {
		t.Fatalf("keyringReady = %v", err)
	}
	s, _ := Open(dir)
	err := s.capture([]*http.Cookie{{Name: "a", Value: "b", Domain: ".loverslab.com", Path: "/"}})
	if err == nil || err.Error() != errNoKeyring.Error() {
		t.Fatalf("save without a keyring = %v", err)
	}
	if _, e := os.Stat(filepath.Join(dir, "loverslab.session")); !os.IsNotExist(e) {
		t.Fatal("a session file was written without a keyring")
	}
}

// The real keyring, only where RIMARCHO_REAL_KEYRING=1 (the Linux test VM); on macOS the
// keychain that RIMARCHO_KEYCHAIN names (a throwaway one, never the login keychain).
func TestLinuxSessionRealKeyring(t *testing.T) {
	if os.Getenv("RIMARCHO_REAL_KEYRING") != "1" {
		t.Skip("set RIMARCHO_REAL_KEYRING=1 to use this desktop's keyring")
	}
	dir := filepath.Join(t.TempDir(), "accounts")
	t.Cleanup(func() { forgetKey(dir) })
	sealed, err := protect(dir, []byte("synthetic session"))
	if err != nil && err.Error() == errNoKeyring.Error() {
		t.Skip("this desktop has no default keyring")
	}
	if err != nil {
		t.Fatal(err)
	}
	got, err := unprotect(dir, sealed)
	if err != nil || string(got) != "synthetic session" {
		t.Fatalf("unprotect = %q, %v", got, err)
	}
}

// A session the login window saved on this desktop, only where RIMARCHO_REAL_SESSION names its
// folder (the Linux test VM, the Mac with RIMARCHO_KEYCHAIN): it opens with the keyring's key; then it is forgotten, key and all.
// Only cookie names are printed, never values.
func TestLinuxSessionRealWindow(t *testing.T) {
	dir := os.Getenv("RIMARCHO_REAL_SESSION")
	if dir == "" {
		t.Skip("set RIMARCHO_REAL_SESSION to a folder the login window saved")
	}
	s, err := Open(dir)
	if err != nil || !s.exists {
		t.Fatalf("Open = %v (saved %v)", err, s != nil && s.exists)
	}
	var names []string
	for _, c := range s.cookies {
		names = append(names, c.Name+"@"+c.Domain)
	}
	t.Logf("state %q, %d cookies: %v", s.Status().State, len(names), names)
	if err := Forget(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := keyStore.get(sessionKeyName(dir)); !errors.Is(err, secret.ErrNotFound) {
		t.Fatalf("the key stayed in the keyring: %v", err)
	}
}
