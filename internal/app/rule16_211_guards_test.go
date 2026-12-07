package app_test

import (
	"os"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.11 "All saves": a save file written in the last 5 seconds is being written: Can it
// load? gives no verdict for it ("writing") and Rename waits; an older one is checked.
func TestRule16211RecentSaveIsBeingWritten(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	p := e.WriteSave("Fort.rws", testkit.SaveSpec{Faction: "Fort", Seed: "alpha", PRV: 1, Ticks: 60000})
	check := func(age time.Duration) (writing bool, level string, renameErr error) {
		t.Helper()
		at := e.Now().Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		l, err := e.App.ListSaves()
		if err != nil || len(l.Saves()) != 1 {
			t.Fatalf("saves: %+v %v", l, err)
		}
		s := l.Saves()[0]
		c, err := e.App.CheckSave(s)
		if err != nil {
			t.Fatal(err)
		}
		if s.Writing {
			_, renameErr = e.App.RenameSave(s, "Fort renamed")
		}
		return s.Writing, c.Level, renameErr
	}
	if w, lv, err := check(4 * time.Second); !w || lv != "writing" || err == nil {
		t.Fatalf("written 4 s ago: writing %v, level %q, rename %v", w, lv, err)
	}
	if w, lv, _ := check(6 * time.Second); w || lv == "writing" {
		t.Fatalf("written 6 s ago: writing %v, level %q", w, lv)
	}
}
