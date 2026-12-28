//go:build cgo

package gui

import (
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestFitSize(t *testing.T) {
	for _, c := range []struct{ aw, ah, w, h int }{
		{1920, 1050, 1440, 880}, // fits
		{1280, 768, 1152, 691},  // the VM's 1280×800 screen less GNOME's top bar
		{700, 400, 720, 480},    // never below the minimum
		{0, 0, 1440, 880},       // unknown screen
	} {
		if w, h := fitSize(1440, 880, c.aw, c.ah); w != c.w || h != c.h {
			t.Errorf("%dx%d: %dx%d, want %dx%d", c.aw, c.ah, w, h, c.w, c.h)
		}
	}
}

// TestFitBounds: the Linux window opens centred in the work area, title bar included, not
// in the whole monitor: GNOME's top bar and dock are outside it (16 §8.2; linux-vm-d,
// 2026-12-10).
func TestFitBounds(t *testing.T) {
	for _, c := range []struct {
		area       application.Rect
		x, y, w, h int
	}{
		// the VM's 1280×800 screen less GNOME's 32 px top bar and the 66 px dock on the left
		{application.Rect{X: 66, Y: 32, Width: 1214, Height: 768}, 127, 52, 1092, 691},
		{application.Rect{X: 0, Y: 0, Width: 1920, Height: 1050}, 240, 66, 1440, 880},
		// a second monitor right of the first
		{application.Rect{X: 1920, Y: 0, Width: 2560, Height: 1400}, 2480, 241, 1440, 880},
		{application.Rect{}, 0, 0, 1440, 880}, // unknown screen: the default size, placed by the desktop
	} {
		if x, y, w, h := fitBounds(1440, 880, c.area); x != c.x || y != c.y || w != c.w || h != c.h {
			t.Errorf("%+v: %d,%d %dx%d, want %d,%d %dx%d", c.area, x, y, w, h, c.x, c.y, c.w, c.h)
		}
	}
}

// TestRule16SmallLinuxScreenMaximised: 16 §8.2: where the first window would cover over 80% of
// the work area it opens maximised, because GNOME maximises such a window by itself when it is
// first moved; the frame it restores to is below that.
func TestRule16SmallLinuxScreenMaximised(t *testing.T) {
	for _, c := range []struct {
		area  application.Rect
		small bool
	}{
		{application.Rect{X: 66, Y: 32, Width: 1214, Height: 768}, true}, // 1280×800
		{application.Rect{X: 66, Y: 32, Width: 1300, Height: 736}, true}, // 1366×768
		{application.Rect{X: 0, Y: 32, Width: 1600, Height: 868}, true},
		{application.Rect{X: 66, Y: 32, Width: 1854, Height: 1048}, false}, // 1920×1080
		{application.Rect{X: 0, Y: 0, Width: 3440, Height: 900}, false},    // low but wide
		{application.Rect{}, false},                                        // unknown
	} {
		_, _, w, h := fitBounds(1440, 880, c.area)
		if fillsScreen(w, h, c.area) != c.small {
			t.Errorf("%+v: %dx%d maximised: %v, want %v", c.area, w, h, !c.small, c.small)
		}
		if _, _, w, h := fitBounds(c.area.Width*5/6, c.area.Height*5/6-titleBar, c.area); c.small && fillsScreen(w, h, c.area) {
			t.Errorf("%+v: it restores to %dx%d, which GNOME maximises again", c.area, w, h)
		}
	}
}

// The desktop drops a maximise asked for before the window is mapped: it is asked for again
// until it holds, and not after that (the player may restore the window).
func TestMaximiseShown(t *testing.T) {
	asked, looked := 0, 0
	done := make(chan bool)
	maximiseShown(func() bool {
		looked++
		if looked == 4 {
			defer close(done)
			return true
		}
		return false
	}, func() { asked++ }, func(time.Duration) {})
	<-done
	if asked != 4 {
		t.Errorf("asked %d times, want 4", asked)
	}
}

func TestVersionBelow(t *testing.T) {
	for v, below := range map[string]bool{"2.42.5": true, "2.44": false, "2.44.0": false, "2.52.6": false, "2.4.11": true, "3.0": false} {
		if versionBelow(v, webkitFloor) != below {
			t.Errorf("%s below %s: %v", v, webkitFloor, !below)
		}
	}
}
