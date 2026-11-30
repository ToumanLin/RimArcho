//go:build windows || cgo

package gui

import (
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// These set the process's language, so they do not run beside parallel tests (16 §2.14).

// The editor's rows hold worded text: the kept board is built again in another language.
func TestWorkspaceRowsFollowTheLanguage(t *testing.T) {
	lang := view.Lang()
	t.Cleanup(func() { view.SetLang(lang) })
	view.SetLang("en")
	e, api, events := fixture(t)
	e.MustRun("pin", "ws:1001")
	label := func(request uint64) string {
		t.Helper()
		api.Workspace(request)
		r := environmentResult(t, events, request)
		if r.Error != "" || r.Stale {
			t.Fatalf("workspace: %+v", r)
		}
		for _, col := range r.Board.Cols {
			for _, it := range col {
				if it.Name == "Alpha" && it.CopyCount > 1 && it.CopyLabel != "" {
					return it.CopyLabel
				}
			}
		}
		t.Fatal("no copy label")
		return ""
	}
	en := label(1)
	rows := api.workspaceReader.board
	view.SetLang("zh")
	if zh := label(2); zh == en {
		t.Errorf("the copy label stays %q", zh)
	}
	if api.workspaceReader.board == rows {
		t.Error("the board of the language before was kept")
	}
}

// A page read after a switch never joins the same read from before it.
func TestPageReadNeverJoinsAcrossLanguages(t *testing.T) {
	lang := view.Lang()
	t.Cleanup(func() { view.SetLang(lang) })
	view.SetLang("en")
	var f flights
	started, hold, before := make(chan struct{}), make(chan struct{}), make(chan string, 1)
	go func() {
		v, _ := join(&f, "words", func() (string, error) { close(started); <-hold; return "en", nil })
		before <- v
	}()
	<-started
	view.SetLang("zh")
	after := make(chan string, 1)
	go func() {
		v, _ := join(&f, "words", func() (string, error) { return "zh", nil })
		after <- v
	}()
	select {
	case v := <-after:
		if v != "zh" {
			t.Errorf("the read after the switch got %q", v)
		}
	case <-time.After(5 * time.Second):
		t.Error("the read after the switch waited for the one before it")
	}
	close(hold)
	if v := <-before; v != "en" {
		t.Errorf("the read before the switch got %q", v)
	}
	if n := f.started("words"); n != 2 {
		t.Errorf("%d reads, want 2", n)
	}
}
