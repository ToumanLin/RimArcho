package mcp_test

import (
	"context"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/steamworks"
	"github.com/ToumanLin/RimArcho/internal/surface/mcp"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

func TestPublishModArgv(t *testing.T) {
	t.Parallel()
	got, err := mcp.ArgvFor("publish_mod", []byte(`{"mod":"D:\\Beds","new_item":true,"note":"n","visibility":"private","description_file":"D:\\d","description_zh_file":"D:\\z","description_ko_file":"D:\\k","image_file":"D:\\i.png","exclude":["a","b"],"show":"files","page":2,"dry_run":true,"confirm":true,"token":"t"}`))
	want := []string{"workshop", "publish", "--new-item", "--note", "n", "--visibility", "private", "--description", `D:\d`, "--description-zh", `D:\z`, "--description-ko", `D:\k`,
		"--preview", `D:\i.png`, "--exclude", "a", "--exclude", "b", "--show", "files", "--page", "2", "--dry-run", "--yes", "--token", "t", `D:\Beds`}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%q, %v", got, err)
	}
}

// publish_mod previews unless confirm and the preview's token are both there and match;
// Archo Monitor's release has no tool.
func TestPublishModTool(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(false)
	e.WriteFile(filepath.Join(e.Game, steamworks.LibName), "fixture DLL")
	mod := filepath.Join(e.Root, "Beds")
	defs := filepath.Join(mod, "Defs", "Beds.xml")
	e.WriteFile(filepath.Join(mod, "About", "About.xml"), "<ModMetaData><name>Synthetic Beds</name><supportedVersions><li>1.6</li></supportedVersions></ModMetaData>")
	e.WriteFile(defs, "<Defs/>")
	calls := 0
	e.App.SteamWorkerStream = func(_ context.Context, _ string, _ []string, line func(string)) error {
		calls++
		for _, l := range []string{"CREATED 4242 0", "PUBLISHED 4242 0", steamworks.DoneLine(steamworks.Publish, 1)} {
			line(l)
		}
		return nil
	}
	cs := connect(t, e)
	with := func(more map[string]any) map[string]any {
		args := map[string]any{"mod": mod, "new_item": true}
		for k, v := range more {
			args[k] = v
		}
		return args
	}
	out, isErr := call(t, cs, "publish_mod", with(nil))
	m := regexp.MustCompile(`confirm=true token=([0-9a-f]{32})`).FindStringSubmatch(out)
	if isErr || m == nil || !strings.Contains(out, "get their approval") {
		t.Fatalf("preview:\n%s", out)
	}
	token := m[1]
	if out, isErr := call(t, cs, "publish_mod", with(map[string]any{"confirm": true, "token": token, "dry_run": true})); isErr || !strings.HasPrefix(out, "preview of") {
		t.Errorf("dry_run with confirm:\n%s", out)
	}
	if out, isErr := call(t, cs, "publish_mod", with(map[string]any{"token": token})); isErr || !strings.HasPrefix(out, "preview of") {
		t.Errorf("a token without confirm:\n%s", out)
	}
	for name, args := range map[string]map[string]any{
		"no token":            with(map[string]any{"confirm": true}),
		"a wrong token":       with(map[string]any{"confirm": true, "token": "0123"}),
		"another visibility":  with(map[string]any{"confirm": true, "token": token, "visibility": "public"}),
		"a relative folder":   {"mod": "./Beds"},
		"a relative text":     with(map[string]any{"description_file": "page.txt"}),
		"neither new nor old": {"mod": mod},
	} {
		out, isErr := call(t, cs, "publish_mod", args)
		if !isErr {
			t.Errorf("%s:\n%s", name, out)
		}
		if name == "neither new nor old" && (!strings.Contains(out, "new_item=true") || strings.Contains(out, "--")) {
			t.Errorf("%s names CLI flags:\n%s", name, out)
		}
	}
	e.WriteFile(defs, "<defs/>")
	if out, isErr := call(t, cs, "publish_mod", with(map[string]any{"confirm": true, "token": token})); !isErr || !strings.Contains(out, "Steam was not contacted") {
		t.Errorf("a changed file:\n%s", out)
	}
	if calls != 0 {
		t.Fatalf("the worker ran %d times", calls)
	}
	e.WriteFile(defs, "<Defs/>")
	if out, isErr := call(t, cs, "publish_mod", with(map[string]any{"confirm": true, "token": token})); isErr || calls != 1 || !strings.HasPrefix(out, "ws:4242 Synthetic Beds published") {
		t.Fatalf("publish (%d calls):\n%s", calls, out)
	}
	for _, tool := range mcp.Catalog() {
		if strings.Contains(tool.Name, "monitor") {
			t.Errorf("tool %s", tool.Name)
		}
	}
	if argv, _ := mcp.ArgvFor("publish_mod", []byte(`{"mod":"monitor"}`)); argv[0] != "workshop" {
		t.Errorf("argv %q", argv)
	}
}
