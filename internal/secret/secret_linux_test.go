package secret

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// fakeSS is an in-memory Secret Service on a fake session bus: one default collection that
// starts locked, unlocked through a prompt that completes (or is dismissed) when run.
type fakeSS struct {
	mu           sync.Mutex
	items        map[dbus.ObjectPath]*fakeItem
	next         int
	locked       bool
	dismiss      bool // prompts are dismissed instead of completed
	noDefault    bool
	created      bool // a CreateCollection prompt is pending
	refuseCreate bool
	creates      int
	prompts      int
	sessions     int
	plainOnly    bool
	sigs         []chan<- *dbus.Signal
}

type fakeItem struct {
	attrs map[string]string
	value []byte
}

const fakeColl = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")

func newFakeSS(t *testing.T) *fakeSS {
	f := &fakeSS{items: map[dbus.ObjectPath]*fakeItem{}, locked: true, plainOnly: true}
	old := connectBus
	connectBus = func() (ssBus, error) { return f, nil }
	t.Cleanup(func() { connectBus = old })
	return f
}

func (f *fakeSS) Object(dest string, path dbus.ObjectPath) dbus.BusObject {
	return &fakeObj{f: f, dest: dest, path: path}
}
func (f *fakeSS) AddMatchSignal(...dbus.MatchOption) error    { return nil }
func (f *fakeSS) RemoveMatchSignal(...dbus.MatchOption) error { return nil }
func (f *fakeSS) Signal(ch chan<- *dbus.Signal) {
	f.mu.Lock()
	f.sigs = append(f.sigs, ch)
	f.mu.Unlock()
}
func (f *fakeSS) RemoveSignal(chan<- *dbus.Signal) {
	f.mu.Lock()
	f.sigs = nil
	f.mu.Unlock()
}
func (f *fakeSS) Close() error { return nil }

type fakeObj struct {
	dbus.BusObject
	f    *fakeSS
	dest string
	path dbus.ObjectPath
}

func reply(body ...any) *dbus.Call { return &dbus.Call{Body: body} }
func fail(err error) *dbus.Call    { return &dbus.Call{Err: err} }

func (o *fakeObj) GetProperty(p string) (dbus.Variant, error) {
	o.f.mu.Lock()
	defer o.f.mu.Unlock()
	if o.path == fakeColl && p == ssCollection+".Locked" {
		return dbus.MakeVariant(o.f.locked), nil
	}
	return dbus.Variant{}, errors.New("no such property")
}

