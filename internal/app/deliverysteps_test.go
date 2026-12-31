package app

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/ToumanLin/RimArcho/internal/selfupdate"
	"sync"
	"testing"
	"time"
)

// TestRule17DeliverySteps: 17 §2.2. Send a peak time band and mixed
// outcome once per stage even for many concurrent block requests.
func TestRule17DeliverySteps(t *testing.T) {
	ctx, s := watchSteps(t.Context())
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() { s.record("cdn", time.Duration(i)*time.Millisecond*20, i%2 == 0) })
	}
	wg.Wait()
	deliveryStep(ctx, "version")(errors.New("private.example"))
	if got := s.bands(); got != "cdn/mixed/lt3s,version/fail/lt250ms" {
		t.Fatal(got)
	}
	_, other := watchSteps(t.Context())
	if other.bands() != "" {
		t.Fatal("another download inherited data")
	}
}

func TestMeasuredArchiveSeparatesBadDigest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "payload") }))
	defer server.Close()
	c := &selfupdate.Client{HTTP: server.Client()}
	r := &selfupdate.Release{Zip: selfupdate.Asset{Name: "test.zip", URL: server.URL, Size: 7}, Sum: selfupdate.Asset{Name: "test.sha256", URL: server.URL}}
	for _, payload := range []string{"payload", "unexpected"} {
		ctx, steps := watchSteps(t.Context())
		_, err := measuredArchive(ctx, c, r, t.TempDir(), fmt.Appendf(nil, "%x", sha256.Sum256([]byte(payload))), nil)
		outcome := "ok"
		if payload != "payload" {
			outcome = "fail"
			if !errors.Is(err, selfupdate.ErrChecksum) {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		got := steps.bands()
		if !strings.Contains(got, "archive/ok/") || !strings.Contains(got, "verify/"+outcome+"/") || c.Verifying != nil {
			t.Fatal(got)
		}
	}
}
