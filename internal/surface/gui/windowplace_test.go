//go:build windows || cgo

package gui

import (
	"sync"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TestRule16WindowComesBackWhereLeft: the window opens where the player left it: its normal
// frame and whether it was maximised are saved a moment after it last moved or changed size
// and when it closes, per system, and put back before it is shown. A place on no current
// screen (a monitor unplugged, a smaller resolution) gives the default placement; a place
// partly off its screen is moved and shrunk onto it; a minimised or full-screen window
// changes nothing, so the window never comes back minimised (16 §8.2; linux-vm-d bug 6,
// 2026-12-10).
func TestRule16WindowComesBackWhereLeft(t *testing.T) {
	// a 1920×1080 primary with a 40 px taskbar and a 2560×1440 screen right of it
	areas := []application.Rect{{X: 0, Y: 0, Width: 1920, Height: 1040}, {X: 1920, Y: 0, Width: 2560, Height: 1400}}
	for _, c := range []struct {
		name   string
		saved  windowPlace
		chrome int
		want   windowPlace
		screen int // -1: the default placement
	}{
		{"as left", windowPlace{X: 100, Y: 50, Width: 1200, Height: 800}, 0, windowPlace{X: 100, Y: 50, Width: 1200, Height: 800}, 0},
		{"on the second screen, maximised", windowPlace{X: 2200, Y: 100, Width: 1400, Height: 900, Maximised: true}, 0,
			windowPlace{X: 2200, Y: 100, Width: 1400, Height: 900, Maximised: true}, 1},
		{"across both: the screen with most of it", windowPlace{X: 1500, Y: 100, Width: 1200, Height: 800}, 0,
			windowPlace{X: 1920, Y: 100, Width: 1200, Height: 800}, 1},
		{"partly below the taskbar", windowPlace{X: 300, Y: 600, Width: 1200, Height: 800}, 0,
			windowPlace{X: 300, Y: 240, Width: 1200, Height: 800}, 0},
		{"above the top", windowPlace{X: 300, Y: -200, Width: 1200, Height: 800}, 0,
			windowPlace{X: 300, Y: 0, Width: 1200, Height: 800}, 0},
		{"bigger than the screen now", windowPlace{X: -10, Y: -10, Width: 2500, Height: 1500}, 0,
			windowPlace{X: 0, Y: 0, Width: 1920, Height: 1040}, 0},
		{"with a title bar of 37 px", windowPlace{X: 66, Y: 600, Width: 1000, Height: 600}, 37,
			windowPlace{X: 66, Y: 403, Width: 1000, Height: 600}, 0},
		{"on a monitor that is gone", windowPlace{X: 5000, Y: 100, Width: 1200, Height: 800}, 0, windowPlace{}, -1},
		{"a corner too small to take", windowPlace{X: 4400, Y: 1360, Width: 1200, Height: 800}, 0, windowPlace{}, -1},
		{"a minimised window's place", windowPlace{X: -32000, Y: -32000, Width: 160, Height: 28}, 0, windowPlace{}, -1},
	} {
		got, screen, ok := placeOn(c.saved, areas, 720, 480, c.chrome)
		if screen != c.screen || ok != (c.screen >= 0) || ok && got != c.want {
			t.Errorf("%s: %+v on screen %d (%v), want %+v on %d", c.name, got, screen, ok, c.want, c.screen)
		}
	}
	if _, _, ok := placeOn(windowPlace{X: 100, Y: 100, Width: 1200, Height: 800}, nil, 720, 480, 0); ok {
		t.Error("no screens known: want the default placement")
	}

	// the keeper: the normal frame and maximised are saved, minimised and full screen are not
	var mu sync.Mutex
	var saves []string
	k := newPlaceKeeper(func() string { return `{"x":10,"y":20,"w":900,"h":600}` },
		func(s string) { mu.Lock(); saves = append(saves, s); mu.Unlock() })
	if p, ok := k.last(); !ok || p != (windowPlace{X: 10, Y: 20, Width: 900, Height: 600}) {
		t.Fatalf("last: %+v %v", p, ok)
	}
	k.seen(application.Rect{X: 10, Y: 20, Width: 900, Height: 600}, false, false, false) // unchanged
	k.flush()
	k.seen(application.Rect{X: 0, Y: 0, Width: 1920, Height: 1040}, true, false, false)        // maximised
	k.seen(application.Rect{X: -32000, Y: -32000, Width: 160, Height: 28}, false, true, false) // then minimised
	k.seen(application.Rect{X: 0, Y: 0, Width: 1920, Height: 1080}, false, false, true)        // full screen
	k.flush()
	k.seen(application.Rect{X: 40, Y: 50, Width: 1000, Height: 700}, false, false, false) // restored and moved
	k.flush()
	k.flush()
	want := []string{`{"x":10,"y":20,"w":900,"h":600,"max":true}`, `{"x":40,"y":50,"w":1000,"h":700}`}
	mu.Lock()
	if len(saves) != len(want) || saves[0] != want[0] || saves[1] != want[1] {
		t.Errorf("saved %q, want %q", saves, want)
	}
	mu.Unlock()

	// nothing saved yet: maximised alone has no frame to come back to
	k = newPlaceKeeper(func() string { return "" }, func(string) { t.Error("saved without a normal frame") })
	if _, ok := k.last(); ok {
		t.Error("last without a saved place")
	}
	k.seen(application.Rect{Width: 1920, Height: 1040}, true, false, false)
	k.flush()
}

// TestPlaceKeeperSavesAfterMoves: moves are saved once, placeDelay after the last of them.
func TestPlaceKeeperSavesAfterMoves(t *testing.T) {
	saved := make(chan string, 4)
	k := newPlaceKeeper(func() string { return "" }, func(s string) { saved <- s })
	for i := range 5 {
		k.seen(application.Rect{X: i, Y: i, Width: 900, Height: 600}, false, false, false)
	}
	select {
	case s := <-saved:
		if s != `{"x":4,"y":4,"w":900,"h":600}` {
			t.Errorf("saved %s", s)
		}
	case <-time.After(placeDelay + 3*time.Second):
		t.Fatal("not saved after the moves stopped")
	}
	select {
	case s := <-saved:
		t.Errorf("saved again: %s", s)
	case <-time.After(placeDelay / 2):
	}
}

// TestPlaceKeeperLooksInTurn: a look that started first but reads the window last must not
// put an older state over a newer one. Two looks overlap the way Wails' listener goroutines
// do: the second waits until the first has read and passed on what it read, then reads the
// window as it is now; the frame kept is the newer one even though the window ends maximised.
func TestPlaceKeeperLooksInTurn(t *testing.T) {
	k := newPlaceKeeper(func() string { return "" }, func(string) {})
	k.seen(application.Rect{X: 135, Y: 77, Width: 1439, Height: 911}, false, false, false)
	var mu sync.Mutex
	now := struct {
		b   application.Rect
		max bool
	}{application.Rect{X: 135, Y: 77, Width: 1439, Height: 911}, false}
	read := func() (application.Rect, bool, bool, bool) {
		mu.Lock()
		defer mu.Unlock()
		return now.b, now.max, false, false
	}
	gate, inFirst := make(chan struct{}), make(chan struct{})
	first := make(chan struct{})
	go func() {
		k.look(func() (application.Rect, bool, bool, bool) {
			close(inFirst)
			<-gate // the default frame, read but not yet passed on
			return application.Rect{X: 135, Y: 77, Width: 1439, Height: 911}, false, false, false
		})
		close(first)
	}()
	<-inFirst
	second := make(chan struct{})
	go func() { k.look(read); close(second) }()
	mu.Lock()
	now.b = application.Rect{X: 406, Y: 157, Width: 1070, Height: 610} // put back
	mu.Unlock()
	select {
	case <-second:
		t.Fatal("the second look ran while the first was still reading")
	case <-time.After(50 * time.Millisecond):
	}
	close(gate)
	<-first
	<-second
	mu.Lock()
	now.max = true // then maximised
	mu.Unlock()
	k.look(read)
	want := windowPlace{X: 406, Y: 157, Width: 1070, Height: 610, Maximised: true}
	if got := k.place; got != want {
		t.Errorf("kept %+v, want %+v", got, want)
	}
	k.flush()
}

func TestDecodePlace(t *testing.T) {
	p := windowPlace{X: -1200, Y: 30, Width: 1100, Height: 700, Maximised: true}
	if got, ok := decodePlace(p.encode()); !ok || got != p {
		t.Errorf("round trip: %+v %v", got, ok)
	}
	for _, s := range []string{"", "{", `{"x":1,"y":2}`, `{"x":1,"y":2,"w":-5,"h":300}`, `[1,2,3,4]`} {
		if _, ok := decodePlace(s); ok {
			t.Errorf("%q decoded", s)
		}
	}
}

// TestWorkAreas: the primary screen's work area comes first, so a place that shows equally
// on two screens goes to the primary.
func TestWorkAreas(t *testing.T) {
	got := workAreas([]*application.Screen{
		{ID: "2", WorkArea: application.Rect{X: 1920, Width: 2560, Height: 1400}},
		nil,
		{ID: "1", IsPrimary: true, WorkArea: application.Rect{Width: 1920, Height: 1040}},
	})
	if len(got) != 2 || got[0].X != 0 || got[1].X != 1920 {
		t.Errorf("%+v", got)
	}
}

// TestRule16ClosingTheWindowQuits: closing RimArcho's only window ends the program on every
// system, macOS included (Wails' macOS default keeps a windowless process that a second start
// runs beside; the MacBook, 2026-12-10); the window's place is saved by Wails' shutdown tasks
// as well as when Run returns, and saving twice writes it once (16 §8.2).
func TestRule16ClosingTheWindowQuits(t *testing.T) {
	var o application.Options
	quitWithWindow(&o)
	if !o.Mac.ApplicationShouldTerminateAfterLastWindowClosed || o.Windows.DisableQuitOnLastWindowClosed || o.Linux.DisableQuitOnLastWindowClosed {
		t.Errorf("closing the last window must quit: %+v %+v %+v", o.Mac, o.Windows.DisableQuitOnLastWindowClosed, o.Linux.DisableQuitOnLastWindowClosed)
	}
	var saves []string
	k := newPlaceKeeper(func() string { return "" }, func(s string) { saves = append(saves, s) })
	k.seen(application.Rect{X: 10, Y: 20, Width: 900, Height: 600}, false, false, false)
	k.flush() // Wails' shutdown task (macOS ends the process there)
	k.flush() // Run's defer (Windows, Linux)
	if len(saves) != 1 || saves[0] != `{"x":10,"y":20,"w":900,"h":600}` {
		t.Errorf("saves = %q, want the place once", saves)
	}
}
