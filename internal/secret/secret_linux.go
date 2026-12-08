package secret

import (
	"errors"
	"fmt"
	"time"

	"github.com/godbus/dbus/v5"
)

// On Linux the store is the desktop's keyring through the freedesktop Secret Service API on
// the session D-Bus (GNOME Keyring, KWallet, KeePassXC): libsecret's protocol, spoken in pure
// Go (no cgo, 17 §1). Items carry the attributes application=RimArcho and name=<the name>, and
// go into the default collection. Without a Secret Service, or without a default keyring to
// write to, Set refuses with ErrNoKeyring; it never falls back to a file. A locked keyring is
// unlocked through the desktop's own prompt.

// ErrNoKeyring is returned where Linux has no Secret Service (no keyring daemon on the session
// bus) or no default keyring to store into. It wraps ErrUnsupported.
var ErrNoKeyring = fmt.Errorf("%w: no keyring; start GNOME Keyring, KWallet or another Secret Service and unlock it", ErrUnsupported)

const (
	ssName       = "org.freedesktop.secrets"
	ssPath       = dbus.ObjectPath("/org/freedesktop/secrets")
	ssService    = "org.freedesktop.Secret.Service"
	ssCollection = "org.freedesktop.Secret.Collection"
	ssItem       = "org.freedesktop.Secret.Item"
	ssPrompt     = "org.freedesktop.Secret.Prompt"
)

// ssBus is the part of a godbus connection the store uses (tests give a fake Secret Service).
type ssBus interface {
	Object(dest string, path dbus.ObjectPath) dbus.BusObject
	AddMatchSignal(options ...dbus.MatchOption) error
	RemoveMatchSignal(options ...dbus.MatchOption) error
	Signal(ch chan<- *dbus.Signal)
	RemoveSignal(ch chan<- *dbus.Signal)
	Close() error
}

// connectBus opens a private session-bus connection for one operation.
var connectBus = func() (ssBus, error) { return dbus.ConnectSessionBus() }

// promptWait is how long a keyring unlock prompt may stay open.
var promptWait = 2 * time.Minute

// ssSecret is the Secret Service's Secret struct, (oayays).
type ssSecret struct {
	Session     dbus.ObjectPath
	Parameters  []byte
	Value       []byte
	ContentType string
}

type ssConn struct {
	bus     ssBus
	session dbus.ObjectPath
}

// open connects and opens a "plain" session: the value crosses the user's own session bus.
func open() (*ssConn, error) {
	bus, err := connectBus()
	if err != nil {
		return nil, ErrNoKeyring
	}
	c := &ssConn{bus: bus}
	var out dbus.Variant
	if err := c.svc().Call(ssService+".OpenSession", 0, "plain", dbus.MakeVariant("")).Store(&out, &c.session); err != nil {
		bus.Close()
		return nil, noKeyring(err)
	}
	return c, nil
}

func (c *ssConn) close() {
	if c.session != "" && c.session != "/" {
		c.bus.Object(ssName, c.session).Call("org.freedesktop.Secret.Session.Close", 0)
	}
	c.bus.Close()
}

func (c *ssConn) svc() dbus.BusObject { return c.bus.Object(ssName, ssPath) }

// noKeyring: a bus error that means nothing answers for the Secret Service.
func noKeyring(err error) error {
	var de dbus.Error
	if errors.As(err, &de) {
		switch de.Name {
		case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner", "org.freedesktop.DBus.Error.Spawn.ServiceNotFound", "org.freedesktop.DBus.Error.Spawn.ChildExited":
			return ErrNoKeyring
		}
	}
	return err
}

func attrs(target string) map[string]string {
	return map[string]string{"application": "RimArcho", "name": target}
}

// search finds the items stored under target, unlocking locked ones through the prompt.
func (c *ssConn) search(target string) ([]dbus.ObjectPath, error) {
	var unlocked, locked []dbus.ObjectPath
	if err := c.svc().Call(ssService+".SearchItems", 0, attrs(target)).Store(&unlocked, &locked); err != nil {
		return nil, noKeyring(err)
	}
	if len(locked) > 0 {
		more, err := c.unlock(locked)
		if err != nil {
			return nil, err
		}
		unlocked = append(unlocked, more...)
	}
	return unlocked, nil
}

// unlock unlocks objects, through the desktop's prompt when the service asks for one.
func (c *ssConn) unlock(objs []dbus.ObjectPath) ([]dbus.ObjectPath, error) {
	var done []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := c.svc().Call(ssService+".Unlock", 0, objs).Store(&done, &prompt); err != nil {
		return nil, err
	}
	if prompt == "/" || prompt == "" {
		return done, nil
	}
	v, err := c.prompt(prompt)
	if err != nil {
		return nil, err
	}
	var more []dbus.ObjectPath
	if dbus.Store([]any{v.Value()}, &more) != nil {
		return done, nil
	}
	return append(done, more...), nil
}

