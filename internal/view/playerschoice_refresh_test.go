package view_test

import (
	"path/filepath"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// hideAndRefresh hides the item that has an action of kind, then checks it stays hidden
// after a full rebuild and after refresh, a partial rebuild that makes the item anew (the
// window runs RebindNeedsLinks on every save, 16 §2.4).
func hideAndRefresh(t *testing.T, e *testkit.Env, kind string, refresh func(*view.Needs) *view.Needs) {
	t.Helper()
	find := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			for _, a := range n.Items[i].Actions {
				if a.Kind == kind {
					return &n.Items[i]
				}
			}
		}
		t.Fatalf("no item with %s: %+v", kind, n.Items)
		return nil
	}
	n := needsOf(t, e)
	hidden := false
	for _, a := range find(n).Actions {
		if a.Kind == view.ActDismiss {
			if _, err := view.Do(e.App, a, 0); err != nil {
				t.Fatal(err)
			}
			hidden = true
		}
	}
	if !hidden {
		t.Fatal("no dismiss")
	}
	n = needsOf(t, e)
	if !find(n).Dismissed {
		t.Fatal("not hidden after a full rebuild")
	}
	for i := 0; i < 2; i++ {
		if n = refresh(n); !find(n).Dismissed {
			t.Fatalf("shown again by partial refresh %d: %+v", i+1, find(n))
		}
	}
	if es, _ := e.App.Ignored(); len(es) != 1 {
		t.Fatalf("list: %+v", es)
	}
}

func TestHiddenDirectoryItemSurvivesRefresh(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	dirs, err := e.App.ManagedDirectories()
	if err != nil || len(dirs) == 0 {
		t.Fatalf("dirs %v %v", dirs, err)
	}
	// an unfinished location change makes the directory need locating (app.ManagedDirectories)
	if err := e.App.Store.SetMeta("directory.links:"+dirs[0].ID, "x"); err != nil {
		t.Fatal(err)
	}
	hideAndRefresh(t, e, view.ActLocateDirectory, func(n *view.Needs) *view.Needs { return view.RefreshDirectories(e.App, n) })
}

// A broken link is a warning with Ignore (16 §2.4, 09 §2): once ignored, the links item is
// gone after a full rebuild and after RebindNeedsLinks, which makes it anew from the links.
func TestIgnoredLinkItemSurvivesRebind(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.MustRun("scan")
	e.Junction(filepath.Join(e.Game, "Mods", "_Archo_env_old-id"), filepath.Join(e.Root, "missing-target"))
	links := func(n *view.Needs) *view.Need {
		for i := range n.Items {
			if len(n.Items[i].LinkGroups) > 0 && !n.Items[i].Dim {
				return &n.Items[i]
			}
		}
		return nil
	}
	n := needsOf(t, e)
	it := links(n)
	if it == nil {
		t.Fatal("no links item")
	}
	ignored := false
	for _, a := range it.Actions {
		if a.Kind == view.ActIgnore {
			if _, err := view.Do(e.App, a, 0); err != nil {
				t.Fatal(err)
			}
			ignored = true
		}
	}
	if !ignored {
		t.Fatalf("no ignore: %+v", it.Actions)
	}
	if n = needsOf(t, e); links(n) != nil {
		t.Fatal("shown after a full rebuild")
	}
	r, err := e.App.ReadSession()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	ls, err := r.InspectGameLinks()
	if err != nil {
		t.Fatal(err)
	}
	if links(view.RebindNeedsLinks(r, n, ls)) != nil {
		t.Fatal("shown again by the rebind")
	}
	if es, _ := e.App.Ignored(); len(es) != 1 {
		t.Fatalf("list: %+v", es)
	}
}
