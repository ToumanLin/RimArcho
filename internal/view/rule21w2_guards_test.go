package view

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 21 §1: the looks interface and CLI say look, texture and in game; never picture, image or
// appearance. Checked in the text the player and the agent read: Go string literals of the
// looks views, commands and MCP tools, and the T("…") texts of the window's looks modules.
func TestRule21LooksWording(t *testing.T) {
	banned := regexp.MustCompile(`(?i)\b(pictures?|images?|appearances?)\b`)
	goStr := regexp.MustCompile("\"(?:[^\"\\\\\\n]|\\\\.)*\"|`[^`]*`")
	jsT := regexp.MustCompile(`\bTf?\(\s*"((?:[^"\\]|\\.)*)"`)
	root := filepath.Join("..", "..")
	files := map[string]*regexp.Regexp{
		"internal/view/looks.go":        goStr,
		"internal/cmds/looks.go":        goStr,
		"internal/surface/mcp/looks.go": goStr,
		"internal/surface/gui/looks.go": goStr,
	}
	js, _ := filepath.Glob(filepath.Join(root, "internal", "surface", "gui", "assets", "js", "looks*.js"))
	if len(js) < 4 {
		t.Fatalf("looks modules: %v", js)
	}
	for _, f := range js {
		rel, _ := filepath.Rel(root, f)
		files[filepath.ToSlash(rel)] = jsT
	}
	for f, lit := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			if t := strings.TrimSpace(line); strings.HasPrefix(t, "//") || strings.HasPrefix(t, "import") || strings.HasPrefix(t, "\"") && strings.HasSuffix(t, "\"") && strings.Contains(t, "/") {
				continue // comments and import paths
			}
			for _, s := range lit.FindAllString(line, -1) {
				if banned.MatchString(s) {
					t.Errorf("%s: %s", f, s)
				}
			}
		}
	}
	desc, err := os.ReadFile(filepath.Join(root, "internal", "surface", "mcp", "desc.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(desc), "\n") {
		if strings.HasPrefix(line, "const descListLooks") || strings.HasPrefix(line, "const descManageLooks") {
			if banned.MatchString(line) {
				t.Errorf("desc.go: %s", line)
			}
		}
	}
}
