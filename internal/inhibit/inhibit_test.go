package inhibit

import (
	"errors"
	"testing"
)

// TestRule02UninstallBlockToggle: the GUI's uninstall block (02 §3) is taken once while the
// uninstall runs, released when it ends, and a refused block lets the uninstall go on.
func TestRule02UninstallBlockToggle(t *testing.T) {
	taken, released := 0, 0
	take := func() (*Blocker, error) {
		taken++
		return &Blocker{releases: []func(){func() { released++ }}}, nil
	}
	set := Toggle(take, nil)
	set(true)
	set(true)
	if taken != 1 || released != 0 {
		t.Fatalf("taken %d released %d", taken, released)
	}
	set(false)
	set(false)
	if released != 1 {
		t.Fatalf("released %d", released)
	}
	set(true)
	if taken != 2 {
		t.Fatalf("taken again: %d", taken)
	}
	var failures []error
	refuse := Toggle(func() (*Blocker, error) { return nil, errors.New("polkit said no") }, func(err error) { failures = append(failures, err) })
	refuse(true)
	refuse(false)
	if len(failures) != 1 {
		t.Fatalf("failures %v", failures)
	}
	var nilBlocker *Blocker
	nilBlocker.Release()
}
