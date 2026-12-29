package app_test

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/accounts"
	"github.com/ToumanLin/RimArcho/internal/app"
	"github.com/ToumanLin/RimArcho/internal/store"
	"github.com/ToumanLin/RimArcho/internal/subscribe"
	"github.com/ToumanLin/RimArcho/internal/testkit"
)

// 16 §2.16 (automatic checks): Steam-client subscriptions update through Steam and are not
// checked: the automatic Mod check asks the Workshop only about SteamCMD copies.
func TestRule16216SteamClientSubscriptionsNotChecked(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.AddEnv(true)
	folder := filepath.Join(e.SteamCMD, "1002")
	e.WriteMod(folder, testkit.Sample("tester.cmd", "CMD fixture"))
	if err := subscribe.Write(folder, &subscribe.Record{Kind: "steamcmd", WorkshopID: "1002", InstalledAt: e.Now()}); err != nil {
		t.Fatal(err)
	}
	e.AddWorkshop("2001", testkit.Sample("tester.client", "Steam client fixture"))
	e.MustRun("scan")
	var mu sync.Mutex
	asked := map[string]bool{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		mu.Lock()
		for k, vs := range r.Form {
			if strings.HasPrefix(k, "publishedfileids") {
				for _, v := range vs {
					asked[v] = true
				}
			}
		}
		mu.Unlock()
		fmt.Fprintf(w, `{"response":{"publishedfiledetails":[{"publishedfileid":"1002","result":1,"time_updated":%d},{"publishedfileid":"2001","result":1,"time_updated":%d}]}}`,
			e.Now().Add(time.Hour).Unix(), e.Now().Add(time.Hour).Unix())
	}))
	defer server.Close()
	e.App.SteamAPI = server.URL
	e.App.SteamCMDRun = func(string, []string) (string, error) { return "", errors.New("must not download") }
	if ran, err := e.App.RunAutomatic(context.Background(), "mods", nil); !ran || err != nil {
		t.Fatal(ran, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !asked["1002"] || asked["2001"] {
		t.Fatalf("asked the Workshop about %v; want the SteamCMD copy only", asked)
	}
	if s := e.App.AutomaticStatus("mods"); s.Pending != 1 {
		t.Fatalf("pending %d, want the SteamCMD copy only", s.Pending)
	}
}

// 16 §2.16 (gradual replacement): clearing the displayed task history (C, Del) does not discard
// the credit obligations kept in SQLite.
func TestRule16216CreditObligationsOutliveTaskHistory(t *testing.T) {
	t.Parallel()
	e, batch, items := creditEnv(t, "8100", "8200")
	creditStart(t, e, batch, items)
	before, err := e.App.CreditPending()
	if err != nil || len(before) == 0 {
		t.Fatalf("no obligations: %v %v", before, err)
	}
	ts := app.OpenTasks(filepath.Join(e.Home, "tasks.json"))
	id := ts.Begin("steam-credit-replace", "2 mods", nil)
	ts.Finish(id, app.TaskStopped, "stopped")
	cleared, ok := ts.ClearDone()
	if n, saved := ts.Forget([]string{id}); !ok || !saved || n+cleared == 0 {
		t.Fatal("nothing cleared")
	}
	after, err := e.App.CreditPending()
	if err != nil || len(after) != len(before) {
		t.Fatalf("obligations after clearing the history: %d, before %d (%v)", len(after), len(before), err)
	}
}

// 16 §2.16.1 A02: LoversLab session validation takes at most 10 s, and the check warns when less
// than 24 hours of the login remain.
func TestRule162161SessionValidationBoundAndWarning(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("LoversLab sessions are saved with Windows DPAPI (02 §1)")
	}
	e := testkit.New(t)
	clock := time.Now()
	e.App.Now = func() time.Time { return clock } // the cookie jar works on the wall clock
	if err := e.App.Store.SetMeta("account:loverslab:enabled", "true"); err != nil {
		t.Fatal(err)
	}
	var bound time.Duration
	e.App.HTTP = &http.Client{Transport: automaticTestTransport(func(r *http.Request) (*http.Response, error) {
		if d, ok := r.Context().Deadline(); ok {
			bound = time.Until(d)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: r,
			Body: io.NopCloser(strings.NewReader(`<a id="elUserLink">Fixture Player</a><a href="?do=logout">Sign out</a>`))}, nil
	})}
	login := func(left time.Duration) {
		s, err := accounts.Open(e.App.AccountsDir()) // the check saved the session since
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(accounts.Site)
		s.Jar().SetCookies(u, []*http.Cookie{{Name: "ips4_member_id", Value: "fixture", Domain: "loverslab.com", Path: "/", Secure: true, Expires: time.Now().Add(left)}})
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
	}
	login(5 * time.Hour)
	if _, err := e.App.RunAutomaticNow(context.Background(), "session"); err != nil {
		t.Fatal(err, bound)
	}
	if st := e.App.AutomaticStatus("session"); st.State != "session expires soon" || st.Pending != 1 {
		t.Fatalf("5 h left: %+v", st)
	}
	if bound <= 0 || bound > 10*time.Second {
		t.Fatalf("validation may take %v, want at most 10 s", bound)
	}
	login(48 * time.Hour)
	if _, err := e.App.RunAutomaticNow(context.Background(), "session"); err != nil {
		t.Fatal(err)
	}
	if st := e.App.AutomaticStatus("session"); st.State != "available" || st.Pending != 0 {
		t.Fatalf("48 h left: %+v", st)
	}
}

