package view_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/source"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// listOf is the current list's instances, and the installed ones.
func listOf(t *testing.T, e *testkit.Env) (list, installed map[string]bool) {
	t.Helper()
	st, err := e.App.Loadout()
	if err != nil {
		t.Fatal(err)
	}
	list, installed = map[string]bool{}, map[string]bool{}
	for _, x := range st.List {
		list[x.Instance] = true
	}
	for _, m := range st.Ix.Mods {
		installed[m.ID] = true
	}
	return list, installed
}

// copyRef is the ref of the copy in a source kind's folder named folder.
func copyRef(t *testing.T, e *testkit.Env, kind source.Kind, folder string) string {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ix.Mods {
		if m.Kind == kind && filepath.Base(m.Rel) == folder && m.TombstoneAt.IsZero() {
			return ix.Ref(m.ID)
		}
	}
	t.Fatalf("no %s copy %s", kind, folder)
	return ""
}

func pinEnv(t *testing.T) *testkit.Env {
	e := testkit.New(t)
	e.AddWorkshop("5100", testkit.Sample("tester.on", "On"))
	e.AddWorkshop("5110", testkit.Sample("tester.on2", "On Two"))
	e.AddWorkshop("5200", testkit.Sample("tester.off", "Off"))
	two := e.AddWorkshop("5300", testkit.Sample("tester.two", "Two Copies"))
	e.CopyTree(two, filepath.Join(e.Game, "Mods", "Two Copies"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Mine"), testkit.Sample("tester.mine", "Mine"))
	e.WriteMod(filepath.Join(e.Game, "Mods", "Mine Off"), testkit.Sample("tester.mineoff", "Mine Off"))
	e.WriteMod(filepath.Join(e.SteamCMD, "6100"), testkit.Sample("tester.cmd", "From SteamCMD"))
	e.WriteModsConfig("1.6.4633 rev1261", "ludeon.rimworld", "tester.on", "tester.on2", "tester.two", "tester.mine")
	e.AddEnv(true)
	e.MustRun("scan")
	return e
}

// 16 §2.9: the line shown before a version is backed up says what the action then does, in
// every case, and the preview starts with it.
func TestPinNoteSaysWhatPinDoes(t *testing.T) {
	const uses, stays = "The current list will use the new backup", "The current list stays as it is"
	const blocked = stays + ", because the game would not load the new backup"
	for _, c := range []struct {
		name, want string
		kind       source.Kind
		folder     string
		setup      func(e *testkit.Env)
	}{
		{"enabled", uses + ". Workshop updates do not change it.", source.Workshop, "5100", nil},
		{"not enabled", stays + ". Workshop updates do not change the backup.", source.Workshop, "5200", nil},
		{"another copy is enabled", stays + ". Workshop updates do not change the backup.", source.Workshop, "5300", nil},
		{"the game would load another copy", blocked, source.Workshop, "5300", func(e *testkit.Env) {
			e.MustRun("swap", copyRef(e.T.(*testing.T), e, source.Local, "Two Copies"), copyRef(e.T.(*testing.T), e, source.Workshop, "5300"))
		}},
		{"the player's own, enabled", uses, source.Local, "Mine", nil},
		{"the player's own, not enabled", stays, source.Local, "Mine Off", nil},
		{"from SteamCMD, not enabled", stays + ". Later updates do not change the backup.", source.SteamCMD, "6100", nil},
		{"from SteamCMD, enabled", uses + ". Later updates do not change it.", source.SteamCMD, "6100", func(e *testkit.Env) {
			e.MustRun("enable", copyRef(e.T.(*testing.T), e, source.SteamCMD, "6100"))
		}},
		{"a backup version already", uses, source.Extra, "5100_local", func(e *testkit.Env) {
			e.MustRun("pin", copyRef(e.T.(*testing.T), e, source.Workshop, "5100"))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := pinEnv(t)
			e.T = t
			if c.setup != nil {
				c.setup(e)
			}
			ref := copyRef(t, e, c.kind, c.folder)
			note, err := view.PinNoteFor(e.App, ref)
			if err != nil || note != c.want {
				t.Fatalf("note %q %v, want %q", note, err, c.want)
			}
			p, err := view.LibPreview(e.App, view.LibPin, []string{ref})
			if err != nil || !p.Apply || len(p.Lines) < 2 || p.Lines[0] != c.want {
				t.Fatalf("preview: %+v %v", p, err)
			}
			if all := strings.Join(p.Lines, "\n"); strings.Contains(all, "would replace") || strings.Contains(all, "plan:") || strings.Contains(all, "unchanged:") {
				t.Fatalf("the list is said twice:\n%s", all)
			}
			before, known := listOf(t, e)
			if _, err := view.LibDo(e.App, view.LibPin, []string{ref}); err != nil {
				t.Fatal(err)
			}
			after, installed := listOf(t, e)
			if len(after) != len(before) || len(installed) != len(known)+1 {
				t.Fatalf("list %d -> %d, installed %d -> %d", len(before), len(after), len(known), len(installed))
			}
			used := false
			for id := range installed {
				if !known[id] {
					used = after[id]
				}
			}
			if used != strings.HasPrefix(note, uses) {
				t.Fatalf("%q, but the list uses the backup: %v", note, used)
			}
		})
	}
}

// Several Mods at once: one line for all of them, and each copy's own only when they differ.
func TestPinNoteOfSeveral(t *testing.T) {
	t.Parallel()
	e := pinEnv(t)
	on, on2, off := copyRef(t, e, source.Workshop, "5100"), copyRef(t, e, source.Workshop, "5110"), copyRef(t, e, source.Workshop, "5200")
	mine, cmd := copyRef(t, e, source.Local, "Mine"), copyRef(t, e, source.SteamCMD, "6100")
	two := copyRef(t, e, source.Workshop, "5300")
	for _, c := range []struct {
		refs []string
		want string
		each int // copies that say their own outcome
	}{
		{[]string{on, on2}, "The current list will use the 2 new backups. Workshop updates do not change the backups.", 0},
		{[]string{on, off}, "The current list will use 1 of the 2 new backups. Workshop updates do not change the backups.", 2},
		{[]string{off, two}, "The current list stays as it is. Workshop updates do not change the backups.", 0},
		{[]string{off, cmd}, "The current list stays as it is. Later updates do not change the backups.", 0},
		{[]string{on, mine}, "The current list will use the 2 new backups", 0},
		{[]string{on, "#gone0"}, "The current list will use the new backup. Workshop updates do not change it.", 0},
	} {
		p, err := view.LibPreview(e.App, view.LibPin, c.refs)
		if err != nil || !p.Apply || p.Lines[0] != c.want {
			t.Fatalf("%v: %+v %v", c.want, p, err)
		}
		n := 0
		for _, l := range p.Lines[1:] {
			if strings.Contains(l, ": The current list ") {
				n++
			}
		}
		if n != c.each {
			t.Errorf("%s: %d copies say their own\n%s", c.want, n, strings.Join(p.Lines, "\n"))
		}
	}
	before, known := listOf(t, e)
	if _, err := view.LibDo(e.App, view.LibPin, []string{on, off}); err != nil {
		t.Fatal(err)
	}
	after, installed := listOf(t, e)
	n := 0
	for id := range installed {
		if !known[id] && after[id] {
			n++
		}
	}
	if n != 1 || len(after) != len(before) {
		t.Fatalf("the list uses %d of the 2 backups", n)
	}
}

// "Stop using this backup" says what the list uses then and that the backup stays; a
// switch that would be refused cannot be confirmed.
func TestUnpinPreviewSaysWhatUnpinDoes(t *testing.T) {
	t.Parallel()
	e := pinEnv(t)
	e.MustRun("pin", copyRef(t, e, source.Workshop, "5100"))
	e.MustRun("pin", copyRef(t, e, source.Workshop, "5110"))
	ref := copyRef(t, e, source.Extra, "5100_local")
	first := func(ref string) string {
		t.Helper()
		p, err := view.LibPreview(e.App, view.LibUnpin, []string{ref})
		if err != nil || !p.Apply || len(p.Lines) < 2 {
			t.Fatalf("%+v %v", p, err)
		}
		return p.Lines[0]
	}
	if got := first(ref); got != "The current list will use On (Workshop) instead. The backup stays" {
		t.Fatal(got)
	}
	if _, err := view.LibDo(e.App, view.LibUnpin, []string{ref}); err != nil {
		t.Fatal(err)
	}
	if got := first(copyRef(t, e, source.Extra, "5100_local")); got != "The current list does not use this backup, so nothing changes. The backup stays" {
		t.Fatal(got)
	}
	before, _ := listOf(t, e)
	if _, err := view.LibDo(e.App, view.LibUnpin, []string{ref}); err != nil {
		t.Fatal(err)
	}
	if after, _ := listOf(t, e); len(after) != len(before) || !after[idOf(t, e, source.Workshop, "5100")] {
		t.Fatal("the list changed")
	}
	// listed independently: the switch back is refused, so it is said before, not after
	other := copyRef(t, e, source.Extra, "5110_local")
	if _, err := view.LibDo(e.App, view.OpSeparate, []string{other}); err != nil {
		t.Fatal(err)
	}
	p, err := view.LibPreview(e.App, view.LibUnpin, []string{other})
	if err != nil || p.Apply || !strings.Contains(strings.Join(p.Lines, "\n"), "cannot be done now") {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := view.LibDo(e.App, view.LibUnpin, []string{other}); err == nil {
		t.Fatal("the preview refused what the action does")
	}
}

func idOf(t *testing.T, e *testkit.Env, kind source.Kind, folder string) string {
	t.Helper()
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	m, err := ix.ResolveOne(copyRef(t, e, kind, folder))
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

// The automatic note is made anew each time it is shown. One saved with the old words, in
// any language, is the player's text: shown as saved, never rewritten.
func TestCopyNoteWithTheOldWordsStays(t *testing.T) {
	defer view.SetLang("en")
	e := pinEnv(t)
	ref := copyRef(t, e, source.Workshop, "5100")
	for _, note := range []string{"locked version made on Oct 19, for list “Test”", "\u8be5\u9501\u5b9a\u7248\u672c\u521b\u5efa\u4e8e 10 \u6708 19 \u65e5"} {
		if _, err := view.LibSetNote(e.App, ref, note); err != nil {
			t.Fatal(err)
		}
		for _, lang := range []string{"en", "zh", "ja", "ko", "ru"} {
			view.SetLang(lang)
			if i := libRow(t, libPage(t, e, "On"), "On").Insts[0]; i.Note != note {
				t.Fatalf("%s: %q, want %q", lang, i.Note, note)
			}
		}
	}
	// what RimArcho recorded about the copy is a kind, not the words
	i := app.LibInstance{Source: app.LibLocked, Note: &store.CopyNote{Made: &store.Made{Kind: "pin"}}}
	view.SetLang("en")
	if got := view.CopyNoteAuto(&i); !strings.HasPrefix(got, "Backup version made on ") {
		t.Fatal(got)
	}
}

// The backup preview's lines read in the interface language: "would copy … to …" and the
// file count were English behind "dry run, nothing changed" (VM round 119-rest, zh). So is
// the status line after locating a folder ("directory located: …").
func TestPinPreviewAndLocatedInEveryLanguage(t *testing.T) {
	t.Cleanup(func() { view.SetLang("en") })
	e := pinEnv(t)
	ref := copyRef(t, e, source.Local, "Mine")
	for _, lang := range []string{"en", "zh", "ja", "ko", "ru"} {
		view.SetLang(lang)
		p, err := view.LibPreview(e.App, view.LibPin, []string{ref})
		if err != nil || len(p.Lines) < 2 {
			t.Fatalf("%s: %+v %v", lang, p, err)
		}
		all := strings.Join(p.Lines, "\n")
		located := view.Lines([]string{`directory located: D:\Games\RimWorld`})[0]
		if lang == "en" {
			if !strings.Contains(all, "Will copy") || strings.Contains(all, "dry run") || !strings.Contains(all, "files: ") || located != `directory located: D:\Games\RimWorld` {
				t.Fatalf("en:\n%s\n%s", all, located)
			}
			continue
		}
		for _, word := range []string{"would copy", " to ", "files", "dry run"} {
			if strings.Contains(all, word) {
				t.Errorf("%s keeps %q:\n%s", lang, word, all)
			}
		}
		if !strings.Contains(all, "MB") || strings.Contains(located, "located") || !strings.HasSuffix(located, `D:\Games\RimWorld`) {
			t.Errorf("%s:\n%s\n%s", lang, all, located)
		}
	}
}
