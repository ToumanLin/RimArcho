package view

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 16 §7 "Wording" rule 7: every noun counted with view.Plural has its three East Slavic
// forms (@plural.<noun>: one|few|many) in the Russian locale, so a Russian count never falls
// back to "label: number" for a noun that changes with the number.
func TestRule167W3RussianFormsForEveryPluralNoun(t *testing.T) {
	t.Parallel()
	nouns := map[string]string{}
	root := filepath.Join("..")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		inView := f.Name.Name == "view"
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok || len(c.Args) != 2 {
				return true
			}
			switch fn := c.Fun.(type) {
			case *ast.Ident:
				if !inView || fn.Name != "Plural" {
					return true
				}
			case *ast.SelectorExpr:
				if x, ok := fn.X.(*ast.Ident); !ok || x.Name != "view" || fn.Sel.Name != "Plural" {
					return true
				}
			default:
				return true
			}
			if lit, ok := c.Args[1].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				s, _ := strconv.Unquote(lit.Value)
				nouns[strings.ToLower(s)] = fset.Position(c.Pos()).String()
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(nouns) < 3 {
		t.Fatalf("found only %d nouns counted with Plural", len(nouns))
	}
	for noun, at := range nouns {
		key := "@plural." + noun
		forms := localeExtra("ru", key)
		if forms == key || len(strings.Split(forms, "|")) != 3 {
			t.Errorf("%s: Plural(n, %q) has no three Russian forms (%s)", at, noun, key)
		}
	}
}