func (o *fakeObj) Call(method string, _ dbus.Flags, args ...any) *dbus.Call {
	f := o.f
	if o.dest != ssName {
		return fail(dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"})
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch method {
	case ssService + ".OpenSession":
		if args[0] != "plain" {
			return fail(dbus.Error{Name: "org.freedesktop.DBus.Error.NotSupported"})
		}
		f.sessions++
		return reply(dbus.MakeVariant(""), dbus.ObjectPath(fmt.Sprintf("/org/freedesktop/secrets/session/s%d", f.sessions)))
	case "org.freedesktop.Secret.Session.Close":
		return reply()
	case ssService + ".ReadAlias":
		if f.noDefault {
			return reply(dbus.ObjectPath("/"))
		}
		return reply(fakeColl)
	case ssService + ".CreateCollection":
		f.creates++
		if f.refuseCreate {
			return fail(dbus.Error{Name: "org.freedesktop.DBus.Error.NotSupported"})
		}
		f.created = true
		return reply(dbus.ObjectPath("/"), dbus.ObjectPath("/org/freedesktop/secrets/prompt/p2"))
	case ssService + ".SearchItems":
		want := args[0].(map[string]string)
		var hits []dbus.ObjectPath
		for p, it := range f.items {
			if it.attrs["application"] == want["application"] && it.attrs["name"] == want["name"] {
				hits = append(hits, p)
			}
		}
		if f.locked {
			return reply([]dbus.ObjectPath{}, hits)
		}
		return reply(hits, []dbus.ObjectPath{})
	case ssService + ".Unlock":
		if !f.locked {
			return reply(args[0], dbus.ObjectPath("/"))
		}
		return reply([]dbus.ObjectPath{}, dbus.ObjectPath("/org/freedesktop/secrets/prompt/p1"))
	case ssPrompt + ".Prompt":
		f.prompts++
		dismissed := f.dismiss
		result := dbus.MakeVariant([]dbus.ObjectPath{fakeColl})
		if f.created { // the new keyring's prompt: its path
			f.created, f.noDefault, f.locked = false, dismissed, dismissed
			result = dbus.MakeVariant(fakeColl)
		} else if !dismissed {
			f.locked = false
		}
		sig := &dbus.Signal{Path: o.path, Name: ssPrompt + ".Completed", Body: []any{dismissed, result}}
		for _, ch := range f.sigs {
			ch <- sig
		}
		return reply()
	case ssCollection + ".CreateItem":
		if f.locked {
			return fail(dbus.Error{Name: "org.freedesktop.Secret.Error.IsLocked"})
		}
		props := args[0].(map[string]dbus.Variant)
		at := props[ssItem+".Attributes"].Value().(map[string]string)
		s := args[1].(ssSecret)
		if !strings.HasPrefix(string(s.Session), "/org/freedesktop/secrets/session/") {
			return fail(errors.New("no session"))
		}
		for p, it := range f.items {
			if args[2].(bool) && it.attrs["name"] == at["name"] && it.attrs["application"] == at["application"] {
				it.value = append([]byte(nil), s.Value...)
				return reply(p, dbus.ObjectPath("/"))
			}
		}
		f.next++
		p := dbus.ObjectPath(fmt.Sprintf("%s/%d", fakeColl, f.next))
		f.items[p] = &fakeItem{attrs: at, value: append([]byte(nil), s.Value...)}
		return reply(p, dbus.ObjectPath("/"))
	case ssItem + ".GetSecret":
		it := f.items[o.path]
		if it == nil || f.locked {
			return fail(dbus.Error{Name: "org.freedesktop.Secret.Error.NoSuchObject"})
		}
		return reply(ssSecret{Session: args[0].(dbus.ObjectPath), Value: append([]byte(nil), it.value...), ContentType: "text/plain"})
	case ssItem + ".Delete":
		delete(f.items, o.path)
		return reply(dbus.ObjectPath("/"))
	case ssPrompt + ".Dismiss":
		return reply()
	}
	return fail(fmt.Errorf("fake Secret Service: no method %s", method))
}

// The Linux store keeps RimArcho's secrets in the Secret Service's default keyring under
// application=RimArcho, unlocking a locked keyring through its prompt (secret_linux.go).
func TestSecretServiceRoundTrip(t *testing.T) {
	f := newFakeSS(t)
	if _, err := Get("agent-api-key"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get before Set = %v, want ErrNotFound", err)
	}
	if err := Set("agent-api-key", "sk-test-schlüssel-123"); err != nil {
		t.Fatal(err)
	}
	if f.prompts != 1 {
		t.Fatalf("the locked keyring was unlocked through %d prompts, want 1", f.prompts)
	}
	got, err := Get("agent-api-key")
	if err != nil || got != "sk-test-schlüssel-123" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if err := Set("agent-api-key", "second"); err != nil {
		t.Fatal(err)
	}
	if len(f.items) != 1 {
		t.Fatalf("Set again made %d items, want the one replaced", len(f.items))
	}
	for _, it := range f.items {
		if it.attrs["application"] != "RimArcho" || it.attrs["name"] != Prefix+"agent-api-key" {
			t.Fatalf("item attributes = %v", it.attrs)
		}
	}
	if got, _ := Get("agent-api-key"); got != "second" {
		t.Fatalf("replaced value = %q", got)
	}
	if err := Delete("agent-api-key"); err != nil {
		t.Fatal(err)
	}
	if _, err := Get("agent-api-key"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if err := Delete("agent-api-key"); err != nil {
		t.Fatalf("second delete: %v", err)
	}
}

// Where the desktop has no default keyring (a login without a password never made one), Set
// asks the Secret Service to make it, as libsecret does; the desktop asks the player for its
// password, and the secret goes into the new keyring.
func TestSecretServiceMakesDefaultKeyring(t *testing.T) {
	f := newFakeSS(t)
	f.noDefault, f.locked = true, false
	if err := Set("k", "v"); err != nil {
		t.Fatal(err)
	}
	if f.creates != 1 || len(f.items) != 1 {
		t.Fatalf("made %d keyrings, stored %d items", f.creates, len(f.items))
	}
	if got, err := Get("k"); err != nil || got != "v" {
		t.Fatalf("Get = %q, %v", got, err)
	}
}

// A dismissed unlock prompt leaves the secret unread and unwritten, with an error that says so.
func TestSecretServiceDismissedPrompt(t *testing.T) {
	f := newFakeSS(t)
	f.dismiss = true
	err := Set("k", "v")
	if err == nil || !strings.Contains(err.Error(), "locked") {
		t.Fatalf("Set with a dismissed prompt = %v", err)
	}
	if len(f.items) != 0 {
		t.Fatal("an item was written into a locked keyring")
	}
}

// Without a Secret Service on the bus, or without a default keyring, Set refuses with
// ErrNoKeyring (an ErrUnsupported) and never writes elsewhere; Get finds nothing.
func TestSecretServiceNoKeyring(t *testing.T) {
	old := connectBus
	t.Cleanup(func() { connectBus = old })
	connectBus = func() (ssBus, error) { return nil, errors.New("no session bus") }
	if err := Set("k", "v"); !errors.Is(err, ErrNoKeyring) || !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Set without a bus = %v", err)
	}
	if _, err := Get("k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get without a bus = %v", err)
	}
	if err := Delete("k"); err != nil {
		t.Fatalf("Delete without a bus = %v", err)
	}
	f := newFakeSS(t)
	f.noDefault, f.refuseCreate = true, true
	if err := Set("k", "v"); !errors.Is(err, ErrNoKeyring) {
		t.Fatalf("Set without a default keyring = %v", err)
	}
	f.refuseCreate, f.dismiss = false, true
	if err := Set("k", "v"); !errors.Is(err, ErrNoKeyring) || len(f.items) != 0 {
		t.Fatalf("Set when the player dismissed making a keyring = %v", err)
	}
	connectBus = func() (ssBus, error) { return &otherBus{f}, nil }
	if err := Set("k", "v"); !errors.Is(err, ErrNoKeyring) {
		t.Fatalf("Set with no Secret Service on the bus = %v", err)
	}
}

// otherBus is a session bus where nobody owns org.freedesktop.secrets.
type otherBus struct{ *fakeSS }

func (b *otherBus) Object(string, dbus.ObjectPath) dbus.BusObject {
	return &fakeObj{f: b.fakeSS, dest: "nobody"}
}

// An unanswered prompt is dismissed after promptWait.
func TestSecretServicePromptTimeout(t *testing.T) {
	f := newFakeSS(t)
	old := promptWait
	promptWait = 50 * time.Millisecond
	t.Cleanup(func() { promptWait = old })
	f.mu.Lock()
	f.sigs = nil
	f.mu.Unlock()
	connectBus = func() (ssBus, error) { return &silentBus{f}, nil }
	if err := Set("k", "v"); err == nil || !strings.Contains(err.Error(), "nobody answered") {
		t.Fatalf("Set with an unanswered prompt = %v", err)
	}
}

// silentBus never delivers signals.
type silentBus struct{ *fakeSS }

func (b *silentBus) Signal(chan<- *dbus.Signal) {}

// The desktop's real Secret Service, only where RIMARCHO_REAL_KEYRING=1 (the Linux test VM): a
// round trip under a name no player setting uses, removed afterwards.
func TestSecretServiceRealKeyring(t *testing.T) {
	if os.Getenv("RIMARCHO_REAL_KEYRING") != "1" {
		t.Skip("set RIMARCHO_REAL_KEYRING=1 to use this desktop's keyring")
	}
	// the in-memory session keyring: nothing stays in the desktop's own keyrings
	old := storeAlias
	storeAlias = "session"
	t.Cleanup(func() { storeAlias = old })
	const name = "test/secret-roundtrip"
	t.Cleanup(func() { _ = Delete(name) })
	if err := Set(name, "sk-test-schlüssel-123"); err != nil {
		t.Fatal(err)
	}
	if got, err := Get(name); err != nil || got != "sk-test-schlüssel-123" {
		t.Fatalf("Get = %q, %v", got, err)
	}
	if err := Set(name, "second"); err != nil {
		t.Fatal(err)
	}
	if got, _ := Get(name); got != "second" {
		t.Fatalf("replaced value = %q", got)
	}
	if err := Delete(name); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}
