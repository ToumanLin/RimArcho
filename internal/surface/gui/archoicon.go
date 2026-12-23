//go:build windows || cgo

package gui

import "sync"

// archoIcon keeps the window's icon with ui.archo.motion off (16 §8.6): Archo's portrait, or the
// Pearl bow when she is off. Run sets the state the window opened with and the system's way
// to change it (followArchoIcon); Init, which the page calls at start and after every settings
// change, reports the setting, and a change reaches the window at once.
type archoIcon struct {
	mu    sync.Mutex
	archo bool
	known bool
	apply func(archo bool)
}

// follow records the setting; a change from what the window shows is applied.
func (k *archoIcon) follow(archo bool) {
	k.mu.Lock()
	changed := !k.known || k.archo != archo
	k.archo, k.known = archo, true
	apply := k.apply
	k.mu.Unlock()
	if changed && apply != nil {
		apply(archo)
	}
}

// start is the state the window opens with, and how to change it later.
func (k *archoIcon) start(archo bool, apply func(bool)) {
	k.mu.Lock()
	k.archo, k.known, k.apply = archo, true, apply
	k.mu.Unlock()
}
