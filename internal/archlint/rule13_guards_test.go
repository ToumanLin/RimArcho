package archlint

import (
	"fmt"
	"go/ast"
	"slices"
	"strings"
	"testing"
)

// rule13Calls lists "file:line name" for every call in non-test repository code whose
// function or method name is in names.
func rule13Calls(t *testing.T, names ...string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	for _, gf := range repoSource(t) {
		if gf.test {
			continue
		}
		ast.Inspect(gf.f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var name string
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			if slices.Contains(names, name) {
				out[gf.path] = append(out[gf.path], fmt.Sprintf("%s:%d %s", gf.path, gf.fset.Position(call.Pos()).Line, name))
			}
			return true
		})
	}
	return out
}

// 13 §1.3: the operation log is evidence only: it is read only to show it (archo ops and
// MCP list_operations, the window's list, the feedback attachment, the slow-check report's
// matching check row, and whether a rescan's status line may say "outside RimArcho");
// nothing reads it to decide an action, and it never leaves the
// machine except in the feedback attachment.
func TestRule13OpLogReadOnlyToShowIt(t *testing.T) {
	t.Parallel()
	readers := map[string]bool{
		"internal/app/oplog.go":         true, // App.Operations itself
		"internal/app/folderwatch.go":   true, // the words of a rescan's status line (ChangedModFolders)
		"internal/cmds/ops.go":          true, // archo ops, MCP list_operations
		"internal/view/oplog.go":        true, // What RimArcho did; OpsLines
		"internal/view/feedback.go":     true, // the feedback attachment (16 §2.14)
		"internal/view/slowcheck.go":    true, // the slow-check report reads its check row
		"internal/surface/gui/oplog.go": true,
	}
	for file, calls := range rule13Calls(t, "Operations", "Recent", "OpsLines") {
		if strings.HasPrefix(file, "internal/oplog/") || readers[file] {
			continue
		}
		for _, c := range calls {
			t.Errorf("13 §1.3: %s reads the operation log; it is evidence only, read only to show it", c)
		}
	}
}

// 13 §1.3 "Retention": only the window and the TUI prune the operation log (after their
// first page or frame); the CLI and MCP never prune.
func TestRule13OnlyWindowAndTUIPrune(t *testing.T) {
	t.Parallel()
	allowed := map[string]bool{"internal/surface/gui/api.go": true, "internal/surface/tui/model.go": true}
	for file, calls := range rule13Calls(t, "PruneOps") {
		if !allowed[file] {
			t.Errorf("13 §1.3: %v prune the operation log outside the window and the TUI", calls)
		}
	}
	// Log.Prune itself is called only by App.PruneOps.
	for _, gf := range repoSource(t) {
		if gf.test || gf.path == "internal/app/oplog.go" {
			continue
		}
		ast.Inspect(gf.f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "Prune" {
				if x, ok := sel.X.(*ast.SelectorExpr); ok && x.Sel.Name == "Ops" {
					t.Errorf("13 §1.3: %s:%d prunes the operation log directly", gf.path, gf.fset.Position(sel.Pos()).Line)
				}
			}
			return true
		})
	}
}

// 13 §4.4: publishing a Mod uses the signed-in Steam client only: the publish code never
// reaches SteamCMD and never handles a password.
func TestRule13PublishNeverSteamCMDOrPassword(t *testing.T) {
	t.Parallel()
	files := map[string]bool{"internal/app/workshopmod.go": true, "internal/cmds/workshoppublish.go": true}
	for _, gf := range repoSource(t) {
		if gf.test || !(files[gf.path] || gf.dir == "internal/workshoppublish") {
			continue
		}
		ast.Inspect(gf.f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if ok {
				if l := strings.ToLower(id.Name); strings.Contains(l, "steamcmd") || strings.Contains(l, "password") {
					t.Errorf("13 §4.4: %s:%d uses %s: publishing goes through the signed-in Steam client only", gf.path, gf.fset.Position(id.Pos()).Line, id.Name)
				}
			}
			return true
		})
	}
}
