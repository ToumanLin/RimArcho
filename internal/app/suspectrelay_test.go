package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	"github.com/ToumanLin/RimArcho/internal/samplebox"
	"github.com/ToumanLin/RimArcho/internal/testkit/hide"
)

// TestSuspectRelayRoundTrip runs the Go sender against the Worker and Durable
// Object with in-memory bindings. No Cloudflare credentials or live storage.
func TestSuspectRelayRoundTrip(t *testing.T) {
	if os.Getenv("RIMARCHO_LOCAL_SAMPLE_E2E") != "1" {
		t.Skip("requires Node with node:sqlite")
	}
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	cmd := hide.Cmd(exec.CommandContext(ctx, "node", "../../feedback-relay/suspect-harness.mjs", "0"))
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stop(); cmd.Wait() }()
	scanner := bufio.NewScanner(out)
	if !scanner.Scan() {
		t.Fatal("missing harness")
	}
	endpoint := strings.TrimPrefix(scanner.Text(), "RIMARCHO_SUSPECT_URL=")
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") || !scanner.Scan() {
		t.Fatal("missing local receiver")
	}
	token := strings.TrimPrefix(scanner.Text(), "SUSPECT_SAMPLE_READER=")
	b := bytes.Repeat([]byte("rem curl start example only\n"), 50000)
	a, m := suspectFixture(t, map[string]string{"Tools/demo.cmd": string(b), "other.txt": "not included"})
	s, err := a.SuspectFor(m, "synthetic")
	if err != nil || len(s.Files) != 1 || s.Files[0].Path != "Tools/demo.cmd" || s.Truncated {
		t.Fatal("scan", err, s.Body())
	}
	dir := m.RealPath
	k, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	interrupted, cancel := context.WithCancel(ctx)
	defer cancel()
	err = a.submitSamples(interrupted, dir, "fixture", s, endpoint, k.Recipient().String(), func(done, total int64) {
		if done > 0 && done < total {
			cancel()
		}
	})
	var sent *SuspectUploadError
	if !errors.As(err, &sent) || sent.Number <= 0 || interrupted.Err() == nil {
		t.Fatal("did not interrupt after first chunk", err)
	}
	first := int64(-1)
	err = a.RetrySuspectUpload(ctx, sent.Number, func(done, total int64) {
		if first < 0 {
			first = done
		}
	})
	if err != nil || first != 1<<20 {
		t.Fatal("resume", err, first)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/upload/%d/sample", endpoint, sent.Number), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, samplebox.MaxWire+1))
	if err != nil || res.StatusCode != 200 {
		t.Fatal("reader", res.StatusCode, err)
	}
	files, got, err := samplebox.Open(k, sent.Number, data)
	if err != nil || !slices.Equal(files, s.Files) || !bytes.Equal(b, got) {
		t.Fatal("roundtrip mismatch", err)
	}
	t.Logf("resumed at %d, verified %d bytes", first, len(got))
}
