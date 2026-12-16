package app_test

import (
	"slices"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
)

// 16 §2.9 "States": a row shows at most one state, the most urgent, in this order: cannot
// load, subscribed but missing on disk, game ignores this copy, unsubscribe residue, hidden
// by another manager, upstream updated, then source update available; a Lineage with no
// abnormal copy has no state.
func TestRule1629LibraryStateOrder(t *testing.T) {
	want := []string{"unloadable", "missing", "ignored", "residue", "hidden", "updated", "source-update"}
	if !slices.Equal(app.LibStates, want) {
		t.Fatalf("state order %v, want %v", app.LibStates, want)
	}
	inst := func(states ...string) *app.LibInstance { return &app.LibInstance{States: states} }
	for _, c := range []struct {
		copies []*app.LibInstance
		want   string
	}{
		{[]*app.LibInstance{inst(), inst()}, ""},
		{[]*app.LibInstance{inst("hidden"), inst("missing")}, "missing"},
		{[]*app.LibInstance{inst("source-update"), inst("updated")}, "updated"},
		{[]*app.LibInstance{inst("residue"), inst("ignored"), inst("unloadable")}, "unloadable"},
	} {
		if got := (&app.LibLineage{Instances: c.copies}).State(); got != c.want {
			t.Errorf("state of %d copies: %q, want %q", len(c.copies), got, c.want)
		}
	}
}

// 16 §2.9 "Data": the library's filter keys, source values and sort columns that the CLI
// (`archo library --include/--exclude/--sort`), MCP list_library, the GUI and the TUI
// accept: source workshop, local, locked, steamcmd, git, page, extra, monitor, looks; added
// new, week, month, half-year, older; sort name, size, changed, played, state, source,
// used, updated, added, version, author, tags, package, modver. Unsupported and unused are not states.
func TestRule1629LibraryVocabulary(t *testing.T) {
	for _, s := range []string{"workshop", "local", "locked", "steamcmd", "git", "page", "extra", "monitor", "looks"} {
		if !slices.Contains(app.LibSources, s) {
			t.Errorf("source:%s is not a library source", s)
		}
	}
	if !slices.Equal(app.LibAdded, []string{"new", "week", "month", "half-year", "older"}) {
		t.Errorf("added: values %v", app.LibAdded)
	}
	if !slices.Equal(app.LibSorts, []string{"name", "size", "changed", "played", "state", "source", "used", "updated", "added", "version", "author", "tags", "package", "modver"}) {
		t.Errorf("sort columns %v", app.LibSorts)
	}
	for _, k := range []string{"tag", "source", "version", "state", "used", "added", "has", "name", "author", "lists", "lang"} {
		if !slices.Contains(app.LibKeys, k) {
			t.Errorf("filter key %s missing: %v", k, app.LibKeys)
		}
	}
	for _, s := range []string{"unsupported", "unused"} {
		if slices.Contains(app.LibStates, s) {
			t.Errorf("%s must not be a state", s)
		}
	}
}
