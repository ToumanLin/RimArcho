package workshoppublish_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/workshoppublish"
)

// modFixture is an author's synthetic Mod folder; "" in extra leaves a file out.
func modFixture(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"About/About.xml":           "<ModMetaData><name>Synthetic Beds</name><packageId>test.beds</packageId><description> Beds. </description><supportedVersions><li>1.6</li><li>1.7</li></supportedVersions></ModMetaData>",
		"About/PublishedFileId.txt": "4242\n",
		"About/preview.png":         "synthetic preview",
		"1.6/Assemblies/Beds.dll":   "synthetic 1.6",
		"Defs/Beds.xml":             "<Defs/>",
	}
	for name, text := range extra {
		files[name] = text
	}
	for name, text := range files {
		if text != "" {
			write(t, filepath.Join(dir, filepath.FromSlash(name)), []byte(text))
		}
	}
	return dir
}

func paths(m *workshoppublish.ModItem) []string {
	var out []string
	for _, f := range m.Files {
		out = append(out, f.Path)
	}
	return out
}

func leftOut(m *workshoppublish.ModItem) []string {
	var out []string
	for _, f := range m.LeftOut {
		out = append(out, f.Path)
	}
	slices.Sort(out)
	return out
}

func warned(m *workshoppublish.ModItem, path string) bool {
	return slices.ContainsFunc(m.Warnings, func(w string) bool { return strings.HasPrefix(w, path+": ") })
}

