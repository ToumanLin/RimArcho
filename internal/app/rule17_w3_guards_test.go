package app_test

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// rule17w3Funcs parses this package's non-test files (skipping files built only off Windows
// when windowsOnly) and returns their function declarations by name, with the file each is in.
func rule17w3Funcs(t *testing.T, windowsOnly bool) map[string][]*ast.FuncDecl {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	notWindows := regexp.MustCompile(`(?m)^//go:build .*!windows`)
	out := map[string][]*ast.FuncDecl{}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if windowsOnly && (notWindows.Match(src) || strings.HasSuffix(f, "_other.go") || strings.HasSuffix(f, "_linux.go") || strings.HasSuffix(f, "_darwin.go") || strings.HasSuffix(f, "_unix.go")) {
			continue
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				out[fd.Name.Name] = append(out[fd.Name.Name], fd)
			}
		}
	}
	return out
}

// rule17w3Calls reports whether n calls a function or method named name (pkg.name or name).
func rule17w3Calls(n ast.Node, names ...string) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		c, ok := x.(*ast.CallExpr)
		if !ok {
			return true
		}
		var got string
		switch fn := c.Fun.(type) {
		case *ast.Ident:
			got = fn.Name
		case *ast.SelectorExpr:
			if p, ok := fn.X.(*ast.Ident); ok {
				got = p.Name + "." + fn.Sel.Name
			} else {
				got = fn.Sel.Name
			}
		}
		for _, n := range names {
			if got == n {
				found = true
			}
		}
		return !found
	})
	return found
}

// 17 §2: scan and analysis run in short-lived children whose environment comes from
// app.ChildEnv (RIMARCHO_HOME and RIMARCHO_CHILD=1); every function that starts such a
// child sets the command's Env from ChildEnv.
func TestRule17W3ChildSpawnsSetChildEnv(t *testing.T) {
	funcs := rule17w3Funcs(t, false)
	for _, name := range []string{"ChildCommandContext", "ChildMonitorExe", "childProgress", "ChildAnalyzeClocked"} {
		decls := funcs[name]
		if len(decls) == 0 {
			t.Errorf("%s is gone: update this test with the function that starts the child now (17 §2)", name)
		}
		for _, fd := range decls {
			if !rule17w3Calls(fd.Body, "ChildEnv") {
				t.Errorf("%s starts a child without ChildEnv: it would get neither RIMARCHO_HOME nor RIMARCHO_CHILD (17 §2)", name)
			}
		}
	}
	env := app.ChildEnv(`C:\home`)
	if env[len(env)-2] != `RIMARCHO_HOME=C:\home` || env[len(env)-1] != app.ChildEnvVar+"=1" {
		t.Fatalf("ChildEnv tail %v", env[len(env)-2:])
	}
}

// 17 §2.1: on Windows every SteamCMD start goes through steamCMDLaunchPath (the junction
// under %PUBLIC%\RimArcho for a non-English path), and uninstall's SteamCMD item removes
// those junctions. A SteamCMD function that starts a process without it fails here.
func TestRule17W3EverySteamCMDStartUsesLaunchPath(t *testing.T) {
	funcs := rule17w3Funcs(t, true)
	steam := regexp.MustCompile(`(?i)steam(cmd|process)`)
	starters := 0
	for name, decls := range funcs {
		if !steam.MatchString(name) {
			continue
		}
		for _, fd := range decls {
			if !rule17w3Calls(fd.Body, "exec.Command", "exec.CommandContext", "windows.CreateProcess") {
				continue
			}
			starters++
			if !rule17w3Calls(fd.Body, "steamCMDLaunchPath") {
				t.Errorf("%s starts SteamCMD without steamCMDLaunchPath (17 §2.1)", name)
			}
		}
	}
	if starters < 3 {
		t.Fatalf("found %d SteamCMD starters; the test no longer sees them", starters)
	}
	found := false
	for _, fd := range funcs["Uninstall"] {
		ast.Inspect(fd.Body, func(x ast.Node) bool {
			cc, ok := x.(*ast.CaseClause)
			if !ok {
				return true
			}
			for _, e := range cc.List {
				if id, ok := e.(*ast.Ident); ok && id.Name == "UnSteamCMD" {
					for _, s := range cc.Body {
						if rule17w3Calls(s, "removeSteamCMDAliases") {
							found = true
						}
					}
				}
			}
			return true
		})
	}
	if !found {
		t.Error("uninstall's UnSteamCMD step does not remove the SteamCMD junctions (17 §2.1)")
	}
}

// 17 §3: the managed root supplies the defaults for locked Mods, Archo Monitor, SteamCMD,
// todds, account sessions, packs (<local>/packs) and the source library (<local>/source).
func TestRule17W3ManagedRootSuppliesDefaults(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	root := filepath.Join(e.Root, "chosen", "RimArcho")
	if err := e.App.SetManagedRoot(root); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]string{
		"locked":   e.App.LockDir(),
		"monitor":  e.App.MonitorDir(),
		"steamcmd": e.App.SteamCMDDir(),
		"todds":    e.App.ToddsDir(),
		"accounts": e.App.AccountsDir(),
		"packs":    e.App.PacksDir(),
		"source":   e.App.SourceDir(),
	} {
		if want := filepath.Join(root, name); got != want {
			t.Errorf("%s: %s, want %s (17 §3)", name, got, want)
		}
	}
}

// 17 §5.1: a development build neither checks for an update nor installs one.
func TestRule17W3DevBuildNeitherChecksNorInstalls(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	f := newSelfRelease(t)
	f.use(e.App)
	ctx := context.Background()
	if _, err := e.App.RunAutomatic(ctx, "self", nil); err != nil { // 0.9.0 records 0.9.1
		t.Fatal(err)
	}
	before := f.stableHits.Load() + f.lists.Load() + f.workshopHits.Load()
	e.App.SelfVersion = "dev"
	if _, state, err := e.App.CheckSelfUpdate(ctx); err != nil || state != "development build" {
		t.Fatalf("dev check: %q %v", state, err)
	}
	if after := f.stableHits.Load() + f.lists.Load() + f.workshopHits.Load(); after != before {
		t.Fatalf("a development build asked for releases (%d requests)", after-before)
	}
	if !app.SelfUpdateSupported() {
		return
	}
	if _, err := e.App.InstallSelfUpdate(ctx, nil); err == nil || !strings.Contains(err.Error(), "Development builds are not updated") {
		t.Fatalf("dev install: %v", err)
	}
	if f.zipHits.Load() != 0 || f.files(t) != allWith("old") {
		t.Fatal("a development build downloaded or installed")
	}
}
