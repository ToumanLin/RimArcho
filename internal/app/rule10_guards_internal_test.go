package app

import (
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/store"
)

// 10 §1: a pack folder is the Mod's folder name with every run of characters outside
// [A-Za-z0-9._-] replaced by "_", and a name already used (case ignored) gets -2, -3.
// 10 §3 step 3: a pack link is !ArchoPack_<pack name>_<folder>, the pack name's special
// characters replaced by "_".
func TestRule10PackFolderAndLinkNames(t *testing.T) {
	t.Parallel()
	used := map[string]bool{}
	for _, c := range []struct{ rel, want string }{
		{"Mods/My Mod (1)", "My_Mod_1_"},
		{"Mods/My Mod (1)", "My_Mod_1_-2"},
		{"Mods/my mod [1]", "my_mod_1_-3"},
		{"Mods/a.b-c_d", "a.b-c_d"},
		{"Mods/整合", "_"},
	} {
		if got := packFolder(&store.Mod{Rel: c.rel, PackageID: "x.y"}, used); got != c.want {
			t.Errorf("packFolder(%q) = %q, want %q", c.rel, got, c.want)
		}
	}
	if got := packLinkName("my pack!", "Foo"); got != "!ArchoPack_my_pack__Foo" {
		t.Errorf("packLinkName = %q", got)
	}
}

// 10 §1 "Pack names": up to 64 letters, digits, spaces, . _ -, starting with a letter or
// digit, not ending in a dot or space.
func TestRule10PackNameEnds(t *testing.T) {
	t.Parallel()
	for name, ok := range map[string]bool{
		"a.b": true, "a b": true, "a.": false, "a ": false, "": false, ".a": false,
		strings.Repeat("a", 64): true, strings.Repeat("a", 65): false, "a/b": false,
	} {
		if err := checkPackName(name); (err == nil) != ok {
			t.Errorf("checkPackName(%q) = %v, want ok=%v", name, err, ok)
		}
	}
}

// 10 §1 "Carried Mod settings": import refuses a settings file over 4 MB, a total over
// 32 MB, a class that is not part of a file name, and a HugsLib element that is not one
// element named by its id.
func TestRule10CarriedSettingsLimits(t *testing.T) {
	t.Parallel()
	file := func(class string, n int) PackSettingsFile {
		return PackSettingsFile{PackageID: "a.b", Class: class, XML: strings.Repeat("x", n)}
	}
	ok := &PackSettings{Files: []PackSettingsFile{file("Mod", 10)}, HugsLib: []PackHugsLib{{PackageID: "a.b", ID: "Pack", XML: "<Pack><x>1</x></Pack>"}}}
	if err := ok.check(); err != nil {
		t.Fatalf("valid settings refused: %v", err)
	}
	var big []PackSettingsFile
	for i := 0; i < 8; i++ {
		big = append(big, file("Mod", 4<<20))
	}
	if err := (&PackSettings{Files: big}).check(); err != nil {
		t.Fatalf("exactly 32 MB refused: %v", err)
	}
	for name, s := range map[string]*PackSettings{
		"file over 4 MB":     {Files: []PackSettingsFile{file("Mod", 4<<20+1)}},
		"total over 32 MB":   {Files: append(append([]PackSettingsFile{}, big...), file("Mod", 1))},
		"class with a slash": {Files: []PackSettingsFile{file("a/b", 1)}},
		"class with a dot":   {Files: []PackSettingsFile{file("a.b", 1)}},
		"HugsLib other root": {HugsLib: []PackHugsLib{{PackageID: "a.b", ID: "Pack", XML: "<Other/>"}}},
	} {
		if err := s.check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// 10 §5: a pack's ignore key is pack|<name>@<created>.<revision>.<game version>, so it holds
// until the pack or the game changes.
func TestRule10PackIgnoreKey(t *testing.T) {
	t.Parallel()
	p := &Pack{Name: "Big Pack", Revision: 2, Created: time.Unix(1700000000, 0)}
	if got := packKey(p, "1.6.4633 Rev1261"); got != "pack|big pack@1700000000.2.1.6.4633 rev1261" {
		t.Fatalf("packKey = %q", got)
	}
	q := *p
	q.Revision = 3
	if packKey(&q, "1.6") == packKey(p, "1.6") || packKey(p, "1.6") == packKey(p, "1.5") {
		t.Fatal("the key does not change with the revision or the game")
	}
}