// Every place the game loads a DLL from is accepted without a warning; another place, a
// program, a script and an archive are uploaded with one.
func TestReadModDLLLayoutsAndWarnings(t *testing.T) {
	loaded := []string{"Assemblies/A.dll", "Common/Assemblies/A.dll", "1.5/Assemblies/Sub/A.dll", "v1.4/Assemblies/A.dll",
		"Versions/New/Assemblies/A.dll", "Compat/Assemblies/A.dll", "Lunar/Components/A.dll"}
	odd := []string{"Tools/run.exe", "Tools/go.ps1", "Extra/pack.zip", "Extra/A.dll", "Extra/Assemblies/A.dll"}
	extra := map[string]string{"LoadFolders.xml": `<loadFolders><v1.6><li>/</li><li>Versions\New</li><li IfModActive="a.b">Compat/</li><li>../Other</li></v1.6></loadFolders>`}
	for _, p := range slices.Concat(loaded, odd) {
		extra[p] = "synthetic"
	}
	m, err := workshoppublish.ReadMod(modFixture(t, extra), "", workshoppublish.ModOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range loaded {
		if !slices.Contains(paths(m), p) || warned(m, p) {
			t.Errorf("%s: uploaded %v, warned %v; want uploaded without a warning", p, slices.Contains(paths(m), p), warned(m, p))
		}
	}
	for _, p := range odd {
		if !slices.Contains(paths(m), p) || !warned(m, p) {
			t.Errorf("%s: uploaded %v, warned %v; want both", p, slices.Contains(paths(m), p), warned(m, p))
		}
	}
	if !strings.Contains(strings.Join(m.Warnings, "\n"), "../Other") {
		t.Errorf("no warning for a load folder outside the Mod: %q", m.Warnings)
	}
}

// Development files are left out and listed, but never what the game loads.
func TestReadModNeverDropsLoadedContent(t *testing.T) {
	m, err := workshoppublish.ReadMod(modFixture(t, map[string]string{
		"LoadFolders.xml":               "<loadFolders><v1.7><li>bin/1.7</li></v1.7></loadFolders>",
		"Beds.csproj":                   "<Project/>", // obj beside it is output; bin is named above
		"bin/1.7/Assemblies/Beds.dll":   "loaded",
		"obj/Beds.dll":                  "output",
		"Source/Beds.cs":                "code",
		"Source/bin/Beds.dll":           "output",
		"Source/Deep/obj/x.cache":       "output",
		"Textures/Things/bin/Bin.png":   "loaded",
		"1.6/Assemblies/obj/Beds.dll":   "loaded",
		"Data/bin/table.txt":            "read by the Mod's code",
		"Defs/.Hidden.xml":              "loaded",
		".env":                          "secret",
		".git/config":                   "git",
		".gitignore":                    "git",
		"Defs/.vs/state":                "editor",
		"Textures/.DS_Store":            "system",
		"Backups/original/Beds.xml":     "backup",
		"Notes/todo.txt":                "private",
		"Languages/English/obj/Key.xml": "loaded",
	}), "", workshoppublish.ModOptions{Exclude: []string{"backups/", `Notes\todo.txt`, "Missing"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.6/Assemblies/Beds.dll", "1.6/Assemblies/obj/Beds.dll", "About/About.xml", "About/PublishedFileId.txt", "About/preview.png",
		"Beds.csproj", "Data/bin/table.txt", "Defs/.Hidden.xml", "Defs/Beds.xml", "Languages/English/obj/Key.xml", "LoadFolders.xml", "Source/Beds.cs",
		"Textures/Things/bin/Bin.png", "bin/1.7/Assemblies/Beds.dll"}
	if got := paths(m); !slices.Equal(got, want) {
		t.Errorf("uploaded %q\nwant %q", got, want)
	}
	if got := leftOut(m); !slices.Equal(got, []string{".env", ".git", ".gitignore", "Backups", "Defs/.vs", "Notes/todo.txt", "Source/Deep/obj", "Source/bin", "Textures/.DS_Store", "obj"}) {
		t.Errorf("left out %q", got)
	}
	if !warned(m, "Defs/.Hidden.xml") || !slices.Contains(m.Warnings, "the excluded path missing is not in the Mod") {
		t.Errorf("warnings %q", m.Warnings)
	}
}

// The copies are exactly what the hashes say, and an unchanged Mod reads the same.
func TestReadModStagesWhatItHashes(t *testing.T) {
	dir, stage := modFixture(t, nil), filepath.Join(t.TempDir(), "content")
	o := workshoppublish.ModOptions{ID: 99}
	preview, err := workshoppublish.ReadMod(dir, "", o)
	if err != nil {
		t.Fatal(err)
	}
	m, err := workshoppublish.ReadMod(dir, stage, o)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(preview.Files, m.Files) {
		t.Fatalf("preview %+v\npublish %+v", preview.Files, m.Files)
	}
	staged := files(t, stage)
	slices.Sort(staged)
	if !slices.Equal(staged, paths(m)) {
		t.Fatalf("staged %q, listed %q", staged, paths(m))
	}
	for _, f := range m.Files {
		b, err := os.ReadFile(filepath.Join(stage, filepath.FromSlash(f.Path)))
		sum := sha256.Sum256(b)
		if err != nil || int64(len(b)) != f.Size || hex.EncodeToString(sum[:]) != f.SHA256 {
			t.Errorf("%s: staged %d bytes, %+v, %v", f.Path, len(b), f, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(stage, "About", "PublishedFileId.txt")); string(b) != "99\n" {
		t.Errorf("staged ID file %q", b)
	}
	if b, _ := os.ReadFile(m.IDFile); string(b) != "4242\n" || !strings.Contains(strings.Join(m.Warnings, "\n"), "names item 4242") {
		t.Errorf("the Mod's own ID file %q, warnings %q", b, m.Warnings)
	}
	if m.Title != "Synthetic Beds" || m.Description != "Beds." || !slices.Equal(m.Tags, []string{"Mod", "1.6", "1.7"}) || m.Preview == nil || m.Preview.Path != "About/preview.png" {
		t.Errorf("item %+v", m)
	}
}

func TestReadModTargetAndRefusals(t *testing.T) {
	known := func(string) uint64 { return 77 }
	noID := map[string]string{"About/PublishedFileId.txt": ""}
	for _, tc := range []struct {
		name  string
		extra map[string]string
		o     workshoppublish.ModOptions
		id    uint64
		err   string
	}{
		{"its own item", nil, workshoppublish.ModOptions{Known: known}, 4242, ""},
		{"an explicit item", nil, workshoppublish.ModOptions{ID: 99}, 99, ""},
		{"an unfinished item", noID, workshoppublish.ModOptions{Known: known}, 77, ""},
		{"a new item", noID, workshoppublish.ModOptions{New: true}, 0, ""},
		{"no item", noID, workshoppublish.ModOptions{}, 0, "--new-item"},
		{"new with an ID", nil, workshoppublish.ModOptions{New: true}, 0, "names 4242"},
		{"new with an unfinished item", noID, workshoppublish.ModOptions{New: true, Known: known}, 0, "already created item 77"},
		{"new and an item", noID, workshoppublish.ModOptions{New: true, ID: 5}, 0, "together"},
		{"a bad ID file", map[string]string{"About/PublishedFileId.txt": "12x"}, workshoppublish.ModOptions{ID: 5}, 0, "positive decimal"},
		{"the retired item", map[string]string{"About/PublishedFileId.txt": "3835688284"}, workshoppublish.ModOptions{}, 0, "retired"},
		{"official content", map[string]string{"About/About.xml": "<ModMetaData><name>Core</name><packageId>Ludeon.RimWorld</packageId><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>"}, workshoppublish.ModOptions{}, 0, "Ludeon's"},
		{"a long name", map[string]string{"About/About.xml": "<ModMetaData><name>" + strings.Repeat("x", 129) + "</name><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>"}, workshoppublish.ModOptions{}, 0, "at most 128"},
		{"no versions", map[string]string{"About/About.xml": "<ModMetaData><name>No Versions</name></ModMetaData>"}, workshoppublish.ModOptions{}, 0, "supported game versions"},
		{"not a Mod", map[string]string{"About/About.xml": ""}, workshoppublish.ModOptions{}, 0, "not a Mod folder"},
		{"excluding the parent", nil, workshoppublish.ModOptions{Exclude: []string{"a/../../x"}}, 0, "inside the Mod"},
		{"excluding itself", nil, workshoppublish.ModOptions{Exclude: []string{"."}}, 0, "inside the Mod"},
		{"excluding About", nil, workshoppublish.ModOptions{Exclude: []string{`About\About.xml`}}, 0, "About.xml"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := workshoppublish.ReadMod(modFixture(t, tc.extra), "", tc.o)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("error %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil || m.ID != tc.id {
				t.Fatalf("%+v, %v; want item %d", m, err, tc.id)
			}
		})
	}
}

// A link (a junction on Windows) anywhere in the upload is refused, whether it leaves the
// Mod or not; one that is left out is never followed. A link to the Mod itself is resolved.
func TestReadModLinks(t *testing.T) {
	outside := t.TempDir()
	write(t, filepath.Join(outside, "private.txt"), []byte("outside"))
	link := func(t *testing.T, to, target string) {
		t.Helper()
		if err := source.CreateLink(to, target); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = source.RemoveLink(to) })
	}
	for _, rel := range []string{"Textures", "Source/bin", "bin"} {
		dir := modFixture(t, map[string]string{"Source/Beds.cs": "code"})
		link(t, filepath.Join(dir, filepath.FromSlash(rel)), outside)
		m, err := workshoppublish.ReadMod(dir, "", workshoppublish.ModOptions{})
		if err == nil || !strings.Contains(err.Error(), rel+" is a link") {
			t.Errorf("%s to a folder outside: %v, %v", rel, m, err)
		}
		m, err = workshoppublish.ReadMod(dir, "", workshoppublish.ModOptions{Exclude: []string{rel}})
		if err != nil || slices.ContainsFunc(paths(m), func(p string) bool { return strings.Contains(p, "private") }) {
			t.Errorf("%s excluded: %v", rel, err)
		}
	}
	dir := modFixture(t, nil)
	link(t, filepath.Join(dir, "Patches"), filepath.Join(dir, "Defs"))
	if _, err := workshoppublish.ReadMod(dir, "", workshoppublish.ModOptions{}); err == nil || !strings.Contains(err.Error(), "is a link") {
		t.Errorf("a link inside the Mod: %v", err)
	}
	about := t.TempDir()
	link(t, filepath.Join(about, "About"), filepath.Join(modFixture(t, nil), "About"))
	if _, err := workshoppublish.ReadMod(about, "", workshoppublish.ModOptions{}); err == nil {
		t.Error("read About through a link")
	}
	real := modFixture(t, nil)
	alias := filepath.Join(t.TempDir(), "alias")
	link(t, alias, real)
	want, _ := source.RealPath(real)
	if m, err := workshoppublish.ReadMod(alias, "", workshoppublish.ModOptions{}); err != nil || m.Source != want {
		t.Errorf("a link to the Mod: %+v, %v", m, err)
	}
	// A file link needs a privilege on Windows, so it is checked where it can be made.
	for _, rel := range []string{"About/PublishedFileId.txt", "LoadFolders.xml", "Defs/Linked.xml"} {
		dir := modFixture(t, map[string]string{"About/PublishedFileId.txt": ""})
		if err := os.Symlink(filepath.Join(outside, "private.txt"), filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			if runtime.GOOS != "windows" {
				t.Fatal(err)
			}
			continue
		}
		if _, err := workshoppublish.ReadMod(dir, "", workshoppublish.ModOptions{New: true}); err == nil || !strings.Contains(err.Error(), rel+" is a link") {
			t.Errorf("%s: %v", rel, err)
		}
	}
}
