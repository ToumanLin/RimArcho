package subscribe_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// 17 §1: Git subscriptions use go-git (pure Go), never the system git: no file of the
// subscribe package starts a program.
func TestRule17GitSubscriptionsArePureGo(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	seen := false
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		ast, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range ast.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if p == "os/exec" {
				t.Errorf("%s imports os/exec: Git subscriptions must not run the system git", f)
			}
			if strings.HasPrefix(p, "github.com/go-git/go-git/") {
				seen = true
			}
		}
	}
	if !seen {
		t.Error("no file imports go-git: where do Git subscriptions fetch now?")
	}
}
