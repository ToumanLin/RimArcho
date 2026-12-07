package modsearch

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// 17 §7.5: file search is pure Go and never runs rg.exe or any other program.
func TestRule17SearchIsPureGo(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		ast, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range ast.Imports {
			if p := strings.Trim(imp.Path.Value, `"`); p == "os/exec" || p == "syscall" {
				t.Errorf("%s imports %s: file search runs no program", f, p)
			}
		}
	}
}
