package netcfg

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const uploadPath = "/suspect/upload/42"

// A dedicated bearer and ciphertext may go only to the exact relay route
// or a loopback fixture in tests, never a redirect destination.
func TestUploadEndpoint(t *testing.T) {
	const host = "https://feedback.zixianz.com"
	for _, base := range []string{host, "http://127.0.0.1:1234", "http://[::1]:1234"} {
		if !uploadEndpoint(base + uploadPath) {
			t.Error(base)
		}
	}
	for _, base := range []string{"http://feedback.zixianz.com", host + ":443", host + ".invalid", host + "@localhost", "https://user@feedback.zixianz.com", "https://192.0.2.1", "ftp://localhost"} {
		if uploadEndpoint(base + uploadPath) {
			t.Error(base)
		}
	}
	for _, suffix := range []string{"", "0", "01", "-1", "%31", "42/", "42#", "42?", "42?x=1", "42/sample", "../42"} {
		if uploadEndpoint(host + "/suspect/upload/" + suffix) {
			t.Error(suffix)
		}
	}
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	for _, in := range []struct {
		token string
		b     []byte
	}{{"", []byte{1}}, {"secret", nil}, {"secret", make([]byte, 21<<20+1)}, {"secret", []byte{1}}} {
		err := UploadChunks(t.Context(), s.URL+uploadPath, in.token, in.b, nil)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatal(hits.Load())
	}
}

// Resume counts out-of-order chunks once, retries only missing data, and
// repeats completion without sending a chunk header or replaying the file.
func TestUploadResume(t *testing.T) {
	b := make([]byte, 3<<20+7)
	for i := range b {
		b[i] = byte(i * 17)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(b))
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer upload-only" || r.Header.Get("X-Upload-SHA256") != sum || r.Header.Get("X-Upload-Size") != "3145735" {
			t.Error("wrong upload headers")
		}
		data, _ := io.ReadAll(r.Body)
		hash := r.Header.Get("X-Chunk-SHA256")
		if r.Method != "PUT" && (len(data) != 0 || hash != "") {
			t.Error("unexpected chunk")
		}
		switch n {
		case 1, 7:
			if r.Method != "GET" || r.URL.Path != uploadPath {
				t.Error(r.Method, r.URL)
			}
			fmt.Fprintf(w, `{"received":[2,0],"complete":%t}`, n == 7)
		case 2, 3, 4:
			i := 1
			if n == 4 {
				i = 3
			}
			part := b[i<<20 : min((i+1)<<20, len(b))]
			if r.Method != "PUT" || r.URL.Path != fmt.Sprintf("%s/%d", uploadPath, i) || !bytes.Equal(data, part) || hash != fmt.Sprintf("%x", sha256.Sum256(part)) {
				t.Error("wrong chunk", n)
			}
			if n == 2 {
				w.WriteHeader(503)
			}
		case 5, 6:
			if r.Method != "POST" || r.URL.Path != uploadPath+"/complete" {
				t.Error(r.Method, r.URL)
			}
			if n == 5 {
				w.WriteHeader(502)
			} else {
				io.WriteString(w, `{"ok":true,"complete":true}`)
			}
		default:
			t.Error("unexpected request")
		}
	}))
	defer s.Close()
	var got []int64
	progress := func(done, total int64) {
		if total != int64(len(b)) {
			t.Fatal(total)
		}
		got = append(got, done)
	}
	for range 2 {
		if err := UploadChunks(t.Context(), s.URL+uploadPath, "upload-only", b, progress); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 7 || !slices.Equal(got, []int64{2 << 20, 3 << 20, 3145735, 3145735}) {
		t.Fatal(calls.Load(), got)
	}
}

// Invalid status and permanent failures stop before any chunk is sent.
// Transient failures have a finite budget and errors omit server text.
func TestUploadFailures(t *testing.T) {
	for _, tc := range []struct {
		code int
		body string
		want int32
	}{
		{403, "secret", 1}, {503, "secret", 3}, {200, "{}", 1},
		{200, `{"received":[1],"complete":false}`, 1},
		{200, `{"received":[0,0],"complete":false}`, 1},
		{200, `{"received":[null],"complete":false}`, 1},
		{200, strings.Repeat(" ", 4097), 1},
	} {
		var hits atomic.Int32
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(tc.code)
			io.WriteString(w, tc.body)
		}))
		err := UploadChunks(t.Context(), s.URL+uploadPath, "secret", []byte{1}, nil)
		s.Close()
		if err == nil || strings.Contains(err.Error(), "secret") || hits.Load() != tc.want {
			t.Fatal(tc.code, err, hits.Load())
		}
	}
}

// The upload waits in the background file lane, leaving the last slot
// available to downloads, and obeys cancellation both queued and in flight.
func TestUploadCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		cancel()
		<-r.Context().Done()
	}))
	defer s.Close()
	var slots []func()
	for range fileLimit - 1 {
		free, err := TransferSlot(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		defer free()
		slots = append(slots, free)
	}
	queued, stop := context.WithTimeout(ctx, 50*time.Millisecond)
	defer stop()
	upload := func(ctx context.Context) error { return UploadChunks(ctx, s.URL+uploadPath, "secret", []byte{1}, nil) }
	if err := upload(queued); !errors.Is(err, context.DeadlineExceeded) || hits.Load() != 0 {
		t.Fatal(err, hits.Load())
	}
	slots[0]()
	if err := upload(ctx); !errors.Is(err, context.Canceled) || hits.Load() != 1 {
		t.Fatal(err, hits.Load())
	}
}

// Explicit proxies carry only the CONNECT handshake outside TLS. A failed
// tunnel must not send the token or switch to a mirror.
func TestUploadProxy(t *testing.T) {
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != "CONNECT" || r.Host != "feedback.zixianz.com:443" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected proxy request")
		}
		w.WriteHeader(403)
	}))
	defer proxy.Close()
	defer Configure(current())
	Configure(Settings{Proxy: proxy.URL, Mirror: proxy.URL})
	err := UploadChunks(t.Context(), "https://feedback.zixianz.com"+uploadPath, "upload-only", []byte{1}, nil)
	if err == nil || hits.Load() != 3 {
		t.Fatal(err, hits.Load())
	}
}

// Cancellation after the first acknowledgement leaves the partial file
// resumable, including when the last chunk is exactly one MiB.
func TestUploadInterrupted(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		switch n {
		case 1:
			io.WriteString(w, `{"received":[],"complete":false}`)
		case 3:
			io.WriteString(w, `{"received":[0],"complete":false}`)
		case 2, 4:
			data, err := io.ReadAll(r.Body)
			if err != nil || len(data) != 1<<20 || r.URL.Path != fmt.Sprintf("%s/%d", uploadPath, n/2-1) || r.Method != "PUT" {
				t.Error("wrong chunk", n)
			}
		case 5:
			if r.Method != "POST" || r.URL.Path != uploadPath+"/complete" {
				t.Error("missing completion")
			}
			io.WriteString(w, `{"ok":true,"complete":true}`)
		default:
			t.Error("extra request")
		}
	}))
	defer s.Close()
	b := make([]byte, 2<<20)
	err := UploadChunks(ctx, s.URL+uploadPath, "upload-only", b, func(done, total int64) {
		if done == 1<<20 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || hits.Load() != 2 {
		t.Fatal(err, hits.Load())
	}
	if err := UploadChunks(t.Context(), s.URL+uploadPath, "upload-only", b, nil); err != nil || hits.Load() != 5 {
		t.Fatal(err, hits.Load())
	}
}
