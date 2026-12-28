//go:build windows || cgo

package gui

import (
	"encoding/json"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16UndoKnowsGosList: an edit's, an undo's and a redo's answer carries the list Go made
// of it (ListShape), the same as the board read after it says: order, unsaved marks, staging and
// groups. Its From is the last answer's or read's list and its Key the next read's, so the
// window's undo draws only lists Go had (localundo.js, 16 §2.5); a change from elsewhere shows as
// another From, and a refused edit leaves the list and its key alone.
func TestRule16UndoKnowsGosList(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	var req uint64
	key := ""
	read := func() *Board {
		t.Helper()
		req++
		api.environment.mu.Lock()
		api.environment.readSeq = req
		seq := api.environment.seq
		api.environment.mu.Unlock()
		r, _ := api.workspaceRead(req, seq)
		if r == nil || r.Error != "" || r.Stale || r.ListKey == "" {
			t.Fatalf("read: %+v", r)
		}
		if key != "" && r.ListKey != key {
			t.Fatalf("the read's list %q is not the last answer's %q", r.ListKey, key)
		}
		key = r.ListKey
		return r.Board
	}
	b := read()
	id := func(col view.Column, name string) string {
		t.Helper()
		for _, it := range b.Cols[col] {
			if it.Name == name {
				return it.ID
			}
		}
		t.Fatalf("no %s in column %d", name, col)
		return ""
	}
	check := func(what, by string, r *view.Result, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		w, _ := r.List.(*ListShape)
		if w == nil || w.Table == "" || w.From != key || w.Key == key || w.By != by {
			t.Fatalf("%s: %+v, want one %s after %s", what, w, by, key)
		}
		key = w.Key
		b = read()
		if w.Table != b.Table || js(w.On) != js(b.On) || js(w.OnUnsaved) != js(b.OnUnsaved) || len(w.Stage)+len(b.Stage) > 0 && js(w.Stage) != js(b.Stage) || js(w.Groups) != js(b.Groups) {
			t.Fatalf("%s: the answer's list differs from the board read after it:\n%s %s %s %s\n%s %s %s %s", what,
				js(w.On), js(w.OnUnsaved), js(w.Stage), js(w.Groups), js(b.On), js(b.OnUnsaved), js(b.Stage), js(b.Groups))
		}
	}
	harmony, alpha := id(view.Inactive, "Harmony"), id(view.Active, "Alpha")
	r, err := api.Toggle(int(view.Inactive), []string{harmony}, nil)
	check("enable", "edit", r, err)
	r, err = api.NewGroup("G", []string{alpha}, nil, 0)
	check("group", "edit", r, err)
	r, err = api.PlaceIn(int(view.Active), []string{harmony}, 3, b.Groups.List[0].ID)
	check("into the group", "edit", r, err)
	r, err = api.Stage(int(view.Active), []string{alpha})
	check("stage", "edit", r, err)
	for range 4 {
		r, err = api.Undo()
		check("undo", "undo", r, err)
	}
	for range 2 {
		r, err = api.Redo()
		check("redo", "redo", r, err)
	}
	if _, err := api.MoveBy([]string{"no-such-mod"}, 1); err == nil {
		t.Fatal("an edit of nothing was taken")
	}
	read() // the refused edit left the list and its key
	// another process edits: the next answer's From is not what the window knew
	e.MustRun("enable", "pkg:tester.b")
	r, err = api.MoveBy([]string{harmony}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if w := r.List.(*ListShape); w.From == key {
		t.Fatal("a change from elsewhere went unseen")
	}
}
