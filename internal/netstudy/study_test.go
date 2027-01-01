package netstudy

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"github.com/ToumanLin/RimArcho/internal/netcfg"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/ToumanLin/RimArcho/internal/releasefeed"
)

// TestRule17StudyPlan: 17 §2.2 permits only signed, bounded weights over fixed targets.
func TestRule17StudyPlan(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	now := time.Now()
	seal := func(p any) []byte {
		b, _ := json.Marshal(p)
		data, _ := json.Marshal(releasefeed.Envelope{Payload: b, Signature: ed25519.Sign(priv, append([]byte(Domain), b...))})
		return data
	}
	p := Plan{3, now.Add(time.Hour).Unix(), [6]int{1, 0, 2}}
	blob := seal(p)
	got, e := verify(blob, pub, now)
	if e != nil || got != p {
		t.Fatal(e)
	}
	pick := func(int) int { return 0 }
	if got.pick(pick) != [6]bool{true, false, true} || (Plan{}).pick(pick) != [6]bool{} {
		t.Fatal("selection")
	}
	if _, e := verify(blob, pub, now.Add(time.Hour)); e == nil {
		t.Fatal("expired")
	}
	blob[len(blob)/2] ^= 1
	p.Weights[3] = 101
	for _, data := range [][]byte{blob, seal(p), seal(struct {
		Plan
		URL string
	}{got, "other"})} {
		if _, e := verify(data, pub, now); e == nil {
			t.Fatal("accepted invalid plan")
		}
	}
	for range 500 {
		set := Default().pick(func(n int) int { return n - 1 })
		if set != [6]bool{false, false, false, false, true, true} {
			t.Fatal(set)
		}
	}
}

// TestRule17StudyBudget: 17 §2.2 reserves the shared byte cap before concurrent socket I/O.
func TestRule17StudyBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := budget{stop: cancel}
	b.left.Store(MaxBytes)
	var wg sync.WaitGroup
	counts := make([]int, 8)
	for i := range counts {
		wg.Go(func() {
			buf := make([]byte, 65536)
			for {
				n, e := b.io(buf, func(p []byte) (int, error) { return len(p), nil })
				counts[i] += n
				if e != nil {
					return
				}
			}
		})
	}
	wg.Wait()
	total := 0
	for _, n := range counts {
		total += n
	}
	if total != MaxBytes || ctx.Err() == nil {
		t.Fatal(total)
	}
	b.limit()
	if !b.limited.Load() {
		t.Fatal("throttle")
	}
}

// TestRule17StudySelection: 17 §2.2 records original groups even if no
// request starts. A missing candidate never appears as a failed attempt.
func TestRule17StudySelection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := Report{Legs: map[string]string{}}
	q := round{r: &r}
	q.execute(ctx, [6]bool{false, true, true})
	q.record("httpother", 0, false)
	if r.HTTPOnly != 2 || r.Absent != 0 {
		t.Fatal(r)
	}
	r.HTTPOnly = 0
	q.record("nocn", 0, false)
	q.record("cdn", time.Second, false)
	if r.Selected != 6 || r.Absent != 1 || len(r.Legs) != 1 || r.Legs["cdn"] != "fail/lt3s" {
		t.Fatal(r)
	}
}

// TestRule17StudyMoved: 17 §2.2 never upload a paired observation through
// another configuration. The old client must stop before dialing.
func TestRule17StudyMoved(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b := budget{stop: cancel}
	c := b.client()
	defer c.CloseIdleConnections()
	netcfg.Configure(netcfg.Settings{Fallback: "off"})
	req, _ := http.NewRequestWithContext(ctx, "GET", "https://example.invalid", nil)
	_, e := c.Do(req)
	if e == nil || ctx.Err() == nil {
		t.Fatal("did not abandon old network")
	}
}