// rule162161SlowILSpy writes one decompiled file per assembly, slowly.
type rule162161SlowILSpy struct {
	mu    sync.Mutex
	calls int
}

func (f *rule162161SlowILSpy) run(_ context.Context, _, outDir, _ string, _ []string) error {
	time.Sleep(150 * time.Millisecond)
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	os.MkdirAll(filepath.Join(outDir, "ModA"), 0o755)
	return os.WriteFile(filepath.Join(outDir, "ModA", "CompBroken.cs"), []byte("class CompBroken { void CompTick() { parent.AllComps.Remove(this); } }\n"), 0o644)
}

// 16 §2.16.1 W10: at the source search's deadline no new decompile starts: the started ones
// finish and the rest are counted as pending; without a budget (the CLI unless --budget)
// everything is decompiled.
func TestRule162161SourceSearchBudget(t *testing.T) {
	t.Parallel()
	e := testkit.New(t)
	e.HarmonyLogFixture()
	dll, err := os.ReadFile(filepath.Join(e.Game, "Mods", "ModA", "Assemblies", "ModA.dll"))
	if err != nil {
		t.Fatal(err)
	}
	const n = 8
	for i := range n {
		id := fmt.Sprint(4000000100 + i)
		e.AddWorkshop(id, testkit.Mod{PackageID: "tester.budget" + id, Name: "Budget " + id, Files: map[string]string{"Assemblies/ModA.dll": string(dll) + id}})
	}
	e.MustRun("scan")
	ix, err := e.App.Index()
	if err != nil {
		t.Fatal(err)
	}
	var mods []*store.Mod
	for i := range n {
		m, err := ix.ResolveOne(fmt.Sprintf("ws:%d", 4000000100+i))
		if err != nil {
			t.Fatal(err)
		}
		mods = append(mods, m)
	}
	st, _ := e.App.Loadout()
	f := &rule162161SlowILSpy{}
	e.App.Decompile = f.run
	r, err := e.App.SourceSearchContext(context.Background(), st, mods, "AllComps.Remove(", nil, 0, 50*time.Millisecond, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Pending == 0 || r.Decompiled == 0 || r.Decompiled+r.Pending != n || r.Decompiled != f.calls {
		t.Fatalf("budget: %d decompiled, %d pending, %d started; want the started ones finished and the rest pending", r.Decompiled, r.Pending, f.calls)
	}
	refs := []string{"source", "search", "AllComps.Remove("}
	for _, m := range mods {
		refs = append(refs, "--in", "#"+m.ID)
	}
	out := e.MustRun(refs...)
	if f.calls != n || strings.Contains(out, "pending") {
		t.Fatalf("the CLI without --budget left work: %d of %d decompiled\n%s", f.calls, n, out)
	}
}

// 16 §2.16.1 W04: closing waits at most 30 s for a begun replacement of the program files: the
// window's Close and the TUI's exit both wait with that bound.
func TestRule162161SelfSwapWaitIs30s(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"../surface/gui/readers.go", "../surface/tui/model.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "WaitSelfSwap" {
				calls++
				if got := types16216Expr(c.Args[0]); got != "30*time.Second" {
					t.Errorf("%s waits %s for the replacement, want 30 s", file, got)
				}
			}
			return true
		})
		if calls == 0 {
			t.Errorf("%s does not wait for a begun replacement", file)
		}
	}
}

// types16216Expr prints a small expression without spaces.
func types16216Expr(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BinaryExpr:
		return types16216Expr(x.X) + x.Op.String() + types16216Expr(x.Y)
	case *ast.SelectorExpr:
		return types16216Expr(x.X) + "." + x.Sel.Name
	case *ast.Ident:
		return x.Name
	case *ast.BasicLit:
		return x.Value
	}
	return fmt.Sprintf("%T", e)
}
