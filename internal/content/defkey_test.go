package content

import (
	"os"
	"path/filepath"
	"testing"
)

// DefKey leaves out a folder only a condition loads when it holds no Defs, Assemblies or
// Lunar/Components: flipping a patch-only compatibility folder keeps the key, flipping one
// with Defs or DLLs changes it, and a folder also loaded without a condition always counts.
func TestDefKeyIgnoresConditionalFoldersWithoutFacts(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"1.6/Defs", "Compat/Patches/Patches", "Compat/Defs/Defs", "Compat/Code/Assemblies", "Both/Patches"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	lf := `<loadFolders><v1.6>
<li>/</li><li>1.6</li>
<li IfModActive="a.patches">Compat/Patches</li>
<li IfModActive="a.defs">Compat/Defs</li>
<li IfModActive="a.code">Compat/Code</li>
<li IfModActive="a.both">Both</li><li>Both</li>
</v1.6></loadFolders>`
	snap := []byte{1, 2}
	key := func(on ...string) (string, string) {
		act := map[string]bool{}
		for _, p := range on {
			act[p] = true
		}
		r := Resolve(root, lf, "1.6", func(p string) bool { return act[p] })
		return r.DefKey(snap, HasFactFolders), r.Key(snap, "1.6")
	}
	base, baseAll := key()
	if k, all := key("a.patches"); k != base || all == baseAll {
		t.Errorf("a patch-only folder: DefKey changed (%v) or Key did not (%v)", k != base, all == baseAll)
	}
	if k, _ := key("a.defs"); k == base {
		t.Error("a folder with Defs: DefKey did not change")
	}
	if k, _ := key("a.code"); k == base {
		t.Error("a folder with Assemblies: DefKey did not change")
	}
	if k, _ := key("a.both"); k == base {
		t.Error("a folder also loaded without a condition (twice now): DefKey did not change")
	}
	r := Resolve(root, lf, "1.6", func(string) bool { return true })
	if r.DefKey(snap, nil) != r.Key(snap, "1.6") {
		t.Error("DefKey without has is not Key")
	}
}
