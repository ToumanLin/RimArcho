//go:build linux || darwin

package accounts

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ToumanLin/RimArcho/internal/secret"
)

// On Linux and macOS the session file is sealed with AES-256-GCM under a random key that lives
// in the desktop's keyring (Secret Service, secret_linux.go) or the keychain (secret_darwin.go),
// as DPAPI keeps the key out of the file on Windows. Without a keyring there is no session: protect refuses before anything is
// written, and the login window does not open (keyringReady).

// sessionKeyName is the keyring item holding the key of the accounts folder dir
// ("RimArcho/accounts-session-key/<hash of the folder>"): each RimArcho home has its own, and
// forgetting the sessions (or uninstalling) deletes it.
func sessionKeyName(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	h := sha256.Sum256([]byte(filepath.Clean(dir)))
	return "accounts-session-key/" + hex.EncodeToString(h[:8])
}

// sealMagic starts every sealed session file.
var sealMagic = []byte("RAS1")

// errNoKeyring is the helper-log stage when no keyring can hold the session's key.
var errNoKeyring = helperFailure(noKeyringStage(), 0)

func noKeyringStage() string {
	if runtime.GOOS == "darwin" {
		return "No keychain to protect the session. Unlock the login keychain in Keychain Access."
	}
	return "No keyring to protect the session. Start GNOME Keyring or KWallet and unlock it."
}

// keyStore reads and writes the session key (tests replace it).
var keyStore = struct {
	get func(string) (string, error)
	set func(string, string) error
	del func(string) error
}{secret.Get, secret.Set, secret.Delete}

// sessionKey returns dir's key, making and storing one when create and none exists.
func sessionKey(dir string, create bool) ([]byte, error) {
	v, err := keyStore.get(sessionKeyName(dir))
	switch {
	case err == nil:
		if k, e := base64.StdEncoding.DecodeString(v); e == nil && len(k) == 32 {
			return k, nil
		}
		if !create {
			return nil, ErrSession
		}
	case !errors.Is(err, secret.ErrNotFound):
		return nil, errNoKeyring // a locked keyring whose prompt was dismissed
	case !create:
		return nil, ErrSession
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, ErrSession
	}
	if err := keyStore.set(sessionKeyName(dir), base64.StdEncoding.EncodeToString(k)); err != nil {
		return nil, errNoKeyring
	}
	return k, nil
}

// keyringReady: the keyring can hold the session's key (the login window opens only then).
func keyringReady(dir string) error {
	_, err := sessionKey(dir, true)
	return err
}

// forgetKey deletes dir's key from the keyring.
func forgetKey(dir string) { _ = keyStore.del(sessionKeyName(dir)) }

func sealer(dir string, create bool) (cipher.AEAD, error) {
	k, err := sessionKey(dir, create)
	if err != nil {
		return nil, err
	}
	defer clear(k)
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, ErrSession
	}
	return cipher.NewGCM(block)
}

func protect(dir string, b []byte) ([]byte, error) {
	g, err := sealer(dir, true)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, ErrSession
	}
	out := append(append([]byte(nil), sealMagic...), nonce...)
	return g.Seal(out, nonce, b, sealMagic), nil
}

func unprotect(dir string, b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, sealMagic) {
		return nil, ErrSession
	}
	g, err := sealer(dir, false)
	if err != nil {
		return nil, ErrSession
	}
	b = b[len(sealMagic):]
	if len(b) < g.NonceSize() {
		return nil, ErrSession
	}
	out, err := g.Open(nil, b[:g.NonceSize()], b[g.NonceSize():], sealMagic)
	if err != nil {
		return nil, ErrSession
	}
	return out, nil
}

// privateDir makes dir readable by this user only.
func privateDir(dir string) error {
	if err := safePath(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.Chmod(dir, 0o700)
}
