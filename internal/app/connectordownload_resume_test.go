package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// rangeStart reads the open-ended request range in connectorServer.
func rangeStart(h string) int64 {
	h, ok := strings.CutPrefix(h, "bytes ")
	first, _, dash := strings.Cut(h, "-")
	n, err := strconv.ParseInt(first, 10, 64)
	if !ok || !dash || err != nil {
		return -1
	}
	return n
}

type connectorReply func(*http.Request) *http.Response

func (reply connectorReply) RoundTrip(req *http.Request) (*http.Response, error) {
	return reply(req), nil
}

const resumeBytes = "0123456789"

func resumeJob(name string, reply connectorReply) *connectorJob {
	ctx, cancel := context.WithCancel(context.Background())
	return &connectorJob{ctx: ctx, cancel: cancel, name: name, digest: fmt.Sprintf("%x", sha256.Sum256([]byte(resumeBytes))), url: "https://example.invalid/rsc", client: http.Client{Transport: reply}, step: func(int64, int64) {}}
}

func resumeResponse(code int, body string, length int64) *http.Response {
	h := http.Header{}
	h.Set("ETag", "\"asset\"")
	if code == 206 {
		h.Set("Content-Range", "bytes 4-9/10")
	}
	return &http.Response{StatusCode: code, ContentLength: length, Header: h, Body: io.NopCloser(strings.NewReader(body))}
}

func stopConnector(t *testing.T) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "rsc.exe")
	j := resumeJob(name, func(*http.Request) *http.Response { return resumeResponse(200, "0123", 10) })
	j.step = func(int64, int64) { j.cancel() }
	if err := j.run(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("installed partial", err)
	}
	return name
}

// TestRule17ConnectorCheckpoint: after cancellation or a crash only bytes
// matching a saved length, prefix checksum and release pin are resumed (17 §5).
func TestRule17ConnectorCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		label, part string
		resume      bool
	}{
		{"unchanged", "0123", true}, {"crash tail", "0123junk", true}, {"changed", "012x", false},
		{"truncated", "012", false}, {"missing record", "0123", false}, {"wrong pin", "0123", false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			name := stopConnector(t)
			var first [2]int64
			j := resumeJob(name, func(req *http.Request) *http.Response {
				if req.Header.Get("Accept-Encoding") != "identity" {
					t.Fatal(req.Header)
				}
				if tc.resume {
					if req.Header.Get("Range") != "bytes=4-" || req.Header.Get("If-Range") != "\"asset\"" || first != [2]int64{4, 10} {
						t.Fatal(req.Header, first)
					}
					return resumeResponse(206, "456789", 6)
				}
				if req.Header.Get("Range") != "" || req.Header.Get("If-Range") != "" {
					t.Fatal(req.Header)
				}
				return resumeResponse(200, resumeBytes, 10)
			})
			j.step = func(done, total int64) {
				if first[0] == 0 {
					first = [2]int64{done, total}
				}
			}
			if err := os.WriteFile(j.part(), []byte(tc.part), 0600); err != nil {
				t.Fatal(err)
			}
			switch tc.label {
			case "missing record":
				if err := os.Remove(j.checkpoint()); err != nil {
					t.Fatal(err)
				}
			case "wrong pin":
				b, err := os.ReadFile(j.checkpoint())
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(j.checkpoint(), []byte(strings.ReplaceAll(string(b), j.digest, "different")), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := j.run(); err != nil || !checkedConnector(name, j.digest) {
				t.Fatal(err)
			}
			if files, err := os.ReadDir(filepath.Dir(name)); err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
		})
	}
}

