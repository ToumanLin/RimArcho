//go:build windows || cgo

package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/testkit"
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
	"LoverInstallPreview":    "reaches LoversLab over the network",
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
		"CopyModSettingsFrom":  {"main", []string{}, true},
		"PlanExport":           {int64(1), "xml", false},
		"PlanSources":          {int64(1)},
		"TagPreview":           {[]string{"a"}, "b"},
		"Inspect":              {[]string{"problems"}},
		"LibraryPreview":       {"disable", []string{core}},
	}
}

// TestNoNullArraysOnEmptyHome calls every method of API whose reply can hold a list on
// a new data directory and on one with a game installation and only Core, and fails on
// any list the page would receive as null (16 §8.2). Methods that need state the empty
// home lacks reply with an error, which is fine; the page shows the error.
func TestNoNullArraysOnEmptyHome(t *testing.T) {
	for _, k := range []string{"APPDATA", "LOCALAPPDATA", "USERPROFILE", "HOME"} {
		t.Setenv(k, t.TempDir()) // nothing a method reads or writes reaches the host
	}
	for _, state := range []string{"new", "core-only"} {
		t.Run(state, func(t *testing.T) {
			e := testkit.New(t)
			if state == "core-only" {
				e.AddEnv(false)
				e.MustRun("scan")
			}
			api := NewAPI(e.App, func(string, any) {})
			api.analyzeSettle = time.Hour
			api.open = func(string) error { return nil }
			api.openDir = func(string) error { return nil }
			defer api.Close()
			var raw, failed []string
			for _, m := range replyMethods() {
				if replySkip[m.Name] != "" {
					continue
				}
				res, err := replyCall(api, m, replyArgs(e)[m.Name])
				if err != nil {
					failed = append(failed, m.Name+": "+err.Error())
					continue
				}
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
			t.Logf("methods that replied with an error on this home: %d\n  %s", len(failed), strings.Join(failed, "\n  "))
		})
	}
}

// replyMethods are the exported methods of API whose first result can hold a slice.
func replyMethods() []reflect.Method {
	var out []reflect.Method
	at := reflect.TypeFor[*API]()
	for i := range at.NumMethod() {
		m := at.Method(i)
		if m.Type.NumOut() > 0 && m.Type.Out(0) != reflect.TypeFor[error]() && holdsSlice(m.Type.Out(0)) {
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
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/index.html", nil))
	if !passed {
		t.Error("a page request did not reach the asset handler")
	}
}
