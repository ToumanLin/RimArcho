package view

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/l10ndata"
)

var updateErrors = flag.Bool("update-errors", false, "rewrite testdata/internal_errors.txt")

// playerErrorFiles are the sources whose errors reach the window or its command panel: the
// launch, lists and Game Configs, the commands themselves, the Workshop, SteamCMD, downloads,
// folders, links, recovery, packs, looks, Mod options and imports.
var playerErrorFiles = regexp.MustCompile(`^(?:subscribe/.*|steamworks/.*|selfupdate/.*|netcfg/netcfg|` +
	`app/(?:workshop|subscri|steam|revision|link|gamedl|deps|pin|locklib|trash|deploy|localmove|copylocal|gitcop|githist|sourcelib|localmod|dupmove|behind|toolupdates|verifyreceipt|folders|directories|gamedrive|collection|connectorverify|launch|` +
	`describe|generated|listformats|looks|migration|modsettings|optionpairs|ordercompare|pack|rimcrow|rimsortaux|rimstack|styles|` +
	`loadout|plan\.|env|refs|groups|topicgroups|gamecopy|gametexcache|hidden|libraryact|handoff|seedsubscribe|switchplace|monitor\.|settings\.|sortnotices|useinstalled|analysisbusy|brokenlinks|selfupdate|selfmove|connectordownload|toolbusy|uninstall|guiswitch|switchqueue|planfollow|tasks|saves\.|savechoice|saveactions)[^/]*|` +
	`cmds/(?:registry|config|env|library|loadout|plan|subscribe|textures|update|workshop|workshop_recover))\.go$`)

// writtenText is the text an error is given, as a format: a part of a joined text that is no
// literal is %s; "" when nothing of it is written here.
func writtenText(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(e.Value); err == nil && e.Kind == token.STRING {
			return s
		}
	case *ast.BinaryExpr:
		x, y := writtenText(e.X), writtenText(e.Y)
		if x == "" && y == "" {
			return ""
		}
		return cmp.Or(x, "%s") + cmp.Or(y, "%s")
	case *ast.CallExpr:
		if fn, ok := e.Fun.(*ast.SelectorExpr); ok && fn.Sel.Name == "Sprintf" && len(e.Args) > 0 {
			return writtenText(e.Args[0])
		}
	}
	return ""
}

