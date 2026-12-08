// Package inhibit asks the desktop session not to end (shut down, restart, sleep or log out)
// while RimArcho does something that must not be cut short, such as an uninstall (02 §2, 16 §8.2).
// It is the Linux and macOS counterpart of Windows' ShutdownBlockReasonCreate.
package inhibit

import "sync"

// Blocker holds a session-end block; Release lifts it. A nil Blocker holds nothing.
type Blocker struct{ releases []func() }

// Release lifts every block Session took. Safe on nil and to call twice.
func (b *Blocker) Release() {
	if b == nil {
		return
	}
	for _, r := range b.releases {
		r()
	}
	b.releases = nil
}

// Held reports whether any block was taken.
func (b *Blocker) Held() bool { return b != nil && len(b.releases) > 0 }

// Toggle takes a block on true (once, however often it is called) and releases it on false.
// A failed take is reported to failed and the caller goes on without a block.
func Toggle(take func() (*Blocker, error), failed func(error)) func(bool) {
	var mu sync.Mutex
	var held *Blocker
	return func(active bool) {
		mu.Lock()
		defer mu.Unlock()
		if !active {
			held.Release()
			held = nil
			return
		}
		if held != nil {
			return
		}
		b, err := take()
		if err != nil && failed != nil {
			failed(err)
		}
		held = b
	}
}