// prompt runs a Secret Service prompt and waits for its Completed signal.
func (c *ssConn) prompt(path dbus.ObjectPath) (dbus.Variant, error) {
	match := []dbus.MatchOption{dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(ssPrompt), dbus.WithMatchMember("Completed")}
	if err := c.bus.AddMatchSignal(match...); err != nil {
		return dbus.Variant{}, err
	}
	defer c.bus.RemoveMatchSignal(match...)
	ch := make(chan *dbus.Signal, 4)
	c.bus.Signal(ch)
	defer c.bus.RemoveSignal(ch)
	if err := c.bus.Object(ssName, path).Call(ssPrompt+".Prompt", 0, "").Err; err != nil {
		return dbus.Variant{}, err
	}
	timeout := time.NewTimer(promptWait) // not scheduled: how long one keyring prompt may wait
	defer timeout.Stop()
	for {
		select {
		case s := <-ch:
			if s == nil || s.Path != path || s.Name != ssPrompt+".Completed" || len(s.Body) < 2 {
				continue
			}
			if dismissed, _ := s.Body[0].(bool); dismissed {
				return dbus.Variant{}, errors.New("the keyring stayed locked (its prompt was dismissed)")
			}
			v, _ := s.Body[1].(dbus.Variant)
			return v, nil
		case <-timeout.C:
			c.bus.Object(ssName, path).Call(ssPrompt+".Dismiss", 0)
			return dbus.Variant{}, errors.New("the keyring stayed locked (nobody answered its prompt)")
		}
	}
}

// storeAlias is the keyring Set writes into: "default" (tests on a real desktop use the
// in-memory "session" one).
var storeAlias = "default"

// collection is the default keyring, unlocked. Where there is none (a desktop that logs in
// without a password never made one) it asks the Secret Service to make it, as libsecret
// does: the desktop asks the player for the new keyring's password. ErrNoKeyring if not.
func (c *ssConn) collection() (dbus.ObjectPath, error) {
	var coll dbus.ObjectPath
	if err := c.svc().Call(ssService+".ReadAlias", 0, storeAlias).Store(&coll); err != nil {
		return "", noKeyring(err)
	}
	if coll == "/" || coll == "" {
		var prompt dbus.ObjectPath
		props := map[string]dbus.Variant{ssCollection + ".Label": dbus.MakeVariant("Default keyring")}
		if err := c.svc().Call(ssService+".CreateCollection", 0, props, storeAlias).Store(&coll, &prompt); err != nil {
			return "", ErrNoKeyring
		}
		if prompt != "/" && prompt != "" {
			v, err := c.prompt(prompt)
			if err != nil {
				return "", fmt.Errorf("%w (%v)", ErrNoKeyring, err)
			}
			coll, _ = v.Value().(dbus.ObjectPath)
		}
		if coll == "/" || coll == "" {
			return "", ErrNoKeyring
		}
		return coll, nil
	}
	v, err := c.bus.Object(ssName, coll).GetProperty(ssCollection + ".Locked")
	if err != nil {
		return "", noKeyring(err)
	}
	if locked, _ := v.Value().(bool); locked {
		if _, err := c.unlock([]dbus.ObjectPath{coll}); err != nil {
			return "", err
		}
	}
	return coll, nil
}

func set(target, value string) error {
	c, err := open()
	if err != nil {
		return err
	}
	defer c.close()
	coll, err := c.collection()
	if err != nil {
		return err
	}
	props := map[string]dbus.Variant{
		ssItem + ".Label":      dbus.MakeVariant(target),
		ssItem + ".Attributes": dbus.MakeVariant(attrs(target)),
	}
	s := ssSecret{Session: c.session, Parameters: []byte{}, Value: []byte(value), ContentType: "text/plain; charset=utf8"}
	defer clear(s.Value)
	var item, prompt dbus.ObjectPath
	if err := c.bus.Object(ssName, coll).Call(ssCollection+".CreateItem", 0, props, s, true).Store(&item, &prompt); err != nil {
		return noKeyring(err)
	}
	if prompt != "/" && prompt != "" {
		if _, err := c.prompt(prompt); err != nil {
			return err
		}
	}
	return nil
}

func get(target string) (string, error) {
	c, err := open()
	if errors.Is(err, ErrNoKeyring) {
		return "", ErrNotFound // nothing can be stored where no keyring runs
	}
	if err != nil {
		return "", err
	}
	defer c.close()
	items, err := c.search(target)
	if err != nil {
		return "", err
	}
	if len(items) == 0 {
		return "", ErrNotFound
	}
	var s ssSecret
	if err := c.bus.Object(ssName, items[0]).Call(ssItem+".GetSecret", 0, c.session).Store(&s); err != nil {
		return "", err
	}
	defer clear(s.Value)
	return string(s.Value), nil
}

func del(target string) error {
	c, err := open()
	if errors.Is(err, ErrNoKeyring) {
		return nil
	}
	if err != nil {
		return err
	}
	defer c.close()
	items, err := c.search(target)
	if err != nil {
		return err
	}
	for _, it := range items {
		var prompt dbus.ObjectPath
		if err := c.bus.Object(ssName, it).Call(ssItem+".Delete", 0).Store(&prompt); err != nil {
			return err
		}
		if prompt != "/" && prompt != "" {
			if _, err := c.prompt(prompt); err != nil {
				return err
			}
		}
	}
	return nil
}
