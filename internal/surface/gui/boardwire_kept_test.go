package gui

import (
	"testing"
)

// Kept Mod tables: a table used again counts as the newest. The page diffs the next table
// against the one it has, so going back to an earlier one (an earlier Not enabled order, a
// tag taken off again) must not leave it first in line to be dropped: the next edit would
// send the whole table instead of the changed rows (bb7a87c0).
//
// Not parallel: the kept tables are the package's, and parallel tests' boards would take
// their places in line.
func TestModTableUsedAgainIsNewest(t *testing.T) {
	e, api := tableHome(t)
	first := api.Board().Table
	tag := func(remove bool, names ...string) string {
		t.Helper()
		if _, err := e.App.SetTags([]string{"tester.beta"}, names, remove); err != nil {
			t.Fatal(err)
		}
		return api.Board().Table
	}
	// three more tables of this Game Config: four kept, the first the oldest
	for _, name := range []string{"x1", "x2", "x3"} {
		tag(false, name)
	}
	if again := tag(true, "x1", "x2", "x3"); again != first {
		t.Fatalf("the tags taken off again made table %s, not the first one %s", again, first)
	}
	if tableReply("", first) == nil {
		t.Fatal("the first table is no longer kept before the next edit")
	}
	// the next edit makes a fifth table: one goes, not the table in use
	next := tag(false, "x4")
	if tableReply("", first) == nil {
		t.Fatal("the table used again was dropped as the oldest")
	}
	if r := tableReply(first, next); r == nil || r.Base != first {
		t.Fatalf("the next table is not sent as the rows changed since the one in use: %+v", r)
	}
}
