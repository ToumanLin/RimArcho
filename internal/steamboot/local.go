package steamboot

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ToumanLin/RimArcho/internal/netcfg"
)

// Only encrypted payload blocks can come over this transport. No manifest
// requests, redirect targets, cookies, proxy credentials or account keys.
// Steam issues a depot delivery query specifically for this anonymous CDN.
var chunkClient = netcfg.PublicSteamBlocks()

func localBlock(ctx context.Context, client *http.Client, h, permit string, key []byte, c msg) ([]byte, error) {
	n := c.u(5)
	if !localCDN(h) || !validPermit(permit) || n < 32 || n > maxBlock || n%16 != 0 || len(c.get(1)) != 20 {
		return nil, errInvalid
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+h+"/depot/294100/chunk/"+hex.EncodeToString(c.get(1)), nil)
	if err != nil {
		return nil, errInvalid
	}
	req.URL.RawQuery = strings.TrimPrefix(permit, "?")
	r, err := client.Do(req)
	if err != nil {
		return nil, errInvalid
	}
	defer r.Body.Close()
	if r.StatusCode != 200 || r.ContentLength != int64(n) || r.Header.Get("Content-Encoding") != "" {
		return nil, errInvalid
	}
	data := make([]byte, int(n))
	if _, err = io.ReadFull(r.Body, data); err != nil {
		return nil, errInvalid
	}
	// The expected plaintext digest and sizes came from the HTTPS manifest.
	// Fetch also checks the independent release SHA-256 before acceptance.
	return unpack(key, data, c)
}

func validPermit(q string) bool {
	if strings.TrimPrefix(q, "?") == "" || len(q) > 4096 {
		return false
	}
	for _, ch := range q {
		if ch < 33 || ch > 126 || ch == '#' {
			return false
		}
	}
	return true
}

// The bootstrap CM is anonymous, and is closed before data transfer.
// Never cache or log the returned query. Failure leaves HTTPS intact.
func anonymousPermit(ctx context.Context, s *cm, h string) string {
	if !localCDN(h) {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+h+"/", nil)
	if err != nil {
		return ""
	}
	if proxy, e := netcfg.ProxyFor(req); e != nil || proxy != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	b, e := s.call(ctx, 151, "ContentServerDirectory.GetCDNAuthToken", msg(nil).num(1, App).str(2, h).num(3, App))
	q := string(b.get(1))
	if e != nil || !validPermit(q) || b.u(2) <= uint64(time.Now().Unix()) {
		return ""
	}
	return q
}
