package archlint

import (
	"fmt"
	"go/ast"
	"strconv"
	"testing"
)

// rule17w3aWithTests is every Go file with its whole syntax, tests included. repoSource
// leaves _test.go files out, so the test-file halves of testChildWindowProblems and
// trashProblems never see a test through it.
var rule17w3aWithTests parsed

func rule17w3aRepoWithTests(t testing.TB) []*goFile {
	return parseRepo(t, &rule17w3aWithTests, 0, true)
}

// rule17w3aUnhiddenTestChildren is testChildWindowProblems that also accepts the two-step
// form `cmd := exec.Command(…); … hide.Cmd(cmd)` within one top-level declaration.
func rule17w3aUnhiddenTestChildren(files []*goFile, mod string) []string {
	var out []string
	for _, g := range files {
		if !g.test || g.dir == "internal/archlint" || unixOnly(g.path) {
			continue
		}
		imp := g.imports()
		isHide := func(call *ast.CallExpr) bool {
			s, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || s.Sel.Name != "Cmd" || len(call.Args) != 1 {
				return false
			}
			id, ok := s.X.(*ast.Ident)
			return ok && imp[id.Name] == mod+"/internal/testkit/hide"
		}
		isStart := func(call *ast.CallExpr) bool {
			s, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (s.Sel.Name != "Command" && s.Sel.Name != "CommandContext") {
				return false
			}
			id, ok := s.X.(*ast.Ident)
			return ok && imp[id.Name] == "os/exec"
		}
		for _, d := range g.f.Decls {
			wrapped := map[ast.Node]bool{}
			hiddenVars := map[string]bool{}
			assigned := map[ast.Node]string{}
			ast.Inspect(d, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if isHide(n) {
						wrapped[n.Args[0]] = true
						if id, ok := n.Args[0].(*ast.Ident); ok {
							hiddenVars[id.Name] = true
						}
					}
				case *ast.AssignStmt:
					for i, r := range n.Rhs {
						if id, ok := n.Lhs[min(i, len(n.Lhs)-1)].(*ast.Ident); ok {
							assigned[r] = id.Name
						}
					}
				case *ast.ValueSpec:
					for i, r := range n.Values {
						if i < len(n.Names) {
							assigned[r] = n.Names[i].Name
						}
					}
				}
				return true
			})
			ast.Inspect(d, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || !isStart(call) || wrapped[call] || hiddenVars[assigned[call]] {
					return true
				}
				out = append(out, fmt.Sprintf("17 §4: %s starts a test's child without hiding its console window; wrap it in hide.Cmd (internal/testkit/hide)", loc(g.fset.Position(call.Pos()), g.path)))
				return true
			})
		}
	}
	return out
}

// TestRule17W3ATestChildrenHidden: 17 §4 safety 6: tests open no windows; every
// exec.Command / exec.CommandContext in a test that can run on Windows is wrapped in hide.Cmd
// (directly, or through the variable it is assigned to in the same declaration).
func TestRule17W3ATestChildrenHidden(t *testing.T) {
	t.Parallel()
	_, mod := repoRoot(t)
	report(t, rule17w3aUnhiddenTestChildren(rule17w3aRepoWithTests(t), mod))
	const m = "example.com/x"
	src := "package p\nimport (\n\"os/exec\"\n\"testing\"\n\"" + m + "/internal/testkit/hide\"\n)\n" +
		"func TestA(t *testing.T) { hide.Cmd(exec.Command(\"a\")).Run() }\n" +
		"func TestB(t *testing.T) { cmd := exec.Command(\"b\"); hide.Cmd(cmd).Run() }\n" +
		"func TestC(t *testing.T) { exec.Command(\"c\").Run() }\n" +
		"func TestD(t *testing.T) { cmd := exec.Command(\"d\"); cmd.Run() }\n"
	expect(t, "detection", rule17w3aUnhiddenTestChildren(synthetic(t, map[string]string{"internal/app/x_test.go": src}), m), 2)
}

// TestRule17W3ATestsNeverTrash: 17 §4 safety 1: a test recycles through its App's TrashFunc
// (testkit.Env.Recycle), never by calling source.Trash, the real recycle bin.
func TestRule17W3ATestsNeverTrash(t *testing.T) {
	t.Parallel()
	_, mod := repoRoot(t)
	var tests []*goFile
	for _, g := range rule17w3aRepoWithTests(t) {
		if g.test {
			tests = append(tests, g)
		}
	}
	report(t, trashProblems(tests, mod))
}

// rule17w3aXmlqueryProblems reports files outside spikes/ that import antchfx/xmlquery.
func rule17w3aXmlqueryProblems(files []*goFile) []string {
	var out []string
	for _, g := range files {
		if under(g.dir, "spikes") {
			continue
		}
		for _, s := range g.f.Imports {
			if p, _ := strconv.Unquote(s.Path.Value); p == "github.com/antchfx/xmlquery" {
				out = append(out, fmt.Sprintf("17 §1: %s imports antchfx/xmlquery; the XPath simulation runs antchfx/xpath over internal/xdoc, xmlquery is only for spikes/", loc(g.fset.Position(s.Pos()), g.path)))
			}
		}
	}
	return out
}

// TestRule17W3AXmlqueryOnlyInSpikes: 17 §1: the patch simulation uses antchfx/xpath over
// internal/xdoc; antchfx/xmlquery is imported only under spikes/.
func TestRule17W3AXmlqueryOnlyInSpikes(t *testing.T) {
	t.Parallel()
	report(t, rule17w3aXmlqueryProblems(repoImports(t)))
	expect(t, "detection", rule17w3aXmlqueryProblems(synthetic(t, map[string]string{
		"internal/xdoc/x.go":         "package xdoc\nimport _ \"github.com/antchfx/xmlquery\"\n",
		"spikes/xpathcompat/main.go": "package main\nimport _ \"github.com/antchfx/xmlquery\"\n",
	})), 1)
}
