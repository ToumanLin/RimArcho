package content

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// 17 §6: LoadFolders' IfDLCActive / IfDLCNotActive count as IfModActive / IfModNotActive,
// and a _steam suffix in the package IDs is stripped before the check.
func TestRule17IfDLCActiveIsIfModActive(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"Ideo", "NoIdeo", "Steam"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	xml := `<loadFolders><v1.6>
  <li>/</li>
  <li IfDLCActive="Ludeon.RimWorld.Ideology">Ideo</li>
  <li IfDLCNotActive="Ludeon.RimWorld.Ideology">NoIdeo</li>
  <li IfModActive="some.mod_steam">Steam</li>
</v1.6></loadFolders>`
	rel := func(r Resolved) []string {
		var out []string
		for _, f := range r.Folders {
			if f != root {
				out = append(out, filepath.Base(f))
			}
		}
		slices.Sort(out)
		return out
	}
	with := Resolve(root, xml, "1.6", func(p string) bool { return p == "ludeon.rimworld.ideology" || p == "some.mod" })
	if got := rel(with); !slices.Equal(got, []string{"Ideo", "Steam"}) {
		t.Errorf("Ideology and some.mod active: folders %v, want [Ideo Steam]", got)
	}
	without := Resolve(root, xml, "1.6", func(string) bool { return false })
	if got := rel(without); !slices.Equal(got, []string{"NoIdeo"}) {
		t.Errorf("nothing active: folders %v, want [NoIdeo]", got)
	}
}
