package releasefeed

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// Download at most two disjoint parts at a time, only when a signed length
// tells us exactly which parts exist. Never fetch a speculative tail.
func downloadKnown(ctx context.Context, c *http.Client, f *os.File, digest string, size int64) error {
	work, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	var retried atomic.Bool
	jobs := make(chan int64)
	for range 2 {
		wg.Go(func() {
			for at := range jobs {
				if work.Err() != nil {
					return
				}
				want := min(PartSize, size-at)
				err := fetchPart(work, c, f, digest, at, want)
				// One extra GET per archive, never for a status, digest or disk error.
				if work.Err() == nil && (errors.Is(err, netcfg.ErrStalled) || errors.Is(err, io.ErrUnexpectedEOF)) && retried.CompareAndSwap(false, true) {
					err = fetchPart(work, c, f, digest, at, want)
				}
				if err != nil {
					cancel(err)
					return
				}
			}
		})
	}
send:
	for at := int64(0); at < size; at += PartSize {
		select {
		case jobs <- at:
		case <-work.Done():
			break send
		}
	}
	close(jobs)
	wg.Wait()
	if work.Err() != nil {
		return context.Cause(work)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.NewSectionReader(f, 0, size))
	if err != nil {
		return err
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != digest {
		return ErrInvalid
	}
	return ctx.Err()
}

func fetchPart(ctx context.Context, c *http.Client, f *os.File, digest string, at, want int64) error {
	watch := netcfg.NewSteady(ctx, 20*time.Second, 1)
	defer watch.Stop()
	req, err := http.NewRequestWithContext(watch.Ctx, "GET", fmt.Sprintf("%s/%s/%d.bin", PreviewOrigin, digest, at/PartSize), nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return watch.Err(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.ContentLength > 0 && resp.ContentLength != want {
		return ErrInvalid
	}
	n, err := io.Copy(io.NewOffsetWriter(f, at), io.LimitReader(watch.Read(resp.Body), want))
	if err != nil {
		return watch.Err(err)
	}
	if n != want {
		return ErrInvalid
	}
	if extra, err := io.Copy(io.Discard, io.LimitReader(resp.Body, 1)); err != nil || extra != 0 {
		return ErrInvalid
	}
	return nil
}
