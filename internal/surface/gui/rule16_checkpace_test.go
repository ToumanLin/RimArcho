//go:build windows || cgo

package gui

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	testhide "github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// 16 §8.9: the page says whether the player looks at Can it run, in the window with the
// focus, and every check of the window goes by it (app.TestRule16CheckPace); a check of the
// page's own sessions too, which the launch tells of the game.
func TestRule16LookAtCheck(t *testing.T) {
	e := testkit.New(t)
	e.AddEnv(false)
	s := NewAPI(e.App, nil)
	defer s.Close()
	for _, on := range []bool{true, false} {
		s.LookAtCheck(on)
		if s.a.Pace.Looking() != on || s.a.AnalyzeFrom("").Pace != s.pace {
			t.Errorf("looking %v did not reach the check", on)
		}
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("needs node")
	}
	js, err := os.ReadFile("assets/js/screens.js")
	if err != nil {
		t.Fatal(err)
	}
	_, src, ok := strings.Cut(string(js), "let looking = false;")
	src, _, end := strings.Cut(src, "// The screen covers the editor")
	if !ok || !end {
		t.Fatal("screens.js: lookAtCheck is not where this test reads it")
	}
	out, err := testhide.Cmd(exec.Command(node, "--input-type=module", "-e", `
let focus = true; const said = [], on = {};
const S = { screen: null }, api = { LookAtCheck: async (v) => { said.push(v); } };
globalThis.document = { visibilityState: "visible", hasFocus: () => focus, addEventListener: (e, f) => { on[e] = f; } };
globalThis.addEventListener = (e, f) => { on[e] = f; };
let looking = false;
`+strings.Replace(src, "export ", "", 1)+`
const step = (f) => { f(); said.push("|"); };
step(() => { S.screen = "log"; lookAtCheck(); });
step(() => { S.screen = "needs"; lookAtCheck(); });
step(() => { focus = false; on.blur(); });
step(() => { focus = true; on.focus(); on.focus(); });
step(() => { document.visibilityState = "hidden"; on.visibilitychange(); });
step(() => { document.visibilityState = "visible"; on.visibilitychange(); });
step(() => { S.screen = null; lookAtCheck(); });
console.log(said.join(""));`)).CombinedOutput()
	if got := strings.TrimSpace(string(out)); err != nil || got != "|true|false|true|false|true|false|" {
		t.Errorf("the page said %q (%v)", got, err)
	}
	if n := strings.Count(string(js), "  lookAtCheck();\n"); n != 2 {
		t.Errorf("opening and closing a page both say it: %d of 2", n)
	}
}
