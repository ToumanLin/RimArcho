package inhibit

import (
	"errors"
	"syscall"

	"github.com/godbus/dbus/v5"
)

// Session blocks shutdown, restart and sleep through systemd-logind (an inhibitor lock in
// "block" mode, which the desktop's power-off dialog names with reason) and logging out
// through the GNOME session manager where one runs. A privileged forced shutdown still
// proceeds, as on Windows. The error is logind's when neither block was taken.
func Session(app, reason string) (*Blocker, error) {
	b := &Blocker{}
	errLogind := logind(b, app, reason)
	gnomeSession(b, app, reason)
	if !b.Held() {
		return nil, errors.Join(errors.New("no session-end block"), errLogind)
	}
	return b, nil
}

func logind(b *Blocker, app, reason string) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return err
	}
	var fd dbus.UnixFD
	err = conn.Object("org.freedesktop.login1", "/org/freedesktop/login1").
		Call("org.freedesktop.login1.Manager.Inhibit", 0, "shutdown:sleep", app, reason, "block").Store(&fd)
	if err != nil {
		conn.Close()
		return err
	}
	// the lock lasts while the descriptor is open; closing it (or exiting) releases it
	b.releases = append(b.releases, func() {
		syscall.Close(int(fd))
		conn.Close()
	})
	return nil
}

// gnomeSession blocks logging out (flag 1) in a GNOME session; elsewhere there is no such
// service and nothing is taken.
func gnomeSession(b *Blocker, app, reason string) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return
	}
	obj := conn.Object("org.gnome.SessionManager", "/org/gnome/SessionManager")
	var cookie uint32
	if err := obj.Call("org.gnome.SessionManager.Inhibit", 0, app, uint32(0), reason, uint32(1)).Store(&cookie); err != nil {
		conn.Close()
		return
	}
	b.releases = append(b.releases, func() {
		obj.Call("org.gnome.SessionManager.Uninhibit", 0, cookie)
		conn.Close()
	})
}
