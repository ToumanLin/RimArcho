//go:build windows || cgo

package gui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule18LibraryLeavesCompletionValues: 18 §2. The Mod library page sent to the window
// leaves out the values of name:, author: and id: (one or more per Mod: about 1.6 MB of a
// 5.1 MB page at 5,300 Mods). Their groups stay, marked lazy, so the search box still offers
// the keys; LibraryValues gives the same values the full page would have, once per library
// state, which the page's stamp names. The page's read does not gather those values at all.
func TestRule18LibraryLeavesCompletionValues(t *testing.T) {
	e, api, _ := fixture(t)
	p, err := api.Library("", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	var lazy []string
	for _, g := range p.Groups {
		if g.Lazy != slices.Contains(view.LibLazyKeys, g.Key) {
			t.Errorf("group %s: lazy %v", g.Key, g.Lazy)
		}
		if g.Lazy {
			lazy = append(lazy, g.Key)
			if len(g.Values) != 0 {
				t.Errorf("group %s sent %d values", g.Key, len(g.Values))
			}
		}
	}
	slices.Sort(lazy)
	if want := slices.Sorted(slices.Values(view.LibLazyKeys)); !reflect.DeepEqual(lazy, want) {
		t.Fatalf("lazy groups %v, want %v", lazy, want)
	}

	lib, err := api.library()
	if err != nil {
		t.Fatal(err)
	}
	full, err := view.BuildLibrary(lib, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	// the window's read neither gathers nor counts those values (board cmxmqzj00h3xq: 27 to
	// 17 ms on the synthetic 1,354-Mod home); every other group and the rows are the same
	lazyPage, err := view.BuildLibraryLazy(lib, "", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(lazyPage.Groups) != len(full.Groups) || len(lazyPage.Rows) != len(full.Rows) {
		t.Fatalf("lazy page: %d groups, %d rows; full: %d, %d", len(lazyPage.Groups), len(lazyPage.Rows), len(full.Groups), len(full.Rows))
	}
	for i, g := range lazyPage.Groups {
		if g.Lazy {
			continue
		}
		if !reflect.DeepEqual(g, full.Groups[i]) {
			t.Errorf("group %s differs from the full page's", g.Key)
		}
	}
	for _, g := range full.Groups {
		if !slices.Contains(view.LibLazyKeys, g.Key) {
			continue
		}
		got, err := api.LibraryValues(g.Key)
		if err != nil {
			t.Fatal(err)
		}
		var want []view.LibChoice
		for _, v := range g.Values {
			want = append(want, view.LibChoice{Filter: v.Filter, Label: v.Label})
		}
		if len(want) == 0 && g.Key != "author" {
			t.Fatalf("the fixture has no %s values", g.Key)
		}
		if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
			t.Errorf("LibraryValues(%s) = %v, want %v", g.Key, got, want)
		}
	}
	if vs, err := api.LibraryValues("tag"); err != nil || len(vs) != 0 {
		t.Errorf("LibraryValues(tag) = %v %v, want none", vs, err)
	}

	if p.Stamp == "" || strings.ContainsAny(p.Stamp, "|") {
		t.Fatalf("stamp %q", p.Stamp)
	}
	again, err := api.Library("tester", nil, "")
	if err != nil || again.Stamp != p.Stamp {
		t.Fatalf("same library, stamp %q then %q (%v)", p.Stamp, again.Stamp, err)
	}
	e.MustRun("disable", "pkg:tester.a")
	changed, err := api.Library("", nil, "")
	if err != nil || changed.Stamp == "" || changed.Stamp == p.Stamp {
		t.Fatalf("after a change, stamp %q then %q (%v)", p.Stamp, changed.Stamp, err)
	}
}

// TestRule18FileSearchLeavesCompletionValues: 18 §2. Search files re-reads the Mods field's
// facets as the player types; like the library page, those replies leave out the name:,
// author: and id: values, and FileSearchValues gives the ones the full facets would have.
func TestRule18FileSearchLeavesCompletionValues(t *testing.T) {
	_, api, _ := fixture(t)
	info, err := api.FileSearchInfo()
	if err != nil {
		t.Fatal(err)
	}
	filtered, err := api.FileSearchFilters("tester")
	if err != nil {
		t.Fatal(err)
	}
	for _, reply := range []*view.FileSearchInfo{info, filtered} {
		var lazy []string
		for _, g := range reply.Groups {
			if g.Lazy != slices.Contains(view.LibLazyKeys, g.Key) || (g.Lazy && len(g.Values) != 0) {
				t.Errorf("group %s: lazy %v, %d values", g.Key, g.Lazy, len(g.Values))
			}
			if g.Lazy {
				lazy = append(lazy, g.Key)
			}
		}
		if len(lazy) != len(view.LibLazyKeys) {
			t.Fatalf("lazy groups %v", lazy)
		}
	}

	lib, err := api.fileSearchLibrary()
	if err != nil {
		t.Fatal(err)
	}
	full, err := view.BuildFileSearchInfo(lib, "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range full.Groups {
		if !slices.Contains(view.LibLazyKeys, g.Key) {
			continue
		}
		got, err := api.FileSearchValues(g.Key)
		if err != nil {
			t.Fatal(err)
		}
		var want []view.LibChoice
		for _, v := range g.Values {
			want = append(want, view.LibChoice{Filter: v.Filter, Label: v.Label})
		}
		if len(want) == 0 && g.Key != "author" {
			t.Fatalf("the fixture has no %s values", g.Key)
		}
		if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
			t.Errorf("FileSearchValues(%s) = %v, want %v", g.Key, got, want)
		}
	}
	if vs, err := api.FileSearchValues("tag"); err != nil || len(vs) != 0 {
		t.Errorf("FileSearchValues(tag) = %v %v, want none", vs, err)
	}
}
