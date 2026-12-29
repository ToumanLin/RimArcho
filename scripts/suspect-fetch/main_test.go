package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"filippo.io/age"
	"github.com/ToumanLin/RimArcho/internal/feedback"
	"github.com/ToumanLin/RimArcho/internal/samplebox"
)

func TestDownloadIdentityBeforeSave(t *testing.T) {
	body := []byte("age-encryption.org/v1\nsynthetic")
	size, hash := strconv.Itoa(len(body)), fmt.Sprintf("%x", sha256.Sum256(body))
	out := filepath.Join(t.TempDir(), "report.age")
	download := func(b []byte, n, digest string, duplicate bool) error {
		r := &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b)), Header: make(http.Header)}
		if n != "" {
			r.Header.Set("X-Upload-Size", n)
		}
		if digest != "" {
			r.Header.Set("X-Upload-SHA256", digest)
		}
		if duplicate {
			r.Header.Add("X-Upload-SHA256", digest)
		}
		return saveResponse(r, out)
	}
	for _, tc := range []struct {
		data      []byte
		n, digest string
		duplicate bool
	}{
		{body, "", hash, false},
		{body, size, "", false},
		{body, "1", hash, false},
		{body, size, hash, true},
		{body[:len(body)-1], size, hash, false},
		{[]byte("age-encryption.org/v1\nSynthetic"), size, hash, false},
	} {
		if download(tc.data, tc.n, tc.digest, tc.duplicate) == nil {
			t.Fatal("accepted invalid download")
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("left a file after failed verification")
		}
	}
	if err := download(body, size, hash, false); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(out); err != nil || !bytes.Equal(got, body) {
		t.Fatal("download mismatch")
	}
}

func TestOfflineInspection(t *testing.T) {
	k, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	b := []byte("synthetic sample only")
	f := feedback.SuspectFile{Path: "../escape.exe", Size: int64(len(b)), SHA256: fmt.Sprintf("%x", sha256.Sum256(b))}
	sealed, err := samplebox.Seal(k.Recipient().String(), 12, []feedback.SuspectFile{f}, b)
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	in, key, out := filepath.Join(d, "test.age"), filepath.Join(d, "id"), filepath.Join(d, "review")
	if save(in, sealed) != nil || save(key, []byte("# synthetic\n"+k.String()+"\n")) != nil {
		t.Fatal("fixture")
	}
	if inspect(13, in, key, out) == nil {
		t.Fatal("wrong report")
	}
	if err = inspect(12, in, key, out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out, "01.sample"))
	if err != nil || !bytes.Equal(b, got) {
		t.Fatal("bytes mismatch")
	}
	if _, err = os.Stat(filepath.Join(d, "escape.exe")); !os.IsNotExist(err) {
		t.Fatal("used supplied name")
	}
	if inspect(12, in, key, out) == nil {
		t.Fatal("overwrote existing evidence")
	}
}
