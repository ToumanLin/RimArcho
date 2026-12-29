package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"filippo.io/age"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/samplebox"
)

func sampleFixture(t *testing.T) (*App, string, feedback.Suspect, []byte) {
	t.Helper()
	a := &App{Home: t.TempDir()}
	// Production passes the scanned physical path, not macOS's /var alias.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := bytes.Repeat([]byte("harmless synthetic evidence\n"), 50000)
	if err := os.WriteFile(filepath.Join(dir, "fixture.bin"), b, 0600); err != nil {
		t.Fatal(err)
	}
	s := feedback.Suspect{Format: 1, Workshop: "123", App: "1.3.3", Level: "high", Rules: []feedback.SuspectRule{{Rule: "program-files", Level: "high"}}, DLLs: []string{}, Files: []feedback.SuspectFile{{Path: "fixture.bin", Rule: "program-files", Kind: "script", Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}}}
	return a, dir, s, b
}

// 16 §4.5: retries send identical ciphertext, not a second report or edited files.
func TestRule16SuspectAttachmentRetry(t *testing.T) {
	a, dir, s, b := sampleFixture(t)
	k, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var reports, first, second int
	var cipher bytes.Buffer
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/suspect" {
			if r.Header.Get("X-Suspect-Attach") != "1" {
				t.Error("missing opt-in")
			}
			reports++
			var got feedback.Suspect
			if json.NewDecoder(r.Body).Decode(&got) != nil || got.Body() != s.Body() {
				t.Error("preview mismatch")
			}
			fmt.Fprint(w, `{"ok":true,"number":7,"token":"verdict","uploadToken":"attachment"}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer attachment" {
			t.Error("wrong token")
		}
		switch r.URL.Path {
		case "/suspect/upload/7":
			if first == 0 {
				fmt.Fprint(w, `{"received":[],"complete":false}`)
			} else {
				fmt.Fprint(w, `{"received":[0],"complete":false}`)
			}
		case "/suspect/upload/7/0":
			first++
			io.Copy(&cipher, r.Body)
			fmt.Fprint(w, `{"ok":true}`)
		case "/suspect/upload/7/1":
			second++
			if second == 1 {
				w.WriteHeader(409)
				return
			}
			io.Copy(&cipher, r.Body)
			fmt.Fprint(w, `{"ok":true}`)
		case "/suspect/upload/7/complete":
			fmt.Fprint(w, `{"ok":true,"complete":true}`)
		default:
			t.Error("unexpected request")
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	endpoint := srv.URL + "/suspect"
	err = a.submitSamples(t.Context(), dir, "fixture", s, endpoint, k.Recipient().String(), nil)
	var e *SuspectUploadError
	if !errors.As(err, &e) || e.Number != 7 {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(dir, "fixture.bin")); err != nil {
		t.Fatal(err)
	}
	if err = a.RetrySuspectUpload(t.Context(), 7, nil); err != nil {
		t.Fatal(err)
	}
	if a.RetrySuspectUpload(t.Context(), 7, nil) == nil {
		t.Fatal("consumed retry")
	}
	mu.Lock()
	defer mu.Unlock()
	if first != 1 || second != 2 || reports != 1 || bytes.Contains(cipher.Bytes(), b[:48]) {
		t.Fatal(first, second, reports)
	}
	files, got, err := samplebox.Open(k, 7, cipher.Bytes())
	if err != nil || !slices.Equal(files, s.Files) || !bytes.Equal(got, b) {
		t.Fatal("roundtrip", err)
	}
	if _, _, err = samplebox.Open(k, 8, cipher.Bytes()); err == nil {
		t.Fatal("wrong report")
	}
	corrupted := cipher.Bytes()
	corrupted[len(corrupted)-1] ^= 1
	if _, _, err = samplebox.Open(k, 7, corrupted); err == nil {
		t.Fatal("corruption")
	}
}

func TestSuspectAttachmentConsent(t *testing.T) {
	a, dir, s, _ := sampleFixture(t)
	if _, err := age.ParseX25519Recipient(string(bytes.TrimSpace([]byte(sampleRecipient)))); err != nil {
		t.Fatal("bad embedded public key")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/suspect" {
			t.Error("unexpected file transfer")
		}
		fmt.Fprint(w, `{"ok":true,"number":42,"token":"old"}`)
	}))
	defer srv.Close()
	t.Setenv("RIMARCHO_SUSPECT_URL", srv.URL+"/suspect")
	if err := a.SendSuspect(t.Context(), s, "test"); err != nil {
		t.Fatal(err)
	}
	var sent *SuspectUploadError
	if err := a.submitSamples(t.Context(), dir, "test", s, feedback.SuspectURL(), "", nil); !errors.As(err, &sent) || sent.Number != 0 {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readSamples(ctx, dir, s); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	s.Files[0].SHA256 = "wrong"
	if _, err := readSamples(t.Context(), dir, s); err == nil {
		t.Fatal("changed bytes")
	}
	s.Files[0].Size = samplebox.MaxBytes + 1
	if _, err := readSamples(t.Context(), dir, s); err == nil {
		t.Fatal("oversize")
	}
}

// 16 §4.5: report-only sends mask all path components; an accepted report
// whose receipt cannot be stored is not reported as an unsent submission.
func TestSuspectMetadataReceiptFailure(t *testing.T) {
	a, _, s, _ := sampleFixture(t)
	s.Files[0].Path = "Profiles/Example/Example.cmd"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if strings.Contains(string(data), "Example") || !strings.Contains(string(data), `"path":"file-1"`) || r.Header.Get("X-Suspect-Attach") != "" {
			t.Errorf("metadata: %s", data)
		}
		fmt.Fprint(w, `{"ok":true,"number":42,"token":"private"}`)
	}))
	defer srv.Close()
	t.Setenv("RIMARCHO_SUSPECT_URL", srv.URL)
	if err := os.Mkdir(filepath.Join(a.Home, feedback.ReportsFile+".tmp"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := a.SendSuspect(t.Context(), s, "test"); !errors.Is(err, ErrSuspectReceipt) {
		t.Fatal(err)
	}
	if s.Files[0].Path != "Profiles/Example/Example.cmd" {
		t.Fatal("mutated local manifest")
	}
}
