package view_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.9: the library's default columns, in order, are the user's (2026-12-15): Name,
// Supported versions, State, Update date (GitHub #80, #81), Size, Source, Package, Author;
// the header menu adds Mod version, Used in, Added, Tags and Last played, hidden until chosen. Saved column choices stay as saved (datatables.mjs).
func TestRule1629WALibraryDefaultColumns(t *testing.T) {
	t.Parallel()
	p := libPage(t, libEnv(t), "")
	var shown, hidden []string
	for _, c := range p.Columns {
		if c.Shown {
			shown = append(shown, c.Key)
		} else {
			hidden = append(hidden, c.Key)
		}
	}
	if !slices.Equal(shown, []string{"name", "version", "state", "updated", "size", "source", "package", "author"}) {
		t.Errorf("default columns %v", shown)
	}
	if !slices.Equal(hidden, []string{"modver", "used", "added", "tags", "played"}) {
		t.Errorf("header menu columns %v", hidden)
	}
}

// 16 §2.9: Delete applies to residue (a Workshop folder without a subscription), as to a
// copy in the game's Mods/.
func TestRule1629WADeleteAppliesToResidue(t *testing.T) {
	t.Parallel()
	e := libEnv(t)
	e.WriteMod(filepath.Join(e.Workshop, "5500"), testkit.Sample("tester.gone", "Gone")) // not subscribed
	e.MustRun("scan")
	p := libPage(t, e, "")
	if ops := libRow(t, p, "Gone").Insts[0].Ops; !slices.Contains(ops, view.LibDelete) {
		t.Errorf("residue offers no delete: %v", ops)
	}
	if ops := libRow(t, p, "Lockable").Insts[1].Ops; !slices.Contains(ops, view.LibDelete) {
		t.Errorf("the Mods/ copy offers no delete: %v", ops)
	}
}

// 16 §2.9: the menu and bar offer unpin on a backup version.
func TestRule1629WABackupVersionOffersUnpin(t *testing.T) {
	t.Parallel()
	e := libEnv(t)
	e.MustRun("pin", "ws:5100")
	for _, i := range libRow(t, libPage(t, e, ""), "Lockable").Insts {
		if strings.HasPrefix(i.Label, "Backup version") {
			if !slices.Contains(i.Ops, view.LibUnpin) {
				t.Fatalf("backup version offers no unpin: %v", i.Ops)
			}
			return
		}
	}
	t.Fatal("no backup version")
}

// 16 §2.9: a copy's details carry the library fields (state, used in, size, supported
// versions, update date, last played) in the editor's field list.
func TestRule1629WACopyDetailLibraryFields(t *testing.T) {
	t.Parallel()
	e := libEnv(t)
	lib := mustLibrary(t, e)
	r := libRow(t, libPage(t, e, ""), "Lockable")
	i := lib.Instance(r.Insts[1].Ref) // the Mods/ copy, used in the default list
	i.Played = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	i.States = append(i.States, app.LibUnloadable)
	var got []string
	for _, f := range view.LibFields(e.App, lib, i, nil) {
		got = append(got, f.Kind)
	}
	for _, k := range []string{view.FieldState, view.FieldUsed, view.FieldSize, view.FieldVersions, view.FieldUpdated, view.FieldPlayed} {
		if !slices.Contains(got, k) {
			t.Errorf("no %s field: %v", k, got)
		}
	}
}
