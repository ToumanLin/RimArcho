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
	"time"
)

const PreviewOrigin = "https://network.zixianz.com"
const PartSize = 16 << 20

// Download concatenates fixed-size assets, never trusting paths from the
// descriptor. The expected digest comes from the signed feed or RSC build pin.
func Download(ctx context.Context, tr http.RoundTripper, dst, digest string, size int64) (err error) {
	raw, e := hex.DecodeString(digest)
	if e != nil || len(raw) != 32 || size < 0 || size > 200<<20 {
		return ErrInvalid
	}
	f, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer func() {
		err = errors.Join(err, f.Close())
		if err != nil {
			os.Remove(dst)
		}
	}()
	h := sha256.New()
	w := io.MultiWriter(f, h)
	c := http.Client{Transport: tr, Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if size > 2*PartSize {
		return downloadKnown(ctx, &c, f, digest, size)
	}
	var total int64
	for n := 0; n < 13; n++ {
		req, e := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("%s/%s/%d.bin", PreviewOrigin, digest, n), nil)
		if e != nil {
			return e
		}
		resp, e := c.Do(req)
		if e != nil {
			return e
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			return ErrInvalid
		}
		got, e := io.Copy(w, io.LimitReader(resp.Body, PartSize+1))
		resp.Body.Close()
		total += got
		if e != nil {
			return e
		}
		if got == 0 || got > PartSize || total > 200<<20 || size > 0 && total > size {
			return ErrInvalid
		}
		if (size == 0 || size == total) && hex.EncodeToString(h.Sum(nil)) == digest {
			return ctx.Err()
		}
		if got < PartSize || total == size {
			return ErrInvalid
		}
	}
	return ErrInvalid
}
