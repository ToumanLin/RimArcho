package app_test

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.16.1 (triggers and intervals): an interval restarts after a cycle and does not
// include the work's duration: the next check is due one interval after the last one started.
func TestRule162161IntervalExcludesWorkDuration(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	ran, err := e.App.RunAutomatic(context.Background(), "mods", func(context.Context) (int, string, error) {
		e.Advance(3 * time.Hour) // a slow check
		return 0, "check complete", nil
	})
	if !ran || err != nil {
		t.Fatal(ran, err)
	}
	e.Advance(21*time.Hour - time.Second)
	if e.App.AutomaticDue("mods") {
		t.Fatal("due before one interval from the check's start")
	}
	e.Advance(time.Second)
	if !e.App.AutomaticDue("mods") {
		t.Fatal("not due one interval after the check started: the interval includes the work's duration")
	}
}

// 16 §2.16.1 A02: when the LoversLab login expires within twice the interval, the session check
// comes after min(interval, max(5 min, half the time left)).
func TestRule162161SessionCheckNearExpiry(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("LoversLab sessions are saved with Windows DPAPI (02 §1)")
	}
	e := testkit.New(t)
	// The cookie jar works on the wall clock; so does the App here.
	clock := time.Now()
	e.App.Now = func() time.Time { return clock }
	if err := e.App.Store.SetMeta("account:loverslab:enabled", "true"); err != nil {
		t.Fatal(err)
	}
	s, err := accounts.Open(e.App.AccountsDir())
	if err != nil {
		t.Fatal(err)
	}
	rule162161Login := func(expiry time.Time) {
		u, _ := url.Parse(accounts.Site)
		s.Jar().SetCookies(u, []*http.Cookie{{Name: "ips4_member_id", Value: "fixture", Domain: "loverslab.com", Path: "/", Secure: true, Expires: expiry}})
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
	}
	// 5 h left (within 2 × 4 h): after the check, due when half the remaining time has passed.
	rule162161Login(clock.Add(5 * time.Hour))
	rule162161Run(t, e, "session")
	clock = clock.Add(time.Hour) // 4 h left: half is 2 h
	if e.App.AutomaticDue("session") {
		t.Fatal("due after 1 h with 4 h left")
	}
	clock = clock.Add(time.Hour) // 3 h left: half is 1.5 h, 2 h have passed
	if !e.App.AutomaticDue("session") {
		t.Fatal("not due 2 h after the check with 3 h left: the interval does not shrink near expiry")
	}
	// 6 min left: the half has a 5-minute floor.
	clock = time.Now()
	rule162161Login(clock.Add(6 * time.Minute))
	rule162161Run(t, e, "session")
	clock = clock.Add(4 * time.Minute)
	if e.App.AutomaticDue("session") {
		t.Fatal("due 4 min after the check: below the 5-minute floor")
	}
	clock = clock.Add(time.Minute)
	if !e.App.AutomaticDue("session") {
		t.Fatal("not due 5 min after the check with a minute left")
	}
}

// rule162161Run records a successful check of kind now, without the network.
func rule162161Run(t *testing.T, e *testkit.Env, kind string) {
	t.Helper()
	if err := e.App.Store.SetMeta("automatic:"+kind, ""); err != nil {
		t.Fatal(err)
	}
	ran, err := e.App.RunAutomatic(context.Background(), kind, func(context.Context) (int, string, error) { return 0, "available", nil })
	if !ran || err != nil {
		t.Fatal(ran, err)
	}
}

// 16 §2.16.1 A14: a followed collection is read again at most once per 10 minutes unless the
// check is forced (`plan sync --check`).
func TestRule162161FollowedCollectionTimeGate(t *testing.T) {
	t.Parallel()
	e := loadoutEnv(t)
	scanNow(t, e)
	var reads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/collection":
			reads.Add(1)
			w.Write([]byte(`{"response":{"result":1,"resultcount":1,"collectiondetails":[{"publishedfileid":"3000000009","result":1,"children":[{"publishedfileid":"1001","sortorder":1,"filetype":0}]}]}}`))
		case "/api":
			w.Write([]byte(`{"response":{"publishedfiledetails":[{"publishedfileid":"3000000009","result":1,"title":"Pack of Mods"}]}}`))
		}
	}))
	t.Cleanup(srv.Close)
	e.App.SteamAPI, e.App.SteamCollectionAPI = srv.URL+"/api", srv.URL+"/collection"
	e.MustRun("plan", "follow", "default", "3000000009")
	base := reads.Load()
	checkNow := func(force bool) int32 {
		t.Helper()
		if _, err := e.App.CheckFollowed("default", "", force); err != nil {
			t.Fatal(err)
		}
		return reads.Load() - base
	}
	if n := checkNow(false); n != 0 {
		t.Fatalf("read again right after following: %d reads", n)
	}
	e.Advance(10*time.Minute - time.Second)
	if n := checkNow(false); n != 0 {
		t.Fatalf("read again within 10 minutes: %d reads", n)
	}
	e.Advance(time.Second)
	if n := checkNow(false); n != 1 {
		t.Fatalf("not read after 10 minutes: %d reads", n)
	}
	if n := checkNow(true); n != 2 {
		t.Fatalf("a forced check did not read: %d reads", n-1)
	}
}

// 16 §2.16.1 (interfaces) and 16 §2.16: on-demand CLI and MCP operations never start automatic
// maintenance, and read its status without starting the timer; they do not read the task history
// either (their commands finish in the foreground). Only the GUI and the TUI call AutomaticLoop,
// RunAutomaticCycle, RunAutomatic, OpenTasks or BuildTasks, and the CLI and MCP do not reach them.
func TestRule162161CLIAndMCPStayInTheForeground(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	const module = "github.com/ToumanLin/RimArcho/internal/"
	imports := map[string][]string{}
	callers := map[string]string{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, filepath.Dir(p))
		pkg := filepath.ToSlash(rel)
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return err
		}
		for _, im := range f.Imports {
			v, _ := strconv.Unquote(im.Path.Value)
			if strings.HasPrefix(v, module) {
				imports[pkg] = append(imports[pkg], strings.TrimPrefix(v, module))
			}
		}
		if pkg == "app" {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "AutomaticLoop", "RunAutomaticCycle", "RunAutomatic":
					callers[pkg] = "starts automatic maintenance"
				case "OpenTasks", "BuildTasks":
					callers[pkg] = "reads the task history"
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for pkg, what := range callers {
		if pkg != "surface/gui" && pkg != "surface/tui" {
			t.Errorf("%s %s; only the GUI and the TUI may", pkg, what)
		}
	}
	for _, start := range []string{"cmds", "surface/mcp"} {
		seen := map[string]bool{}
		var walk func(string)
		walk = func(p string) {
			if seen[p] {
				return
			}
			seen[p] = true
			if what := callers[p]; what != "" {
				t.Errorf("%s reaches %s, which %s", start, p, what)
			}
			for _, q := range imports[p] {
				walk(q)
			}
		}
		walk(start)
	}
}
