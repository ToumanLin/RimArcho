//go:build windows || cgo

package gui

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// 16 §3.1 rule 6: everything the mouse can do, the keyboard can do. Every op the editor's
// and Mod library's rows can have has a key or the row menu (the menu key, shift+F10), and the
// page runs it: as one of the editor's verbs (main.js rowOp), one of Mod library's own cases
// (library.js run), or through LibDo.
func TestOpsRunnable(t *testing.T) {
	t.Parallel()
	read := func(p string) string {
		b, err := fs.ReadFile(assets, p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// Mod library runs its copies' ops through copyop.js (shared with the details)
	main, lib := read("assets/js/main.js"), read("assets/js/library.js")+read("assets/js/copyop.js")
	verbs := regexp.MustCompile(`const verbs = \{([^}]*)\}`).FindStringSubmatch(main)
	if verbs == nil {
		t.Fatal("main.js has no rowOp verbs")
	}
	for _, o := range view.OpTable() {
		if !view.OpKeyed(o.Code) {
			t.Errorf("%s: no key and no menu", o.Code)
		}
		q := `"` + o.Code + `"`
		ed := strings.Contains(verbs[1], q) || strings.Contains(verbs[1], o.Code+":") || view.LibDoes(o.Code) || strings.Contains(main, "code === "+q)
		// the list ops are the editor's only: Mod library's menu has library ops (16 §8.5)
		lb := strings.Contains(lib, "case "+q) || view.LibDoes(o.Code) || o.Code == view.OpEnableAt || o.Code == view.OpMoveTo ||
			o.Code == view.OpRotate || // an Enabled row's op: the library offers no place ops (CopyOps)
			o.Code == view.OpEnableWorkshop || o.Code == view.OpEnableLocal // several rows of Disabled
		if !ed {
			t.Errorf("%s: the editor does not run it", o.Code)
		}
		if !lb {
			t.Errorf("%s: Mod library does not run it", o.Code)
		}
	}
	// the keys the table names are the ones the pages read
	// Data table headers share mouse and keyboard behavior (16 §3.9).
	for _, name := range []string{"library", "tasks", "packs", "textures"} {
		source := read("assets/js/" + name + ".js")
		for _, marker := range []string{`from "./datatable.js"`, `.key(e)`} {
			if !strings.Contains(source, marker) {
				t.Errorf("%s: missing shared table entry %s", name, marker)
			}
		}
	}
	if !strings.Contains(main, `return tex.key(e)`) {
		t.Error("texture table keys do not reach the page")
	}
	for _, k := range []string{`Delete`, `"\\"`, `menuKey`} {
		if !strings.Contains(main, k) || !strings.Contains(lib, k) {
			t.Errorf("%s: not read on both pages", k)
		}
	}
}

// Player-invoked forms are pages; irreversible list deletion still confirms (16 §3.1, 16 §6).
func TestFormRoutesRunnable(t *testing.T) {
	t.Parallel()
	read := func(p string) string {
		b, err := fs.ReadFile(assets, "assets/js/"+p+".js")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	main, navigation, plans, exchange := read("main"), read("navigation"), read("plans"), read("exchange")
	for _, route := range []string{`case "plan-import"`, `case "plan-export"`} {
		if !strings.Contains(navigation, route) {
			t.Errorf("missing page route %s", route)
		}
	}
	for _, route := range []string{`case "new-plan"`, `newList:`, `undoStatus()`} {
		if !strings.Contains(main, route) {
			t.Errorf("missing route %s", route)
		}
	}
	if strings.Contains(exchange, "pop.open") || strings.Contains(plans, `pop.open("plan-new"`) {
		t.Fatal("form still opens a popup")
	}
	if !strings.Contains(plans, `pop.confirm(T("Delete the list")`) {
		t.Fatal("delete lost confirmation")
	}
	// going to a step or version runs directly, from the comparison (16 §2.5); only clearing the
	// history, which cannot be undone, asks (#123)
	compare := read("ordercompare")
	if strings.Count(compare, "pop.confirm") != 1 || !strings.Contains(compare, `pop.confirm(T("Clear history")`) {
		t.Fatal("clearing the history, and nothing else in its menu, must ask first")
	}
	if !strings.Contains(compare, "api.UseOrder") {
		t.Fatal("history checkout must run directly with undo")
	}
}

// 16 §2.9: a finished download offers its Mods that the current list lacks, and adding them
// is one undoable edit; Mods the list holds are not offered again.
func TestDownloadedOfferAndAdd(t *testing.T) {
	t.Parallel()
	e, api, _ := fixture(t)
	task := app.Task{Kind: view.TaskSubscribe, Items: []app.TaskItem{{Ref: "ws:2009463077", State: app.ItemOK}, {Ref: "ws:1001", State: app.ItemOK}}}
	o, err := view.DownloadedOffer(e.App, task)
	if err != nil || len(o.Refs) != 1 || o.Names[0] != "Harmony" || o.List == "" {
		t.Fatalf("offer: %+v %v", o, err)
	}
	r, err := api.AddDownloaded(o.Refs)
	if err != nil || !r.Undo {
		t.Fatalf("add: %+v %v", r, err)
	}
	if o, err := view.DownloadedOffer(e.App, task); err != nil || len(o.Refs) != 0 {
		t.Fatalf("offered again after adding: %+v %v", o, err)
	}
}

// TestRule16EditorVerifyRoute: 16 §4.1. A detail click carries the displayed
// copy, so it must reach the verification dialog before generic RunOp.
func TestRule16EditorVerifyRoute(t *testing.T) {
	b, err := fs.ReadFile(assets, "assets/js/main.js")
	if err != nil {
		t.Fatal(err)
	}
	_, op, ok := strings.Cut(string(b), "async function rowOp(")
	route, _, found := strings.Cut(op, "api.RunOp(")
	if !ok || !found || !strings.Contains(route, `only && (code === "steam-verify" || code === "workshop-local-tools")`) ||
		!strings.Contains(route, "return workshopTools(only[0], code)") {
		t.Fatal("editor details must confirm verification of the displayed copy")
	}
}
