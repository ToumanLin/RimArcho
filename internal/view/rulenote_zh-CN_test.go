package view

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestRule16ImportedTextInTheLanguage: what RimArcho itself writes into a Chinese window is
// Chinese: the note of a rule imported from another manager, and the status line after a
// folder is moved or located in Settings, which said the CLI's "directory moved: …" (16 §7
// "Text"; 1.1.11 VM round V3, Bug 4). A note the player typed stays as typed.
func TestRule16ImportedTextInTheLanguage(t *testing.T) {
	SetLang("zh")
	defer SetLang("en")
	for in, want := range map[string]string{
		"imported from RimSort":  "从 RimSort 导入",
		"imported from RimCrow":  "从 RimCrow 导入",
		"imported from RimStack": "从 RimStack 导入",
		"my own note":            "my own note",
	} {
		if got := RuleNote(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	js, err := os.ReadFile(filepath.Join("..", "surface", "gui", "assets", "js", "screens.js"))
	if err != nil {
		t.Fatal(err)
	}
	cli := regexp.MustCompile(`(?s)ApplySetting\(\["folder", "(?:move|set)"[^\n]*\n(?:[^\n]*\n){0,2}[^\n]*say\("ok", lines\?\.\[0\]`)
	if m := cli.Find(js); m != nil {
		t.Errorf("Settings shows the CLI's English line after a folder change:\n%s", m)
	}
}
