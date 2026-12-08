package accounts

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/ToumanLin/RimArcho/internal/secret"
)

// The real login window, only where RIMARCHO_REAL_LOGIN_WINDOW=1 (the Mac, signed in at its
// screen): AppKit needs the main thread, which only TestMain has, so the window runs there
// before the tests. It opens the site's login page, closes itself once the page has loaded,
// and saves the logged-out cookies as a sealed session under a key in a throwaway keychain;
// the session reopens, then is forgotten with its key. No account is signed in.
var realWindow = os.Getenv("RIMARCHO_REAL_LOGIN_WINDOW") == "1"

var realWindowResult error

func init() {
	if realWindow {
		runtime.LockOSThread()
	}
}

func TestMain(m *testing.M) {
	if realWindow {
		realWindowResult = runRealWindow()
	}
	os.Exit(m.Run())
}

func TestMacLoginWindowReal(t *testing.T) {
	if !realWindow {
		t.Skip("set RIMARCHO_REAL_LOGIN_WINDOW=1 on a Mac's screen session")
	}
	if realWindowResult != nil {
		t.Fatal(realWindowResult)
	}
}

func runRealWindow() error {
	sf, err := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return err
	}
	var create func(path string, n uint32, pw []byte, prompt bool, access uintptr, kc *uintptr) int32
	var remove func(kc uintptr) int32
	var interaction func(allowed bool) int32
	purego.RegisterLibFunc(&create, sf, "SecKeychainCreate")
	purego.RegisterLibFunc(&remove, sf, "SecKeychainDelete")
	purego.RegisterLibFunc(&interaction, sf, "SecKeychainSetUserInteractionAllowed")
	interaction(false) // no keychain dialog on the screen
	tmp, err := os.MkdirTemp("", "rimarcho-login-window-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	pw := make([]byte, 24)
	rand.Read(pw)
	pass := []byte(base64.RawURLEncoding.EncodeToString(pw))
	var kc uintptr
	if st := create(filepath.Join(tmp, "throwaway.keychain-db"), uint32(len(pass)), pass, false, 0, &kc); st != 0 {
		return fmt.Errorf("SecKeychainCreate: %d", st)
	}
	defer remove(kc)
	os.Setenv(secret.KeychainEnv, filepath.Join(tmp, "throwaway.keychain-db"))

	dir := filepath.Join(tmp, "accounts")
	s, err := Open(dir)
	if err != nil {
		return err
	}
	s.title = "RimArcho test window (closes itself)"
	start := time.Now()
	var loaded time.Time
	var refused int
	loginTick = func(w *macLogin) {
		refused = w.refused
		if w.closing {
			return
		}
		if loaded.IsZero() && !objc.Send[bool](w.view, objc.RegisterName("isLoading")) && goString(msg(msg(w.view, "URL"), "absoluteString")) != "" {
			loaded = time.Now()
		}
		if !loaded.IsZero() && time.Since(loaded) > 3*time.Second || time.Since(start) > 60*time.Second {
			windowShouldClose(0, 0, 0)
		}
	}
	defer func() { loginTick = nil }()
	err = s.login(false)
	fmt.Printf("login window: loaded after %v, %d navigations refused, err %v\n", loaded.Sub(start).Round(time.Millisecond), refused, err)
	if loaded.IsZero() {
		return errors.New("the login page never finished loading")
	}
	if err != nil {
		return fmt.Errorf("saving the session: %w", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "loverslab.session"))
	if err != nil || !bytes.HasPrefix(b, sealMagic) {
		return fmt.Errorf("no sealed session: %v", err)
	}
	again, err := Open(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, c := range again.cookies {
		names = append(names, c.Name+"@"+c.Domain)
	}
	fmt.Printf("sealed session reopened: %d cookies %v (values not shown)\n", len(names), names)
	if err := Forget(dir); err != nil {
		return err
	}
	if _, err := keyStore.get(sessionKeyName(dir)); !errors.Is(err, secret.ErrNotFound) {
		return fmt.Errorf("the key stayed in the keychain: %v", err)
	}
	return nil
}
