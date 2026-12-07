package tui

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 17 §7.3 "Lazy log parsing": TUI startup reads only the stored log report; the newest
// Player.log is parsed when the Problems view opens, not before.
func TestRule17TUIStartupDoesNotParseTheLog(t *testing.T) {
	e := testkit.New(t)
	e.HarmonyLogFixture()
	m := direct(t, e, 160, 50)
	if !m.app.LazyLog || !m.app.LogCacheOnly {
		t.Fatalf("TUI startup: LazyLog %v, LogCacheOnly %v; want both on", m.app.LazyLog, m.app.LogCacheOnly)
	}
	m.View()
	if _, err := e.App.CachedLog(filepath.Join(e.UserData, "Player.log")); err == nil {
		t.Error("TUI startup parsed the newest Player.log")
	}
}
