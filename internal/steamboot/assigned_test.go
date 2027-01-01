package steamboot

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// TestRule17CDNProtocols: 17 §2.2. HTTP-only assignments are not HTTPS
// candidates, missing assignments, or permission to use an unrelated host.
func TestRule17CDNProtocols(t *testing.T) {
	const cn = "dl.steam.clngaa.com"
	const other = "cache9-lax2.steamcontent.com"
	node := func(host, protocol string) msg { return msg(nil).str(8, host).str(12, protocol) }
	plain := node(cn, "unavailable").str(9, cn).str(1, "CDN")
	for _, entry := range []msg{plain.num(7, 1), plain.num(13, 1), node(cn, "unavailable").str(9, "invalid.example").str(1, "CDN")} {
		src, err := assigned(source{}, []msg{entry})
		if err != nil || len(src.local) != 0 {
			t.Fatal("ineligible cache accepted")
		}
	}
	s, e := assigned(source{}, []msg{plain, node(other, "unavailable")})
	if e != nil || s.httpOnly != 3 || len(s.local) != 1 || len(s.hosts) != 0 {
		t.Fatal(s, e)
	}
	s, e = assigned(source{}, []msg{plain, node(other, "mandatory")})
	if e != nil || s.httpOnly != 1 || len(s.hosts) != 1 || s.hosts[0] != other {
		t.Fatal(s, e)
	}
	s, e = assigned(source{}, []msg{plain, node(cn, "optional"), node(other, "")})
	if e != nil || s.httpOnly != 0 || len(s.hosts) != 2 {
		t.Fatal(s, e)
	}
	if _, e = assigned(source{}, []msg{plain.num(10, 1), node("invalid.example", "unavailable")}); e == nil {
		t.Fatal("empty or proxy-only directory accepted")
	}
}

// TestRule17SharedCDNQueue: 17 §2.2. One stalled transfer must not
// reserve later chunks. Each chunk is dispatched exactly once.
func TestRule17SharedCDNQueue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var seen [21]atomic.Int32
	var done atomic.Int32
	ready := make(chan struct{})
	err := transferChunks(ctx, len(seen), func(ctx context.Context, worker, chunk int) error {
		if seen[chunk].Add(1) != 1 || worker >= 4 {
			t.Error(worker, chunk)
		}
		if chunk == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ready:
				return nil
			}
		}
		if done.Add(1) == int32(len(seen)-1) {
			close(ready)
		}
		return nil
	})
	if err != nil || seen[0].Load() != 1 || done.Load() != 20 {
		t.Fatal(err)
	}
	cancel()
	if err = transferChunks(ctx, 2, nil); err != context.Canceled {
		t.Fatal(err)
	}
}
