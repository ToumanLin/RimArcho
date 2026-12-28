package netcfg

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

// TestRule17SchedulerOrder: files and metadata retain independent budgets.
// Downloads and visible work pass queued refreshes, equals run FIFO and
// research waits for both lanes to be idle (17 §2.2).
func TestRule17SchedulerOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := scheduler{files: lane{limit: 2}, metadata: lane{limit: 2}}
		ctx := context.Background()
		if priority(ctx, true) != PriorityDownload || priority(ctx, false) != PriorityVisible {
			t.Fatal("ordinary request priorities changed")
		}
		file, _ := s.acquire(ctx, true)
		first, _ := s.acquire(ctx, false)
		last, _ := s.acquire(ctx, false)
		type grant struct {
			id   string
			free func()
		}
		got := make(chan grant, 5)
		for _, job := range []struct {
			id string
			p  Priority
		}{{"probe", PriorityResearch}, {"refresh", PriorityBackground}, {"image", PriorityVisible},
			{"page", PriorityVisible}, {"download", PriorityDownload}} {
			go func() {
				free, err := s.acquire(WithPriority(ctx, job.p), false)
				if err != nil {
					t.Error(err)
					return
				}
				got <- grant{job.id, free}
			}()
			synctest.Wait()
		}
		next := func(id string) {
			t.Helper()
			synctest.Wait()
			if len(got) != 1 {
				t.Fatalf("want only %s, got %d grants", id, len(got))
			}
			g := <-got
			if g.id != id {
				t.Fatalf("got %s before %s", g.id, id)
			}
			g.free()
			g.free()
		}
		first()
		next("download")
		next("image")
		next("page")
		synctest.Wait()
		if len(got) != 0 {
			t.Fatal("refresh took the reserved slot")
		}
		last()
		next("refresh")
		synctest.Wait()
		if len(got) != 0 {
			t.Fatal("probe started during file transfer")
		}
		file()
		next("probe")
	})
}

// TestRule17SchedulerBounds: saturation is local to one class. Cancellation,
// timeout and a simultaneous handoff never strand a slot (17 §2.2).
func TestRule17SchedulerBounds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := scheduler{metadata: lane{limit: 2}}
		ctx := context.Background()
		first, _ := s.acquire(ctx, false)
		bg, cancel := context.WithCancel(WithPriority(ctx, PriorityBackground))
		done := make(chan error, queueLimit)
		for range queueLimit {
			go func() {
				_, err := s.acquire(bg, false)
				done <- err
			}()
		}
		synctest.Wait()
		if _, err := s.acquire(bg, false); !errors.Is(err, ErrQueueFull) {
			t.Fatal("unbounded queue", err)
		}
		visible, err := s.acquire(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		cancel()
		first()
		visible()
		for range queueLimit {
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		}
		hold, _ := s.acquire(ctx, false)
		if _, err := s.acquire(WithPriority(ctx, PriorityBackground), false); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("missing queue timeout", err)
		}
		hold()
		if s.metadata.active != 0 || len(s.metadata.waiting[PriorityBackground]) != 0 {
			t.Fatal("slot or queue entry leaked")
		}
	})
}

// TestRule17SchedulerHTTP: a download holds one slot through the body even
// with nested transports. Cancellation releases it before a late Close (17 §2.2).
func TestRule17SchedulerHTTP(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		for range fileLimit - 1 {
			free, err := TransferSlot(ctx, true)
			if err != nil {
				t.Fatal(err)
			}
			defer free()
		}
		base := transferFixture(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
		})
		client := &http.Client{Transport: TransferTransport{Base: base, Operation: "archive"}}
		q, cancel := context.WithCancel(ctx)
		req, _ := http.NewRequestWithContext(q, "GET", "https://fixture.invalid/file", nil)
		resp, err := SteadyDo(client, req, time.Minute, 1)
		if err != nil {
			t.Fatal(err)
		}
		short, stop := context.WithTimeout(ctx, time.Second)
		defer stop()
		if _, err := TransferSlot(short, true); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("slot released at headers", err)
		}
		cancel()
		free, err := TransferSlot(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		resp.Body.Close()
		free()
	})
}

// TestRule17SchedulerProxy: a full metadata lane still lets its admitted
// request reach the selected proxy, without another reservation (17 §2.2).
func TestRule17SchedulerProxy(t *testing.T) {
	Configure(Settings{Proxy: "http://proxy.invalid:8888"})
	defer Configure(Settings{})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for range metadataLimit - 1 {
		free, err := TransferSlot(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		defer free()
	}
	dialed := make(chan string, 2)
	base := New(&http.Transport{DialContext: func(_ context.Context, _, addr string) (net.Conn, error) {
		dialed <- addr
		return nil, errors.New("synthetic refusal")
	}})
	for _, tr := range []http.RoundTripper{TransferTransport{Base: base, Operation: "page"}, base} {
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://api.steampowered.com/fixture", nil)
		if _, err := tr.RoundTrip(req); err == nil || len(dialed) != 1 || <-dialed != "proxy.invalid:8888" {
			t.Fatalf("missing proxy attempt or recursive slot acquisition: %v", err)
		}
	}
}
