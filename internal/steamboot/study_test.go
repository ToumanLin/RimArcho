package steamboot

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/coder/websocket"
	"strings"
	"testing"
)

type studyTransport func(*http.Request) (*http.Response, error)

func (f studyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestRule17StudyPrefix: 17 §2.2 requests only a fixed prefix and rejects short or HTML replies.
func TestRule17StudyPrefix(t *testing.T) {
	for _, tc := range []struct {
		status, size int
		span, mime   string
		ok           bool
	}{
		{206, 65536, "bytes 0-65535/81000", "application/octet-stream", true},
		{206, 65536, "bytes 1-65536/81000", "application/octet-stream", false},
		{200, 65535, "", "", false}, {200, 65536, "", "text/html; charset=utf-8", false},
		{403, 65536, "", "", false},
	} {
		c := &http.Client{Transport: studyTransport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Range") != "bytes=0-65535" {
				t.Fatal("unbounded")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": {tc.mime}, "Content-Range": {tc.span}}, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", tc.size)))}, nil
		})}
		if prefixProbe(context.Background(), c, "example.invalid", "chunk") != tc.ok {
			t.Fatal(tc)
		}
	}
}

// TestRule17StudyStages: 17 §2.2. Report attempted stages, keep fallback
// and rate limiting, and distinguish missing peers from failed probes.
func TestRule17StudyStages(t *testing.T) {
	const cmOK = "directory+ connect+ login+ cm+ "
	const catalog = cmOK + "rsc+ catalog+ "
	for _, tc := range []struct{ name, host, want string }{
		{"fallback", "", "directory- connect- cm-"},
		{"limited", "", "directory+ connect+ login- cm-"},
		{"catalog failure", "", cmOK + "rsc+ catalog-"},
		{"local", "st.dl.eccdnx.com", catalog + "noother- cncdn-"},
		{"other", "a.steamcontent.com", catalog + "cdn- nocn-"},
		{"cancel", "a.steamcontent.com", catalog + "cdn-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ws, err := websocket.Accept(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer ws.CloseNow()
				login := uint64(1)
				if tc.name == "limited" {
					login = 84
				}
				details := func(id uint64) msg {
					d := msg(nil).num(1, 1).num(2, id).num(5, App).num(14, 42)
					return msg(nil).str(1, string(d))
				}
				list := msg(nil).str(1, string(msg(nil).str(8, tc.host)))
				for i, body := range []msg{msg(nil).num(1, login), details(2009463077), details(BetaRSC), msg(nil).num(1, 7), list} {
					if _, _, err := ws.Read(ctx); err != nil {
						return
					}
					code, result := uint32(147), uint64(1)
					if i == 0 {
						code = 751
					}
					if i == 4 && tc.name == "catalog failure" {
						result = 2
					}
					h := msg(nil).fixed(11, uint64(i+1)).num(13, result)
					frame := le.AppendUint32(nil, code|1<<31)
					frame = le.AppendUint32(frame, uint32(len(h)))
					if err := ws.Write(ctx, websocket.MessageBinary, append(append(frame, h...), body...)); err != nil {
						return
					}
				}
			}))
			defer server.Close()
			fallback := false
			c := &http.Client{Transport: studyTransport(func(r *http.Request) (*http.Response, error) {
				switch r.URL.Host {
				case "api.steampowered.com":
					if tc.name == "fallback" {
						return nil, errInvalid
					}
					body := `{"response":{"serverlist":[{"endpoint":"test.steamserver.net:443"}]}}`
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
				case fallbackCM:
					fallback = true
					if tc.name != "fallback" {
						t.Error("unexpected fallback")
					}
				case "test.steamserver.net:443":
					req := r.Clone(r.Context())
					req.URL.Scheme, req.URL.Host = "http", server.Listener.Addr().String()
					return server.Client().Transport.RoundTrip(req)
				case tc.host:
					if tc.name == "cancel" {
						cancel()
					}
				default:
					t.Errorf("unexpected host %q", r.URL.Host)
				}
				return nil, errInvalid
			})}
			var got []string
			limited := 0
			Study(ctx, c, true, true, false, func(label string, d time.Duration, ok bool) {
				if (label == "nocn" || label == "noother") && d != 0 {
					t.Errorf("%s took %v", label, d)
				}
				if ok {
					got = append(got, label+"+")
				} else {
					got = append(got, label+"-")
				}
			}, func() { limited++ })
			if fallback != (tc.name == "fallback") {
				t.Fatal("wrong CM selection")
			}
			if strings.Join(got, " ") != tc.want || (limited == 1) != (tc.name == "limited") {
				t.Fatalf("got %v (limits %d), want %s", got, limited, tc.want)
			}
		})
	}
}

// TestRule17StudyTLS: 17 §2.2 classify manifest trust failures without
// sharing the certificate, server name or raw error.
func TestRule17StudyTLS(t *testing.T) {
	for _, x := range []struct {
		e    error
		want string
	}{
		{x509.HostnameError{Host: "example.invalid"}, "name"},
		{x509.UnknownAuthorityError{}, "issuer"},
		{x509.CertificateInvalidError{Reason: x509.Expired}, "time"},
		{errors.New("other"), "cert"},
	} {
		if got := certificateClass(&tls.CertificateVerificationError{Err: x.e}); got != x.want {
			t.Fatal(got)
		}
	}
	if certificateClass(context.DeadlineExceeded) != "" {
		t.Fatal("timeout")
	}
}
