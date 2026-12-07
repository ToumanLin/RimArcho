package view_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/view"
)

// TestRule16214FoldOrderGameLocalDataOthers: 16 §2.14 Folders: the folds come in a fixed
// order: game and Workshop, RimArcho's local folder, its data folder, then each other parent
// folder in the order its rows were found.
func TestRule16214FoldOrderGameLocalDataOthers(t *testing.T) {
	t.Parallel()
	e, _, _ := shellEnv(t)
	moved := filepath.Join(e.Root, "elsewhere", "source")
	if err := os.MkdirAll(moved, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.App.Store.SetMeta("cfg:source.dir", moved); err != nil {
		t.Fatal(err)
	}
	rule16214Rank := func(k string) int {
		switch {
		case k == "game":
			return 0
		case k == "local":
			return 1
		case k == "data":
			return 2
		case strings.HasPrefix(k, "at-"):
			return 3
		}
		t.Fatalf("unknown fold key %q", k)
		return -1
	}
	var keys []string
	last := -1
	for _, f := range view.DirectoryGroup(e.App).Folds {
		keys = append(keys, f.Key)
		r := rule16214Rank(f.Key)
		if r < last {
			t.Fatalf("folds out of order: %v", keys)
		}
		last = r
	}
	if len(keys) < 3 || keys[0] != "game" || keys[1] != "local" || last != 3 {
		t.Fatalf("expected game, local, ..., another parent: %v", keys)
	}
}

// TestRule16214WorkshopFetchAndImagesRows: 16 §2.14 Interface: Workshop descriptions and
// images in descriptions are each an on/off row (workshop.fetch, workshop.images).
func TestRule16214WorkshopFetchAndImagesRows(t *testing.T) {
	e, _, _ := shellEnv(t)
	defer view.SetLang("en")
	view.SetLang("en")
	found := map[string]int{}
	for _, g := range view.SettingSections(view.SettingsPage(e.App, nil)) {
		for _, it := range g.Items {
			for _, key := range []string{"workshop.fetch", "workshop.images"} {
				if strings.Join(it.Argv, " ") != "config set "+key+" {}" {
					continue
				}
				found[key]++
				if it.Edit != "choice" || strings.Join(it.Choices, ",") != "on,off" || it.Value != "on" {
					t.Fatalf("%s row: %+v", key, it)
				}
			}
		}
	}
	if found["workshop.fetch"] != 1 || found["workshop.images"] != 1 {
		t.Fatalf("on/off rows found: %v", found)
	}
}
