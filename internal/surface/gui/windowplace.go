//go:build windows || cgo

package gui

import (
	"encoding/json"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The window comes back where the player left it (16 §8.2): its normal (unmaximised) frame
// and whether it was maximised are kept per system in the store, saved a moment after the
// window last moved or changed size and again when it closes, and put back before the
// window is shown. A place that no longer shows on any screen (a monitor unplugged, a
// smaller resolution) is dropped for the default placement; minimised is never restored.

// windowPlace is the window's saved place: the frame of its normal state in Wails' window
// coordinates (DIP on Windows; on Linux the frame's top left and the size below the title
// bar, as GTK takes them) and whether it was maximised.
type windowPlace struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"w"`
	Height    int  `json:"h"`
	Maximised bool `json:"max,omitempty"`
}

// placeKey is the store key of the window's place on this system: a home used from two
// systems (a shared drive, Proton) keeps one place for each.
func placeKey() string { return "window.place:" + runtime.GOOS }

// placeSeen is how much of the window must lie in a work area for its place to count as
// visible there: enough to see it and take it by its top.
const placeSeenW, placeSeenH = 160, 80

func decodePlace(s string) (windowPlace, bool) {
	var p windowPlace
	if s == "" || json.Unmarshal([]byte(s), &p) != nil || p.Width <= 0 || p.Height <= 0 {
		return windowPlace{}, false
	}
	return p, true
}

func (p windowPlace) encode() string {
	b, _ := json.Marshal(p)
	return string(b)
}

// placeOn puts a saved place on today's work areas. It picks the area that holds most of
// the window; none that holds placeSeenW×placeSeenH of it means the place is gone (ok false,
// the default placement follows). The window is then shrunk to that area (never below the
// window's minimum) and moved into it, so all of it shows. chrome is the height the window
// manager adds above the saved height (the Linux title bar; 0 where the saved frame is whole).
func placeOn(p windowPlace, areas []application.Rect, minW, minH, chrome int) (windowPlace, int, bool) {
	if p.Width <= 0 || p.Height <= 0 {
		return p, -1, false
	}
	best, bestArea := -1, 0
	for i, a := range areas {
		w := min(p.X+p.Width, a.X+a.Width) - max(p.X, a.X)
		h := min(p.Y+p.Height+chrome, a.Y+a.Height) - max(p.Y, a.Y)
		if w < placeSeenW || h < placeSeenH {
			continue
		}
		if w*h > bestArea {
			best, bestArea = i, w*h
		}
	}
	if best < 0 {
		return p, -1, false
	}
	a := areas[best]
	p.Width = max(minW, min(p.Width, a.Width))
	p.Height = max(minH, min(p.Height, a.Height-chrome))
	p.X = max(a.X, min(p.X, a.X+a.Width-p.Width))
	p.Y = max(a.Y, min(p.Y, a.Y+a.Height-p.Height-chrome))
	return p, best, true
}

// workAreas lists the screens' work areas, primary first.
func workAreas(screens []*application.Screen) []application.Rect {
	var areas []application.Rect
	for _, primary := range []bool{true, false} {
		for _, s := range screens {
			if s != nil && s.IsPrimary == primary {
				areas = append(areas, s.WorkArea)
			}
		}
	}
	return areas
}

// windowMinW and windowMinH are the window's minimum size.
const windowMinW, windowMinH = 720, 480

// putBack moves and sizes the window to its saved place when that place is on a screen
// now (placeOn): placed false leaves the default placement to the caller, maximise says the
// window was maximised (the caller maximises it from the normal frame just set, where
// restoring it returns). It runs while the window is hidden, so it is never seen anywhere
// else.
func putBack(w *application.App, win *application.WebviewWindow, k *placeKeeper, chrome int) (placed, maximise bool) {
	saved, ok := k.last()
	if !ok {
		return false, false
	}
	p, _, ok := placeOn(saved, workAreas(w.Screen.GetAll()), windowMinW, windowMinH, chrome)
	if !ok {
		return false, false
	}
	setFrame(win, p.X, p.Y, p.Width, p.Height)
	return true, p.Maximised
}

// putBackMaximised is putBack that also maximises the hidden window, so it is first seen
// maximised (Windows, macOS).
func putBackMaximised(w *application.App, win *application.WebviewWindow, k *placeKeeper) {
	if _, max := putBack(w, win, k, 0); max {
		win.Maximise()
	}
}

// placeDelay is how long after the window last moved or changed size its place is saved.
const placeDelay = time.Second

// placeKeeper follows the window's place and saves it placeDelay after it last changed
// and when the window closes.
type placeKeeper struct {
	load func() string
	save func(string)

	looking sync.Mutex // one look at a time, so a later look reads a later state
	mu      sync.Mutex
	place   windowPlace
	known   bool // place holds a normal frame
	saved   string
	pending *time.Timer
}

func newPlaceKeeper(load func() string, save func(string)) *placeKeeper {
	k := &placeKeeper{load: load, save: save}
	k.saved = load()
	if p, ok := decodePlace(k.saved); ok {
		k.place, k.known = p, true
	}
	return k
}

// last is the place saved by the last run, if any.
func (k *placeKeeper) last() (windowPlace, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return decodePlace(k.saved)
}

// seen takes the window's state after it moved or changed size. Minimised and full-screen
// windows change nothing; a maximised one keeps its normal frame and is marked maximised.
func (k *placeKeeper) seen(bounds application.Rect, maximised, minimised, fullscreen bool) {
	if minimised || fullscreen {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if maximised {
		if !k.known {
			return // no normal frame to come back to yet
		}
		k.place.Maximised = true
	} else {
		if bounds.Width <= 0 || bounds.Height <= 0 {
			return
		}
		k.place = windowPlace{X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height}
		k.known = true
	}
	if k.place.encode() == k.saved {
		return
	}
	if k.pending != nil {
		k.pending.Stop()
	}
	k.pending = time.AfterFunc(placeDelay, k.flush) // not scheduled: a debounce of window moves
}

// flush saves the place now if it changed since it was last saved.
func (k *placeKeeper) flush() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.pending != nil {
		k.pending.Stop()
		k.pending = nil
	}
	if !k.known {
		return
	}
	if s := k.place.encode(); s != k.saved {
		k.save(s)
		k.saved = s
	}
}

// look reads the window's state with read and passes it to seen. Wails calls window listeners
// on goroutines of their own, so two looks can overlap: reading inside one lock means the look
// that reaches seen last also read last. Without it, the first event of a start (the default
// frame, before putBack) could reach seen after the frame put back and be saved as the place,
// which a maximised window never corrects (seen it on macOS, 2026-12-10).
func (k *placeKeeper) look(read func() (bounds application.Rect, maximised, minimised, fullscreen bool)) {
	k.looking.Lock()
	defer k.looking.Unlock()
	k.seen(read())
}

// followPlace keeps the keeper up to date as the window moves, changes size or is
// maximised and restored.
func followPlace(win *application.WebviewWindow, k *placeKeeper) {
	read := func() (application.Rect, bool, bool, bool) {
		return win.Bounds(), win.IsMaximised(), win.IsMinimised(), win.IsFullscreen()
	}
	look := func(*application.WindowEvent) { k.look(read) }
	for _, e := range []events.WindowEventType{events.Common.WindowDidMove, events.Common.WindowDidResize,
		events.Common.WindowMaximise, events.Common.WindowUnMaximise} {
		win.OnWindowEvent(e, look)
	}
}

// showPlaced shows the hidden window once its page has loaded (the event loaded), placed by
// place first; if that event has not come within 5 s, it shows it anyway.
func showPlaced(win *application.WebviewWindow, loaded events.WindowEventType, place func()) {
	var once sync.Once
	show := func() {
		once.Do(func() {
			place()
			win.Show()
		})
	}
	win.OnWindowEvent(loaded, func(*application.WindowEvent) { show() })
	time.AfterFunc(5*time.Second, show) // not scheduled: a fail-safe if the page never loads
}
