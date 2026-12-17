package upgradewin

import "sync/atomic"

// archoOff: the player turned Archo off (ui.archo.motion off, 16 §8.6), so a window that
// draws its own icon draws Pearl instead of the exe's Archo. Only the Windows window has
// an icon of its own; macOS and Linux dialogs show their host's.
var archoOff atomic.Bool

// SetArcho records whether Archo is shown, before Open.
func SetArcho(on bool) { archoOff.Store(!on) }
