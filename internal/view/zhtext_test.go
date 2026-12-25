package view_test

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/cmds"
	"github.com/ToumanLin/RimArcho/internal/l10ndata"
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
		zhLines(t, "Local mod", lines, "Loose", "About/About.xml")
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
	result := view.Tf("%d done · %d failed", 3, 1)
	why := view.Tf("No game executable in %s", `D:\Games\RimWorld`) + view.T("; ") + "Steam said no"
	obj := view.Tf("%d mods", 14)
	src := []struct {
		raw  string
		text []app.TaskText
	}{{result, view.Source(result)}, {why, view.Source(why)}, {obj, view.Source(obj)}, {"неизвестный текст", view.Source("неизвестный текст")}}
	if src[3].text != nil {
		t.Fatalf("text that is no interface string: %+v", src[3].text)
	}
	view.SetLang("en")
	want := []string{"3 done · 1 failed", `No game executable in D:\Games\RimWorld; Steam said no`, "14 mods", "неизвестный текст"}
	for i, s := range src {
		if got := view.Render(s.text, s.raw); !strings.EqualFold(got, want[i]) { // "%d mods" and "%d Mods" read the same in Chinese
			t.Errorf("%q in English: %q (%+v), want %q", s.raw, got, s.text, want[i])
		}
	}
	view.SetLang("ko")
	if got := view.Render(src[0].text, src[0].raw); got != view.Tf("%d done · %d failed", 3, 1) {
		t.Errorf("in Korean: %q", got)
	}
}

// A count of 1 in English is written in the singular ("retry 1 item"); the record still
// finds its key, and Render never writes a %!d (review of 12-04: "retry 1 item" fell onto
// "Retry %d" and Chinese showed %!d(string=1 item)).
func TestTaskTextSingularEnglish(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("en")
	var texts []string
	var srcs [][]app.TaskText
	for _, s := range []string{view.Tf("Retry %d items", 1), view.Tf("%d done · %d failed", 1, 1), view.Tf("%d mods", 1), view.Tf("%d done · %d failed", 1, 2)} {
		texts = append(texts, s)
		srcs = append(srcs, view.Source(s))
	}
	view.SetLang("zh")
	for i, s := range texts {
		got := view.Render(srcs[i], s)
		if strings.Contains(got, "%!") || got == s {
			t.Errorf("%q in Chinese: %q (%+v)", s, got, srcs[i])
		}
	}
	// an argument that does not fit its verb gives the text as written, never %!d
	if got := view.Render([]app.TaskText{{Key: "Retry %d items", Args: []string{"all"}}}, "retry all"); got != "retry all" {
		t.Errorf("unfit argument: %q", got)
	}
}

// Every English count string written with a count of 1 is found again and renders in
// Chinese without a %! (all of english-one.json, not only the samples above).
func TestEverySingularFindsItsKey(t *testing.T) {
	defer view.SetLang("en")
	verb := regexp.MustCompile(`%(?:\[\d+\])?[sdvq]`)
	type sample struct{ key, text string }
	var all []sample
	view.SetLang("en")
	for key := range l10ndata.EnglishOneRules() {
		var args []any
		for _, v := range verb.FindAllString(strings.ReplaceAll(view.T(key), "%%", ""), -1) {
			if strings.HasSuffix(v, "d") {
				args = append(args, 1)
			} else {
				args = append(args, "Alpha")
			}
		}
		all = append(all, sample{key, view.Tf(key, args...)})
	}
	srcs := make([][]app.TaskText, len(all))
	for i, s := range all {
		srcs[i] = view.Source(s.text)
	}
	view.SetLang("zh")
	missed := 0
	for i, s := range all {
		got := view.Render(srcs[i], s.text)
		if strings.Contains(got, "%!") {
			t.Errorf("%q in Chinese: %q", s.text, got)
		}
		if len(srcs[i]) == 0 {
			missed++
			t.Logf("not found: %q (%s)", s.text, s.key)
		}
	}
	if missed > 0 {
		t.Errorf("%d of %d singular strings not found", missed, len(all))
	}
}

// A Mod's name inside a translated line stays as its author wrote it, even when it contains
// an interface phrase; only a count phrase is translated inside another string.
func TestTextKeepsModNames(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("zh")
	name := "Tweaks; setting saved"
	got := view.Text("would unsubscribe " + name)
	if !strings.Contains(got, name) {
		t.Errorf("the name was translated: %q", got)
	}
	if got := view.Text("would unsubscribe 3 Workshop items"); strings.Contains(got, "Workshop items") {
		t.Errorf("the count phrase stayed English: %q", got)
	}
	// a nested reason the interface knows is translated whole (review of 12-04: these kept
	// their English tail)
	for _, s := range []string{
		// a recording that opened no window (app.recordNotBegun; VM 12-23)
		fmt.Sprintf(app.RecordNone, app.SteamTouched, `C:\sim\log`),
		fmt.Sprintf(app.RecordNone, fmt.Sprintf(app.SteamTouchedBy, "sim, log"), `C:\sim\log`),
		fmt.Sprintf(app.LagNotRun, app.SteamTouched, `C:\sim\log`),
		fmt.Sprintf(app.LagNotRun, fmt.Sprintf(app.SteamTouchedBy, "sim"), `C:\sim\log`),
		fmt.Sprintf(app.LagNotRun, app.OfflineFailed, `C:\sim\log`),
		fmt.Sprintf(app.RecordNone, fmt.Sprintf(app.RecordNoRecorder, "0.18.0", "0.19.0"), `C:\sim\log`),
		"failed: Steam did not download it (timeout); check Steam",
		"check failed: Game running: env:sim (pid 5). Close it before repairing links.",
		"check failed: Game running (pid 5). Close it before updating subscriptions.",
	} {
		if left := englishLeft(view.Text(s), "Steam", "env:sim", "timeout", "Archo", "Monitor", "sim", "log"); left != "" {
			t.Errorf("%q in Chinese: %q (English %q)", s, view.Text(s), left)
		}
	}
}

// A folder move's "from:" line names the folder it leaves, not an operation's source
// (Japanese read it as the source of an operation).
func TestCLIFromIsAFolder(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("ja")
	got := view.CLILine(nil, `from: D:\Mods\Old`)
	if want := view.T("source folder"); !strings.HasPrefix(got, want) || strings.HasPrefix(got, view.T("from")) {
		t.Errorf("from line in Japanese: %q", got)
	}
}

// The Import page says in the interface language why RimCrow's Mod folder is not added
// (review of 12-04: the reason came as English text).
func TestRimCrowFolderWhyChinese(t *testing.T) {
	defer view.SetLang("en")
	view.SetLang("zh")
	for _, why := range []string{
		fmt.Sprintf(app.CrowFolderOverlap, `D:\RimCrow\mods`, "2", `D:\RimCrow`),
		`data directory D:\RimArcho overlaps D:\RimCrow\mods; RimArcho never writes into game or mod folders`,
		app.CrowFolderRemoved,
	} {
		got := view.Humanize(nil, why)
		if left := englishLeft(got); left != "" {
			t.Errorf("%q in Chinese: %q (English %q)", why, got, left)
		}
	}
}
