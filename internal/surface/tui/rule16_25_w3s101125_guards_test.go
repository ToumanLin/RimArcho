package tui

import (
	"encoding/json"
	"testing"
)

// 16 §2.5 "TUI widths": > widens the focused area by 2 cells, and the widths are stored per
// Game Config in meta ui.columns:<env id>.
func TestRule1625TUIWidthsStoredPerGameConfig(t *testing.T) {
	t.Parallel()
	e, _ := fixture(t)
	m := direct(t, e, 160, 30)
	w0 := slotW(t, m, cActive)
	press(m, ">")
	if got := slotW(t, m, cActive); got != w0+2 {
		t.Fatalf("> : %d, want %d", got, w0+2)
	}
	en, err := e.App.Env()
	if err != nil {
		t.Fatal(err)
	}
	raw := e.App.Store.Meta("ui.columns:" + en.ID)
	var p colPrefs
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.W[cActive] != w0+2 {
		t.Fatalf("meta ui.columns:%s = %q (%v)", en.ID, raw, err)
	}
}
