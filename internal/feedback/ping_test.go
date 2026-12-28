package feedback

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The fields sent, for PingSet. When this test fails, decide whether the change sends a new
// kind of data: if so, raise PingSet, so players who said yes are asked again; then update
// the list (16 §2.14 "Usage count").
func TestPingSetFields(t *testing.T) {
	// Beta is the separate research extension (already covers channel and update
	// outcomes), never sent on the authority of PingSet alone.
	if strings.Contains((Ping{}).Body(), `"beta"`) {
		t.Fatal("daily count alone included research")
	}
	want := strings.Fields("beta kind format id app build surface os lang lang_auto sys_lang games")
	var got []string
	typ := reflect.TypeFor[Ping]()
	for i := range typ.NumField() {
		name, _, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		got = append(got, name)
	}
	if PingSet != 1 || !slices.Equal(got, want) {
		t.Errorf("the fields sent or PingSet (%d) changed: %v", PingSet, got)
	}
}

func TestPingWords(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"zh-Hans-CN", "zh-Hans"}, {"zh-CN", "zh-Hans"}, {"zh-TW", "zh-Hant"}, {"zh_HK.UTF-8", "zh-Hant"},
		{"de-DE", "de"}, {"en_US.UTF-8", "en"}, {"ja", "ja"}, {"C", "und"}, {"", "und"}, {"POSIX", "und"}, {"x1-y", "und"},
	} {
		if got := PingSysLang(c.in); got != c.want {
			t.Errorf("PingSysLang(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if PingLang("zh-TW") != "zh-Hant" || PingLang("zh") != "zh" || PingLang("ko") != "ko" || PingLang("en") != "en" {
		t.Error("PingLang")
	}
	if PingOS("windows", 26100) != "windows-11" || PingOS("windows", 19045) != "windows-10" || PingOS("windows", 0) != "windows-other" ||
		PingOS("linux", 0) != "linux" || PingOS("darwin", 0) != "macos" || PingOS("freebsd", 0) != "other" {
		t.Error("PingOS")
	}
	seen := map[string]bool{}
	for range 200 {
		id := NewID()
		if !ValidID(id) || seen[id] {
			t.Fatal("NewID", id)
		}
		seen[id] = true
	}
	for _, bad := range []string{"", "x", "00000000-0000-1000-8000-000000000000", "ABCDEF01-2345-4678-89AB-CDEF01234567", "abcdef01-2345-4678-89ab-cdef01234567 "} {
		if ValidID(bad) {
			t.Error("ValidID", bad)
		}
	}
	if got := PingGames([]string{"1.6", "", "1.5", "1.6", "1.7", "1.4", "1.3"}); !slices.Equal(got, []string{"1.3", "1.4", "1.5", "1.6"}) {
		t.Error(got)
	}
	if got := PingGames(nil); got == nil || len(got) != 0 {
		t.Error("games must be an empty list, not null")
	}
}

func TestPingURL(t *testing.T) {
	t.Setenv("RIMARCHO_FEEDBACK_RELAY", "https://relay.example/report")
	if got := PingURL(); got != "https://relay.example/ping" {
		t.Error(got)
	}
	t.Setenv("RIMARCHO_USAGE_PING", "off")
	if PingURL() != "" {
		t.Error("off")
	}
	t.Setenv("RIMARCHO_USAGE_PING", "http://127.0.0.1:8787/ping")
	if PingURL() != "http://127.0.0.1:8787/ping" {
		t.Error("override")
	}
}

func TestSendPingAnswers(t *testing.T) {
	status := http.StatusNoContent
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 1024)
		n, _ := r.Body.Read(b)
		got = string(b[:n])
		w.WriteHeader(status)
	}))
	defer srv.Close()
	body := Ping{Kind: "ping", Games: []string{}}.Body()
	if err := SendPing(context.Background(), nil, srv.URL+"/ping", "RimArcho/1.2.0", body); err != nil || got != body {
		t.Fatal(err, got)
	}
	status = http.StatusBadGateway
	if err := SendPing(context.Background(), nil, srv.URL+"/ping", "RimArcho/1.2.0", body); !errors.Is(err, ErrPingRetry) {
		t.Fatal(err)
	}
	status = http.StatusNotFound
	if err := SendPing(context.Background(), nil, srv.URL+"/ping", "RimArcho/1.2.0", body); err == nil || errors.Is(err, ErrPingRetry) {
		t.Fatal(err)
	}
	if err := SendPing(context.Background(), nil, "http://example.com/ping", "RimArcho/1.2.0", body); err == nil {
		t.Fatal("plain http to another computer")
	}
}

func TestMineAndForget(t *testing.T) {
	var paths, bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 256)
		n, _ := r.Body.Read(b)
		paths, bodies = append(paths, r.URL.Path), append(bodies, string(b[:n]))
		switch r.URL.Path {
		case "/mine":
			w.Write([]byte(`{"days":2,"first":"2026-12-04","last":"2026-12-05","facts":3,"connection_tests":["2026-12-05 bj auto"],"retention_days":180,"rows":["2026-12-05 1.2.0"]}`))
		case "/forget":
			w.Write([]byte(`{"deleted":5}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"not_found"}`))
		}
	}))
	defer srv.Close()
	id := NewID()
	h, err := Mine(context.Background(), nil, srv.URL+"/ping", "RimArcho/1.2.0", id)
	if err != nil || h.Days != 2 || h.Facts != 3 || len(h.ConnectionTests) != 1 || h.ConnectionTests[0] != "2026-12-05 bj auto" || h.Retention != 180 || len(h.Rows) != 1 {
		t.Fatal(h, err)
	}
	if n, err := Forget(context.Background(), nil, srv.URL+"/ping", "RimArcho/1.2.0", id); err != nil || n != 5 {
		t.Fatal(n, err)
	}
	if !slices.Equal(paths, []string{"/mine", "/forget"}) || bodies[0] != `{"id":"`+id+`"}` {
		t.Fatal(paths, bodies)
	}
	if _, err := Forget(context.Background(), nil, srv.URL+"/nothing/ping", "RimArcho/1.2.0", id); err == nil {
		t.Fatal("404")
	}
}
