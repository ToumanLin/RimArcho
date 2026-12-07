//go:build windows || cgo

package gui

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §2.16 (Steam credit prompt: esc or a failed answer is no answer):
// testdata/rule16_216-guards.mjs, run on its own so it needs no entry in frontendNodeSuites.
func TestRule16216FrontendGuards(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed for the frontend behavior tests")
	}
	if out, err := hide.Cmd(exec.Command(node, "--experimental-vm-modules", "--test", "testdata/rule16_216-guards.mjs")).CombinedOutput(); err != nil {
		t.Fatalf("rule16_216-guards.mjs: %v\n%s", err, out)
	}
}

// 16 §2.16.1 W01: a GUI page session waits 200 ms for a running analysis, then shows what is
// ready while the analysis goes on.
func TestRule162161PageAnalysisWait(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := NewAPI(e.App, nil)
	t.Cleanup(api.Close)
	api.mu.Lock()
	r, err := api.pageReader()
	api.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if r.AnalyzeWait != 200*time.Millisecond {
		t.Fatalf("a page waits %v for the analysis, want 200 ms", r.AnalyzeWait)
	}
}

// 16 §2.16 (gradual replacement): closing the window cancels the Steam replacement worker.
func TestRule16216CloseCancelsCreditWorker(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	api := NewAPI(e.App, nil)
	cancelled := false
	api.creditCancel = func() { cancelled = true }
	api.Close()
	if !cancelled {
		t.Fatal("closing left the credit worker running")
	}
}

// 16 §2.16 (automatic checks): the GUI records each automatic check as a task, but a failed one
// makes no unread red badge.
func TestRule16216AutomaticFailuresMakeNoBadges(t *testing.T) {
	t.Parallel()
	e := testkit.New(t) // offline: the data check fails
	api := NewAPI(e.App, nil)
	t.Cleanup(api.Close)
	api.automaticCycle(context.Background())
	failed := 0
	for _, task := range api.tasks.List() {
		if task.Kind == view.TaskAutomatic && task.State == app.TaskFailed {
			failed++
		}
	}
	if failed == 0 {
		t.Fatal("no automatic check failed offline; the test needs one")
	}
	if p := view.BuildTasks(api.tasks.List(), time.Now()); p.Unseen != 0 {
		t.Fatalf("%d unread red badges from automatic failures", p.Unseen)
	}
}

// 16 §2.16.1 W04: closing the window waits at most 3 s for automatic maintenance and 3 s for the
// credit runner, each timeout on its own (two selects in Close, each with its own 3 s timer), and
// then goes on closing. Read from the code: hanging both for real costs 6 s.
func TestRule162161CloseWaitsAreBounded(t *testing.T) {
	t.Parallel()
	f, err := parser.ParseFile(token.NewFileSet(), "readers.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var waits []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "Close" || fn.Recv == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectStmt)
			if !ok {
				return true
			}
			for _, c := range sel.Body.List {
				comm := c.(*ast.CommClause)
				if comm.Comm == nil {
					t.Error("Close has a select with a default case")
					continue
				}
				x, ok := comm.Comm.(*ast.ExprStmt)
				if !ok {
					continue
				}
				recv, ok := x.X.(*ast.UnaryExpr)
				if !ok {
					continue
				}
				if call, ok := recv.X.(*ast.CallExpr); ok {
					if f, ok := call.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "After" {
						if b, ok := call.Args[0].(*ast.BinaryExpr); ok {
							if lit, ok := b.X.(*ast.BasicLit); ok {
								if unit, ok := b.Y.(*ast.SelectorExpr); ok {
									waits = append(waits, lit.Value+"*"+unit.Sel.Name)
								}
							}
						}
					}
				}
			}
			return true
		})
	}
	if len(waits) != 2 || waits[0] != "3*Second" || waits[1] != "3*Second" {
		t.Fatalf("Close waits %v, want two separate 3 s waits (maintenance, credit runner)", waits)
	}
}
