package content

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// rule05Mod makes a Mod folder with the given subfolders (and an XML file at each relative
// path in files) and returns its root.
func rule05Mod(t *testing.T, dirs []string, files ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("<Defs/>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// rule05Rel returns r.Folders relative to root, with "." for the root.
func rule05Rel(t *testing.T, root string, r Resolved) []string {
	t.Helper()
	var out []string
	for _, f := range r.Folders {
		rel, err := filepath.Rel(root, f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out
}

func rule05Active(ids ...string) Active {
	return func(p string) bool { return slices.Contains(ids, p) }
}

// 05 §1 "Without LoadFolders.xml": the version folder (exact, else the highest not above
// the game's, else the lowest; names ^[vV]?\d+\.\d+$; versions compare as numbers, 1.10 >
// 1.6), then Common, then the root, highest priority first.
func TestRule05VersionFoldersWithoutLoadFolders(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		dirs []string
		mm   string
		want []string
	}{
		{"exact", []string{"1.5", "1.6", "Common"}, "1.6", []string{"1.6", "Common", "."}},
		{"highest not above", []string{"1.4", "1.5", "1.7"}, "1.6", []string{"1.5", "."}},
		{"lowest when all above", []string{"1.7", "1.8"}, "1.6", []string{"1.7", "."}},
		{"numeric compare", []string{"1.6", "1.10"}, "1.10", []string{"1.10", "."}},
		{"numeric not above", []string{"1.9", "1.10"}, "1.9", []string{"1.9", "."}},
		{"numeric lowest", []string{"1.6", "1.10"}, "1.5", []string{"1.6", "."}},
		{"v prefix", []string{"v1.6", "Common"}, "1.6", []string{"v1.6", "Common", "."}},
		{"not a version name", []string{"1.6-old", "Version 1.6"}, "1.6", []string{"."}},
	}
	for _, c := range cases {
		root := rule05Mod(t, c.dirs)
		got := rule05Rel(t, root, Resolve(root, "", c.mm, nil))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: folders %v, want %v", c.name, got, c.want)
		}
	}
}

// 05 §1 "With LoadFolders.xml": the exact tag, else the highest tag not above the game's,
// else <default>, else the lowest; within it unconditional entries apply and IfModActive,
// IfModNotActive, IfModActiveAll (and the legacy IfDLCActive / IfDLCNotActive as the first
// two) are evaluated against the list, with "_steam" stripped from their packageIds; a
// loaded conditional folder records the packages its condition names (Requires).
func TestRule05LoadFoldersTagsAndConditions(t *testing.T) {
	t.Parallel()
	root := rule05Mod(t, nil)
	tags := `<loadFolders>
  <v1.4><li>/</li><li>old</li></v1.4>
  <v1.5><li>/</li><li>five</li></v1.5>
  <v1.8><li>/</li><li>eight</li></v1.8>
  <default><li>/</li><li>dflt</li></default>
</loadFolders>`
	for mm, want := range map[string][]string{
		"1.5": {"five", "."},  // exact
		"1.6": {"five", "."},  // highest not above
		"1.3": {"dflt", "."},  // none not above: default
		"1.8": {"eight", "."}, // exact
	} {
		if got := rule05Rel(t, root, Resolve(root, tags, mm, nil)); !slices.Equal(got, want) {
			t.Errorf("tag for %s: %v, want %v", mm, got, want)
		}
	}
	lowest := `<loadFolders><v1.7><li>seven</li></v1.7><v1.8><li>eight</li></v1.8></loadFolders>`
	if got := rule05Rel(t, root, Resolve(root, lowest, "1.6", nil)); !slices.Equal(got, []string{"seven"}) {
		t.Errorf("lowest tag: %v", got)
	}

	conds := `<loadFolders><v1.6>
  <li>/</li>
  <li IfModActive="Author.Lib_steam">lib</li>
  <li IfModNotActive="author.other">noother</li>
  <li IfModActiveAll="a.one,a.two">both</li>
  <li IfDLCActive="ludeon.rimworld.biotech">bio</li>
  <li IfDLCNotActive="ludeon.rimworld.ideology">noideo</li>
</v1.6></loadFolders>`
	r := Resolve(root, conds, "1.6", rule05Active("author.lib", "a.one", "ludeon.rimworld.biotech", "ludeon.rimworld.ideology"))
	got := rule05Rel(t, root, r)
	slices.Sort(got)
	if want := []string{".", "bio", "lib", "noother"}; !slices.Equal(got, want) {
		t.Errorf("conditions: %v, want %v", got, want)
	}
	if req := r.Requires[filepath.Join(root, "lib")]; !slices.Equal(req, []string{"author.lib"}) {
		t.Errorf("Requires of lib = %v, want [author.lib] (lower case, _steam stripped)", req)
	}
	r = Resolve(root, conds, "1.6", rule05Active("author.lib", "a.one", "a.two"))
	if got := rule05Rel(t, root, r); !slices.Contains(got, "both") || slices.Contains(got, "bio") || !slices.Contains(got, "noideo") {
		t.Errorf("IfModActiveAll / IfDLC*: %v", got)
	}
}

// 05 §1: for resources with the same relative path only the copy with the highest priority
// is used.
func TestRule05SameRelativePathHighestPriority(t *testing.T) {
	t.Parallel()
	root := rule05Mod(t, nil, "1.6/Defs/Things.xml", "Defs/Things.xml", "Defs/Other.xml")
	r := Resolve(root, "", "1.6", nil)
	var rels []string
	for _, a := range Assets(root, r.Folders, "Defs") {
		rels = append(rels, a.Rel)
	}
	if want := []string{"1.6/Defs/Things.xml", "Defs/Other.xml"}; !slices.Equal(rels, want) {
		t.Errorf("assets %v, want %v", rels, want)
	}
}

// 05 §1 "Cache key": the folder key keeps priority order and duplicates, and cleans paths
// and separators first.
func TestRule05FolderKeyOrderAndCleaning(t *testing.T) {
	t.Parallel()
	h := []byte{1, 2}
	if FolderKey(h, []string{"a", "b"}) == FolderKey(h, []string{"b", "a"}) {
		t.Error("order does not change the key")
	}
	if FolderKey(h, []string{"a", "a"}) == FolderKey(h, []string{"a"}) {
		t.Error("a duplicate does not change the key")
	}
	if FolderKey(h, []string{`x/./y/`}) != FolderKey(h, []string{filepath.Join("x", "y")}) {
		t.Error("paths are not cleaned before keying")
	}
}