// TestRule17ConnectorRangeGate: a changed validator, inconsistent range or
// refusal calls for a fresh GET, never appending a suspect body (17 §5).
func TestRule17ConnectorRangeGate(t *testing.T) {
	pause := connectorPause
	connectorPause = 0
	t.Cleanup(func() { connectorPause = pause })
	for _, bad := range []string{"start", "end", "total", "length", "tag", "encoding", "416"} {
		t.Run(bad, func(t *testing.T) {
			name := stopConnector(t)
			calls := 0
			j := resumeJob(name, func(req *http.Request) *http.Response {
				calls++
				if calls > 1 {
					if calls != 2 || req.Header.Get("Range") != "" || req.Header.Get("If-Range") != "" {
						t.Fatal(calls, req.Header)
					}
					return resumeResponse(200, resumeBytes, 10)
				}
				r := resumeResponse(206, "xxxxxx", 6)
				switch bad {
				case "start":
					r.Header.Set("Content-Range", "bytes 3-9/10")
				case "end":
					r.Header.Set("Content-Range", "bytes 4-8/10")
				case "total":
					r.Header.Set("Content-Range", "bytes 4-9/11")
				case "length":
					r.ContentLength = 7
				case "tag":
					r.Header.Set("ETag", "\"other\"")
				case "encoding":
					r.Header.Set("Content-Encoding", "gzip")
				case "416":
					r.StatusCode = 416
				}
				return r
			})
			if err := j.run(); err != nil || calls != 2 || !checkedConnector(name, j.digest) {
				t.Fatal(err, calls)
			}
		})
	}
}

// TestRule17ConnectorRetain: an interrupted 200 restart cannot erase a
// longer checkpoint; offline retries still report its original total (17 §5).
func TestRule17ConnectorRetain(t *testing.T) {
	name := stopConnector(t)
	j := resumeJob(name, func(*http.Request) *http.Response { return resumeResponse(200, "01", 10) })
	j.step = func(int64, int64) { j.cancel() }
	if err := j.run(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	j = resumeJob(name, func(*http.Request) *http.Response { return resumeResponse(404, "", 0) })
	var d *ConnectorDownloadError
	if err := j.run(); !errors.As(err, &d) || d.Done != 4 || d.Total != 10 {
		t.Fatal(err)
	}
	b, err := os.ReadFile(j.part())
	if err != nil || string(b) != "0123" {
		t.Fatal(string(b), err)
	}
}

// TestRule17ConnectorFinalPin: a matching range is not proof of integrity.
// Reject wrong completed bytes and clear the poisoned checkpoint (17 §5).
func TestRule17ConnectorFinalPin(t *testing.T) {
	name := stopConnector(t)
	j := resumeJob(name, func(*http.Request) *http.Response { return resumeResponse(206, "45678X", 6) })
	if err := j.run(); !errors.Is(err, ErrConnectorIntegrity) {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(filepath.Dir(name)); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}

// TestRule17ConnectorPrivatePart: resuming never appends through another
// file's hard link, even when its bytes match the checkpoint (17 §5).
func TestRule17ConnectorPrivatePart(t *testing.T) {
	name := stopConnector(t)
	j := resumeJob(name, func(*http.Request) *http.Response { return resumeResponse(206, "456789", 6) })
	other := name + ".other"
	if err := os.Link(j.part(), other); err != nil {
		t.Skip(err)
	}
	if err := j.run(); err != nil || !checkedConnector(name, j.digest) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(other); err != nil || string(b) != "0123" {
		t.Fatal(string(b), err)
	}
}

// TestRule17ConnectorInFlight: a long download has a checkpoint even
// before a job gets a chance to handle an interruption (17 §5).
func TestRule17ConnectorInFlight(t *testing.T) {
	name := filepath.Join(t.TempDir(), "rsc.exe")
	j := resumeJob(name, nil)
	defer j.cancel()
	f, err := os.Create(j.part())
	if err != nil {
		t.Fatal(err)
	}
	const block = 4 << 20
	p := connectorPrefix{Digest: j.digest, Total: block + 10, sum: sha256.New()}
	err = j.stream(f, strings.NewReader(strings.Repeat("x", block+5)), &p, false)
	if err = errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
	next := resumeJob(name, nil)
	defer next.cancel()
	if ok, err := next.restorePrefix(); err != nil || !ok || next.kept.Size != block {
		t.Fatal(ok, err, next.kept.Size)
	}
	if st, err := os.Stat(next.part()); err != nil || st.Size() != block {
		t.Fatal(st, err)
	}
}
