package mcp_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// pkgDir is this package's directory, where go test starts; fixed before any test changes directory.
var pkgDir, _ = filepath.Abs(".")

func lookPNG(t *testing.T, shade uint8) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < 4; i++ {
		img.SetNRGBA(i%2, i/2, color.NRGBA{shade, uint8(i), 7, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// looksEnv: Core, then A and B (Workshop), which both ship Things/Item/Gun (south and north)
// with different content; A's ThingDef uses it and S defines a style category. B loads
// after A and wins. The same shape as internal/cmds' looks fixture.
func looksEnv(t *testing.T) *testkit.Env {
	t.Helper()
	e := testkit.New(t)
	e.AddEnv(false)
	e.AddWorkshop("1001", testkit.Mod{PackageID: "looks.a", Name: "A", Files: map[string]string{
		"Textures/Things/Item/Gun_south.png": lookPNG(t, 10),
		"Textures/Things/Item/Gun_north.png": lookPNG(t, 11),
		"Textures/UI/Icon.png":               lookPNG(t, 12),
		"Defs/Gun.xml":                       `<Defs><ThingDef><defName>A_Gun</defName><label>gun</label><graphicData><texPath>Things/Item/Gun</texPath><graphicClass>Graphic_Multi</graphicClass></graphicData></ThingDef></Defs>`,
	}})
	e.AddWorkshop("1002", testkit.Mod{PackageID: "looks.b", Name: "B", Files: map[string]string{
		"Textures/Things/Item/Gun_south.png": lookPNG(t, 60),
		"Textures/Things/Item/Gun_north.png": lookPNG(t, 61),
	}})
	e.WriteMod(filepath.Join(e.Game, "Mods", "S"), testkit.Mod{PackageID: "looks.s", Name: "S", Files: map[string]string{
		"Defs/Styles.xml": `<Defs><StyleCategoryDef><defName>Rustic</defName></StyleCategoryDef></Defs>`,
	}})
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "looks.a", "looks.b", "looks.s")
	e.MustRun("scan")
	return e
}

type looksStep struct {
	tool   string
	args   map[string]any
	cli    []string
	before func(e *testkit.Env) // done to both fixtures first
}

// 21, 13 §1.2: list_looks and manage_looks run every action through MCP on one fixture and
// the matching archo looks command on an identical one. The texts must be the same once
// the CLI's commands are written as tool calls (I1), and the MCP transcript is compared
// with testdata/golden/mcp_looks.txt.
func TestGoldenLooksTools(t *testing.T) {
	t.Parallel()
	em, ec := looksEnv(t), looksEnv(t)
	cs := connect(t, em)
	gun := "things/item/gun"
	running := func(e *testkit.Env) {
		e.App.GameProbe = func(string) *app.GameRun { return &app.GameRun{PID: 7, Started: e.Now()} }
	}
	stopped := func(e *testkit.Env) { e.App.GameProbe = func(string) *app.GameRun { return nil } }
	steps := []looksStep{
		{tool: "list_looks", cli: []string{"looks"}},
		{tool: "list_looks", args: map[string]any{"filter": "overriding", "mod": "pkg:looks.b"}, cli: []string{"looks", "--filter", "overriding", "--mod", "pkg:looks.b"}},
		{tool: "list_looks", args: map[string]any{"search": "icon"}, cli: []string{"looks", "--search", "icon"}},
		{tool: "list_looks", args: map[string]any{"action": "show", "look": "Things/Item/Gun"}, cli: []string{"looks", "show", "Things/Item/Gun"}},
		{tool: "list_looks", args: map[string]any{"action": "show", "look": "nope"}, cli: []string{"looks", "show", "nope"}},
		{tool: "manage_looks", args: map[string]any{"action": "apply", "look": gun, "from": "pkg:looks.a", "dry_run": true}, cli: []string{"looks", "apply", gun, "--from", "pkg:looks.a", "--dry-run"}},
		{tool: "manage_looks", args: map[string]any{"action": "apply", "look": gun}, cli: []string{"looks", "apply", gun}},
		{tool: "manage_looks", args: map[string]any{"action": "apply", "look": gun, "from": "pkg:looks.a"}, cli: []string{"looks", "apply", gun, "--from", "pkg:looks.a"}},
		{tool: "list_looks", args: map[string]any{"action": "show", "look": gun}, cli: []string{"looks", "show", gun}},
		{tool: "list_looks", args: map[string]any{"action": "show"}, cli: []string{"list_looks action=show needs look=<id>: list_looks lists the looks"}},
		{tool: "list_looks", args: map[string]any{"action": "style_choices", "from": "pkg:looks.a"}, cli: []string{"list_looks action=style_choices needs look=<id>: list_looks lists the looks"}},
		{tool: "manage_looks", args: map[string]any{"action": "apply", "look": gun, "from": "pkg:looks.b", "slots": []string{"south"}, "scope": "all"},
			cli: []string{"looks", "apply", gun, "--from", "pkg:looks.b", "--slot", "south", "--scope", "all"}},
		{tool: "manage_looks", args: map[string]any{"action": "apply", "look": gun, "from": "pkg:looks.b", "slots": "west"}, cli: []string{"looks", "apply", gun, "--from", "pkg:looks.b", "--slot", "west"}},
		{tool: "list_looks", args: map[string]any{"filter": "chosen"}, cli: []string{"looks", "--filter", "chosen"}},
		{tool: "manage_looks", args: map[string]any{"action": "undo", "look": gun, "dry_run": true}, cli: []string{"looks", "undo", gun, "--dry-run"}},
		{tool: "manage_looks", args: map[string]any{"action": "undo", "look": gun}, cli: []string{"looks", "undo", gun}},
		// While a game runs the choice is stored and the rebuild is refused (21 §4); the
		// next rebuild writes it.
		{tool: "manage_looks", args: map[string]any{"action": "apply", "look": gun, "from": "pkg:looks.a"}, cli: []string{"looks", "apply", gun, "--from", "pkg:looks.a"}, before: running},
		{tool: "manage_looks", args: map[string]any{"action": "rebuild", "dry_run": true}, cli: []string{"looks", "rebuild", "--dry-run"}, before: stopped},
		{tool: "manage_looks", args: map[string]any{"action": "rebuild"}, cli: []string{"looks", "rebuild"}},
		{tool: "manage_looks", args: map[string]any{"action": "undo", "look": gun}, cli: []string{"looks", "undo", gun}},
		{tool: "manage_looks", args: map[string]any{"action": "undo", "look": gun, "scope": "all"}, cli: []string{"looks", "undo", gun, "--scope", "all"}},
		{tool: "list_looks", args: map[string]any{"action": "styles"}, cli: []string{"looks", "style", "list"}},
		{tool: "list_looks", args: map[string]any{"action": "style_choices", "look": gun, "from": "pkg:looks.a"}, cli: []string{"looks", "style", "choices", gun, "--from", "pkg:looks.a"}},
		{tool: "manage_looks", args: map[string]any{"action": "style_add", "look": gun, "from": "pkg:looks.a", "variant": "default"}, cli: []string{"looks", "style", "add", gun, "--from", "pkg:looks.a", "--variant", "default"}},
		{tool: "manage_looks", args: map[string]any{"action": "style_add", "look": gun, "from": "pkg:looks.a", "category": "Rustic", "random": true, "dry_run": true},
			cli: []string{"looks", "style", "add", gun, "--from", "pkg:looks.a", "--category", "Rustic", "--random", "--dry-run"}},
		{tool: "manage_looks", args: map[string]any{"action": "style_add", "look": gun, "from": "pkg:looks.a", "category": "Rustic", "random": true},
			cli: []string{"looks", "style", "add", gun, "--from", "pkg:looks.a", "--category", "Rustic", "--random"}},
		{tool: "list_looks", args: map[string]any{"action": "styles"}, cli: []string{"looks", "style", "list"}},
		{tool: "manage_looks", args: map[string]any{"action": "style_remove", "entry": "1", "dry_run": true}, cli: []string{"looks", "style", "remove", "1", "--dry-run"}},
		{tool: "manage_looks", args: map[string]any{"action": "style_remove", "entry": "1"}, cli: []string{"looks", "style", "remove", "1"}},
		{tool: "manage_looks", args: map[string]any{"action": "nope"}, cli: []string{`manage_looks: unknown action "nope"`}},
	}
	var sb strings.Builder
	for _, st := range steps {
		if st.before != nil {
			st.before(em)
			st.before(ec)
		}
		got, isErr := call(t, cs, st.tool, st.args)
		want, code := ec.Run(st.cli...)
		if len(st.cli) == 1 && strings.Contains(st.cli[0], " ") { // the argv builder's refusal
			want, code = "error: "+st.cli[0]+"\n", cmds.ExitUsage
		}
		want = cmds.MCPHints(want)
		if em.Scrub(got) != ec.Scrub(want) {
			t.Errorf("%s %v: MCP text differs from `archo %s`:\n--- mcp\n%s\n--- cli\n%s", st.tool, st.args, strings.Join(st.cli, " "), got, want)
		}
		if isErr != (code == cmds.ExitError || code == cmds.ExitUsage) {
			t.Errorf("%s %v: isError=%v, exit %d", st.tool, st.args, isErr, code)
		}
		args := []byte("{}")
		if st.args != nil {
			args, _ = json.Marshal(st.args)
		}
		fmt.Fprintf(&sb, "> %s %s\n%s", st.tool, args, mcpWindowsShape(testkit.WindowsShaped(em.Scrub(got))))
		if isErr {
			sb.WriteString("[isError]\n")
		}
		sb.WriteString("\n")
	}
	path := filepath.Join(pkgDir, "..", "..", "..", "testdata", "golden", "mcp_looks.txt")
	if *update {
		if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/surface/mcp -update)", err)
	}
	if want := strings.ReplaceAll(string(b), "\r\n", "\n"); sb.String() != want {
		t.Errorf("mcp_looks.txt differs from golden (go test ./internal/surface/mcp -update):\n%s", sb.String())
	}
}