// errorLiterals are the texts given to errors.New, fmt.Errorf and the message or hint of a
// UsageError or RefError, by file and line; with no files named, every text the code writes.
func errorLiterals(t *testing.T, want *regexp.Regexp) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir("..", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		name := strings.TrimPrefix(filepath.ToSlash(path), "../")
		if want != nil && !want.MatchString(name) {
			return nil
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		add := func(e ast.Expr) {
			if s := writtenText(e); s != "" {
				out[s] = fmt.Sprintf("%s:%d", name, fset.Position(e.Pos()).Line)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit, *ast.BinaryExpr:
				if want == nil {
					add(n.(ast.Expr))
					if s := writtenText(n.(ast.Expr)); strings.HasPrefix(s, "error: ") {
						out[strings.TrimSpace(strings.TrimPrefix(s, "error: "))] = name
					}
				}
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok && strings.HasPrefix(name, "cmds/") && key.Name == "Msg" || ok && name == "app/refs.go" && key.Name == "Hint" {
					add(n.Value)
				}
			case *ast.CallExpr:
				fn, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || len(n.Args) == 0 {
					return true
				}
				if pkg, _ := fn.X.(*ast.Ident); pkg != nil && (pkg.Name == "errors" && fn.Sel.Name == "New" || pkg.Name == "fmt" && fn.Sel.Name == "Errorf") {
					add(n.Args[0])
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRule16PlayerErrorsTranslated: an error of the Workshop, SteamCMD, folders, links,
// recovery, packs, looks, Mod options and imports is said in the interface language:
// a text of errors.json (in every language), or named in testdata/internal_errors.txt as one
// no player meets or that only wraps another (16 §2.14; VM round 13, V3 Open 1).
// A new error goes in one of the two; `go test ./internal/view -run PlayerErrors -update-errors` adds it to the second.
func TestRule16PlayerErrorsTranslated(t *testing.T) {
	zh := l10ndata.Locales["zh"]()
	const list = "testdata/internal_errors.txt"
	data, err := os.ReadFile(list)
	if err != nil && !*updateErrors {
		t.Fatal(err)
	}
	internal := map[string]bool{}
	for _, l := range strings.Split(strings.ReplaceAll(string(data), "\r", ""), "\n") {
		if s, err := strconv.Unquote(l); err == nil {
			internal[s] = true
		}
	}
	registered := map[string]bool{}
	for _, f := range interfaceFormats {
		registered[f.key] = true
	}
	var left []string
	for text, where := range errorLiterals(t, playerErrorFiles) {
		bare := strings.TrimPrefix(text, "%w: ") // after a sentinel such as ErrLaunchBlocked
		known := zh.Text[text] != "" || zh.ExtraText[text] != "" || registered[text] || zh.Text[bare] != "" || registered[bare]
		if known {
			if internal[text] {
				t.Errorf("%s: %q is translated: take it out of %s", where, text, list)
			}
			continue
		}
		left = append(left, strconv.Quote(text))
		if !internal[text] && !*updateErrors {
			t.Errorf("%s: %q has no translation: add it to locale/*/errors.json, or to %s if no player meets it", where, text, list)
		}
	}
	slices.Sort(left)
	if *updateErrors {
		head := "# Errors no player meets in the window, that only wrap another, or that spell out the syntax of a\n# command few players type (TestRule16PlayerErrorsTranslated).\n"
		if err := os.WriteFile(list, []byte(head+strings.Join(left, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	all := errorLiterals(t, nil)
	for _, key := range zh.Errors {
		_, whole := all[key]
		if _, wrapped := all["%w: "+key]; !whole && !wrapped && !strings.HasPrefix(key, "launch blocked: ") {
			t.Errorf("errors.json: nothing says %q any more", key)
		}
	}
	for code, load := range l10ndata.Locales {
		if got := load().Errors; len(got) != len(zh.Errors) {
			t.Errorf("%s has %d of the %d error texts", code, len(got), len(zh.Errors))
		}
		for _, key := range zh.Errors {
			text := load().Text[key]
			if strings.Join(errorVerbRe.FindAllString(text, -1), "") != strings.Join(errorVerbRe.FindAllString(key, -1), "") {
				t.Errorf("%s: %q does not keep the arguments of %q", code, text, key)
			}
		}
	}
}

// TestErrorTextFindsTheKey: every error with arguments, written as fmt writes it, is found
// again, and its arguments stand in the translation.
func TestErrorTextFindsTheKey(t *testing.T) {
	defer SetLang(Lang())
	for code, load := range l10ndata.Locales {
		SetLang(code)
		for _, key := range load().Errors {
			var args []any
			for _, v := range errorVerbRe.FindAllString(key, -1) {
				switch v {
				case "%d":
					args = append(args, 41)
				case "%w":
					args = append(args, errors.New(`open D:\x: Access is denied.`))
				case "%%":
				default:
					args = append(args, `D:\Mods\Aé`+strconv.Itoa(len(args)))
				}
			}
			said := fmt.Errorf(key, args...).Error()
			got := Text(said)
			if got == said || strings.Contains(got, "%!") {
				t.Errorf("%s: %q stays %q", code, key, got)
			}
			for _, a := range args {
				if _, quoted := a.(string); !quoted && !strings.Contains(got, fmt.Sprint(a)) {
					t.Errorf("%s: %q lost %v: %q", code, key, a, got)
				}
			}
		}
	}
}

// TestCLIErrorsInTheInterfaceLanguage: the command panel and the TUI's command line say a
// command's refusal in the interface language, a reason inside it too; output that is no
// error stays as the command wrote it (V2 round, finding 3).
func TestCLIErrorsInTheInterfaceLanguage(t *testing.T) {
	defer SetLang(Lang())
	SetLang("zh")
	zh := l10ndata.Locales["zh"]().Text
	in := "saved v2\nerror: launch blocked: Steam not found; use archo env set --launch direct\n"
	want := "saved v2\n" + zh["error: "] + fmt.Sprintf(zh["launch blocked: %s"], strings.Replace(zh["%w; use archo env set --launch direct"], "%w", zh["Steam not found"], 1)) + "\n"
	if got := CLIErrors(in); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	SetLang("en")
	if got := CLIErrors(in); got != in {
		t.Errorf("English changed: %q", got)
	}
}

// TestPackAndLooksErrorsInTheInterface keeps wrapped reasons, pack names and verification details
// when a command writes an error on several lines (16 §2.14).
func TestPackAndLooksErrorsInTheInterface(t *testing.T) {
	defer SetLang(Lang())
	for code, load := range l10ndata.Locales {
		SetLang(code)
		msg := load().Text
		const refused = "looks: rebuild refused"
		const rebuild = "%s is not rebuilt while a game runs (%s); the %s are kept and the next write to the game rebuilds it"
		got := ErrorText(refused + ": " + fmt.Sprintf(rebuild, "Demo", "RimWorld", "choices"))
		if want := msg[refused] + msg[": "] + fmt.Sprintf(msg[rebuild], "Demo", "RimWorld", msg["choices"]); got != want {
			t.Errorf("%s: got %q, want %q", code, got, want)
		}
		const running = "a build of this pack is running"
		if got := ErrorText(running + " (Demo)"); got != msg[running]+" (Demo)" {
			t.Errorf("%s: build in progress: %q", code, got)
		}
		const key = "pack verification failed:\n  %s"
		const detail = "Demo (pkg:a.b, mods/A): "
		const why = "carried folder is missing"
		in := "error: " + fmt.Sprintf(key, detail+why) + "\nnext line\n"
		want := msg["error: "] + fmt.Sprintf(msg[key], detail+msg[why]) + "\nnext line\n"
		if got := CLIErrors(in); got != want {
			t.Errorf("%s: got %q, want %q", code, got, want)
		}
	}
}

// TestErrorWordsInEnglish: the English interface says list and backup library where the
// command line says plan and lock library, with arguments too (16 §7.2).
func TestErrorWordsInEnglish(t *testing.T) {
	defer SetLang(Lang())
	SetLang("en")
	for in, want := range map[string]string{
		"both Workshop copies are enabled; plan unchanged":        "both Workshop copies are enabled; list unchanged",
		"moving Mods/A B into the lock library: access is denied": "moving Mods/A B into the backup library: access is denied",
		"Game Config a already uses D:\\b":                        "Game Config a already uses D:\\b",
	} {
		if got := Humanize(nil, in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// TestErrorTextKeepsWhatIsAlreadySaid: the window's one way for a call's error and the TUI's
// status line pass every failure through ErrorText, so a translated one must come back as it
// is, a usage line must keep its command, and a known half must not hide the other.
func TestErrorTextKeepsWhatIsAlreadySaid(t *testing.T) {
	defer SetLang(Lang())
	for code, load := range l10ndata.Locales {
		SetLang(code)
		text := load().Text
		for _, key := range load().Errors {
			if errorVerbRe.MatchString(key) {
				continue
			}
			if said := ErrorText(key); ErrorText(said) != said {
				t.Errorf("%s: %q said twice becomes %q", code, said, ErrorText(said))
			}
		}
		notFound := text["Steam not found"]
		for in, want := range map[string]string{
			"pack has revision -1": fmt.Sprintf(text["pack has revision %d"], -1),
			"wrong number of arguments\nusage: archo env use <name>": text["wrong number of arguments"] + "\n" + text["usage: "] + "archo env use <name>",
			"Workshop item Foo: Steam not found":                     "Workshop item Foo: " + notFound,
			"not trashable: save.rws":                                text["not trashable"] + text[": "] + "save.rws",
			"open D:\\x: Access is denied.":                          "open D:\\x: Access is denied.",
			"Some Mod: Library":                                      "Some Mod: Library", // a Mod's name is no error
		} {
			if got := ErrorText(in); got != want {
				t.Errorf("%s: %q: got %q, want %q", code, in, got, want)
			}
		}
	}
	SetLang("en")
	if in := "wrong number of arguments\nusage: archo env use <name>"; ErrorText(in) != in {
		t.Errorf("English changed: %q", ErrorText(in))
	}
}

// TestRule16ErrorFieldsTranslated: a result of the window or the TUI that carries an error in
// a field (Error, Problem, Why) gives it through view or humanize: only a call's own error
// passes reply.go, a field reaches the page as it is (16 §2.14).
func TestRule16ErrorFieldsTranslated(t *testing.T) {
	fields := map[string]bool{"Error": true, "Problem": true, "Why": true}
	for _, dir := range []string{"../surface/gui", "../surface/tui"} {
		files, err := filepath.Glob(dir + "/*.go")
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %d files, %v", dir, len(files), err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			raw := func(field string, value ast.Expr) {
				ast.Inspect(value, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					fn, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if x, ok := fn.X.(*ast.Ident); ok && x.Name == "view" || fn.Sel.Name == "humanize" {
						return false
					}
					if fn.Sel.Name == "Error" && len(call.Args) == 0 {
						t.Errorf("%s: %s gets an error's own text: use view.ErrorText", fset.Position(n.Pos()), field)
					}
					return true
				})
			}
			ast.Inspect(file, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					for i, left := range n.Lhs {
						if to, ok := left.(*ast.SelectorExpr); ok && fields[to.Sel.Name] && len(n.Lhs) == len(n.Rhs) {
							raw(to.Sel.Name, n.Rhs[i])
						}
					}
				case *ast.KeyValueExpr:
					if key, ok := n.Key.(*ast.Ident); ok && fields[key.Name] {
						raw(key.Name, n.Value)
					}
				}
				return true
			})
		}
	}
}
