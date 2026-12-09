//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// A block of preformatted lines (a dry run's text) is never a word-facts group: that class
// makes it a flex row, so each marked path became an item of its own beside the text before
// it (VM round 119-rest: Add subscription › local folder showed the folder label under the Mod's name
// and the folder far right).
func TestUIPreLinesNotFlex(t *testing.T) {
	t.Parallel()
	pre := regexp.MustCompile(`el\("pre",\s*"([^"]*)"`)
	files, err := fs.Glob(assets, "assets/js/*.js")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, f := range files {
		b, err := fs.ReadFile(assets, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range pre.FindAllStringSubmatch(string(b), -1) {
			if strings.Contains(" "+m[1]+" ", " word-facts ") {
				t.Errorf("%s: el(\"pre\", %q): lines are not a word-facts group", f, m[1])
			}
		}
	}
}
