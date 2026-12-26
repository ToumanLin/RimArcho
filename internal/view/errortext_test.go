package view

import (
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

// playerErrorFiles are the sources whose errors reach the window: the Workshop, SteamCMD,
// downloads, folders, links and recovery.
var playerErrorFiles = regexp.MustCompile(`^(?:subscribe/.*|steamworks/.*|app/(?:workshop|subscri|steam|revision|link|gamedl|deps|pin|locklib|trash|deploy|localmove|copylocal|gitcop|githist|sourcelib|localmod|dupmove|behind|toolupdates|verifyreceipt|folders|directories|gamedrive|collection|connectorverify|launch)[^/]*)\.go$`)

// errorLiterals are the texts given to errors.New and fmt.Errorf, by file and line.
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
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, _ := fn.X.(*ast.Ident)
			if pkg == nil || (pkg.Name != "errors" || fn.Sel.Name != "New") && (pkg.Name != "fmt" || fn.Sel.Name != "Errorf" && fn.Sel.Name != "Sprintf") {
				return true
			}
			if fn.Sel.Name == "Sprintf" && want != nil {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					out[s] = fmt.Sprintf("%s:%d", name, fset.Position(lit.Pos()).Line)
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

// TestRule16PlayerErrorsTranslated: an error of the Workshop, SteamCMD, folders, links and
// recovery code is said in the interface language: a text of errors.json (in every language),
// or named in testdata/internal_errors.txt as one no player meets or that only wraps another
// (16 §2.14; VM round 13, V3 Open 1). A new error goes in one of the
// two; `go test ./internal/view -run PlayerErrors -update-errors` adds it to the second.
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
		known := zh.Text[text] != "" || registered[text] || zh.Text[bare] != "" || registered[bare]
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
		head := "# Errors no player meets in the window, or that only wrap another (TestRule16PlayerErrorsTranslated).\n"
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
