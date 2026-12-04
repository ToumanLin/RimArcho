package archlint

import (
	"fmt"
	"go/ast"
	"testing"
)

// guiReplyBypasses finds GUI code that would let a reply or an event reach the page
// without gui.Reply, which turns nil slices into [] (16 §8.2):
//   - an application.Options literal without Transport: newReplyTransport();
//   - a Wails transport made anywhere but reply.go;
//   - an event emitted other than through the function given to setEmit (API.send
//     calls it with Reply's result);
//   - emitFn read outside send;
//   - an exported API method whose reply is pre-encoded JSON (json.RawMessage, []byte).
func guiReplyBypasses(g *goFile) []string {
	if g.dir != "internal/surface/gui" || g.test {
		return nil
	}
	var out []string
	bad := func(n ast.Node, why string) {
		out = append(out, fmt.Sprintf("%s: %s (16 §8.2: replies and events reach the page through gui.Reply)", g.fset.Position(n.Pos()), why))
	}
	for _, d := range g.f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fd.Recv != nil && fd.Name.IsExported() && recvName(fd) == "API" && fd.Type.Results != nil && len(fd.Type.Results.List) > 0 {
			if r := exprString(fd.Type.Results.List[0].Type); r == "json.RawMessage" || r == "[]byte" {
				bad(fd, fmt.Sprintf("API.%s replies with pre-encoded JSON (%s), which Reply cannot fill", fd.Name.Name, r))
			}
		}
		ast.Inspect(fd, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if exprString(n.Type) == "application.Options" && !hasKeyValue(n, "Transport", "newReplyTransport()") {
					bad(n, "application.Options without Transport: newReplyTransport()")
				}
			case *ast.CallExpr:
				switch name := exprString(n.Fun); {
				case name == "setEmit" || hasSuffix(name, ".setEmit"):
					return false // the emitter itself: send gives it Reply's result
				case name == "application.NewHTTPTransport" && g.path != "internal/surface/gui/reply.go":
					bad(n, "a Wails transport made outside reply.go")
				case hasSuffix(name, ".Emit") || hasSuffix(name, ".EmitEvent"):
					bad(n, "an event emitted outside setEmit's function; use s.send")
				}
			case *ast.SelectorExpr:
				if n.Sel.Name == "emitFn" && fd.Name.Name != "send" && fd.Name.Name != "setEmit" {
					bad(n, "emitFn read outside send; use s.send")
				}
			}
			return true
		})
	}
	return out
}

func recvName(fd *ast.FuncDecl) string {
	t := fd.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func hasKeyValue(lit *ast.CompositeLit, key, value string) bool {
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok && exprString(kv.Key) == key && exprString(kv.Value) == value {
			return true
		}
	}
	return false
}

func hasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

// exprString writes the few expression shapes these checks compare.
func exprString(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return exprString(e.X) + "." + e.Sel.Name
	case *ast.StarExpr:
		return "*" + exprString(e.X)
	case *ast.ArrayType:
		if e.Len == nil {
			return "[]" + exprString(e.Elt)
		}
	case *ast.CallExpr:
		if len(e.Args) == 0 {
			return exprString(e.Fun) + "()"
		}
	}
	return ""
}

func TestArchGUIReplies(t *testing.T) {
	t.Parallel()
	for _, g := range repoSource(t) {
		for _, p := range guiReplyBypasses(g) {
			t.Error(p)
		}
	}
}

func TestArchDetectsGUIReplyBypasses(t *testing.T) {
	t.Parallel()
	code := `package gui
func run() {
	_ = application.Options{Services: nil}
	_ = application.NewHTTPTransport()
	api.setEmit(func(name string, data any) { w.Event.Emit(name, data) })
	w.Event.Emit("x", nil)
}
func (s *API) Raw() (json.RawMessage, error) { return nil, nil }
func (s *API) Bytes() []byte { return nil }
func (s *API) Fine() []string { return nil }
func (s *API) other() { (*s.emitFn.Load())("x", 1) }
func (s *API) send(name string, data any) { s.emitFn.Load() }`
	files := synthetic(t, map[string]string{"internal/surface/gui/api.go": code})
	if got := guiReplyBypasses(files[0]); len(got) != 6 {
		t.Fatalf("found %d, want 6:\n%v", len(got), got)
	}
	ok := `package gui
func run() { _ = application.Options{Transport: newReplyTransport()} }`
	files = synthetic(t, map[string]string{"internal/surface/gui/gui.go": ok})
	if got := guiReplyBypasses(files[0]); len(got) != 0 {
		t.Fatalf("flagged %v", got)
	}
}
