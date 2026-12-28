//go:build windows || cgo

package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/ToumanLin/RimArcho/internal/app"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
	"github.com/ToumanLin/RimArcho/internal/view"
	"github.com/wailsapp/wails/v3/pkg/application"
)

type replyInner struct {
	Names []string
	Bytes []byte
	Tags  map[string][]int
}

type replyOuter struct {
	Rows   []replyInner
	Inner  *replyInner
	Any    any
	Nested [][]string
	Hidden []string `json:"-"`
	Kept   []string `json:"kept,omitempty"`
	Map    map[string]string
}

func TestReplyFillsNilSlices(t *testing.T) {
	in := &replyOuter{
		Rows:   []replyInner{{Tags: map[string][]int{"a": nil}}},
		Inner:  &replyInner{},
		Any:    replyInner{},
		Nested: [][]string{nil, {"x"}},
	}
	before, _ := json.Marshal(in)
	b, err := ReplyJSON(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"Rows":[{"Names":[],"Bytes":null,"Tags":{"a":[]}}],"Inner":{"Names":[],"Bytes":null,"Tags":null},` +
		`"Any":{"Names":[],"Bytes":null,"Tags":null},"Nested":[[],["x"]],"Map":null}`
	if string(b) != want {
		t.Errorf("ReplyJSON:\n got %s\nwant %s", b, want)
	}
	if after, _ := json.Marshal(in); string(after) != string(before) {
		t.Errorf("Reply changed its argument:\n%s\n%s", before, after)
	}
	if got, _ := ReplyJSON([]string(nil)); string(got) != "[]" {
		t.Errorf("a nil slice reply = %s, want []", got)
	}
	same := &replyInner{Names: []string{"a"}, Tags: map[string][]int{}}
	if Reply(same) != any(same) {
		t.Error("a reply without nil slices was copied")
	}
	quiet := &struct {
		Tags []string `json:"tags,omitempty"`
		Rows []replyInner
	}{Rows: []replyInner{{Names: []string{}, Tags: map[string][]int{}}}}
	if Reply(quiet) != any(quiet) {
		t.Error("a reply whose only nil slices are omitempty was copied")
	}
	type tree struct {
		Kids []tree
		Next *tree
	}
	if got, _ := ReplyJSON(tree{Kids: []tree{{}}, Next: &tree{}}); string(got) != `{"Kids":[{"Kids":[],"Next":null}],"Next":{"Kids":[],"Next":null}}` {
		t.Errorf("a recursive type = %s", got)
	}
	if got, _ := ReplyJSON(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)); string(got) != `"2026-01-02T03:04:05Z"` {
		t.Errorf("a value that marshals itself = %s", got)
	}
}

// The events the page receives go through Reply too (API.send).
func TestReplyEvents(t *testing.T) {
	e := testkit.New(t)
	got := make(chan string, 1)
	api := NewAPI(e.App, func(name string, data any) {
		b, _ := json.Marshal(data)
		got <- string(b)
	})
	defer api.Close()
	api.send("x", struct{ Names []string }{})
	if s := <-got; s != `{"Names":[]}` {
		t.Errorf("event data = %s, want {\"Names\":[]}", s)
	}
}

// replySkip: the methods returning lists that TestNoNullArraysOnEmptyHome does not call,
// and why. Every other such method is called; a new one is called without being listed.
var replySkip = map[string]string{
	"AccountAction":          "signs in or out of Steam or LoversLab accounts",
	"SteamLogin":             "starts SteamCMD's sign-in",
	"SetAgentKey":            "stores a key in the system's credential store",
	"DiscoverManagerImports": "looks for other Mod managers on the host (shortcuts, Start menu)",
	"GuideFind":              "searches the host's drives for game installations",
	"GuideDownloadInfo":      "asks Steam over the network",
	"LoverFiles":             "reaches LoversLab over the network",
	"LoverFollow":            "reaches LoversLab over the network",
	"FeedbackSend":           "posts to the feedback relay (http.DefaultClient, not the fixture's offline client)",
	"FeedbackCheck":          "asks the feedback relay (http.DefaultClient)",
	"FeedbackReports":        "asks the feedback relay (http.DefaultClient)",
	"FeedbackSimilar":        "asks the feedback relay (http.DefaultClient)",
	"FeedbackAttach":         "asks the feedback relay (http.DefaultClient)",
}

// replyArgs: minimal valid arguments where zero values name nothing (a list, a Mod, a
// Game Config). Methods not listed get zero values.
func replyArgs(e *testkit.Env) map[string][]any {
	core := "pkg:ludeon.rimworld"
	if ix, err := e.App.Index(); err == nil && len(ix.Mods) > 0 {
		core = ix.Mods[0].ID // Core, the one Mod of the core-only home
	}
	return map[string][]any{
		"ChangeNotes":          {core, "", int64(0), int64(0), false},
		"Detail":               {core, false, false, false},
		"Sections":             {core},
		"LibraryFields":        {core},
		"SecurityPanel":        {core},
		"ModSettingsFile":      {core, ""},
		"SetModSetting":        {core, "", "", "", "", false},
		"EnvRemovePreview":     {"main"},
		"EnvGameChangePreview": {"main", e.Game},
		"GameConfigLists":      {"main"},
		"CompareModOptions":    {"main", "main", core, "", []app.OptionPair{}},
		"CopyModSettingsFrom":  {"main", []string{}, true},
		"PlanExport":           {int64(1), "xml", false},
		"PlanSources":          {int64(1)},
		"TagPreview":           {[]string{"a"}, "b"},
		"Inspect":              {[]string{"problems"}},
		"LibraryPreview":       {"disable", []string{core}},
		"MoveBy":               {[]string{core}, 1},
		"MoveShown":            {[]string{core}, 1, []int{}},
		"Preview":              {view.ListLaunch},
	}
}

// TestNoNullArraysOnEmptyHome calls every method of API whose reply can hold a list on
// three homes: a new data directory, a game installation with only Core, and one with
// three Mods and a list (api_test.go's fixture); it fails on any list the page would
// receive as null (16 §8.2). A call that replies with an error is not checked (the page
// shows the error); the log lists them and how many methods were checked, and fewer than
// replyCheckedFloor fails.
func TestNoNullArraysOnEmptyHome(t *testing.T) {
	for _, k := range []string{"APPDATA", "LOCALAPPDATA", "USERPROFILE", "HOME"} {
		t.Setenv(k, t.TempDir()) // nothing a method reads or writes reaches the host
	}
	checked := map[string]bool{}
	methods := replyMethods()
	for _, state := range []string{"new", "core-only", "mods"} {
		t.Run(state, func(t *testing.T) {
			var e *testkit.Env
			var api *API
			if state == "mods" { // Harmony, Alpha and Beta, a list with Alpha (api_test.go's fixture)
				e, api, _ = fixture(t)
			} else {
				e = testkit.New(t)
				if state == "core-only" {
					e.AddEnv(false)
					e.MustRun("scan")
				}
				api = NewAPI(e.App, func(string, any) {})
				api.analyzeSettle = time.Hour
				t.Cleanup(api.Close)
			}
			api.open = func(string) error { return nil }
			api.openDir = func(string) error { return nil }
			var raw, failed []string
			for _, m := range methods {
				if replySkip[m.Name] != "" {
					continue
				}
				res, err := replyCall(api, m, replyArgs(e)[m.Name])
				if err != nil {
					failed = append(failed, m.Name+": "+err.Error())
					continue
				}
				checked[m.Name] = true
				if res == nil {
					continue
				}
				out := m.Type.Out(0)
				if b, _ := json.Marshal(res); len(nullArrays(b, out)) > 0 {
					raw = append(raw, m.Name+" "+strings.Join(nullArrays(b, out), ", "))
				}
				b, err := ReplyJSON(res)
				if err != nil {
					t.Errorf("%s: %v", m.Name, err)
					continue
				}
				for _, p := range nullArrays(b, out) {
					t.Errorf("16 §8.2: %s sends the page null for the list %s (a nil slice Reply cannot fill: a type that marshals itself, or an `any` field)", m.Name, p)
				}
			}
			sort.Strings(raw)
			t.Logf("lists that json.Marshal alone would send as null (Reply sends []): %d\n  %s", len(raw), strings.Join(raw, "\n  "))
			t.Logf("methods that replied with an error on this home (their replies are not checked): %d\n  %s", len(failed), strings.Join(failed, "\n  "))
		})
	}
	var never []string
	for _, m := range methods {
		if !checked[m.Name] && replySkip[m.Name] == "" {
			never = append(never, m.Name)
		}
	}
	t.Logf("checked %d of %d methods whose reply can hold a list (%d skipped); never without an error: %s",
		len(checked), len(methods), len(replySkip), strings.Join(never, " "))
	// a floor, so a change that makes most calls fail (a broken fixture) cannot pass quietly
	if len(checked) < replyCheckedFloor {
		t.Errorf("only %d methods replied without an error on the three homes (floor %d); give the failing ones arguments in replyArgs", len(checked), replyCheckedFloor)
	}
}

// replyCheckedFloor: how many methods TestNoNullArraysOnEmptyHome checks at least.
const replyCheckedFloor = 95

// replyMethods are the exported methods of API whose first result can hold a slice.
func replyMethods() []reflect.Method {
	var out []reflect.Method
	at := reflect.TypeFor[*API]()
	for i := range at.NumMethod() {
		m := at.Method(i)
		if m.Type.NumOut() > 0 && m.Type.Out(0) != reflect.TypeFor[error]() && planFor(m.Type.Out(0)) != nil {
			out = append(out, m)
		}
	}
	return out
}

// replyCall calls m with the arguments given, then zero values, within 30 s.
func replyCall(api *API, m reflect.Method, given []any) (res any, err error) {
	in := []reflect.Value{reflect.ValueOf(api)}
	for i := 1; i < m.Type.NumIn(); i++ {
		if i-1 < len(given) {
			in = append(in, reflect.ValueOf(given[i-1]).Convert(m.Type.In(i)))
		} else {
			in = append(in, reflect.Zero(m.Type.In(i)))
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("panic: %v", p)
			}
		}()
		out := m.Func.Call(in)
		if last := out[len(out)-1]; last.Type() == reflect.TypeFor[error]() && !last.IsNil() {
			err = last.Interface().(error)
			return
		}
		res = out[0].Interface()
	}()
	select {
	case <-done:
		return res, err
	case <-time.After(30 * time.Second):
		return nil, fmt.Errorf("no reply in 30 s")
	}
}

// nullArrays lists the paths in the JSON b where a value of Go type t has a slice and
// the JSON has null.
func nullArrays(b []byte, t reflect.Type) []string {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return nil
	}
	var out []string
	walkNulls(v, t, "$", &out, 0)
	return slices.Compact(out)
}

func walkNulls(v any, t reflect.Type, path string, out *[]string, depth int) {
	if depth > 32 {
		return
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Implements(jsonMarshaler) || reflect.PointerTo(t).Implements(jsonMarshaler) {
		return
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
			return
		}
		if v == nil && t.Kind() == reflect.Slice {
			*out = append(*out, path)
			return
		}
		if a, ok := v.([]any); ok {
			for _, e := range a {
				walkNulls(e, t.Elem(), path+"[]", out, depth+1)
			}
		}
	case reflect.Map:
		if m, ok := v.(map[string]any); ok {
			for _, e := range m {
				walkNulls(e, t.Elem(), path+"{}", out, depth+1)
			}
		}
	case reflect.Struct:
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		walkFields(m, t, path, out, depth)
	}
}

func walkFields(m map[string]any, t reflect.Type, path string, out *[]string, depth int) {
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" && opts == "" {
			continue
		}
		ft := f.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if f.Anonymous && name == "" && ft.Kind() == reflect.Struct {
			walkFields(m, ft, path, out, depth+1)
			continue
		}
		if name == "" {
			name = f.Name
		}
		if v, ok := m[name]; ok {
			walkNulls(v, f.Type, path+"."+name, out, depth+1)
		}
	}
}

// The window's transport answers runtime calls itself, plain and in chunks, encodes the
// reply through Reply and passes every other request on. Every request reaches the message
// processor with Args set (a nil Args once crashed the window at its first runtime call).
func TestReplyTransport(t *testing.T) {
	tr := newReplyTransport()
	var got []*application.RuntimeRequest
	tr.handle = func(_ context.Context, r *application.RuntimeRequest) (any, error) {
		got = append(got, r)
		switch r.Method {
		case 1:
			return "text", nil
		case 2:
			return nil, fmt.Errorf("refused")
		case 3:
			return nil, &application.CallError{Kind: application.RuntimeError, Message: (&app.ErrBusy{}).Error()}
		case 4:
			return nil, &application.CallError{Kind: application.RuntimeError, Message: "Steam not found"}
		}
		return struct{ Rows []string }{}, nil
	}
	passed := false
	h := tr.Handler()(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { passed = true }))
	serve := func(body string, hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/wails/runtime", strings.NewReader(body))
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := serve(`{"object":0,"method":0}`, map[string]string{"x-wails-window-id": "3"}); w.Code != 200 || w.Body.String() != `{"Rows":[]}` {
		t.Errorf("a list reply: %d %s", w.Code, w.Body)
	}
	if r := got[0]; r.Args == nil || r.WebviewWindowID != 3 {
		t.Errorf("request reached the processor as %+v", r)
	}
	if w := serve(`{"object":0,"method":1,"args":{"x":1}}`, nil); w.Body.String() != "text" || w.Header().Get("Content-Type") != "text/plain" {
		t.Errorf("a text reply: %s %s", w.Header().Get("Content-Type"), w.Body)
	}
	if w := serve(`{"object":0,"method":2}`, nil); w.Code != http.StatusUnprocessableEntity || w.Body.String() != "refused" {
		t.Errorf("an error: %d %s", w.Code, w.Body)
	}
	if w := serve(`{"object":0,"method":0}`, map[string]string{"x-wails-window-id": "x"}); w.Code != http.StatusUnprocessableEntity || len(got) != 3 {
		t.Errorf("a bad window id: %d %s, %d calls", w.Code, w.Body, len(got))
	}
	if w := serve(`{"object":0,"method":0,"args":"`+strings.Repeat("x", replyMaxBody)+`"}`, nil); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("an oversized body: %d", w.Code)
	}
	if w := serve(strings.Repeat("x", replyMaxChunk+1), map[string]string{"x-wails-chunk-id": "big", "x-wails-chunk-index": "0", "x-wails-chunk-total": "2"}); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("an oversized chunk: %d", w.Code)
	}
	if w := serve(`{"method":0}`, nil); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("no object: %d %s", w.Code, w.Body)
	}
	body := `{"object":0,"method":0,"args":{}}`
	for i, part := range []string{body[10:], body[:10]} { // the second piece first
		w := serve(part, map[string]string{"x-wails-chunk-id": "c1", "x-wails-chunk-index": fmt.Sprint(1 - i), "x-wails-chunk-total": "2"})
		if want := []string{"", `{"Rows":[]}`}[i]; w.Body.String() != want {
			t.Errorf("chunk %d: %d %q, want %q", i, w.Code, w.Body, want)
		}
	}
	// a call the launch lock refuses reaches every page's handler as the window's own words
	if w := serve(`{"object":0,"method":3}`, nil); w.Code != http.StatusUnprocessableEntity || strings.Contains(w.Body.String(), "busy:") || !strings.Contains(w.Body.String(), "Try again in a moment") {
		t.Errorf("a busy list: %d %s", w.Code, w.Body)
	}
	// any other refusal in the interface language too, whatever the called method did
	defer view.SetLang(view.Lang())
	view.SetLang("zh")
	if w := serve(`{"object":0,"method":4}`, nil); strings.Contains(w.Body.String(), "Steam not found") || !strings.Contains(w.Body.String(), view.T("Steam not found")) {
		t.Errorf("an untranslated refusal: %s", w.Body)
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/index.html", nil))
	if !passed {
		t.Error("a page request did not reach the asset handler")
	}
}

// A field tagged `json:"-,"` is a field named "-" for encoding/json, and filled.
func TestReplyDashField(t *testing.T) {
	// built at run time: staticcheck (SA5008) refuses the tag in source, encoding/json takes it
	v := reflect.New(reflect.StructOf([]reflect.StructField{
		{Name: "Dash", Type: reflect.TypeFor[[]string](), Tag: `json:"-,"`},
		{Name: "Gone", Type: reflect.TypeFor[[]string](), Tag: `json:"-"`},
	})).Elem().Interface()
	if got, _ := ReplyJSON(v); string(got) != `{"-":[]}` {
		t.Errorf("got %s", got)
	}
}

// Replies of a type nobody has replied with yet are built from many goroutines at once
// (the window calls methods concurrently): a plan is stored only once it is final, so a
// reply never walks one that another goroutine is still trimming. Each round makes new
// types with reflect.StructOf, so every round is a first use. Run with -race where the
// race detector works; without it a half-trimmed plan shows as a panic or a wrong reply.
func TestReplyPlansConcurrently(t *testing.T) {
	for round := range 200 {
		suffix := fmt.Sprint(freshTypes.Add(1))
		inner := reflect.StructOf([]reflect.StructField{
			{Name: "X" + suffix, Type: reflect.TypeFor[[]string](), Tag: `json:"x"`},
			{Name: "N", Type: reflect.TypeFor[int](), Tag: `json:"n"`},
			{Name: "Q", Type: reflect.TypeFor[string](), Tag: `json:"q"`}, // a field without a plan: trimmed
		})
		outer := reflect.StructOf([]reflect.StructField{
			{Name: "Rows", Type: reflect.SliceOf(inner), Tag: `json:"rows"`},
			{Name: "One", Type: reflect.PointerTo(inner), Tag: `json:"one"`},
			{Name: "Ints", Type: reflect.TypeFor[[]int](), Tag: `json:"ints,omitempty"`},
			{Name: "Name", Type: reflect.TypeFor[string](), Tag: `json:"name"`},
		})
		v := reflect.New(outer).Elem()
		v.Field(0).Set(reflect.MakeSlice(reflect.SliceOf(inner), 3, 3))
		v.Field(1).Set(reflect.New(inner))
		value := v.Interface()
		const want = `{"rows":[{"x":[],"n":0,"q":""},{"x":[],"n":0,"q":""},{"x":[],"n":0,"q":""}],"one":{"x":[],"n":0,"q":""},"name":""}`
		start := make(chan struct{})
		errs := make(chan string, 8)
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				defer func() {
					if p := recover(); p != nil {
						errs <- fmt.Sprint("panic: ", p)
					}
				}()
				<-start
				if got, err := ReplyJSON(value); err != nil || string(got) != want {
					errs <- fmt.Sprintf("%s %v", got, err)
				}
			})
		}
		close(start)
		wg.Wait()
		close(errs)
		for e := range errs {
			t.Fatalf("round %d: %s", round, e)
		}
	}
}

// A stored plan, and every plan it leads to, is final: what TestReplyPlansConcurrently
// relies on, checked without the race detector (it cannot start on some Windows hosts).
func TestReplyPlansFinalWhenStored(t *testing.T) {
	var seen []*fillPlan
	var at []string
	planStored = func(p *fillPlan) { seen = append(seen, p); at = append(at, planShape(p, map[*fillPlan]bool{})) }
	defer func() { planStored = nil }()
	for round := range 50 { // new types each round (plans are kept per type); map order varies
		n := fmt.Sprint(freshTypes.Add(1))
		leaf := reflect.StructOf([]reflect.StructField{{Name: "Q" + n, Type: reflect.TypeFor[string]()}}) // nothing to fill
		kid := reflect.StructOf([]reflect.StructField{
			{Name: "X", Type: reflect.TypeFor[[]string]()}, {Name: "L", Type: leaf}, {Name: "M", Type: reflect.MapOf(reflect.TypeFor[string](), leaf)},
		})
		top := reflect.StructOf([]reflect.StructField{
			{Name: "Kids", Type: reflect.SliceOf(kid)}, {Name: "K", Type: reflect.PointerTo(kid)}, {Name: "L", Type: leaf},
			{Name: "Ints", Type: reflect.TypeFor[[]int](), Tag: `json:",omitempty"`},
		})
		seen, at = nil, nil
		if planFor(top) == nil || len(seen) == 0 {
			t.Fatal("no plan built")
		}
		for i, p := range seen {
			if now := planShape(p, map[*fillPlan]bool{}); now != at[i] {
				t.Fatalf("round %d: a plan changed after it was stored: %s, now %s", round, at[i], now)
			}
		}
	}
}

// freshTypes names the reflect.StructOf types of these tests apart, so each is new to
// planFor also when the tests run again in one process (-count).
var freshTypes atomic.Int64

func planShape(p *fillPlan, seen map[*fillPlan]bool) string {
	if p == nil {
		return "nil"
	}
	if seen[p] {
		return "^"
	}
	seen[p] = true
	s := fmt.Sprintf("%v{elem:%s", p.kind, planShape(p.elem, seen))
	for _, f := range p.fields {
		s += fmt.Sprintf(" %d:%s", f.index, planShape(f.plan, seen))
	}
	return s + "}"
}
