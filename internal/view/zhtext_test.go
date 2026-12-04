package view_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/view"
)

// englishLeft is the English left in a line meant for the Chinese interface: two or more
// lower-case English words in a row, after paths, references and the given names are taken
// out. Names, paths and IDs are data and stay as they are.
var (
	pathTok  = regexp.MustCompile(`\S*[\/]\S*|#\S+|ws:\S+|\b\d\S*`)
	engWords = regexp.MustCompile(`\b[a-z]{2,}(?:[ '-]+[a-z]{2,})+\b`)
)

func englishLeft(line string, names ...string) string {
	for _, n := range names {
		line = strings.ReplaceAll(line, n, " ")
	}
	return engWords.FindString(pathTok.ReplaceAllString(line, " "))
}

func zhLines(t *testing.T, what string, lines []string, names ...string) {
	t.Helper()
	for _, l := range lines {
		if w := englishLeft(l, names...); w != "" {
			t.Errorf("%s: English %q in the Chinese interface: %q", what, w, l)
		}
	}
}

// The confirmations of the Mod library's file-changing actions read in Chinese in the Chinese
// interface: the CLI's dry-run lines they show are translated (VM rounds 12-02 V3 bug 11,
// 12-03 V3 bug 13).
func TestLibPreviewChinese(t *testing.T) {
	defer view.SetLang("en")
	e := libEnv(t)
	view.SetLang("zh")
	idle := libRow(t, libPage(t, e, ""), "Idle").Insts[0]
	cp := libRow(t, libPage(t, e, ""), "Lockable").Insts[1]
	for _, c := range []struct {
		kind, ref string
	}{{view.LibUnsub, idle.Ref}, {view.LibResub, idle.Ref}, {view.LibTrash, cp.Ref}, {view.LibMove, cp.Ref}} {
		p, err := view.LibPreview(e.App, c.kind, []string{c.ref})
		if err != nil {
			t.Fatal(c.kind, err)
		}
		t.Logf("%s:\n  %s", c.kind, strings.Join(p.Lines, "\n  "))
		zhLines(t, c.kind, p.Lines, "Idle", "Lockable Copy", "Lockable", "Steam", "Mods", "RimArcho")
	}
}

// The add-subscription card's local Mod preview (VM V3 bug 4), a refused launch's reason
// (bug 10), and a link plan's lines (the folder-move confirmation, bug 8).
func TestCLILinesChinese(t *testing.T) {
	defer view.SetLang("en")
	e := libEnv(t)
	src := filepath.Join(e.Root, "src", "Loose")
	e.WriteFile(filepath.Join(src, "About", "About.xml"), "<ModMetaData><packageId>tester.loose</packageId><name>Loose</name></ModMetaData>")
	e.WriteFile(filepath.Join(e.Root, "src", "bad.zip"), "not a zip")
	notMod := filepath.Join(e.Root, "src", "notmod.zip")
	zipWith(t, notMod, "readme.txt")
	view.SetLang("zh")
	st, _ := e.App.Loadout()
	for _, from := range []string{src, notMod} {
		out, _ := cmds.Execute(e.App, []string{"subscribe", "local", from, "--dry-run"})
		var lines []string
		for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
			if !strings.HasPrefix(l, "next:") {
				lines = append(lines, view.CLILine(st, l))
			}
		}
		t.Logf("local %s:\n  %s", filepath.Base(from), strings.Join(lines, "\n  "))
		zhLines(t, "local Mod", lines, "Loose", "About/About.xml")
	}
	zhLines(t, "launch refusal", view.RefusalLines(view.Text(`no game executable in D:\Games\RimWorld`)))
	zhLines(t, "link plan", view.Lines([]string{`RimWorld: D:\Games\RimWorld\Mods\_Archo_x -> D:\a; detach and reattach -> D:\b`, `RimWorld: D:\Games\RimWorld\Mods\_Archo_x -> ; create link -> D:\b`}), "RimWorld")
}

func zipWith(t *testing.T, path string, names ...string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	for _, n := range names {
		x, _ := w.Create(n)
		x.Write([]byte("x"))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

// A background task's result, reason and object are kept as the interface strings they were
// made from and shown in the language of the moment (VM round 12-03 V2 smaller 15).
func TestTaskTextFollowsLanguage(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("zh")
	result := view.Tf("%d done, %d failed", 3, 1)
	why := view.Tf("no game executable in %s", `D:\Games\RimWorld`) + view.T("; ") + "Steam said no"
	obj := view.Tf("%d mods", 14)
	src := []struct {
		raw  string
		text []app.TaskText
	}{{result, view.Source(result)}, {why, view.Source(why)}, {obj, view.Source(obj)}, {"неизвестный текст", view.Source("неизвестный текст")}}
	if src[3].text != nil {
		t.Fatalf("text that is no interface string: %+v", src[3].text)
	}
	view.SetLang("en")
	want := []string{"3 done, 1 failed", `no game executable in D:\Games\RimWorld; Steam said no`, "14 mods", "неизвестный текст"}
	for i, s := range src {
		if got := view.Render(s.text, s.raw); !strings.EqualFold(got, want[i]) { // "%d mods" and "%d Mods" read the same in Chinese
			t.Errorf("%q in English: %q (%+v), want %q", s.raw, got, s.text, want[i])
		}
	}
	view.SetLang("ko")
	if got := view.Render(src[0].text, src[0].raw); got != view.Tf("%d done, %d failed", 3, 1) {
		t.Errorf("in Korean: %q", got)
	}
}
