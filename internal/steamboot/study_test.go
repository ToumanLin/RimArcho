package steamboot

import (
	"context"
	"io"
	"net/http"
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
