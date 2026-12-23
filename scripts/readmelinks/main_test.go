package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestReleaseReadmeLinks: a release's README has no relative link to a file the release does
// not carry; such a link leads to this version on GitHub, pictures to their raw file, and
// links to files beside it, to a section and to other sites stay (17 §5).
func TestReleaseReadmeLinks(t *testing.T) {
	t.Parallel()
	has := func(name string) bool { return name == "LICENSE" }
	for in, want := range map[string]string{
		"[p](docs/privacy.md#what)":         "[p](" + repository + "/blob/v1.3.0/docs/privacy.md#what)",
		`<img src="docs/assets/a.gif" w>`:   `<img src="` + repository + `/raw/v1.3.0/docs/assets/a.gif" w>`,
		"[![x](docs/b.webp)](UserGuide/)":   "[![x](" + repository + "/raw/v1.3.0/docs/b.webp)](" + repository + "/blob/v1.3.0/UserGuide)",
		"[l](LICENSE) [s](#install)":        "[l](LICENSE) [s](#install)",
		"[o](https://example.com/README.x)": "[o](https://example.com/README.x)",
	} {
		if got := links(in, "1.3.0", has); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
	dir := t.TempDir()
	for _, n := range []string{"README.md", "README.zh-CN.md", "CHANGELOG.md", "LICENSE"} {
		b, err := os.ReadFile(filepath.Join("..", "..", n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := rewrite(dir, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	relative := regexp.MustCompile(`(?:\]\(|(?:src|href)=")((?:docs|UserGuide|internal|skills)/[^)"]*)`)
	for _, n := range []string{"README.md", "README.zh-CN.md"} {
		b, _ := os.ReadFile(filepath.Join(dir, n))
		if m := relative.FindString(string(b)); m != "" {
			t.Errorf("%s still has %s", n, m)
		}
		if !strings.Contains(string(b), "/blob/v1.3.0/docs/privacy") {
			t.Errorf("%s does not lead to the privacy page", n)
		}
	}
}
